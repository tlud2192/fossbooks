package handlers

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/tlud/fossboooks/backend/internal/models"
)

const customerPaymentSelect = `cp.id, cp.customer_id, COALESCE(c.name,''), cp.txn_date::text,
	cp.amount, cp.method, cp.memo, cp.voided, cp.created_at`

func scanCustomerPayment(row interface{ Scan(...any) error }) (models.CustomerPayment, error) {
	var p models.CustomerPayment
	err := row.Scan(&p.ID, &p.CustomerID, &p.CustomerName, &p.TxnDate, &p.Amount,
		&p.Method, &p.Memo, &p.Voided, &p.CreatedAt)
	p.Applications = []models.PaymentApplication{}
	return p, err
}

// loadPaymentApplications accepts a trusted, internally constructed WHERE
// clause. queryer lets callers load from the pool or from an open transaction.
func loadPaymentApplications(ctx context.Context, q queryer, where string, args ...any) ([]models.PaymentApplication, error) {
	rows, err := q.Query(ctx, `SELECT pa.id, pa.payment_id, pa.invoice_id, pa.amount,
		pa.applied_date::text, pa.created_at
		FROM payment_applications pa JOIN customer_payments cp ON cp.id=pa.payment_id `+
		where+` ORDER BY pa.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.PaymentApplication{}
	for rows.Next() {
		var app models.PaymentApplication
		if err := rows.Scan(&app.ID, &app.PaymentID, &app.InvoiceID, &app.Amount,
			&app.AppliedDate, &app.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, app)
	}
	return out, rows.Err()
}

func (h *Handler) loadCustomerPayments(ctx context.Context, where string, args ...any) ([]models.CustomerPayment, error) {
	rows, err := h.DB.Query(ctx, `SELECT `+customerPaymentSelect+` FROM customer_payments cp
		LEFT JOIN customers c ON c.id=cp.customer_id `+where+` ORDER BY cp.txn_date DESC, cp.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	list := []models.CustomerPayment{}
	for rows.Next() {
		p, err := scanCustomerPayment(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, p)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for i := range list {
		apps, err := loadPaymentApplications(ctx, h.DB, "WHERE pa.payment_id=$1", list[i].ID)
		if err != nil {
			return nil, err
		}
		list[i].Applications = apps
	}
	return list, nil
}

func (h *Handler) getCustomerPayment(ctx context.Context, id int64) (models.CustomerPayment, error) {
	list, err := h.loadCustomerPayments(ctx, "WHERE cp.id=$1", id)
	if err != nil {
		return models.CustomerPayment{}, err
	}
	if len(list) == 0 {
		return models.CustomerPayment{}, fmt.Errorf("customer payment not found")
	}
	return list[0], nil
}

type customerPaymentApplicationInput struct {
	InvoiceID int64   `json:"invoice_id"`
	Amount    float64 `json:"amount"`
}

// date is accepted as an alias for txn_date for older front-end payloads.
type customerPaymentInput struct {
	CustomerID   int64                             `json:"customer_id"`
	TxnDate      string                            `json:"txn_date"`
	Date         string                            `json:"date"`
	Amount       float64                           `json:"amount"`
	Method       string                            `json:"method"`
	Memo         string                            `json:"memo"`
	Applications []customerPaymentApplicationInput `json:"applications"`
}

// normalizeCustomerPaymentInput rounds money, collapses duplicate invoice ids
// into one application per invoice and checks that applications total the
// payment amount (within one cent).
func normalizeCustomerPaymentInput(in *customerPaymentInput) ([]customerPaymentApplicationInput, float64, string) {
	if in.TxnDate == "" {
		in.TxnDate = in.Date
	}
	amount := roundMoney(in.Amount)
	if in.CustomerID <= 0 || !validDate(in.TxnDate) || amount <= 0 {
		return nil, 0, "customer_id, valid txn_date and amount>0 required"
	}
	if len(in.Applications) == 0 {
		return nil, 0, "at least one application required"
	}

	byInvoice := map[int64]float64{}
	order := []int64{}
	for _, app := range in.Applications {
		appAmount := roundMoney(app.Amount)
		if app.InvoiceID <= 0 || appAmount <= 0 {
			return nil, 0, "each application requires invoice_id and amount>0"
		}
		if _, seen := byInvoice[app.InvoiceID]; !seen {
			order = append(order, app.InvoiceID)
		}
		byInvoice[app.InvoiceID] = roundMoney(byInvoice[app.InvoiceID] + appAmount)
	}

	apps := make([]customerPaymentApplicationInput, 0, len(order))
	total := 0.0
	for _, invoiceID := range order {
		appAmount := byInvoice[invoiceID]
		apps = append(apps, customerPaymentApplicationInput{InvoiceID: invoiceID, Amount: appAmount})
		total = roundMoney(total + appAmount)
	}
	if roundMoney(math.Abs(total-amount)) > 0.01 {
		return nil, 0, fmt.Sprintf("application amounts (%.2f) must sum to payment amount (%.2f)", total, amount)
	}
	return apps, amount, ""
}

// applyCustomerPaymentApplications locks every invoice, checks its customer and
// open balance, then records the application and updates the invoice. A
// non-empty message is a caller-facing validation failure.
func applyCustomerPaymentApplications(ctx context.Context, tx pgx.Tx, paymentID, customerID int64, apps []customerPaymentApplicationInput) (string, error) {
	for _, app := range apps {
		var invoiceCustomerID int64
		var total, paid float64
		err := tx.QueryRow(ctx, `
			SELECT customer_id, total, amount_paid FROM invoices WHERE id=$1 FOR UPDATE`, app.InvoiceID,
		).Scan(&invoiceCustomerID, &total, &paid)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Sprintf("Invoice #%d not found", app.InvoiceID), nil
		}
		if err != nil {
			return "", err
		}
		if invoiceCustomerID != customerID {
			return fmt.Sprintf("Invoice #%d belongs to a different customer", app.InvoiceID), nil
		}
		open := roundMoney(total - paid)
		if app.Amount > open {
			return fmt.Sprintf("amount %.2f exceeds open balance %.2f on Invoice #%d", app.Amount, open, app.InvoiceID), nil
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO payment_applications (payment_id, invoice_id, amount)
			VALUES ($1,$2,$3)`, paymentID, app.InvoiceID, app.Amount); err != nil {
			return "", err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE invoices SET
				amount_paid = amount_paid + $2,
				status = CASE WHEN amount_paid + $2 >= total THEN 'paid'
				              WHEN status = 'draft' THEN 'sent'
				              ELSE status END
			WHERE id=$1`, app.InvoiceID, app.Amount); err != nil {
			return "", err
		}
	}
	return "", nil
}

// reverseCustomerPaymentApplications restores the invoice balances consumed by
// a payment. The caller holds the payment header locked; application rows and
// invoices are locked here too. Voided payments keep their application rows for
// history, so callers pass keepApplications=true for a void.
func reverseCustomerPaymentApplications(ctx context.Context, tx pgx.Tx, paymentID int64, keepApplications bool) error {
	rows, err := tx.Query(ctx, `
		SELECT invoice_id, amount FROM payment_applications WHERE payment_id=$1 FOR UPDATE`, paymentID)
	if err != nil {
		return err
	}
	apps := []customerPaymentApplicationInput{}
	for rows.Next() {
		var app customerPaymentApplicationInput
		if err := rows.Scan(&app.InvoiceID, &app.Amount); err != nil {
			rows.Close()
			return err
		}
		apps = append(apps, app)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	for _, app := range apps {
		var paid float64
		err := tx.QueryRow(ctx, `SELECT amount_paid FROM invoices WHERE id=$1 FOR UPDATE`, app.InvoiceID).Scan(&paid)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE invoices SET
				amount_paid = GREATEST(0, amount_paid - $2),
				status = CASE WHEN status='paid' AND amount_paid - $2 < total THEN 'sent' ELSE status END
			WHERE id=$1`, app.InvoiceID, app.Amount); err != nil {
			return err
		}
	}
	if !keepApplications {
		if _, err := tx.Exec(ctx, `DELETE FROM payment_applications WHERE payment_id=$1`, paymentID); err != nil {
			return err
		}
	}
	return nil
}

// lockCustomerPayment locks a payment header and reports whether it is voided.
func lockCustomerPayment(ctx context.Context, tx pgx.Tx, id int64) (voided bool, found bool, err error) {
	err = tx.QueryRow(ctx, `SELECT voided FROM customer_payments WHERE id=$1 FOR UPDATE`, id).Scan(&voided)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	return voided, true, nil
}

func (h *Handler) ListCustomerPayments(w http.ResponseWriter, r *http.Request) {
	list, err := h.loadCustomerPayments(r.Context(), "")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) GetCustomerPayment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	p, err := h.getCustomerPayment(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "customer payment not found")
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (h *Handler) CreateCustomerPayment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in customerPaymentInput
	if !decodeJSON(w, r, &in) {
		return
	}
	apps, amount, msg := normalizeCustomerPaymentInput(&in)
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	ok, err := exists(ctx, h.DB, `SELECT EXISTS (SELECT 1 FROM customers WHERE id=$1)`, in.CustomerID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !ok {
		writeError(w, http.StatusBadRequest, "customer not found")
		return
	}

	tx, err := h.DB.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback(ctx)

	var id int64
	err = tx.QueryRow(ctx, `
		INSERT INTO customer_payments (customer_id, txn_date, amount, method, memo)
		VALUES ($1,$2,$3,$4,$5) RETURNING id`,
		in.CustomerID, in.TxnDate, amount, in.Method, in.Memo,
	).Scan(&id)
	if err != nil {
		dbError(w, err)
		return
	}
	msg, err = applyCustomerPaymentApplications(ctx, tx, id, in.CustomerID, apps)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	p, err := h.getCustomerPayment(ctx, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(ctx, "create", "customer_payment", id, in.Memo)
	writeJSON(w, http.StatusCreated, p)
}

func (h *Handler) UpdateCustomerPayment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in customerPaymentInput
	if !decodeJSON(w, r, &in) {
		return
	}
	apps, amount, msg := normalizeCustomerPaymentInput(&in)
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	ok, err := exists(ctx, h.DB, `SELECT EXISTS (SELECT 1 FROM customers WHERE id=$1)`, in.CustomerID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !ok {
		writeError(w, http.StatusBadRequest, "customer not found")
		return
	}

	tx, err := h.DB.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback(ctx)

	voided, found, err := lockCustomerPayment(ctx, tx, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "customer payment not found")
		return
	}
	if voided {
		writeError(w, http.StatusBadRequest, "voided payment cannot be edited")
		return
	}
	if err := reverseCustomerPaymentApplications(ctx, tx, id, false); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, err = tx.Exec(ctx, `
		UPDATE customer_payments SET customer_id=$1, txn_date=$2, amount=$3, method=$4, memo=$5
		WHERE id=$6`, in.CustomerID, in.TxnDate, amount, in.Method, in.Memo, id)
	if err != nil {
		dbError(w, err)
		return
	}
	msg, err = applyCustomerPaymentApplications(ctx, tx, id, in.CustomerID, apps)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	p, err := h.getCustomerPayment(ctx, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(ctx, "update", "customer_payment", id, in.Memo)
	writeJSON(w, http.StatusOK, p)
}

func (h *Handler) DeleteCustomerPayment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	tx, err := h.DB.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback(ctx)

	voided, found, err := lockCustomerPayment(ctx, tx, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "customer payment not found")
		return
	}
	// A void already reversed the invoices; deleting its header only removes
	// the retained application history through the cascade.
	if !voided {
		if err := reverseCustomerPaymentApplications(ctx, tx, id, false); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM customer_payments WHERE id=$1`, id); err != nil {
		dbError(w, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(ctx, "delete", "customer_payment", id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

func (h *Handler) VoidCustomerPayment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	tx, err := h.DB.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback(ctx)

	voided, found, err := lockCustomerPayment(ctx, tx, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "customer payment not found")
		return
	}
	if !voided {
		if err := reverseCustomerPaymentApplications(ctx, tx, id, true); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if _, err := tx.Exec(ctx, `UPDATE customer_payments SET voided=true WHERE id=$1`, id); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	p, err := h.getCustomerPayment(ctx, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(ctx, "void", "customer_payment", id, "")
	writeJSON(w, http.StatusOK, p)
}
