package handlers

import (
	"context"
	"fmt"
	"math"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/tlud/fossboooks/backend/internal/models"
)

const invoiceSelect = `i.id, i.customer_id, COALESCE(c.name,''), i.issue_date::text, i.due_date::text,
	i.status, i.memo, i.total, i.tax_code_id, COALESCE(tc.name,''), COALESCE(tc.rate,0),
	i.tax_amount, i.amount_paid, i.created_at`

type invoiceInput struct {
	CustomerID int64          `json:"customer_id"`
	IssueDate  string         `json:"issue_date"`
	DueDate    string         `json:"due_date"`
	Status     string         `json:"status"`
	Memo       string         `json:"memo"`
	TaxCodeID  *int64         `json:"tax_code_id"`
	TaxAmount  float64        `json:"tax_amount"`
	Items      []documentLine `json:"items"`
}

func scanInvoice(row interface{ Scan(...any) error }) (models.Invoice, error) {
	var inv models.Invoice
	err := row.Scan(&inv.ID, &inv.CustomerID, &inv.CustomerName, &inv.IssueDate, &inv.DueDate,
		&inv.Status, &inv.Memo, &inv.Total, &inv.TaxCodeID, &inv.TaxCodeName, &inv.TaxRate,
		&inv.TaxAmount, &inv.AmountPaid, &inv.CreatedAt)
	inv.Items = []models.InvoiceItem{}
	inv.Balance = inv.Total - inv.AmountPaid
	inv.TotalWithTax = inv.Total + inv.TaxAmount
	return inv, err
}

