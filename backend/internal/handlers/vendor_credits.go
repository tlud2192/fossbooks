package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/tlud/fossboooks/backend/internal/models"
)

const vendorCreditSelect = `vc.id, vc.vendor_id, COALESCE(v.name,''), vc.txn_date::text,
	vc.number, vc.memo, vc.subtotal, vc.tax_amount, vc.total,
	vc.applied_amount, vc.created_at`

// vendorCreditLineInput accepts both "rate" and the bill-style "unit_price"
// alias. An explicit amount wins over quantity * rate.
type vendorCreditLineInput struct {
	ItemID           *int64  `json:"item_id"`
	Description      string  `json:"description"`
	Quantity         float64 `json:"quantity"`
	Rate             float64 `json:"rate"`
	UnitPrice        float64 `json:"unit_price"`
	Amount           float64 `json:"amount"`
	ExpenseAccountID *int64  `json:"expense_account_id"`
}

type vendorCreditInput struct {
	VendorID  int64                   `json:"vendor_id"`
	TxnDate   string                  `json:"txn_date"`
	Number    string                  `json:"number"`
	TaxCodeID *int64                  `json:"tax_code_id"`
	Memo      string                  `json:"memo"`
	Lines     []vendorCreditLineInput `json:"lines"`
	Items     []vendorCreditLineInput `json:"items"`
}

type vendorCreditApplyInput struct {
	BillID int64   `json:"bill_id"`
	Amount float64 `json:"amount"`
}

func inputVendorCreditLines(lines, items []vendorCreditLineInput) []vendorCreditLineInput {
	if len(lines) > 0 {
		return lines
	}
	return items
}

// prepareVendorCreditLines drops blank editor rows, validates the rest and
// recomputes each line amount from quantity * rate unless amount is explicit.
func (h *Handler) prepareVendorCreditLines(ctx context.Context, in []vendorCreditLineInput) ([]vendorCreditLineInput, float64, string) {
	lines := make([]vendorCreditLineInput, 0, len(in))
	subtotal := 0.0
	for _, line := range in {
		rate := line.Rate
		if rate == 0 && line.UnitPrice != 0 {
			rate = line.UnitPrice
		}
		if line.Description == "" && line.ItemID == nil && line.Quantity <= 0 && line.Amount == 0 && rate == 0 {
			continue
		}
		if line.ItemID != nil {
			if *line.ItemID <= 0 {
				return nil, 0, "invalid item_id"
			}
			if line.Description == "" {
				var name string
				if err := h.DB.QueryRow(ctx, `SELECT name FROM items WHERE id=$1`, *line.ItemID).Scan(&name); err != nil {
					return nil, 0, fmt.Sprintf("item %d not found", *line.ItemID)
				}
				line.Description = name
			} else {
				ok, err := exists(ctx, h.DB, `SELECT EXISTS (SELECT 1 FROM items WHERE id=$1)`, *line.ItemID)
				if err != nil {
					return nil, 0, err.Error()
				}
				if !ok {
					return nil, 0, fmt.Sprintf("item %d not found", *line.ItemID)
				}
			}
		}
		if line.Description == "" {
			return nil, 0, "each line needs a description"
		}
		if line.Quantity <= 0 {
			return nil, 0, "each line needs quantity>0"
		}
		if rate < 0 {
			return nil, 0, "rate must not be negative"
		}
		if line.ExpenseAccountID != nil {
			if *line.ExpenseAccountID <= 0 {
				return nil, 0, "invalid expense_account_id"
			}
			ok, err := exists(ctx, h.DB, `SELECT EXISTS (SELECT 1 FROM accounts WHERE id=$1)`, *line.ExpenseAccountID)
			if err != nil {
				return nil, 0, err.Error()
			}
			if !ok {
				return nil, 0, fmt.Sprintf("expense account %d not found", *line.ExpenseAccountID)
			}
		}
		amount := line.Amount
		if amount == 0 {
			amount = line.Quantity * rate
		} else if amount < 0 {
			return nil, 0, "line amount must not be negative"
		}
		line.Rate = rate
		line.Amount = roundMoney(amount)
		subtotal += line.Amount
		lines = append(lines, line)
	}
	return lines, roundMoney(subtotal), ""
}

