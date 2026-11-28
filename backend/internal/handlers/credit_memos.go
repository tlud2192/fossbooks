package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/tlud/fossboooks/backend/internal/models"
)

const creditMemoSelect = `cm.id, cm.customer_id, COALESCE(c.name,''), cm.txn_date::text,
	cm.number, cm.tax_code_id, cm.memo, cm.subtotal, cm.tax_amount, cm.total,
	cm.applied_amount, cm.created_at`

type creditMemoInput struct {
	CustomerID int64           `json:"customer_id"`
	TxnDate    string          `json:"txn_date"`
	Number     string          `json:"number"`
	TaxCodeID  *int64          `json:"tax_code_id"`
	Memo       string          `json:"memo"`
	Lines      []coreLineInput `json:"lines"`
	Items      []coreLineInput `json:"items"`
}

type creditMemoApplyInput struct {
	InvoiceID int64   `json:"invoice_id"`
	Amount    float64 `json:"amount"`
}

func insertCreditMemoLines(ctx context.Context, tx pgx.Tx, memoID int64, lines []coreLineInput) error {
	for _, line := range lines {
		if _, err := tx.Exec(ctx, `
			INSERT INTO credit_memo_lines (credit_memo_id, item_id, description, quantity, rate, amount, tax_code_id)
			VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			memoID, line.ItemID, line.Description, line.Quantity, line.Rate, line.Amount, line.TaxCodeID,
		); err != nil {
			return err
		}
	}
	return nil
}

func (h *Handler) loadCreditMemoLines(ctx context.Context, memoID int64) ([]models.CreditMemoLine, error) {
	rows, err := h.DB.Query(ctx, `
		SELECT cml.id, cml.credit_memo_id, cml.item_id, COALESCE(it.name,''), cml.description,
		       cml.quantity, cml.rate, cml.amount, cml.tax_code_id, COALESCE(tc.name,''),
		       COALESCE(tc.rate,0), cml.created_at
		FROM credit_memo_lines cml
		LEFT JOIN items it ON it.id=cml.item_id
		LEFT JOIN tax_codes tc ON tc.id=cml.tax_code_id
		WHERE cml.credit_memo_id=$1 ORDER BY cml.id`, memoID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.CreditMemoLine{}
	for rows.Next() {
		var line models.CreditMemoLine
		if err := rows.Scan(&line.ID, &line.CreditMemoID, &line.ItemID, &line.ItemName,
			&line.Description, &line.Quantity, &line.Rate, &line.Amount, &line.TaxCodeID,
			&line.TaxCodeName, &line.TaxRate, &line.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, line)
	}
	return out, rows.Err()
}

func (h *Handler) loadCreditMemoApplications(ctx context.Context, memoID int64) ([]models.CreditMemoApplication, error) {
	rows, err := h.DB.Query(ctx, `
		SELECT id, credit_memo_id, invoice_id, amount, applied_date::text, created_at
		FROM credit_memo_applications WHERE credit_memo_id=$1 ORDER BY id`, memoID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.CreditMemoApplication{}
	for rows.Next() {
		var app models.CreditMemoApplication
		if err := rows.Scan(&app.ID, &app.CreditMemoID, &app.InvoiceID, &app.Amount,
			&app.AppliedDate, &app.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, app)
	}
	return out, rows.Err()
}

// loadCreditMemos accepts a trusted, internally constructed WHERE clause.
func (h *Handler) loadCreditMemos(ctx context.Context, where string, args ...any) ([]models.CreditMemo, error) {
	rows, err := h.DB.Query(ctx, `SELECT `+creditMemoSelect+` FROM credit_memos cm
		LEFT JOIN customers c ON c.id=cm.customer_id `+where+` ORDER BY cm.txn_date DESC, cm.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	list := []models.CreditMemo{}
	for rows.Next() {
		var cm models.CreditMemo
		if err := rows.Scan(&cm.ID, &cm.CustomerID, &cm.CustomerName, &cm.TxnDate, &cm.Number,
			&cm.TaxCodeID, &cm.Memo, &cm.Subtotal, &cm.TaxAmount, &cm.Total,
			&cm.AppliedAmount, &cm.CreatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		cm.Lines = []models.CreditMemoLine{}
		cm.Applications = []models.CreditMemoApplication{}
		list = append(list, cm)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for i := range list {
		lines, err := h.loadCreditMemoLines(ctx, list[i].ID)
		if err != nil {
			return nil, err
		}
		apps, err := h.loadCreditMemoApplications(ctx, list[i].ID)
		if err != nil {
			return nil, err
		}
		list[i].Lines = lines
		list[i].Applications = apps
	}
	return list, nil
}

func (h *Handler) getCreditMemo(ctx context.Context, id int64) (models.CreditMemo, error) {
	list, err := h.loadCreditMemos(ctx, "WHERE cm.id=$1", id)
	if err != nil {
		return models.CreditMemo{}, err
	}
	if len(list) == 0 {
		return models.CreditMemo{}, fmt.Errorf("credit memo not found")
	}
	return list[0], nil
}

func (h *Handler) ListCreditMemos(w http.ResponseWriter, r *http.Request) {
	list, err := h.loadCreditMemos(r.Context(), "")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) GetCreditMemo(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	cm, err := h.getCreditMemo(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "credit memo not found")
		return
	}
	writeJSON(w, http.StatusOK, cm)
}

func (h *Handler) validateCreditMemoInput(ctx context.Context, in *creditMemoInput) ([]coreLineInput, float64, float64, string) {
	if in.CustomerID <= 0 || !validDate(in.TxnDate) {
		return nil, 0, 0, "customer_id and valid txn_date required"
	}
	ok, err := exists(ctx, h.DB, `SELECT EXISTS (SELECT 1 FROM customers WHERE id=$1)`, in.CustomerID)
	if err != nil {
		return nil, 0, 0, err.Error()
	}
	if !ok {
		return nil, 0, 0, "customer not found"
	}
	return h.prepareCoreLines(ctx, inputCoreLines(in.Lines, in.Items), in.TaxCodeID)
}

func (h *Handler) saveCreditMemo(w http.ResponseWriter, r *http.Request, id int64) {
	creating := id == 0
	var in creditMemoInput
	if !decodeJSON(w, r, &in) {
		return
	}
	lines, subtotal, tax, msg := h.validateCreditMemoInput(r.Context(), &in)
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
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
			INSERT INTO credit_memos (customer_id, txn_date, number, tax_code_id, memo, subtotal, tax_amount, total)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
			in.CustomerID, in.TxnDate, in.Number, in.TaxCodeID, in.Memo, subtotal, tax, total,
		).Scan(&id)
		if err != nil {
			dbError(w, err)
			return
		}
	} else {
		found, err := exists(r.Context(), tx, `SELECT EXISTS (SELECT 1 FROM credit_memos WHERE id=$1)`, id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if !found {
			writeError(w, http.StatusNotFound, "credit memo not found")
			return
		}
		var applied float64
		if err := tx.QueryRow(r.Context(), `
			SELECT number, applied_amount FROM credit_memos WHERE id=$1`, id,
		).Scan(&existingNumber, &applied); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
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
			number = fmt.Sprintf("CM-%d", id)
		}
	}
	if creating {
		_, err = tx.Exec(r.Context(), `UPDATE credit_memos SET number=$1 WHERE id=$2`, number, id)
	} else {
		_, err = tx.Exec(r.Context(), `
			UPDATE credit_memos SET customer_id=$1, txn_date=$2, number=$3, tax_code_id=$4,
				memo=$5, subtotal=$6, tax_amount=$7, total=$8 WHERE id=$9`,
			in.CustomerID, in.TxnDate, number, in.TaxCodeID, in.Memo, subtotal, tax, total, id)
	}
	if err != nil {
		dbError(w, err)
		return
	}

	if _, err := tx.Exec(r.Context(), `DELETE FROM credit_memo_lines WHERE credit_memo_id=$1`, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := insertCreditMemoLines(r.Context(), tx, id, lines); err != nil {
		dbError(w, err)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	cm, err := h.getCreditMemo(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	action := "update"
	if creating {
		action = "create"
	}
	h.audit(r.Context(), action, "credit_memo", id, in.Memo)
	if creating {
		writeJSON(w, http.StatusCreated, cm)
	} else {
		writeJSON(w, http.StatusOK, cm)
	}
}

func (h *Handler) CreateCreditMemo(w http.ResponseWriter, r *http.Request) {
	h.saveCreditMemo(w, r, 0)
}

func (h *Handler) UpdateCreditMemo(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	h.saveCreditMemo(w, r, id)
}

// ApplyCreditMemo posts a credit to an invoice without touching bank activity.
func (h *Handler) ApplyCreditMemo(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in creditMemoApplyInput
	if !decodeJSON(w, r, &in) {
		return
	}
	amount := roundMoney(in.Amount)
	if in.InvoiceID <= 0 || amount <= 0 {
		writeError(w, http.StatusBadRequest, "invoice_id and amount>0 required")
		return
	}

	tx, err := h.DB.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback(r.Context())

	var memoTotal, applied float64
	err = tx.QueryRow(r.Context(), `
		SELECT total, applied_amount FROM credit_memos WHERE id=$1 FOR UPDATE`, id,
	).Scan(&memoTotal, &applied)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "credit memo not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	remaining := roundMoney(memoTotal - applied)
	if remaining <= 0 {
		writeError(w, http.StatusBadRequest, "credit memo has no remaining balance")
		return
	}
	if amount > remaining {
		writeError(w, http.StatusBadRequest, "amount exceeds credit memo remaining balance")
		return
	}

	var invoiceTotal, invoicePaid float64
	err = tx.QueryRow(r.Context(), `
		SELECT total, amount_paid FROM invoices WHERE id=$1 FOR UPDATE`, in.InvoiceID,
	).Scan(&invoiceTotal, &invoicePaid)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusBadRequest, "invoice not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	open := roundMoney(invoiceTotal - invoicePaid)
	if open <= 0 {
		writeError(w, http.StatusBadRequest, "invoice is already paid")
		return
	}
	if amount > open {
		writeError(w, http.StatusBadRequest, "amount exceeds invoice open balance")
		return
	}

	if _, err := tx.Exec(r.Context(), `
		INSERT INTO credit_memo_applications (credit_memo_id, invoice_id, amount)
		VALUES ($1,$2,$3)`, id, in.InvoiceID, amount); err != nil {
		dbError(w, err)
		return
	}
	if _, err := tx.Exec(r.Context(), `
		UPDATE credit_memos SET applied_amount=applied_amount+$2 WHERE id=$1`, id, amount); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err := tx.Exec(r.Context(), `
		UPDATE invoices SET
			amount_paid = amount_paid + $2,
			status = CASE WHEN amount_paid + $2 >= total THEN 'paid' ELSE 'open' END
		WHERE id=$1`, in.InvoiceID, amount); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	cm, err := h.getCreditMemo(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "apply", "credit_memo", id, fmt.Sprintf("invoice %d", in.InvoiceID))
	writeJSON(w, http.StatusOK, cm)
}

func (h *Handler) DeleteCreditMemo(w http.ResponseWriter, r *http.Request) {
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

	found, err := exists(r.Context(), tx, `SELECT EXISTS (SELECT 1 FROM credit_memos WHERE id=$1)`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "credit memo not found")
		return
	}

	type application struct {
		invoiceID int64
		amount    float64
	}
	apps := []application{}
	rows, err := tx.Query(r.Context(), `
		SELECT invoice_id, amount FROM credit_memo_applications WHERE credit_memo_id=$1`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	for rows.Next() {
		var app application
		if err := rows.Scan(&app.invoiceID, &app.amount); err != nil {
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

	// Reversing applications keeps invoice balances consistent.
	for _, app := range apps {
		if _, err := tx.Exec(r.Context(), `
			UPDATE invoices SET
				amount_paid = GREATEST(0, amount_paid - $2),
				status = CASE WHEN GREATEST(0, amount_paid - $2) < total THEN 'open' ELSE status END
			WHERE id=$1`, app.invoiceID, app.amount); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if _, err := tx.Exec(r.Context(), `DELETE FROM credit_memo_applications WHERE credit_memo_id=$1`, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err := tx.Exec(r.Context(), `DELETE FROM credit_memo_lines WHERE credit_memo_id=$1`, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err := tx.Exec(r.Context(), `DELETE FROM credit_memos WHERE id=$1`, id); err != nil {
		dbError(w, err)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "delete", "credit_memo", id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}
