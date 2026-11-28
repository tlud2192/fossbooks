package handlers

import (
	"context"
	"net/http"
	"sort"

	"github.com/tlud/fossboooks/backend/internal/models"
)

const customerSelect = `c.id, c.name, c.company_name, c.email, c.phone, c.address, c.city, c.state, c.zip,
	COALESCE((SELECT SUM(i.total - i.amount_paid) FROM invoices i
		WHERE i.customer_id = c.id AND i.status <> 'draft'), 0) AS balance, c.created_at`

func scanCustomer(row interface{ Scan(...any) error }) (models.Customer, error) {
	var c models.Customer
	err := row.Scan(&c.ID, &c.Name, &c.CompanyName, &c.Email, &c.Phone, &c.Address,
		&c.City, &c.State, &c.Zip, &c.Balance, &c.CreatedAt)
	return c, err
}

func (h *Handler) ListCustomers(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query(r.Context(), `SELECT `+customerSelect+` FROM customers c ORDER BY c.id DESC`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	out := []models.Customer{}
	for rows.Next() {
		c, err := scanCustomer(rows)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		out = append(out, c)
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) getCustomer(ctx context.Context, id int64) (models.Customer, error) {
	return scanCustomer(h.DB.QueryRow(ctx, `SELECT `+customerSelect+` FROM customers c WHERE c.id=$1`, id))
}

func (h *Handler) GetCustomer(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	c, err := h.getCustomer(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "customer not found")
		return
	}
	invoices, err := h.loadInvoices(r.Context(), "WHERE i.customer_id=$1", id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	payments, err := h.loadPayments(r.Context(), "WHERE p.customer_id=$1", id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	transactions, err := h.customerTransactions(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	customerPayments, err := h.loadCustomerPayments(r.Context(), "WHERE cp.customer_id=$1", id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	paymentApplications, err := loadPaymentApplications(r.Context(), h.DB, "WHERE cp.customer_id=$1", id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, models.CustomerDetail{
		Customer: c, Invoices: invoices, Payments: payments, Transactions: transactions,
		CustomerPayments: customerPayments, PaymentApplications: paymentApplications,
	})
}

func (h *Handler) CreateCustomer(w http.ResponseWriter, r *http.Request) {
	var c models.Customer
	if !decodeJSON(w, r, &c) {
		return
	}
	if c.Name == "" {
		writeError(w, http.StatusBadRequest, "name required")
		return
	}
	var id int64
	err := h.DB.QueryRow(r.Context(), `
		INSERT INTO customers (name, company_name, email, phone, address, city, state, zip)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
		c.Name, c.CompanyName, c.Email, c.Phone, c.Address, c.City, c.State, c.Zip,
	).Scan(&id)
	if err != nil {
		dbError(w, err)
		return
	}
	created, err := h.getCustomer(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "create", "customer", id, c.Name)
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) UpdateCustomer(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var c models.Customer
	if !decodeJSON(w, r, &c) {
		return
	}
	if c.Name == "" {
		writeError(w, http.StatusBadRequest, "name required")
		return
	}
	tag, err := h.DB.Exec(r.Context(), `
		UPDATE customers SET name=$1, company_name=$2, email=$3, phone=$4,
			address=$5, city=$6, state=$7, zip=$8 WHERE id=$9`,
		c.Name, c.CompanyName, c.Email, c.Phone, c.Address, c.City, c.State, c.Zip, id,
	)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "customer not found")
		return
	}
	updated, err := h.getCustomer(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "update", "customer", id, c.Name)
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) DeleteCustomer(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	tag, err := h.DB.Exec(r.Context(), `DELETE FROM customers WHERE id=$1`, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "customer not found")
		return
	}
	h.audit(r.Context(), "delete", "customer", id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

func (h *Handler) CustomerTransactions(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := h.getCustomer(r.Context(), id); err != nil {
		writeError(w, http.StatusNotFound, "customer not found")
		return
	}
	rows, err := h.customerTransactions(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (h *Handler) customerTransactions(ctx context.Context, id int64) ([]models.CustomerTransaction, error) {
	rows, err := h.DB.Query(ctx, `
		SELECT id, issue_date::text, 'invoice', 'Invoice #' || id::text, total FROM invoices
		WHERE customer_id=$1 AND status <> 'draft'
		UNION ALL
		SELECT id, date::text, 'payment', COALESCE(NULLIF(memo,''), 'Payment #' || id::text), -amount
		FROM payments WHERE customer_id=$1
		ORDER BY 2, 1`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []models.CustomerTransaction{}
	for rows.Next() {
		var t models.CustomerTransaction
		if err := rows.Scan(&t.ID, &t.Date, &t.Type, &t.Description, &t.Amount); err != nil {
			return nil, err
		}
		items = append(items, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	balance := 0.0
	for i := range items {
		balance += items[i].Amount
		items[i].Balance = balance
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Date == items[j].Date {
			return items[i].ID > items[j].ID
		}
		return items[i].Date > items[j].Date
	})
	return items, nil
}
