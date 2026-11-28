package handlers

import (
	"context"
	"fmt"
	"net/http"

	"github.com/tlud/fossboooks/backend/internal/models"
)

const estimateSelect = `e.id, e.customer_id, COALESCE(c.name, ''), e.estimate_date::text,
	e.expiration_date::text, e.status, e.memo, e.message, e.total, e.created_at`

type estimateInput struct {
	CustomerID     int64          `json:"customer_id"`
	EstimateDate   string         `json:"estimate_date"`
	ExpirationDate string         `json:"expiration_date"`
	Status         string         `json:"status"`
	Memo           string         `json:"memo"`
	Message        string         `json:"message"`
	Items          []documentLine `json:"items"`
}

func scanEstimate(row interface{ Scan(...any) error }) (models.Estimate, error) {
	var e models.Estimate
	err := row.Scan(&e.ID, &e.CustomerID, &e.CustomerName, &e.EstimateDate, &e.ExpirationDate,
		&e.Status, &e.Memo, &e.Message, &e.Total, &e.CreatedAt)
	e.Items = []models.EstimateItem{}
	return e, err
}

func (h *Handler) loadEstimateItems(ctx context.Context, estimateID int64) ([]models.EstimateItem, error) {
	rows, err := h.DB.Query(ctx, `
		SELECT ei.id, ei.estimate_id, ei.item_id, COALESCE(it.name,''), ei.description,
		       ei.quantity, ei.unit_price, ei.amount
		FROM estimate_items ei LEFT JOIN items it ON it.id=ei.item_id
		WHERE ei.estimate_id=$1 ORDER BY ei.id`, estimateID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.EstimateItem{}
	for rows.Next() {
		var it models.EstimateItem
		if err := rows.Scan(&it.ID, &it.EstimateID, &it.ItemID, &it.ItemName, &it.Description,
			&it.Quantity, &it.UnitPrice, &it.Amount); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (h *Handler) loadEstimates(ctx context.Context, where string, args ...any) ([]models.Estimate, error) {
	rows, err := h.DB.Query(ctx, `SELECT `+estimateSelect+` FROM estimates e
		LEFT JOIN customers c ON c.id=e.customer_id `+where+` ORDER BY e.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	list := []models.Estimate{}
	for rows.Next() {
		e, err := scanEstimate(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, e)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for i := range list {
		items, err := h.loadEstimateItems(ctx, list[i].ID)
		if err != nil {
			return nil, err
		}
		list[i].Items = items
	}
	return list, nil
}

func (h *Handler) getEstimate(ctx context.Context, id int64) (models.Estimate, error) {
	list, err := h.loadEstimates(ctx, "WHERE e.id=$1", id)
	if err != nil {
		return models.Estimate{}, err
	}
	if len(list) == 0 {
		return models.Estimate{}, fmt.Errorf("estimate not found")
	}
	return list[0], nil
}

func (h *Handler) ListEstimates(w http.ResponseWriter, r *http.Request) {
	list, err := h.loadEstimates(r.Context(), "")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) GetEstimate(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	e, err := h.getEstimate(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "estimate not found")
		return
	}
	writeJSON(w, http.StatusOK, e)
}

func validEstimateStatus(s string) bool {
	switch s {
	case "", "draft", "sent", "accepted", "rejected", "converted":
		return true
	}
	return false
}

func (h *Handler) saveEstimate(w http.ResponseWriter, r *http.Request, id int64) {
	creating := id == 0
	var in estimateInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.CustomerID <= 0 || !validDate(in.EstimateDate) || !validDate(in.ExpirationDate) {
		writeError(w, http.StatusBadRequest, "customer_id, estimate_date, expiration_date required")
		return
	}
	if !validEstimateStatus(in.Status) {
		writeError(w, http.StatusBadRequest, "invalid status")
		return
	}
	if in.Status == "" {
		in.Status = "draft"
	}
	ok, err := exists(r.Context(), h.DB, `SELECT EXISTS (SELECT 1 FROM customers WHERE id=$1)`, in.CustomerID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !ok {
		writeError(w, http.StatusBadRequest, "customer not found")
		return
	}
	lines, total, msg := h.prepareLines(r.Context(), in.Items, false)
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	tx, err := h.DB.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback(r.Context())
	if creating {
		err = tx.QueryRow(r.Context(), `
			INSERT INTO estimates (customer_id, estimate_date, expiration_date, status, memo, message, total)
			VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`,
			in.CustomerID, in.EstimateDate, in.ExpirationDate, in.Status, in.Memo, in.Message, total,
		).Scan(&id)
	} else {
		found, existsErr := exists(r.Context(), tx, `SELECT EXISTS (SELECT 1 FROM estimates WHERE id=$1)`, id)
		if existsErr != nil {
			writeError(w, http.StatusInternalServerError, existsErr.Error())
			return
		}
		if !found {
			writeError(w, http.StatusNotFound, "estimate not found")
			return
		}
		_, err = tx.Exec(r.Context(), `
			UPDATE estimates SET customer_id=$1, estimate_date=$2, expiration_date=$3, status=$4,
				memo=$5, message=$6, total=$7 WHERE id=$8`,
			in.CustomerID, in.EstimateDate, in.ExpirationDate, in.Status, in.Memo, in.Message, total, id)
	}
	if err != nil {
		dbError(w, err)
		return
	}
	if _, err := tx.Exec(r.Context(), `DELETE FROM estimate_items WHERE estimate_id=$1`, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	for _, line := range lines {
		if _, err := tx.Exec(r.Context(), `
			INSERT INTO estimate_items (estimate_id, item_id, description, quantity, unit_price, amount)
			VALUES ($1,$2,$3,$4,$5,$6)`,
			id, line.ItemID, line.Description, line.Quantity, line.UnitPrice, line.Amount); err != nil {
			dbError(w, err)
			return
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	e, err := h.getEstimate(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), map[bool]string{true: "create", false: "update"}[creating], "estimate", id, in.Memo)
	if creating {
		writeJSON(w, http.StatusCreated, e)
	} else {
		writeJSON(w, http.StatusOK, e)
	}
}

func (h *Handler) CreateEstimate(w http.ResponseWriter, r *http.Request) { h.saveEstimate(w, r, 0) }

func (h *Handler) UpdateEstimate(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	h.saveEstimate(w, r, id)
}

func (h *Handler) DeleteEstimate(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	tx, err := h.DB.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback(r.Context())
	if _, err := tx.Exec(r.Context(), `DELETE FROM estimate_items WHERE estimate_id=$1`, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	tag, err := tx.Exec(r.Context(), `DELETE FROM estimates WHERE id=$1`, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "estimate not found")
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "delete", "estimate", id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

func (h *Handler) AcceptEstimate(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	tag, err := h.DB.Exec(r.Context(), `UPDATE estimates SET status='accepted' WHERE id=$1`, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "estimate not found")
		return
	}
	e, err := h.getEstimate(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "accept", "estimate", id, "")
	writeJSON(w, http.StatusOK, e)
}

// ConvertEstimate creates an invoice from an accepted/sent estimate and marks
// the estimate converted. Invoice totals stay pre-tax, matching the API's
// long-standing meaning of "total".
func (h *Handler) ConvertEstimate(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	e, err := h.getEstimate(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "estimate not found")
		return
	}
	if e.Status == "converted" {
		writeError(w, http.StatusBadRequest, "estimate already converted")
		return
	}
	in := invoiceInput{
		CustomerID: e.CustomerID,
		IssueDate:  e.EstimateDate,
		DueDate:    e.ExpirationDate,
		Status:     "sent",
		Memo:       e.Memo,
		Items:      make([]documentLine, 0, len(e.Items)),
	}
	for _, line := range e.Items {
		in.Items = append(in.Items, documentLine{
			ItemID: line.ItemID, Description: line.Description,
			Quantity: line.Quantity, UnitPrice: line.UnitPrice, Amount: line.Amount,
		})
	}
	lines, total, taxAmount, msg := h.validateInvoiceInput(r.Context(), &in)
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	tx, err := h.DB.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback(r.Context())
	invoiceID, err := insertInvoiceDocument(r.Context(), tx, in, lines, total, taxAmount)
	if err != nil {
		dbError(w, err)
		return
	}
	if _, err := tx.Exec(r.Context(), `UPDATE estimates SET status='converted' WHERE id=$1`, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	inv, err := h.getInvoice(r.Context(), invoiceID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "convert", "estimate", id, fmt.Sprintf("invoice %d", inv.ID))
	writeJSON(w, http.StatusOK, inv)
}
