package handlers

import (
	"context"
	"fmt"
	"net/http"

	"github.com/tlud/fossboooks/backend/internal/models"
)

const expenseSelect = `e.id, e.account_id, COALESCE(a.name,''), e.vendor_id, e.vendor, e.description,
	e.amount, e.expense_date::text, e.payment_method, e.created_at`

func scanExpense(row interface{ Scan(...any) error }) (models.Expense, error) {
	var e models.Expense
	err := row.Scan(&e.ID, &e.AccountID, &e.AccountName, &e.VendorID, &e.Vendor,
		&e.Description, &e.Amount, &e.ExpenseDate, &e.PaymentMethod, &e.CreatedAt)
	return e, err
}

func (h *Handler) loadExpenses(ctx context.Context, where string, args ...any) ([]models.Expense, error) {
	rows, err := h.DB.Query(ctx, `SELECT `+expenseSelect+` FROM expenses e
		LEFT JOIN accounts a ON a.id=e.account_id `+where+`
		ORDER BY e.expense_date DESC, e.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Expense{}
	for rows.Next() {
		e, err := scanExpense(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (h *Handler) getExpense(ctx context.Context, id int64) (models.Expense, error) {
	list, err := h.loadExpenses(ctx, "WHERE e.id=$1", id)
	if err != nil {
		return models.Expense{}, err
	}
	if len(list) == 0 {
		return models.Expense{}, fmt.Errorf("expense not found")
	}
	return list[0], nil
}

func (h *Handler) ListExpenses(w http.ResponseWriter, r *http.Request) {
	list, err := h.loadExpenses(r.Context(), "")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) GetExpense(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	e, err := h.getExpense(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "expense not found")
		return
	}
	writeJSON(w, http.StatusOK, e)
}

// expenseVendor resolves the legacy vendor text from a vendors table reference.
func (h *Handler) expenseVendor(ctx context.Context, e *models.Expense) bool {
	if e.VendorID != nil {
		var name string
		if err := h.DB.QueryRow(ctx, `SELECT name FROM vendors WHERE id=$1`, *e.VendorID).Scan(&name); err != nil {
			return false
		}
		e.Vendor = name
	}
	return e.Vendor != ""
}

func (h *Handler) CreateExpense(w http.ResponseWriter, r *http.Request) {
	var e models.Expense
	if !decodeJSON(w, r, &e) {
		return
	}
	if !h.expenseVendor(r.Context(), &e) {
		writeError(w, http.StatusBadRequest, "vendor or valid vendor_id required")
		return
	}
	if e.Amount <= 0 || !validDate(e.ExpenseDate) {
		writeError(w, http.StatusBadRequest, "positive amount and expense_date required")
		return
	}
	var id int64
	err := h.DB.QueryRow(r.Context(), `
		INSERT INTO expenses (account_id, vendor_id, vendor, description, amount, expense_date, payment_method)
		VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`,
		e.AccountID, e.VendorID, e.Vendor, e.Description, e.Amount, e.ExpenseDate, e.PaymentMethod,
	).Scan(&id)
	if err != nil {
		dbError(w, err)
		return
	}
	created, err := h.getExpense(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "create", "expense", id, e.Description)
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) UpdateExpense(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var e models.Expense
	if !decodeJSON(w, r, &e) {
		return
	}
	if !h.expenseVendor(r.Context(), &e) {
		writeError(w, http.StatusBadRequest, "vendor or valid vendor_id required")
		return
	}
	if e.Amount <= 0 || !validDate(e.ExpenseDate) {
		writeError(w, http.StatusBadRequest, "positive amount and expense_date required")
		return
	}
	tag, err := h.DB.Exec(r.Context(), `
		UPDATE expenses SET account_id=$1, vendor_id=$2, vendor=$3, description=$4,
			amount=$5, expense_date=$6, payment_method=$7 WHERE id=$8`,
		e.AccountID, e.VendorID, e.Vendor, e.Description, e.Amount, e.ExpenseDate, e.PaymentMethod, id,
	)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "expense not found")
		return
	}
	updated, err := h.getExpense(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "update", "expense", id, e.Description)
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) DeleteExpense(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	tag, err := h.DB.Exec(r.Context(), `DELETE FROM expenses WHERE id=$1`, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "expense not found")
		return
	}
	h.audit(r.Context(), "delete", "expense", id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}
