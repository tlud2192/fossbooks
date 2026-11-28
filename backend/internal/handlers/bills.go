package handlers

import (
	"context"
	"fmt"
	"net/http"

	"github.com/tlud/fossboooks/backend/internal/models"
)

const billSelect = `b.id, b.vendor_id, COALESCE(v.name, ''), b.bill_date::text, b.due_date::text,
	b.status, b.memo, b.total, b.amount_paid, b.created_at`

const billPaymentColumns = `id, vendor_id, bill_id, date::text, amount, method, memo, created_at`

const billPaymentSelect = `bp.id, bp.vendor_id, COALESCE(v.name, ''), bp.bill_id, bp.date::text,
	bp.amount, bp.method, bp.memo, bp.created_at`

type billInput struct {
	VendorID int64          `json:"vendor_id"`
	BillDate string         `json:"bill_date"`
	DueDate  string         `json:"due_date"`
	Status   string         `json:"status"`
	Memo     string         `json:"memo"`
	Items    []documentLine `json:"items"`
}

type billPaymentInput struct {
	VendorID int64   `json:"vendor_id"`
	BillID   int64   `json:"bill_id"`
	Date     string  `json:"date"`
	Amount   float64 `json:"amount"`
	Method   string  `json:"method"`
	Memo     string  `json:"memo"`
}

func scanBill(row interface{ Scan(...any) error }) (models.Bill, error) {
	var b models.Bill
	err := row.Scan(&b.ID, &b.VendorID, &b.VendorName, &b.BillDate, &b.DueDate,
		&b.Status, &b.Memo, &b.Total, &b.AmountPaid, &b.CreatedAt)
	b.Items = []models.BillItem{}
	b.Balance = b.Total - b.AmountPaid
	return b, err
}

func scanBillPayment(row interface{ Scan(...any) error }) (models.BillPayment, error) {
	var p models.BillPayment
	err := row.Scan(&p.ID, &p.VendorID, &p.VendorName, &p.BillID, &p.Date,
		&p.Amount, &p.Method, &p.Memo, &p.CreatedAt)
	return p, err
}

