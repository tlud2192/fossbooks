package handlers

import (
	"net/http"
	"strings"

	"github.com/tlud/fossboooks/backend/internal/auth"
	"golang.org/x/crypto/bcrypt"
)

type loginRequest struct {
	Email    string `json:"email"`
	Username string `json:"username"`
	Password string `json:"password"`
}

type passwordChangeRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

const authUserColumns = `id, username, full_name, role, active, password_hash, token_version`

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	identifier := strings.TrimSpace(req.Username)
	if identifier == "" {
		identifier = strings.TrimSpace(req.Email)
	}
	if identifier == "" || req.Password == "" {
		writeError(w, http.StatusBadRequest, "username and password required")
		return
	}

	var (
		id           int64
		username     string
		fullName     string
		role         string
		active       bool
		hash         string
		tokenVersion int32
	)
	err := h.DB.QueryRow(r.Context(), `
		SELECT `+authUserColumns+` FROM users WHERE lower(username) = lower($1)`, identifier,
	).Scan(&id, &username, &fullName, &role, &active, &hash, &tokenVersion)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid username or password")
		return
	}
	if !active {
		writeError(w, http.StatusForbidden, "this user is inactive")
		return
	}
	if hash == "" || bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.Password)) != nil {
		writeError(w, http.StatusUnauthorized, "invalid username or password")
		return
	}

	token, err := auth.Issue(h.Cfg.JWTSecret, auth.Principal{
		ID: id, Username: username, Role: role, Version: tokenVersion,
	}, auth.DefaultTTL)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not issue session")
		return
	}
	h.audit(r.Context(), "login", "user", id, username)
	writeJSON(w, http.StatusOK, map[string]any{
		"token": token,
		"user": map[string]any{
			"id": id, "username": username, "full_name": fullName, "role": role,
		},
		"expires_in": int(auth.DefaultTTL.Seconds()),
	})
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	p, ok := principalFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "sign in required")
		return
	}
	var fullName string
	var active bool
	var role string
	if err := h.DB.QueryRow(r.Context(),
		`SELECT full_name, active, role FROM users WHERE id=$1`, p.ID,
	).Scan(&fullName, &active, &role); err != nil {
		writeError(w, http.StatusUnauthorized, "user no longer exists")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id": p.ID, "username": p.Username, "full_name": fullName,
		"role": role, "active": active,
	})
}

func (h *Handler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	p, ok := principalFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "sign in required")
		return
	}
	var req passwordChangeRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if len(req.NewPassword) < 4 {
		writeError(w, http.StatusBadRequest, "new password must be at least 4 characters")
		return
	}
	var hash string
	var version int32
	if err := h.DB.QueryRow(r.Context(),
		`SELECT password_hash, token_version FROM users WHERE id=$1`, p.ID,
	).Scan(&hash, &version); err != nil {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.CurrentPassword)) != nil {
		writeError(w, http.StatusBadRequest, "current password is incorrect")
		return
	}
	newHash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err := h.DB.Exec(r.Context(),
		`UPDATE users SET password_hash=$1, token_version=token_version+1 WHERE id=$2`,
		string(newHash), p.ID,
	); err != nil {
		dbError(w, err)
		return
	}
	token, err := auth.Issue(h.Cfg.JWTSecret, auth.Principal{
		ID: p.ID, Username: p.Username, Role: p.Role, Version: version + 1,
	}, auth.DefaultTTL)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "could not issue session")
		return
	}
	h.audit(r.Context(), "change_password", "user", p.ID, p.Username)
	writeJSON(w, http.StatusOK, map[string]any{"success": true, "token": token})
}
