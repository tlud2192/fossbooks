package handlers

import (
	"context"
	"net/http"

	"github.com/tlud/fossboooks/backend/internal/models"
)

const vendorSelect = `v.id, v.name, v.company_name, v.email, v.phone, v.address, v.city, v.state, v.zip,
	COALESCE((SELECT SUM(e.amount) FROM expenses e WHERE e.vendor_id = v.id), 0) AS balance, v.created_at`

func scanVendor(row interface{ Scan(...any) error }) (models.Vendor, error) {
	var v models.Vendor
	err := row.Scan(&v.ID, &v.Name, &v.CompanyName, &v.Email, &v.Phone, &v.Address,
		&v.City, &v.State, &v.Zip, &v.Balance, &v.CreatedAt)
	return v, err
}

func (h *Handler) ListVendors(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query(r.Context(), `SELECT `+vendorSelect+` FROM vendors v ORDER BY v.id DESC`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	out := []models.Vendor{}
	for rows.Next() {
		v, err := scanVendor(rows)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) getVendor(ctx context.Context, id int64) (models.Vendor, error) {
	return scanVendor(h.DB.QueryRow(ctx, `SELECT `+vendorSelect+` FROM vendors v WHERE v.id=$1`, id))
}

func (h *Handler) GetVendor(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	v, err := h.getVendor(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "vendor not found")
		return
	}
	expenses, err := h.loadExpenses(r.Context(), "WHERE e.vendor_id=$1", id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	bills, err := h.loadBills(r.Context(), "WHERE b.vendor_id=$1", id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	payments, err := h.loadBillPayments(r.Context(), "WHERE bp.vendor_id=$1", id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, models.VendorDetail{
		Vendor: v, Expenses: expenses, Bills: bills, BillPayments: payments,
	})
}

func (h *Handler) CreateVendor(w http.ResponseWriter, r *http.Request) {
	var v models.Vendor
	if !decodeJSON(w, r, &v) {
		return
	}
	if v.Name == "" {
		writeError(w, http.StatusBadRequest, "name required")
		return
	}
	var id int64
	err := h.DB.QueryRow(r.Context(), `
		INSERT INTO vendors (name, company_name, email, phone, address, city, state, zip)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
		v.Name, v.CompanyName, v.Email, v.Phone, v.Address, v.City, v.State, v.Zip,
	).Scan(&id)
	if err != nil {
		dbError(w, err)
		return
	}
	created, err := h.getVendor(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "create", "vendor", id, v.Name)
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) UpdateVendor(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var v models.Vendor
	if !decodeJSON(w, r, &v) {
		return
	}
	if v.Name == "" {
		writeError(w, http.StatusBadRequest, "name required")
		return
	}
	tag, err := h.DB.Exec(r.Context(), `
		UPDATE vendors SET name=$1, company_name=$2, email=$3, phone=$4,
			address=$5, city=$6, state=$7, zip=$8 WHERE id=$9`,
		v.Name, v.CompanyName, v.Email, v.Phone, v.Address, v.City, v.State, v.Zip, id,
	)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "vendor not found")
		return
	}
	updated, err := h.getVendor(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "update", "vendor", id, v.Name)
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) DeleteVendor(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	tag, err := h.DB.Exec(r.Context(), `DELETE FROM vendors WHERE id=$1`, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "vendor not found")
		return
	}
	h.audit(r.Context(), "delete", "vendor", id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}
