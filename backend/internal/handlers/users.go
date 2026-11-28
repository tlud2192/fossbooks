package handlers

import (
	"net/http"
	"strconv"

	"github.com/tlud/fossboooks/backend/internal/models"
	"golang.org/x/crypto/bcrypt"
)

const userColumns = `id, username, full_name, role, active, created_at`
const auditColumns = `id, user_id, action, entity, entity_id, detail, created_at`

type userInput struct {
	Username string `json:"username"`
	FullName string `json:"full_name"`
	Role     string `json:"role"`
	Active   *bool  `json:"active"`
	Password string `json:"password"`
}

type resetPasswordInput struct {
	Password string `json:"password"`
}

func scanUser(row interface{ Scan(...any) error }) (models.User, error) {
	var u models.User
	err := row.Scan(&u.ID, &u.Username, &u.FullName, &u.Role, &u.Active, &u.CreatedAt)
	return u, err
}

func scanAudit(row interface{ Scan(...any) error }) (models.AuditLog, error) {
	var a models.AuditLog
	err := row.Scan(&a.ID, &a.UserID, &a.Action, &a.Entity, &a.EntityID, &a.Detail, &a.CreatedAt)
	return a, err
}

func validRole(r string) bool {
	switch r {
	case "", "admin", "bookkeeper", "readonly":
		return true
	}
	return false
}

func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query(r.Context(), `SELECT `+userColumns+` FROM users ORDER BY id`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	out := []models.User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		out = append(out, u)
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) CreateUser(w http.ResponseWriter, r *http.Request) {
	var in userInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Username == "" || !validRole(in.Role) {
		writeError(w, http.StatusBadRequest, "username required and role must be admin, bookkeeper or readonly")
		return
	}
	if in.Role == "" {
		in.Role = "bookkeeper"
	}
	if len(in.Password) < 4 {
		writeError(w, http.StatusBadRequest, "password must be at least 4 characters")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var u models.User
	err = h.DB.QueryRow(r.Context(), `
		INSERT INTO users (username, full_name, role, active, password_hash)
		VALUES ($1,$2,$3,$4,$5) RETURNING `+userColumns,
		in.Username, in.FullName, in.Role, activeOrDefault(in.Active), string(hash),
	).Scan(&u.ID, &u.Username, &u.FullName, &u.Role, &u.Active, &u.CreatedAt)
	if err != nil {
		dbError(w, err)
		return
	}
	h.audit(r.Context(), "create", "user", u.ID, in.Username)
	writeJSON(w, http.StatusCreated, u)
}

func (h *Handler) UpdateUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in userInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Username == "" || !validRole(in.Role) {
		writeError(w, http.StatusBadRequest, "username required and role must be admin, bookkeeper or readonly")
		return
	}
	if in.Role == "" {
		in.Role = "bookkeeper"
	}
	active := activeOrDefault(in.Active)
	var currentRole string
	if err := h.DB.QueryRow(r.Context(), `SELECT role FROM users WHERE id=$1`, id).Scan(&currentRole); err != nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if currentRole == "admin" && (in.Role != "admin" || !active) {
		var adminCount int
		if err := h.DB.QueryRow(r.Context(),
			`SELECT COUNT(*) FROM users WHERE role='admin' AND active=true`,
		).Scan(&adminCount); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if adminCount <= 1 {
			writeError(w, http.StatusBadRequest, "at least one active administrator is required")
			return
		}
	}
	passwordHash := ""
	if in.Password != "" {
		if len(in.Password) < 4 {
			writeError(w, http.StatusBadRequest, "password must be at least 4 characters")
			return
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		passwordHash = string(hash)
	}
	tag, err := h.DB.Exec(r.Context(), `
		UPDATE users SET username=$1, full_name=$2, role=$3, active=$4,
			password_hash=CASE WHEN $5='' THEN password_hash ELSE $5 END,
			token_version=CASE WHEN $5='' THEN token_version ELSE token_version+1 END
		WHERE id=$6`,
		in.Username, in.FullName, in.Role, active, passwordHash, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	u, err := scanUser(h.DB.QueryRow(r.Context(), `SELECT `+userColumns+` FROM users WHERE id=$1`, id))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "update", "user", id, in.Username)
	writeJSON(w, http.StatusOK, u)
}

func (h *Handler) DeleteUser(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var role string
	if err := h.DB.QueryRow(r.Context(), `SELECT role FROM users WHERE id=$1`, id).Scan(&role); err != nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if role == "admin" {
		var adminCount int
		if err := h.DB.QueryRow(r.Context(),
			`SELECT COUNT(*) FROM users WHERE role='admin' AND active=true`,
		).Scan(&adminCount); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if adminCount <= 1 {
			writeError(w, http.StatusBadRequest, "at least one active administrator is required")
			return
		}
	}
	tag, err := h.DB.Exec(r.Context(), `DELETE FROM users WHERE id=$1`, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	h.audit(r.Context(), "delete", "user", id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// ResetUserPassword lets an administrator set a new password for another user.
// It also bumps the token version so any existing sessions for that user stop
// working immediately.
func (h *Handler) ResetUserPassword(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in resetPasswordInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if len(in.Password) < 4 {
		writeError(w, http.StatusBadRequest, "password must be at least 4 characters")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	tag, err := h.DB.Exec(r.Context(), `
		UPDATE users SET password_hash=$1, token_version=token_version+1 WHERE id=$2`,
		string(hash), id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	h.audit(r.Context(), "reset_password", "user", id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

func (h *Handler) AuditLog(w http.ResponseWriter, r *http.Request) {
	limit := 100
	if raw := r.URL.Query().Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			writeError(w, http.StatusBadRequest, "invalid limit")
			return
		}
		limit = n
	}
	if limit > 500 {
		limit = 500
	}
	where := ""
	args := []any{}
	conditions := []string{}
	q := r.URL.Query()
	if raw := q.Get("entity"); raw != "" {
		args = append(args, raw)
		conditions = append(conditions, "entity=$"+strconv.Itoa(len(args)))
	}
	if raw := q.Get("from"); raw != "" {
		if !validDate(raw) {
			writeError(w, http.StatusBadRequest, "invalid from date")
			return
		}
		args = append(args, raw)
		conditions = append(conditions, "created_at::date >= $"+strconv.Itoa(len(args))+"::date")
	}
	if raw := q.Get("to"); raw != "" {
		if !validDate(raw) {
			writeError(w, http.StatusBadRequest, "invalid to date")
			return
		}
		args = append(args, raw)
		conditions = append(conditions, "created_at::date <= $"+strconv.Itoa(len(args))+"::date")
	}
	if len(conditions) > 0 {
		where = "WHERE " + joinConditions(conditions) + " "
	}
	args = append(args, limit)
	sql := `SELECT ` + auditColumns + ` FROM audit_log ` + where +
		`ORDER BY id DESC LIMIT $` + strconv.Itoa(len(args))
	rows, err := h.DB.Query(r.Context(), sql, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	out := []models.AuditLog{}
	for rows.Next() {
		a, err := scanAudit(rows)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		out = append(out, a)
	}
	writeJSON(w, http.StatusOK, out)
}
