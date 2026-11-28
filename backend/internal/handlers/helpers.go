package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return false
	}
	return true
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "invalid id")
		return 0, false
	}
	return id, true
}

func validDate(s string) bool {
	if s == "" {
		return false
	}
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

func defaultDate(s, fallback string) string {
	if !validDate(s) {
		return fallback
	}
	return s
}

type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// exists reports whether a SELECT EXISTS (...) query returns true.
func exists(ctx context.Context, q rowQuerier, sql string, args ...any) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, sql, args...).Scan(&ok)
	return ok, err
}

func dbError(w http.ResponseWriter, err error) {
	msg := err.Error()
	if strings.Contains(strings.ToLower(msg), "duplicate key") {
		writeError(w, http.StatusBadRequest, "duplicate value")
		return
	}
	if strings.Contains(strings.ToLower(msg), "foreign key") {
		writeError(w, http.StatusBadRequest, "related record does not exist or is still in use")
		return
	}
	writeError(w, http.StatusBadRequest, msg)
}
