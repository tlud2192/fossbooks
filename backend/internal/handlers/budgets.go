package handlers

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/tlud/fossboooks/backend/internal/models"
)

const budgetSelect = `b.id, b.year, b.month, b.account_id, COALESCE(a.name, ''),
	COALESCE(a.code, ''), b.amount, b.created_at`

type budgetInput struct {
	Year      int     `json:"year"`
	Month     int     `json:"month"`
	AccountID int64   `json:"account_id"`
	Amount    float64 `json:"amount"`
}

func scanBudget(row interface{ Scan(...any) error }) (models.Budget, error) {
	var b models.Budget
	err := row.Scan(&b.ID, &b.Year, &b.Month, &b.AccountID, &b.AccountName,
		&b.AccountCode, &b.Amount, &b.CreatedAt)
	return b, err
}

func (h *Handler) loadBudgets(ctx context.Context, where string, args ...any) ([]models.Budget, error) {
	rows, err := h.DB.Query(ctx, `SELECT `+budgetSelect+` FROM budgets b
		LEFT JOIN accounts a ON a.id=b.account_id `+where+` ORDER BY b.year, b.month, a.code, b.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Budget{}
	for rows.Next() {
		b, err := scanBudget(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (h *Handler) ListBudgets(w http.ResponseWriter, r *http.Request) {
	where := ""
	args := []any{}
	if raw := r.URL.Query().Get("year"); raw != "" {
		year, err := strconv.Atoi(raw)
		if err != nil || year <= 0 {
			writeError(w, http.StatusBadRequest, "invalid year")
			return
		}
		where = "WHERE b.year=$1"
		args = append(args, year)
	}
	list, err := h.loadBudgets(r.Context(), where, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) validateBudget(w http.ResponseWriter, r *http.Request, in budgetInput) bool {
	if in.Year <= 0 || in.Month < 1 || in.Month > 12 || in.AccountID <= 0 {
		writeError(w, http.StatusBadRequest, "valid year, month (1-12) and account_id required")
		return false
	}
	ok, err := exists(r.Context(), h.DB, `SELECT EXISTS (SELECT 1 FROM accounts WHERE id=$1)`, in.AccountID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return false
	}
	if !ok {
		writeError(w, http.StatusBadRequest, "account not found")
		return false
	}
	return true
}

func (h *Handler) getBudget(ctx context.Context, id int64) (models.Budget, error) {
	list, err := h.loadBudgets(ctx, "WHERE b.id=$1", id)
	if err != nil {
		return models.Budget{}, err
	}
	if len(list) == 0 {
		return models.Budget{}, errBudgetNotFound
	}
	return list[0], nil
}

var errBudgetNotFound = fmt.Errorf("budget not found")

func (h *Handler) CreateBudget(w http.ResponseWriter, r *http.Request) {
	var in budgetInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if !h.validateBudget(w, r, in) {
		return
	}
	var id int64
	err := h.DB.QueryRow(r.Context(), `
		INSERT INTO budgets (year, month, account_id, amount)
		VALUES ($1,$2,$3,$4) RETURNING id`,
		in.Year, in.Month, in.AccountID, in.Amount,
	).Scan(&id)
	if err != nil {
		dbError(w, err)
		return
	}
	b, err := h.getBudget(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "create", "budget", id, fmt.Sprintf("%d-%02d", in.Year, in.Month))
	writeJSON(w, http.StatusCreated, b)
}

func (h *Handler) UpdateBudget(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in budgetInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if !h.validateBudget(w, r, in) {
		return
	}
	tag, err := h.DB.Exec(r.Context(), `
		UPDATE budgets SET year=$1, month=$2, account_id=$3, amount=$4 WHERE id=$5`,
		in.Year, in.Month, in.AccountID, in.Amount, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "budget not found")
		return
	}
	b, err := h.getBudget(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "update", "budget", id, fmt.Sprintf("%d-%02d", in.Year, in.Month))
	writeJSON(w, http.StatusOK, b)
}

func (h *Handler) DeleteBudget(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	tag, err := h.DB.Exec(r.Context(), `DELETE FROM budgets WHERE id=$1`, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "budget not found")
		return
	}
	h.audit(r.Context(), "delete", "budget", id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// currentYear is used by reports when no year query parameter is supplied.
func currentYear() int {
	return time.Now().Year()
}
