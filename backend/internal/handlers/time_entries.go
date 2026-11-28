package handlers

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/tlud/fossboooks/backend/internal/models"
)

const timeEntrySelect = `te.id, te.customer_id, COALESCE(c.name, ''), te.item_id,
	COALESCE(i.name, ''), te.employee, te.date::text, te.hours, te.rate, te.billable,
	te.invoiced, te.description, te.created_at`

const timeEntryColumns = `id, customer_id, item_id, employee, date::text, hours, rate,
	billable, invoiced, description, created_at`

type timeEntryInput struct {
	CustomerID  int64   `json:"customer_id"`
	ItemID      *int64  `json:"item_id"`
	Employee    string  `json:"employee"`
	Date        string  `json:"date"`
	Hours       float64 `json:"hours"`
	Rate        float64 `json:"rate"`
	Billable    *bool   `json:"billable"`
	Invoiced    *bool   `json:"invoiced"`
	Description string  `json:"description"`
}

func scanTimeEntry(row interface{ Scan(...any) error }) (models.TimeEntry, error) {
	var t models.TimeEntry
	err := row.Scan(&t.ID, &t.CustomerID, &t.CustomerName, &t.ItemID, &t.ItemName,
		&t.Employee, &t.Date, &t.Hours, &t.Rate, &t.Billable, &t.Invoiced,
		&t.Description, &t.CreatedAt)
	t.Amount = t.Hours * t.Rate
	return t, err
}