func (h *Handler) loadInvoiceItems(ctx context.Context, invoiceID int64) ([]models.InvoiceItem, error) {
	rows, err := h.DB.Query(ctx, `
		SELECT ii.id, ii.invoice_id, ii.item_id, ii.description, ii.quantity, ii.unit_price, ii.amount,
		       COALESCE(it.name,'')
		FROM invoice_items ii LEFT JOIN items it ON it.id=ii.item_id
		WHERE ii.invoice_id=$1 ORDER BY ii.id`, invoiceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.InvoiceItem{}
	for rows.Next() {
		var it models.InvoiceItem
		if err := rows.Scan(&it.ID, &it.InvoiceID, &it.ItemID, &it.Description, &it.Quantity, &it.UnitPrice, &it.Amount, &it.ItemName); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// loadInvoices accepts a trusted, internally constructed WHERE clause.
func (h *Handler) loadInvoices(ctx context.Context, where string, args ...any) ([]models.Invoice, error) {
	rows, err := h.DB.Query(ctx, `SELECT `+invoiceSelect+` FROM invoices i
		LEFT JOIN customers c ON c.id=i.customer_id
		LEFT JOIN tax_codes tc ON tc.id=i.tax_code_id `+where+` ORDER BY i.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	list := []models.Invoice{}
	for rows.Next() {
		inv, err := scanInvoice(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, inv)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for i := range list {
		items, err := h.loadInvoiceItems(ctx, list[i].ID)
		if err != nil {
			return nil, err
		}
		list[i].Items = items
	}
	return list, nil
}

func (h *Handler) getInvoice(ctx context.Context, id int64) (models.Invoice, error) {
	list, err := h.loadInvoices(ctx, "WHERE i.id=$1", id)
	if err != nil {
		return models.Invoice{}, err
	}
	if len(list) == 0 {
		return models.Invoice{}, fmt.Errorf("invoice not found")
	}
	return list[0], nil
}

func (h *Handler) ListInvoices(w http.ResponseWriter, r *http.Request) {
	list, err := h.loadInvoices(r.Context(), "")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) GetInvoice(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	inv, err := h.getInvoice(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "invoice not found")
		return
	}
	writeJSON(w, http.StatusOK, inv)
}

func validInvoiceStatus(s string) bool {
	switch s {
	case "", "draft", "sent", "paid", "overdue":
		return true
	}
	return false
}

// validateInvoiceInput normalises an invoice and computes pre-tax total and tax.
// When a tax code is supplied and tax_amount is zero the rate drives the tax.
func (h *Handler) validateInvoiceInput(ctx context.Context, in *invoiceInput) ([]documentLine, float64, float64, string) {
	if in.CustomerID <= 0 || !validDate(in.IssueDate) || !validDate(in.DueDate) {
		return nil, 0, 0, "customer_id, issue_date, due_date required"
	}
	if !validInvoiceStatus(in.Status) {
		return nil, 0, 0, "invalid status"
	}
	if in.Status == "" {
		in.Status = "draft"
	}
	ok, err := exists(ctx, h.DB, `SELECT EXISTS (SELECT 1 FROM customers WHERE id=$1)`, in.CustomerID)
	if err != nil {
		return nil, 0, 0, err.Error()
	}
	if !ok {
		return nil, 0, 0, "customer not found"
	}
	lines, total, msg := h.prepareLines(ctx, in.Items, false)
	if msg != "" {
		return nil, 0, 0, msg
	}
	if in.TaxCodeID != nil {
		var rate float64
		if err := h.DB.QueryRow(ctx, `SELECT rate FROM tax_codes WHERE id=$1`, *in.TaxCodeID).Scan(&rate); err != nil {
			return nil, 0, 0, "tax code not found"
		}
		if in.TaxAmount == 0 {
			in.TaxAmount = math.Round(total*rate*100) / 100
		}
	}
	if in.TaxAmount < 0 {
		return nil, 0, 0, "tax_amount must not be negative"
	}
	return lines, total, in.TaxAmount, ""
}

func insertInvoiceLines(ctx context.Context, tx pgx.Tx, invoiceID int64, lines []documentLine) ([]saleCOGSLine, error) {
	cogsLines := make([]saleCOGSLine, 0, len(lines))
	for _, line := range lines {
		var id int64
		err := tx.QueryRow(ctx, `
			INSERT INTO invoice_items (invoice_id, item_id, description, quantity, unit_price, amount)
			VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`,
			invoiceID, line.ItemID, line.Description, line.Quantity, line.UnitPrice, line.Amount,
		).Scan(&id)
		if err != nil {
			return nil, err
		}
		cogsLines = append(cogsLines, saleCOGSLine{ItemID: line.ItemID, Quantity: line.Quantity, LineID: id})
	}
	return cogsLines, nil
}

// insertInvoiceDocument writes the invoice header and its lines inside an
// existing transaction so callers can combine it with their own updates.
func insertInvoiceDocument(ctx context.Context, tx pgx.Tx, in invoiceInput, lines []documentLine, total, taxAmount float64) (int64, error) {
	var id int64
	err := tx.QueryRow(ctx, `
		INSERT INTO invoices (customer_id, issue_date, due_date, status, memo, total, tax_code_id, tax_amount)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
		in.CustomerID, in.IssueDate, in.DueDate, in.Status, in.Memo, total, in.TaxCodeID, taxAmount,
	).Scan(&id)
	if err != nil {
		return 0, err
	}
	cogsLines, err := insertInvoiceLines(ctx, tx, id, lines)
	if err != nil {
		return 0, err
	}
	if in.Status != "draft" {
		if err := postSaleCOGS(ctx, tx, saleCOGSDocInvoice, id, in.IssueDate,
			fmt.Sprintf("%d", id), cogsLines); err != nil {
			return 0, err
		}
	}
	return id, nil
}

// createInvoice is shared by the API, estimate conversion, time entries and
// recurring templates. It writes the invoice and its lines in one transaction.
func (h *Handler) createInvoice(ctx context.Context, in invoiceInput) (models.Invoice, error) {
	lines, total, taxAmount, msg := h.validateInvoiceInput(ctx, &in)
	if msg != "" {
		return models.Invoice{}, fmt.Errorf("%s", msg)
	}
	tx, err := h.DB.Begin(ctx)
	if err != nil {
		return models.Invoice{}, err
	}
	defer tx.Rollback(ctx)
	id, err := insertInvoiceDocument(ctx, tx, in, lines, total, taxAmount)
	if err != nil {
		return models.Invoice{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return models.Invoice{}, err
	}
	h.audit(ctx, "create", "invoice", id, in.Memo)
	return h.getInvoice(ctx, id)
}

func (h *Handler) saveInvoice(w http.ResponseWriter, r *http.Request, id int64) {
	creating := id == 0
	var in invoiceInput
	if !decodeJSON(w, r, &in) {
		return
	}
	lines, total, taxAmount, msg := h.validateInvoiceInput(r.Context(), &in)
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
			INSERT INTO invoices (customer_id, issue_date, due_date, status, memo, total, tax_code_id, tax_amount)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
			in.CustomerID, in.IssueDate, in.DueDate, in.Status, in.Memo, total, in.TaxCodeID, taxAmount,
		).Scan(&id)
	} else {
		var found bool
		err = tx.QueryRow(r.Context(), `SELECT EXISTS (SELECT 1 FROM invoices WHERE id=$1)`, id).Scan(&found)
		if err == nil && !found {
			writeError(w, http.StatusNotFound, "invoice not found")
			return
		}
		if err == nil {
			_, err = tx.Exec(r.Context(), `
				UPDATE invoices SET customer_id=$1, issue_date=$2, due_date=$3, status=$4, memo=$5,
					total=$6, tax_code_id=$7, tax_amount=$8 WHERE id=$9`,
				in.CustomerID, in.IssueDate, in.DueDate, in.Status, in.Memo, total, in.TaxCodeID, taxAmount, id,
			)
		}
	}
	if err != nil {
		dbError(w, err)
		return
	}

	if !creating {
		if err := reverseSaleCOGS(r.Context(), tx, saleCOGSDocInvoice, id); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if _, err := tx.Exec(r.Context(), `DELETE FROM invoice_items WHERE invoice_id=$1`, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	cogsLines, err := insertInvoiceLines(r.Context(), tx, id, lines)
	if err != nil {
		dbError(w, err)
		return
	}
	if in.Status != "draft" {
		if err := postSaleCOGS(r.Context(), tx, saleCOGSDocInvoice, id, in.IssueDate,
			fmt.Sprintf("%d", id), cogsLines); err != nil {
			dbError(w, err)
			return
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	inv, err := h.getInvoice(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), map[bool]string{true: "create", false: "update"}[creating], "invoice", id, in.Memo)
	if creating {
		writeJSON(w, http.StatusCreated, inv)
	} else {
		writeJSON(w, http.StatusOK, inv)
	}
}

func (h *Handler) CreateInvoice(w http.ResponseWriter, r *http.Request) {
	h.saveInvoice(w, r, 0)
}

func (h *Handler) UpdateInvoice(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	h.saveInvoice(w, r, id)
}

func (h *Handler) DeleteInvoice(w http.ResponseWriter, r *http.Request) {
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
	found, err := exists(r.Context(), tx, `SELECT EXISTS (SELECT 1 FROM invoices WHERE id=$1)`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "invoice not found")
		return
	}
	applied, err := exists(r.Context(), tx, `SELECT EXISTS (SELECT 1 FROM payment_applications WHERE invoice_id=$1)`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if applied {
		writeError(w, http.StatusBadRequest, "invoice has payment applications; void or delete the payment first")
		return
	}
	if err := reverseSaleCOGS(r.Context(), tx, saleCOGSDocInvoice, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err := tx.Exec(r.Context(), `DELETE FROM payments WHERE invoice_id=$1`, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err := tx.Exec(r.Context(), `DELETE FROM invoices WHERE id=$1`, id); err != nil {
		dbError(w, err)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "delete", "invoice", id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}
