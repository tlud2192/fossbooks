package handlers

import (
	"context"
	"net/http"
	"strings"

	"github.com/tlud/fossboooks/backend/internal/auth"
)

type principalContextKey struct{}

func withPrincipal(ctx context.Context, p auth.Principal) context.Context {
	return context.WithValue(ctx, principalContextKey{}, p)
}

func principalFrom(ctx context.Context) (auth.Principal, bool) {
	p, ok := ctx.Value(principalContextKey{}).(auth.Principal)
	return p, ok
}

// AuthRequired verifies the signed session token and reloads the user from the
// database on every request, so deactivating a user or changing their role or
// password takes effect immediately.
func (h *Handler) AuthRequired(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions || r.URL.Path == "/api/health" || r.URL.Path == "/api/auth/login" {
			next.ServeHTTP(w, r)
			return
		}

		token := ""
		parts := strings.Fields(r.Header.Get("Authorization"))
		if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
			token = parts[1]
		}
		if token == "" {
			writeError(w, http.StatusUnauthorized, "sign in required")
			return
		}

		p, err := auth.Verify(h.Cfg.JWTSecret, token)
		if err != nil {
			writeError(w, http.StatusUnauthorized, err.Error())
			return
		}

		var username, role string
		var active bool
		var version int32
		if err := h.DB.QueryRow(r.Context(),
			`SELECT username, role, active, token_version FROM users WHERE id=$1`, p.ID,
		).Scan(&username, &role, &active, &version); err != nil {
			writeError(w, http.StatusUnauthorized, "session user not found")
			return
		}
		if !active {
			writeError(w, http.StatusForbidden, "this user is inactive")
			return
		}
		if version != p.Version {
			writeError(w, http.StatusUnauthorized, "session expired, sign in again")
			return
		}

		p.Username = username
		p.Role = role
		next.ServeHTTP(w, r.WithContext(withPrincipal(r.Context(), p)))
	})
}

// RoleGuard enforces the three QuickBooks-style roles:
//   - admin: full access, including users and company settings
//   - bookkeeper: read/write on business data, no user or company administration
//   - readonly: read-only access to every list and report
func (h *Handler) RoleGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := principalFrom(r.Context())
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		method := strings.ToUpper(r.Method)
		readOnly := method == http.MethodGet || method == http.MethodHead
		if p.Role == "admin" || readOnly || r.URL.Path == "/api/auth/change-password" {
			next.ServeHTTP(w, r)
			return
		}
		if p.Role == "bookkeeper" {
			path := r.URL.Path
			if strings.HasPrefix(path, "/api/users") ||
				strings.HasPrefix(path, "/api/company") ||
				strings.HasPrefix(path, "/api/audit-log") {
				writeError(w, http.StatusForbidden, "administrator permission required")
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		writeError(w, http.StatusForbidden, "read-only access: changes are not permitted")
	})
}