func (h *Handler) loadTimeEntries(ctx context.Context, where string, args ...any) ([]models.TimeEntry, error) {
	rows, err := h.DB.Query(ctx, `SELECT `+timeEntrySelect+` FROM time_entries te
		LEFT JOIN customers c ON c.id=te.customer_id
		LEFT JOIN items i ON i.id=te.item_id `+where+` ORDER BY te.date DESC, te.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.TimeEntry{}
	for rows.Next() {
		t, err := scanTimeEntry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (h *Handler) getTimeEntry(ctx context.Context, id int64) (models.TimeEntry, error) {
	list, err := h.loadTimeEntries(ctx, "WHERE te.id=$1", id)
	if err != nil {
		return models.TimeEntry{}, err
	}
	if len(list) == 0 {
		return models.TimeEntry{}, fmt.Errorf("time entry not found")
	}
	return list[0], nil
}

func (h *Handler) ListTimeEntries(w http.ResponseWriter, r *http.Request) {
	where := ""
	args := []any{}
	conditions := []string{}
	q := r.URL.Query()
	if raw := q.Get("customer_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			writeError(w, http.StatusBadRequest, "invalid customer_id")
			return
		}
		args = append(args, id)
		conditions = append(conditions, fmt.Sprintf("te.customer_id=$%d", len(args)))
	}
	if raw := q.Get("from"); raw != "" {
		if !validDate(raw) {
			writeError(w, http.StatusBadRequest, "invalid from date")
			return
		}
		args = append(args, raw)
		conditions = append(conditions, fmt.Sprintf("te.date >= $%d::date", len(args)))
	}
	if raw := q.Get("to"); raw != "" {
		if !validDate(raw) {
			writeError(w, http.StatusBadRequest, "invalid to date")
			return
		}
		args = append(args, raw)
		conditions = append(conditions, fmt.Sprintf("te.date <= $%d::date", len(args)))
	}
	if len(conditions) > 0 {
		where = "WHERE " + joinConditions(conditions)
	}
	list, err := h.loadTimeEntries(r.Context(), where, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func joinConditions(conditions []string) string {
	out := ""
	for i, c := range conditions {
		if i > 0 {
			out += " AND "
		}
		out += c
	}
	return out
}

func (h *Handler) validateTimeEntry(w http.ResponseWriter, r *http.Request, in *timeEntryInput) bool {
	if in.CustomerID <= 0 || !validDate(in.Date) || in.Hours <= 0 || in.Rate < 0 {
		writeError(w, http.StatusBadRequest, "customer_id, date, hours>0 and rate>=0 required")
		return false
	}
	ok, err := exists(r.Context(), h.DB, `SELECT EXISTS (SELECT 1 FROM customers WHERE id=$1)`, in.CustomerID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return false
	}
	if !ok {
		writeError(w, http.StatusBadRequest, "customer not found")
		return false
	}
	if in.ItemID != nil {
		ok, err := exists(r.Context(), h.DB, `SELECT EXISTS (SELECT 1 FROM items WHERE id=$1)`, *in.ItemID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return false
		}
		if !ok {
			writeError(w, http.StatusBadRequest, "item not found")
			return false
		}
	}
	return true
}

func (h *Handler) CreateTimeEntry(w http.ResponseWriter, r *http.Request) {
	var in timeEntryInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if !h.validateTimeEntry(w, r, &in) {
		return
	}
	var id int64
	err := h.DB.QueryRow(r.Context(), `
		INSERT INTO time_entries (customer_id, item_id, employee, date, hours, rate, billable, invoiced, description)
		VALUES ($1,$2,$3,$4,$5,$6,$7,false,$8) RETURNING id`,
		in.CustomerID, in.ItemID, in.Employee, in.Date, in.Hours, in.Rate,
		activeOrDefault(in.Billable), in.Description,
	).Scan(&id)
	if err != nil {
		dbError(w, err)
		return
	}
	t, err := h.getTimeEntry(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "create", "time_entry", id, in.Description)
	writeJSON(w, http.StatusCreated, t)
}

func (h *Handler) UpdateTimeEntry(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in timeEntryInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if !h.validateTimeEntry(w, r, &in) {
		return
	}
	invoiced := false
	if in.Invoiced != nil {
		invoiced = *in.Invoiced
	}
	tag, err := h.DB.Exec(r.Context(), `
		UPDATE time_entries SET customer_id=$1, item_id=$2, employee=$3, date=$4, hours=$5,
			rate=$6, billable=$7, invoiced=$8, description=$9 WHERE id=$10`,
		in.CustomerID, in.ItemID, in.Employee, in.Date, in.Hours, in.Rate,
		activeOrDefault(in.Billable), invoiced, in.Description, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "time entry not found")
		return
	}
	t, err := h.getTimeEntry(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "update", "time_entry", id, in.Description)
	writeJSON(w, http.StatusOK, t)
}

func (h *Handler) DeleteTimeEntry(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	tag, err := h.DB.Exec(r.Context(), `DELETE FROM time_entries WHERE id=$1`, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "time entry not found")
		return
	}
	h.audit(r.Context(), "delete", "time_entry", id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// InvoiceTimeEntry bills a billable, uninvoiced entry at hours * rate.
func (h *Handler) InvoiceTimeEntry(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	t, err := h.getTimeEntry(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "time entry not found")
		return
	}
	if !t.Billable || t.Invoiced {
		writeError(w, http.StatusBadRequest, "time entry is not billable or already invoiced")
		return
	}
	date, _ := time.Parse("2006-01-02", t.Date)
	description := t.Description
	if description == "" {
		description = "Time entry #" + strconv.FormatInt(id, 10)
	}
	in := invoiceInput{
		CustomerID: t.CustomerID,
		IssueDate:  t.Date,
		DueDate:    date.AddDate(0, 0, 30).Format("2006-01-02"),
		Status:     "sent",
		Memo:       description,
		Items: []documentLine{{
			ItemID: t.ItemID, Description: description,
			Quantity: t.Hours, UnitPrice: t.Rate, Amount: t.Amount,
		}},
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
	if _, err := tx.Exec(r.Context(), `UPDATE time_entries SET invoiced=true WHERE id=$1`, id); err != nil {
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
	h.audit(r.Context(), "invoice", "time_entry", id, fmt.Sprintf("invoice %d", inv.ID))
	writeJSON(w, http.StatusOK, inv)
}
