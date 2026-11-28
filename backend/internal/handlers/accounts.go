package handlers

import (
	"net/http"

	"github.com/tlud/fossboooks/backend/internal/models"
)

const accountColumns = `id, code, name, type, parent_id, description, active, created_at`

type accountInput struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	ParentID    *int64 `json:"parent_id"`
	Description string `json:"description"`
	Active      *bool  `json:"active"`
}

func activeOrDefault(v *bool) bool {
	if v == nil {
		return true
	}
	return *v
}

func (h *Handler) ListAccounts(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query(r.Context(), `SELECT `+accountColumns+` FROM accounts ORDER BY code, id`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	out := []models.Account{}
	for rows.Next() {
		var a models.Account
		if err := rows.Scan(&a.ID, &a.Code, &a.Name, &a.Type, &a.ParentID, &a.Description, &a.Active, &a.CreatedAt); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		out = append(out, a)
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) GetAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	a, err := h.getAccount(r, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "account not found")
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func (h *Handler) getAccount(r *http.Request, id int64) (models.Account, error) {
	var a models.Account
	err := h.DB.QueryRow(r.Context(), `SELECT `+accountColumns+` FROM accounts WHERE id=$1`, id).
		Scan(&a.ID, &a.Code, &a.Name, &a.Type, &a.ParentID, &a.Description, &a.Active, &a.CreatedAt)
	return a, err
}

func (h *Handler) CreateAccount(w http.ResponseWriter, r *http.Request) {
	var in accountInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Code == "" || in.Name == "" || in.Type == "" {
		writeError(w, http.StatusBadRequest, "code, name, type required")
		return
	}
	if !validAccountType(in.Type) {
		writeError(w, http.StatusBadRequest, "type must be asset, liability, equity, income or expense")
		return
	}
	var a models.Account
	err := h.DB.QueryRow(r.Context(), `
		INSERT INTO accounts (code, name, type, parent_id, description, active)
		VALUES ($1,$2,$3,$4,$5,$6) RETURNING `+accountColumns,
		in.Code, in.Name, in.Type, in.ParentID, in.Description, activeOrDefault(in.Active),
	).Scan(&a.ID, &a.Code, &a.Name, &a.Type, &a.ParentID, &a.Description, &a.Active, &a.CreatedAt)
	if err != nil {
		dbError(w, err)
		return
	}
	h.audit(r.Context(), "create", "account", a.ID, a.Code)
	writeJSON(w, http.StatusCreated, a)
}

func validAccountType(t string) bool {
	switch t {
	case "asset", "liability", "equity", "income", "expense":
		return true
	}
	return false
}

func (h *Handler) UpdateAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in accountInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Code == "" || in.Name == "" || in.Type == "" {
		writeError(w, http.StatusBadRequest, "code, name, type required")
		return
	}
	if !validAccountType(in.Type) {
		writeError(w, http.StatusBadRequest, "type must be asset, liability, equity, income or expense")
		return
	}
	tag, err := h.DB.Exec(r.Context(), `
		UPDATE accounts SET code=$1, name=$2, type=$3, parent_id=$4, description=$5, active=$6
		WHERE id=$7`,
		in.Code, in.Name, in.Type, in.ParentID, in.Description, activeOrDefault(in.Active), id,
	)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "account not found")
		return
	}
	updated, err := h.getAccount(r, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "update", "account", id, in.Code)
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) DeleteAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	tag, err := h.DB.Exec(r.Context(), `DELETE FROM accounts WHERE id=$1`, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "account not found")
		return
	}
	h.audit(r.Context(), "delete", "account", id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// AccountRegister returns all ledger activity that touches one account.
func (h *Handler) AccountRegister(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := h.getAccount(r, id); err != nil {
		writeError(w, http.StatusNotFound, "account not found")
		return
	}
	rows, err := fetchLedger(r.Context(), h.DB,
		defaultDate(r.URL.Query().Get("from"), "1900-01-01"),
		defaultDate(r.URL.Query().Get("to"), "2100-12-31"),
		&id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rows)
}