func (h *Handler) loadBillItems(ctx context.Context, billID int64) ([]models.BillItem, error) {
	rows, err := h.DB.Query(ctx, `
		SELECT bi.id, bi.bill_id, bi.item_id, COALESCE(it.name,''), bi.description,
		       bi.quantity, bi.unit_price, bi.amount, bi.expense_account_id,
		       COALESCE(a.name,''), COALESCE(a.code,'')
		FROM bill_items bi
		LEFT JOIN items it ON it.id=bi.item_id
		LEFT JOIN accounts a ON a.id=bi.expense_account_id
		WHERE bi.bill_id=$1 ORDER BY bi.id`, billID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.BillItem{}
	for rows.Next() {
		var it models.BillItem
		if err := rows.Scan(&it.ID, &it.BillID, &it.ItemID, &it.ItemName, &it.Description,
			&it.Quantity, &it.UnitPrice, &it.Amount, &it.ExpenseAccountID,
			&it.AccountName, &it.AccountCode); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (h *Handler) loadBills(ctx context.Context, where string, args ...any) ([]models.Bill, error) {
	rows, err := h.DB.Query(ctx, `SELECT `+billSelect+` FROM bills b
		LEFT JOIN vendors v ON v.id=b.vendor_id `+where+` ORDER BY b.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	list := []models.Bill{}
	for rows.Next() {
		b, err := scanBill(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, b)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for i := range list {
		items, err := h.loadBillItems(ctx, list[i].ID)
		if err != nil {
			return nil, err
		}
		list[i].Items = items
	}
	return list, nil
}

func (h *Handler) getBill(ctx context.Context, id int64) (models.Bill, error) {
	list, err := h.loadBills(ctx, "WHERE b.id=$1", id)
	if err != nil {
		return models.Bill{}, err
	}
	if len(list) == 0 {
		return models.Bill{}, fmt.Errorf("bill not found")
	}
	return list[0], nil
}

func (h *Handler) loadBillPayments(ctx context.Context, where string, args ...any) ([]models.BillPayment, error) {
	rows, err := h.DB.Query(ctx, `SELECT `+billPaymentSelect+` FROM bill_payments bp
		LEFT JOIN vendors v ON v.id=bp.vendor_id `+where+` ORDER BY bp.date DESC, bp.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.BillPayment{}
	for rows.Next() {
		p, err := scanBillPayment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (h *Handler) ListBills(w http.ResponseWriter, r *http.Request) {
	list, err := h.loadBills(r.Context(), "")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) GetBill(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	b, err := h.getBill(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "bill not found")
		return
	}
	writeJSON(w, http.StatusOK, b)
}

func validBillStatus(s string) bool {
	switch s {
	case "", "draft", "open", "paid", "overdue":
		return true
	}
	return false
}

func (h *Handler) saveBill(w http.ResponseWriter, r *http.Request, id int64) {
	creating := id == 0
	var in billInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.VendorID <= 0 || !validDate(in.BillDate) || !validDate(in.DueDate) {
		writeError(w, http.StatusBadRequest, "vendor_id, bill_date, due_date required")
		return
	}
	if !validBillStatus(in.Status) {
		writeError(w, http.StatusBadRequest, "invalid status")
		return
	}
	if in.Status == "" {
		in.Status = "draft"
	}
	ok, err := exists(r.Context(), h.DB, `SELECT EXISTS (SELECT 1 FROM vendors WHERE id=$1)`, in.VendorID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !ok {
		writeError(w, http.StatusBadRequest, "vendor not found")
		return
	}
	lines, total, msg := h.prepareLines(r.Context(), in.Items, true)
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	tx, err := h.DB.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback(r.Context())
	if creating {
		err = tx.QueryRow(r.Context(), `
			INSERT INTO bills (vendor_id, bill_date, due_date, status, memo, total)
			VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`,
			in.VendorID, in.BillDate, in.DueDate, in.Status, in.Memo, total,
		).Scan(&id)
	} else {
		found, existsErr := exists(r.Context(), tx, `SELECT EXISTS (SELECT 1 FROM bills WHERE id=$1)`, id)
		if existsErr != nil {
			writeError(w, http.StatusInternalServerError, existsErr.Error())
			return
		}
		if !found {
			writeError(w, http.StatusNotFound, "bill not found")
			return
		}
		// amount_paid is deliberately preserved on update.
		_, err = tx.Exec(r.Context(), `
			UPDATE bills SET vendor_id=$1, bill_date=$2, due_date=$3, status=$4, memo=$5, total=$6
			WHERE id=$7`,
			in.VendorID, in.BillDate, in.DueDate, in.Status, in.Memo, total, id)
	}
	if err != nil {
		dbError(w, err)
		return
	}
	if _, err := tx.Exec(r.Context(), `DELETE FROM bill_items WHERE bill_id=$1`, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	for _, line := range lines {
		if _, err := tx.Exec(r.Context(), `
			INSERT INTO bill_items (bill_id, item_id, description, quantity, unit_price, amount, expense_account_id)
			VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			id, line.ItemID, line.Description, line.Quantity, line.UnitPrice, line.Amount, line.ExpenseAccountID); err != nil {
			dbError(w, err)
			return
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	b, err := h.getBill(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), map[bool]string{true: "create", false: "update"}[creating], "bill", id, in.Memo)
	if creating {
		writeJSON(w, http.StatusCreated, b)
	} else {
		writeJSON(w, http.StatusOK, b)
	}
}

// createBill is the non-HTTP counterpart of saveBill, used by recurring runs.
func (h *Handler) createBill(ctx context.Context, vendorID int64, billDate, dueDate, memo string, lines []documentLine, total float64) (models.Bill, error) {
	tx, err := h.DB.Begin(ctx)
	if err != nil {
		return models.Bill{}, err
	}
	defer tx.Rollback(ctx)
	var id int64
	err = tx.QueryRow(ctx, `
		INSERT INTO bills (vendor_id, bill_date, due_date, status, memo, total)
		VALUES ($1,$2,$3,'open',$4,$5) RETURNING id`,
		vendorID, billDate, dueDate, memo, total,
	).Scan(&id)
	if err != nil {
		return models.Bill{}, err
	}
	for _, line := range lines {
		if _, err := tx.Exec(ctx, `
			INSERT INTO bill_items (bill_id, item_id, description, quantity, unit_price, amount, expense_account_id)
			VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			id, line.ItemID, line.Description, line.Quantity, line.UnitPrice, line.Amount, line.ExpenseAccountID); err != nil {
			return models.Bill{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return models.Bill{}, err
	}
	h.audit(ctx, "create", "bill", id, memo)
	return h.getBill(ctx, id)
}

func (h *Handler) CreateBill(w http.ResponseWriter, r *http.Request) { h.saveBill(w, r, 0) }

func (h *Handler) UpdateBill(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	h.saveBill(w, r, id)
}

func (h *Handler) DeleteBill(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	tx, err := h.DB.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback(r.Context())
	if _, err := tx.Exec(r.Context(), `DELETE FROM bill_payments WHERE bill_id=$1`, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err := tx.Exec(r.Context(), `DELETE FROM bill_items WHERE bill_id=$1`, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	tag, err := tx.Exec(r.Context(), `DELETE FROM bills WHERE id=$1`, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "bill not found")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "delete", "bill", id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

func (h *Handler) ListBillPayments(w http.ResponseWriter, r *http.Request) {
	list, err := h.loadBillPayments(r.Context(), "")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) CreateBillPayment(w http.ResponseWriter, r *http.Request) {
	var in billPaymentInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.BillID <= 0 || !validDate(in.Date) || in.Amount <= 0 {
		writeError(w, http.StatusBadRequest, "bill_id, date, positive amount required")
		return
	}
	var billVendorID int64
	err := h.DB.QueryRow(r.Context(), `SELECT vendor_id FROM bills WHERE id=$1`, in.BillID).Scan(&billVendorID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bill not found")
		return
	}
	if in.VendorID <= 0 {
		in.VendorID = billVendorID
	}
	if in.VendorID != billVendorID {
		writeError(w, http.StatusBadRequest, "vendor does not match bill")
		return
	}

	tx, err := h.DB.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback(r.Context())
	var p models.BillPayment
	err = tx.QueryRow(r.Context(), `
		INSERT INTO bill_payments (vendor_id, bill_id, date, amount, method, memo)
		VALUES ($1,$2,$3,$4,$5,$6) RETURNING `+billPaymentColumns,
		in.VendorID, in.BillID, in.Date, in.Amount, in.Method, in.Memo,
	).Scan(&p.ID, &p.VendorID, &p.BillID, &p.Date, &p.Amount, &p.Method, &p.Memo, &p.CreatedAt)
	if err != nil {
		dbError(w, err)
		return
	}
	if _, err := tx.Exec(r.Context(), `
		UPDATE bills SET
			amount_paid = amount_paid + $2,
			status = CASE WHEN amount_paid + $2 >= total THEN 'paid' ELSE 'open' END
		WHERE id=$1`, in.BillID, in.Amount); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "create", "bill_payment", p.ID, in.Memo)
	p.VendorName, _ = h.vendorName(r.Context(), p.VendorID)
	writeJSON(w, http.StatusCreated, p)
}

func (h *Handler) vendorName(ctx context.Context, id int64) (string, error) {
	var name string
	err := h.DB.QueryRow(ctx, `SELECT name FROM vendors WHERE id=$1`, id).Scan(&name)
	return name, err
}

func (h *Handler) DeleteBillPayment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	tx, err := h.DB.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback(r.Context())
	var billID int64
	var amount float64
	err = tx.QueryRow(r.Context(), `SELECT bill_id, amount FROM bill_payments WHERE id=$1`, id).
		Scan(&billID, &amount)
	if err != nil {
		writeError(w, http.StatusNotFound, "bill payment not found")
		return
	}
	if _, err := tx.Exec(r.Context(), `
		UPDATE bills SET
			amount_paid = GREATEST(0, amount_paid - $2),
			status = CASE WHEN amount_paid - $2 < total AND status='paid' THEN 'open' ELSE status END
		WHERE id=$1`, billID, amount); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err := tx.Exec(r.Context(), `DELETE FROM bill_payments WHERE id=$1`, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "delete", "bill_payment", id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}
