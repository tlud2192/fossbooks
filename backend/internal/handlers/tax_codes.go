package handlers

import (
	"context"
	"net/http"

	"github.com/tlud/fossboooks/backend/internal/models"
)

const taxCodeColumns = `id, name, rate, description, active, created_at`

type taxCodeInput struct {
	Name        string  `json:"name"`
	Rate        float64 `json:"rate"`
	Description string  `json:"description"`
	Active      *bool   `json:"active"`
}

func scanTaxCode(row interface{ Scan(...any) error }) (models.TaxCode, error) {
	var tc models.TaxCode
	err := row.Scan(&tc.ID, &tc.Name, &tc.Rate, &tc.Description, &tc.Active, &tc.CreatedAt)
	return tc, err
}

func (h *Handler) getTaxCode(ctx context.Context, id int64) (models.TaxCode, error) {
	return scanTaxCode(h.DB.QueryRow(ctx, `SELECT `+taxCodeColumns+` FROM tax_codes WHERE id=$1`, id))
}

func (h *Handler) ListTaxCodes(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query(r.Context(), `SELECT `+taxCodeColumns+` FROM tax_codes ORDER BY name, id`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	out := []models.TaxCode{}
	for rows.Next() {
		tc, err := scanTaxCode(rows)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		out = append(out, tc)
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) CreateTaxCode(w http.ResponseWriter, r *http.Request) {
	var in taxCodeInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Name == "" || in.Rate < 0 {
		writeError(w, http.StatusBadRequest, "name required and rate must not be negative")
		return
	}
	var tc models.TaxCode
	err := h.DB.QueryRow(r.Context(), `
		INSERT INTO tax_codes (name, rate, description, active)
		VALUES ($1,$2,$3,$4) RETURNING `+taxCodeColumns,
		in.Name, in.Rate, in.Description, activeOrDefault(in.Active),
	).Scan(&tc.ID, &tc.Name, &tc.Rate, &tc.Description, &tc.Active, &tc.CreatedAt)
	if err != nil {
		dbError(w, err)
		return
	}
	h.audit(r.Context(), "create", "tax_code", tc.ID, in.Name)
	writeJSON(w, http.StatusCreated, tc)
}

func (h *Handler) UpdateTaxCode(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in taxCodeInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Name == "" || in.Rate < 0 {
		writeError(w, http.StatusBadRequest, "name required and rate must not be negative")
		return
	}
	tag, err := h.DB.Exec(r.Context(), `
		UPDATE tax_codes SET name=$1, rate=$2, description=$3, active=$4 WHERE id=$5`,
		in.Name, in.Rate, in.Description, activeOrDefault(in.Active), id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "tax code not found")
		return
	}
	tc, err := h.getTaxCode(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "update", "tax_code", id, in.Name)
	writeJSON(w, http.StatusOK, tc)
}

func (h *Handler) DeleteTaxCode(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	tag, err := h.DB.Exec(r.Context(), `DELETE FROM tax_codes WHERE id=$1`, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "tax code not found")
		return
	}
	h.audit(r.Context(), "delete", "tax_code", id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}