func insertVendorCreditLines(ctx context.Context, tx pgx.Tx, creditID int64, lines []vendorCreditLineInput) error {
	for _, line := range lines {
		if _, err := tx.Exec(ctx, `
			INSERT INTO vendor_credit_lines (vendor_credit_id, item_id, description, quantity, rate, amount, expense_account_id)
			VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			creditID, line.ItemID, line.Description, line.Quantity, line.Rate, line.Amount, line.ExpenseAccountID,
		); err != nil {
			return err
		}
	}
	return nil
}

func (h *Handler) loadVendorCreditLines(ctx context.Context, creditID int64) ([]models.VendorCreditLine, error) {
	rows, err := h.DB.Query(ctx, `
		SELECT vcl.id, vcl.vendor_credit_id, vcl.item_id, COALESCE(it.name,''), vcl.description,
		       vcl.quantity, vcl.rate, vcl.amount, vcl.expense_account_id,
		       COALESCE(a.name,''), vcl.created_at
		FROM vendor_credit_lines vcl
		LEFT JOIN items it ON it.id=vcl.item_id
		LEFT JOIN accounts a ON a.id=vcl.expense_account_id
		WHERE vcl.vendor_credit_id=$1 ORDER BY vcl.id`, creditID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.VendorCreditLine{}
	for rows.Next() {
		var line models.VendorCreditLine
		if err := rows.Scan(&line.ID, &line.VendorCreditID, &line.ItemID, &line.ItemName,
			&line.Description, &line.Quantity, &line.Rate, &line.Amount,
			&line.ExpenseAccountID, &line.ExpenseAccountName, &line.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, line)
	}
	return out, rows.Err()
}

func (h *Handler) loadVendorCreditApplications(ctx context.Context, creditID int64) ([]models.VendorCreditApplication, error) {
	rows, err := h.DB.Query(ctx, `
		SELECT id, vendor_credit_id, bill_id, amount, applied_date::text, created_at
		FROM vendor_credit_applications WHERE vendor_credit_id=$1 ORDER BY id`, creditID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.VendorCreditApplication{}
	for rows.Next() {
		var app models.VendorCreditApplication
		if err := rows.Scan(&app.ID, &app.VendorCreditID, &app.BillID, &app.Amount,
			&app.AppliedDate, &app.CreatedAt); err != nil {
			return nil, err
		}
		// Bills have no number column; use a stable label derived from the id.
		app.BillNumber = fmt.Sprintf("BILL-%d", app.BillID)
		out = append(out, app)
	}
	return out, rows.Err()
}

// loadVendorCredits accepts a trusted, internally constructed WHERE clause.
func (h *Handler) loadVendorCredits(ctx context.Context, where string, args ...any) ([]models.VendorCredit, error) {
	rows, err := h.DB.Query(ctx, `SELECT `+vendorCreditSelect+` FROM vendor_credits vc
		LEFT JOIN vendors v ON v.id=vc.vendor_id `+where+` ORDER BY vc.txn_date DESC, vc.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	list := []models.VendorCredit{}
	for rows.Next() {
		var vc models.VendorCredit
		if err := rows.Scan(&vc.ID, &vc.VendorID, &vc.VendorName, &vc.TxnDate, &vc.Number,
			&vc.Memo, &vc.Subtotal, &vc.TaxAmount, &vc.Total,
			&vc.AppliedAmount, &vc.CreatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		vc.RemainingAmount = roundMoney(vc.Total - vc.AppliedAmount)
		vc.Lines = []models.VendorCreditLine{}
		vc.Applications = []models.VendorCreditApplication{}
		list = append(list, vc)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for i := range list {
		lines, err := h.loadVendorCreditLines(ctx, list[i].ID)
		if err != nil {
			return nil, err
		}
		apps, err := h.loadVendorCreditApplications(ctx, list[i].ID)
		if err != nil {
			return nil, err
		}
		list[i].Lines = lines
		list[i].Applications = apps
	}
	return list, nil
}

func (h *Handler) getVendorCredit(ctx context.Context, id int64) (models.VendorCredit, error) {
	list, err := h.loadVendorCredits(ctx, "WHERE vc.id=$1", id)
	if err != nil {
		return models.VendorCredit{}, err
	}
	if len(list) == 0 {
		return models.VendorCredit{}, fmt.Errorf("vendor credit not found")
	}
	return list[0], nil
}

func (h *Handler) ListVendorCredits(w http.ResponseWriter, r *http.Request) {
	list, err := h.loadVendorCredits(r.Context(), "")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) GetVendorCredit(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	vc, err := h.getVendorCredit(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "vendor credit not found")
		return
	}
	writeJSON(w, http.StatusOK, vc)
}

func (h *Handler) validateVendorCreditInput(ctx context.Context, in *vendorCreditInput) ([]vendorCreditLineInput, float64, string) {
	if in.VendorID <= 0 || !validDate(in.TxnDate) {
		return nil, 0, "vendor_id and valid txn_date required"
	}
	ok, err := exists(ctx, h.DB, `SELECT EXISTS (SELECT 1 FROM vendors WHERE id=$1)`, in.VendorID)
	if err != nil {
		return nil, 0, err.Error()
	}
	if !ok {
		return nil, 0, "vendor not found"
	}
	return h.prepareVendorCreditLines(ctx, inputVendorCreditLines(in.Lines, in.Items))
}

func (h *Handler) saveVendorCredit(w http.ResponseWriter, r *http.Request, id int64) {
	creating := id == 0
	var in vendorCreditInput
	if !decodeJSON(w, r, &in) {
		return
	}
	lines, subtotal, msg := h.validateVendorCreditInput(r.Context(), &in)
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	// The header tax code is input-only: vendor_credits stores the computed
	// tax_amount but has no tax_code_id column.
	tax := 0.0
	if in.TaxCodeID != nil {
		if *in.TaxCodeID <= 0 {
			writeError(w, http.StatusBadRequest, "invalid tax_code_id")
			return
		}
		var rate float64
		if err := h.DB.QueryRow(r.Context(), `SELECT rate FROM tax_codes WHERE id=$1`, *in.TaxCodeID).Scan(&rate); err != nil {
			writeError(w, http.StatusBadRequest, "tax code not found")
			return
		}
		tax = roundMoney(subtotal * rate)
	}
	total := roundMoney(subtotal + tax)

	tx, err := h.DB.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback(r.Context())

	var existingNumber string
	if creating {
		err = tx.QueryRow(r.Context(), `
			INSERT INTO vendor_credits (vendor_id, txn_date, number, memo, subtotal, tax_amount, total)
			VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`,
			in.VendorID, in.TxnDate, in.Number, in.Memo, subtotal, tax, total,
		).Scan(&id)
		if err != nil {
			dbError(w, err)
			return
		}
	} else {
		found, err := exists(r.Context(), tx, `SELECT EXISTS (SELECT 1 FROM vendor_credits WHERE id=$1)`, id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if !found {
			writeError(w, http.StatusNotFound, "vendor credit not found")
			return
		}
		var applied float64
		if err := tx.QueryRow(r.Context(), `
			SELECT number, applied_amount FROM vendor_credits WHERE id=$1`, id,
		).Scan(&existingNumber, &applied); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		// applied_amount and existing applications are preserved on update.
		if total < applied {
			writeError(w, http.StatusBadRequest, "total cannot be less than applied_amount")
			return
		}
	}

	number := in.Number
	if number == "" {
		if existingNumber != "" {
			number = existingNumber
		} else {
			number = fmt.Sprintf("VC-%d", id)
		}
	}
	if creating {
		_, err = tx.Exec(r.Context(), `UPDATE vendor_credits SET number=$1 WHERE id=$2`, number, id)
	} else {
		_, err = tx.Exec(r.Context(), `
			UPDATE vendor_credits SET vendor_id=$1, txn_date=$2, number=$3, memo=$4,
				subtotal=$5, tax_amount=$6, total=$7 WHERE id=$8`,
			in.VendorID, in.TxnDate, number, in.Memo, subtotal, tax, total, id)
	}
	if err != nil {
		dbError(w, err)
		return
	}

	if _, err := tx.Exec(r.Context(), `DELETE FROM vendor_credit_lines WHERE vendor_credit_id=$1`, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := insertVendorCreditLines(r.Context(), tx, id, lines); err != nil {
		dbError(w, err)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	vc, err := h.getVendorCredit(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	action := "update"
	if creating {
		action = "create"
	}
	h.audit(r.Context(), action, "vendor_credit", id, in.Memo)
	if creating {
		writeJSON(w, http.StatusCreated, vc)
	} else {
		writeJSON(w, http.StatusOK, vc)
	}
}

func (h *Handler) CreateVendorCredit(w http.ResponseWriter, r *http.Request) {
	h.saveVendorCredit(w, r, 0)
}

func (h *Handler) UpdateVendorCredit(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	h.saveVendorCredit(w, r, id)
}

// ApplyVendorCredit posts a credit to a bill without touching bank activity.
func (h *Handler) ApplyVendorCredit(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in vendorCreditApplyInput
	if !decodeJSON(w, r, &in) {
		return
	}
	amount := roundMoney(in.Amount)
	if in.BillID <= 0 || amount <= 0 {
		writeError(w, http.StatusBadRequest, "bill_id and amount>0 required")
		return
	}

	tx, err := h.DB.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback(r.Context())

	var creditVendorID int64
	var creditTotal, applied float64
	err = tx.QueryRow(r.Context(), `
		SELECT vendor_id, total, applied_amount FROM vendor_credits WHERE id=$1 FOR UPDATE`, id,
	).Scan(&creditVendorID, &creditTotal, &applied)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "vendor credit not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	remaining := roundMoney(creditTotal - applied)
	if remaining <= 0 {
		writeError(w, http.StatusBadRequest, "vendor credit has no remaining balance")
		return
	}
	if amount > remaining {
		writeError(w, http.StatusBadRequest, "amount exceeds vendor credit remaining balance")
		return
	}

	var billVendorID int64
	var billTotal, billPaid float64
	err = tx.QueryRow(r.Context(), `
		SELECT vendor_id, total, amount_paid FROM bills WHERE id=$1 FOR UPDATE`, in.BillID,
	).Scan(&billVendorID, &billTotal, &billPaid)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusBadRequest, "bill not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if billVendorID != creditVendorID {
		writeError(w, http.StatusBadRequest, "bill vendor does not match credit vendor")
		return
	}
	open := roundMoney(billTotal - billPaid)
	if open <= 0 {
		writeError(w, http.StatusBadRequest, "bill is already paid")
		return
	}
	if amount > open {
		writeError(w, http.StatusBadRequest, "amount exceeds bill open balance")
		return
	}

	if _, err := tx.Exec(r.Context(), `
		INSERT INTO vendor_credit_applications (vendor_credit_id, bill_id, amount)
		VALUES ($1,$2,$3)`, id, in.BillID, amount); err != nil {
		dbError(w, err)
		return
	}
	if _, err := tx.Exec(r.Context(), `
		UPDATE vendor_credits SET applied_amount=applied_amount+$2 WHERE id=$1`, id, amount); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err := tx.Exec(r.Context(), `
		UPDATE bills SET
			amount_paid = amount_paid + $2,
			status = CASE WHEN amount_paid + $2 >= total THEN 'paid' ELSE 'open' END
		WHERE id=$1`, in.BillID, amount); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	vc, err := h.getVendorCredit(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "apply", "vendor_credit", id, fmt.Sprintf("bill %d", in.BillID))
	writeJSON(w, http.StatusOK, vc)
}

func (h *Handler) DeleteVendorCredit(w http.ResponseWriter, r *http.Request) {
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

	found, err := exists(r.Context(), tx, `SELECT EXISTS (SELECT 1 FROM vendor_credits WHERE id=$1)`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "vendor credit not found")
		return
	}

	type application struct {
		billID int64
		amount float64
	}
	apps := []application{}
	rows, err := tx.Query(r.Context(), `
		SELECT bill_id, amount FROM vendor_credit_applications WHERE vendor_credit_id=$1`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	for rows.Next() {
		var app application
		if err := rows.Scan(&app.billID, &app.amount); err != nil {
			rows.Close()
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		apps = append(apps, app)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	rows.Close()

	// Reversing applications keeps bill balances consistent.
	for _, app := range apps {
		if _, err := tx.Exec(r.Context(), `
			UPDATE bills SET
				amount_paid = GREATEST(0, amount_paid - $2),
				status = CASE WHEN status='paid' AND amount_paid - $2 < total THEN 'open' ELSE status END
			WHERE id=$1`, app.billID, app.amount); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if _, err := tx.Exec(r.Context(), `DELETE FROM vendor_credit_applications WHERE vendor_credit_id=$1`, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err := tx.Exec(r.Context(), `DELETE FROM vendor_credit_lines WHERE vendor_credit_id=$1`, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err := tx.Exec(r.Context(), `DELETE FROM vendor_credits WHERE id=$1`, id); err != nil {
		dbError(w, err)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "delete", "vendor_credit", id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}
