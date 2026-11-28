package handlers

import (
	"context"
	"fmt"
	"net/http"

	"github.com/tlud/fossboooks/backend/internal/models"
)

const paymentColumns = `id, customer_id, invoice_id, date::text, amount, method, memo, created_at`

func scanPayment(row interface{ Scan(...any) error }) (models.Payment, error) {
	var p models.Payment
	err := row.Scan(&p.ID, &p.CustomerID, &p.InvoiceID, &p.Date, &p.Amount,
		&p.Method, &p.Memo, &p.CreatedAt)
	return p, err
}

func (h *Handler) loadPayments(ctx context.Context, where string, args ...any) ([]models.Payment, error) {
	rows, err := h.DB.Query(ctx, `SELECT `+paymentColumns+` FROM payments p `+where+` ORDER BY p.date DESC, p.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Payment{}
	for rows.Next() {
		p, err := scanPayment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (h *Handler) getPayment(ctx context.Context, id int64) (models.Payment, error) {
	list, err := h.loadPayments(ctx, "WHERE p.id=$1", id)
	if err != nil {
		return models.Payment{}, err
	}
	if len(list) == 0 {
		return models.Payment{}, fmt.Errorf("payment not found")
	}
	return list[0], nil
}

func (h *Handler) ListPayments(w http.ResponseWriter, r *http.Request) {
	list, err := h.loadPayments(r.Context(), "")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) GetPayment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	p, err := h.getPayment(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "payment not found")
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (h *Handler) CreatePayment(w http.ResponseWriter, r *http.Request) {
	var p models.Payment
	if !decodeJSON(w, r, &p) {
		return
	}
	if p.CustomerID <= 0 || p.InvoiceID <= 0 || !validDate(p.Date) || p.Amount <= 0 {
		writeError(w, http.StatusBadRequest, "customer_id, invoice_id, date, positive amount required")
		return
	}
	ok, err := exists(r.Context(), h.DB, `SELECT EXISTS (SELECT 1 FROM customers WHERE id=$1)`, p.CustomerID)
	if err != nil || !ok {
		writeError(w, http.StatusBadRequest, "customer not found")
		return
	}
	ok, err = exists(r.Context(), h.DB, `SELECT EXISTS (SELECT 1 FROM invoices WHERE id=$1)`, p.InvoiceID)
	if err != nil || !ok {
		writeError(w, http.StatusBadRequest, "invoice not found")
		return
	}

	tx, err := h.DB.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback(r.Context())

	err = tx.QueryRow(r.Context(), `
		INSERT INTO payments (customer_id, invoice_id, date, amount, method, memo)
		VALUES ($1,$2,$3,$4,$5,$6) RETURNING `+paymentColumns,
		p.CustomerID, p.InvoiceID, p.Date, p.Amount, p.Method, p.Memo,
	).Scan(&p.ID, &p.CustomerID, &p.InvoiceID, &p.Date, &p.Amount, &p.Method, &p.Memo, &p.CreatedAt)
	if err != nil {
		dbError(w, err)
		return
	}
	_, err = tx.Exec(r.Context(), `
		UPDATE invoices SET
			amount_paid = amount_paid + $2,
			status = CASE WHEN amount_paid + $2 >= total THEN 'paid' ELSE status END
		WHERE id=$1`, p.InvoiceID, p.Amount)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "create", "payment", p.ID, p.Memo)
	writeJSON(w, http.StatusCreated, p)
}

func (h *Handler) DeletePayment(w http.ResponseWriter, r *http.Request) {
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

	var invoiceID int64
	var amount float64
	err = tx.QueryRow(r.Context(), `SELECT invoice_id, amount FROM payments WHERE id=$1`, id).
		Scan(&invoiceID, &amount)
	if err != nil {
		writeError(w, http.StatusNotFound, "payment not found")
		return
	}
	_, err = tx.Exec(r.Context(), `
		UPDATE invoices SET
			amount_paid = GREATEST(0, amount_paid - $2),
			status = CASE WHEN amount_paid - $2 < total AND status='paid' THEN 'sent' ELSE status END
		WHERE id=$1`, invoiceID, amount)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err := tx.Exec(r.Context(), `DELETE FROM payments WHERE id=$1`, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "delete", "payment", id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}
