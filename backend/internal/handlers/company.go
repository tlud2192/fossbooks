package handlers

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/tlud/fossboooks/backend/internal/models"
)

const companyColumns = `id, name, address, city, state, zip, phone, email, fiscal_year_start, created_at`

func scanCompany(row interface{ Scan(...any) error }) (models.Company, error) {
	var c models.Company
	err := row.Scan(&c.ID, &c.Name, &c.Address, &c.City, &c.State, &c.Zip,
		&c.Phone, &c.Email, &c.FiscalYearStart, &c.CreatedAt)
	return c, err
}

func (h *Handler) currentCompany(r *http.Request) (models.Company, error) {
	return scanCompany(h.DB.QueryRow(r.Context(),
		`SELECT `+companyColumns+` FROM company WHERE id=1`))
}

func (h *Handler) GetCompany(w http.ResponseWriter, r *http.Request) {
	c, err := h.currentCompany(r)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeJSON(w, http.StatusOK, models.Company{ID: 1, Name: "FossBooks Company", FiscalYearStart: "01-01"})
			return
		}
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (h *Handler) UpdateCompany(w http.ResponseWriter, r *http.Request) {
	var c models.Company
	if !decodeJSON(w, r, &c) {
		return
	}
	if c.Name == "" {
		writeError(w, http.StatusBadRequest, "name required")
		return
	}
	if c.FiscalYearStart == "" {
		c.FiscalYearStart = "01-01"
	}
	_, err := h.DB.Exec(r.Context(), `
		INSERT INTO company (id, name, address, city, state, zip, phone, email, fiscal_year_start)
		VALUES (1,$1,$2,$3,$4,$5,$6,$7,$8)
		ON CONFLICT (id) DO UPDATE SET name=EXCLUDED.name, address=EXCLUDED.address,
			city=EXCLUDED.city, state=EXCLUDED.state, zip=EXCLUDED.zip,
			phone=EXCLUDED.phone, email=EXCLUDED.email, fiscal_year_start=EXCLUDED.fiscal_year_start`,
		c.Name, c.Address, c.City, c.State, c.Zip, c.Phone, c.Email, c.FiscalYearStart)
	if err != nil {
		dbError(w, err)
		return
	}
	updated, err := h.currentCompany(r)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "update", "company", 1, c.Name)
	writeJSON(w, http.StatusOK, updated)
}
