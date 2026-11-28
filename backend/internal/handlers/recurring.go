package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/tlud/fossboooks/backend/internal/models"
)

const recurringSelect = `id, kind, payload::text, frequency, next_date::text, active, last_run_at, created_at`

type recurringInput struct {
	Kind      string          `json:"kind"`
	Payload   json.RawMessage `json:"payload"`
	Frequency string          `json:"frequency"`
	NextDate  string          `json:"next_date"`
	Active    *bool           `json:"active"`
}

type recurringCheckPayload struct {
	Amount    float64 `json:"amount"`
	Payee     string  `json:"payee"`
	Memo      string  `json:"memo"`
	Date      string  `json:"date"`
	AccountID *int64  `json:"account_id"`
}

type recurringExpensePayload struct {
	AccountID     *int64  `json:"account_id"`
	VendorID      *int64  `json:"vendor_id"`
	Vendor        string  `json:"vendor"`
	Description   string  `json:"description"`
	Amount        float64 `json:"amount"`
	ExpenseDate   string  `json:"expense_date"`
	PaymentMethod string  `json:"payment_method"`
}

type recurringBillPayload struct {
	VendorID int64          `json:"vendor_id"`
	BillDate string         `json:"bill_date"`
	DueDate  string         `json:"due_date"`
	Memo     string         `json:"memo"`
	Items    []documentLine `json:"items"`
}

func scanRecurring(row interface{ Scan(...any) error }) (models.RecurringTemplate, error) {
	var t models.RecurringTemplate
	var payload string
	err := row.Scan(&t.ID, &t.Kind, &payload, &t.Frequency, &t.NextDate,
		&t.Active, &t.LastRunAt, &t.CreatedAt)
	t.Payload = json.RawMessage(payload)
	if len(t.Payload) == 0 {
		t.Payload = json.RawMessage("{}")
	}
	return t, err
}

func validRecurringKind(k string) bool {
	switch k {
	case "invoice", "expense", "bill", "check":
		return true
	}
	return false
}

func validFrequency(f string) bool {
	switch f {
	case "weekly", "monthly", "quarterly", "yearly":
		return true
	}
	return false
}

func (h *Handler) getRecurring(ctx context.Context, id int64) (models.RecurringTemplate, error) {
	return scanRecurring(h.DB.QueryRow(ctx, `SELECT `+recurringSelect+` FROM recurring_templates WHERE id=$1`, id))
}

func (h *Handler) ListRecurring(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query(r.Context(), `SELECT `+recurringSelect+` FROM recurring_templates ORDER BY id DESC`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	out := []models.RecurringTemplate{}
	for rows.Next() {
		t, err := scanRecurring(rows)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		out = append(out, t)
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) CreateRecurring(w http.ResponseWriter, r *http.Request) {
	var in recurringInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if !validRecurringKind(in.Kind) || !validFrequency(in.Frequency) || !validDate(in.NextDate) {
		writeError(w, http.StatusBadRequest, "valid kind, frequency and next_date required")
		return
	}
	if len(in.Payload) == 0 {
		in.Payload = json.RawMessage("{}")
	}
	if !json.Valid(in.Payload) {
		writeError(w, http.StatusBadRequest, "payload must be valid json")
		return
	}
	var id int64
	err := h.DB.QueryRow(r.Context(), `
		INSERT INTO recurring_templates (kind, payload, frequency, next_date, active)
		VALUES ($1,$2::jsonb,$3,$4,$5) RETURNING id`,
		in.Kind, string(in.Payload), in.Frequency, in.NextDate, activeOrDefault(in.Active),
	).Scan(&id)
	if err != nil {
		dbError(w, err)
		return
	}
	t, err := h.getRecurring(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "create", "recurring_template", id, in.Kind)
	writeJSON(w, http.StatusCreated, t)
}

func (h *Handler) UpdateRecurring(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in recurringInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if !validRecurringKind(in.Kind) || !validFrequency(in.Frequency) || !validDate(in.NextDate) {
		writeError(w, http.StatusBadRequest, "valid kind, frequency and next_date required")
		return
	}
	if len(in.Payload) == 0 {
		in.Payload = json.RawMessage("{}")
	}
	if !json.Valid(in.Payload) {
		writeError(w, http.StatusBadRequest, "payload must be valid json")
		return
	}
	tag, err := h.DB.Exec(r.Context(), `
		UPDATE recurring_templates SET kind=$1, payload=$2::jsonb, frequency=$3, next_date=$4, active=$5
		WHERE id=$6`,
		in.Kind, string(in.Payload), in.Frequency, in.NextDate, activeOrDefault(in.Active), id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "recurring template not found")
		return
	}
	t, err := h.getRecurring(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "update", "recurring_template", id, in.Kind)
	writeJSON(w, http.StatusOK, t)
}

func (h *Handler) DeleteRecurring(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	tag, err := h.DB.Exec(r.Context(), `DELETE FROM recurring_templates WHERE id=$1`, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "recurring template not found")
		return
	}
	h.audit(r.Context(), "delete", "recurring_template", id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

func advanceDate(date string, frequency string) (string, error) {
	d, err := time.Parse("2006-01-02", date)
	if err != nil {
		return "", err
	}
	switch frequency {
	case "weekly":
		return d.AddDate(0, 0, 7).Format("2006-01-02"), nil
	case "monthly":
		return d.AddDate(0, 1, 0).Format("2006-01-02"), nil
	case "quarterly":
		return d.AddDate(0, 3, 0).Format("2006-01-02"), nil
	case "yearly":
		return d.AddDate(1, 0, 0).Format("2006-01-02"), nil
	default:
		return "", fmt.Errorf("invalid frequency")
	}
}

// executeRecurring interprets the template payload and creates the underlying
// document. The returned value is embedded in the run response.
func (h *Handler) executeRecurring(ctx context.Context, t models.RecurringTemplate) (any, error) {
	switch t.Kind {
	case "invoice":
		var in invoiceInput
		if err := json.Unmarshal(t.Payload, &in); err != nil {
			return nil, fmt.Errorf("invalid payload: %w", err)
		}
		if in.IssueDate == "" {
			in.IssueDate = t.NextDate
		}
		if in.DueDate == "" {
			d, _ := time.Parse("2006-01-02", in.IssueDate)
			in.DueDate = d.AddDate(0, 0, 30).Format("2006-01-02")
		}
		if in.Status == "" {
			in.Status = "draft"
		}
		return h.createInvoice(ctx, in)
	case "expense":
		var p recurringExpensePayload
		if err := json.Unmarshal(t.Payload, &p); err != nil {
			return nil, fmt.Errorf("invalid payload: %w", err)
		}
		if p.Amount <= 0 {
			return nil, fmt.Errorf("payload needs a positive amount")
		}
		if p.ExpenseDate == "" {
			p.ExpenseDate = t.NextDate
		}
		if !validDate(p.ExpenseDate) {
			return nil, fmt.Errorf("invalid expense_date")
		}
		if p.Vendor == "" && p.VendorID != nil {
			name, err := h.vendorName(ctx, *p.VendorID)
			if err != nil {
				return nil, fmt.Errorf("vendor not found")
			}
			p.Vendor = name
		}
		if p.Vendor == "" {
			p.Vendor = "Recurring expense"
		}
		var id int64
		err := h.DB.QueryRow(ctx, `
			INSERT INTO expenses (account_id, vendor_id, vendor, description, amount, expense_date, payment_method)
			VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`,
			p.AccountID, p.VendorID, p.Vendor, p.Description, p.Amount, p.ExpenseDate, p.PaymentMethod,
		).Scan(&id)
		if err != nil {
			return nil, err
		}
		h.audit(ctx, "create", "expense", id, p.Description)
		return h.getExpense(ctx, id)
	case "bill":
		var p recurringBillPayload
		if err := json.Unmarshal(t.Payload, &p); err != nil {
			return nil, fmt.Errorf("invalid payload: %w", err)
		}
		if p.VendorID <= 0 {
			return nil, fmt.Errorf("payload needs vendor_id")
		}
		if p.BillDate == "" {
			p.BillDate = t.NextDate
		}
		if p.DueDate == "" {
			d, _ := time.Parse("2006-01-02", p.BillDate)
			p.DueDate = d.AddDate(0, 0, 30).Format("2006-01-02")
		}
		if !validDate(p.BillDate) || !validDate(p.DueDate) {
			return nil, fmt.Errorf("invalid bill dates")
		}
		ok, err := exists(ctx, h.DB, `SELECT EXISTS (SELECT 1 FROM vendors WHERE id=$1)`, p.VendorID)
		if err != nil || !ok {
			return nil, fmt.Errorf("vendor not found")
		}
		lines, total, msg := h.prepareLines(ctx, p.Items, true)
		if msg != "" {
			return nil, fmt.Errorf("%s", msg)
		}
		return h.createBill(ctx, p.VendorID, p.BillDate, p.DueDate, p.Memo, lines, total)
	case "check":
		var p recurringCheckPayload
		if err := json.Unmarshal(t.Payload, &p); err != nil {
			return nil, fmt.Errorf("invalid payload: %w", err)
		}
		if p.Amount <= 0 {
			return nil, fmt.Errorf("payload needs a positive amount")
		}
		if p.Date == "" {
			p.Date = t.NextDate
		}
		if !validDate(p.Date) {
			return nil, fmt.Errorf("invalid date")
		}
		var bankAccountID int64
		if err := h.DB.QueryRow(ctx, `SELECT id FROM bank_accounts ORDER BY id LIMIT 1`).Scan(&bankAccountID); err != nil {
			return nil, fmt.Errorf("no bank account available for check")
		}
		var id int64
		err := h.DB.QueryRow(ctx, `
			INSERT INTO bank_transactions (bank_account_id, date, type, payee, memo, amount, account_id)
			VALUES ($1,$2,'check',$3,$4,$5,$6) RETURNING id`,
			bankAccountID, p.Date, p.Payee, p.Memo, p.Amount, p.AccountID,
		).Scan(&id)
		if err != nil {
			return nil, err
		}
		h.audit(ctx, "create", "bank_transaction", id, p.Memo)
		return h.getBankTransaction(ctx, id)
	}
	return nil, fmt.Errorf("unknown recurring kind")
}

// RunRecurring executes a template once and advances its schedule.
func (h *Handler) RunRecurring(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	t, err := h.getRecurring(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "recurring template not found")
		return
	}
	if !t.Active {
		writeError(w, http.StatusBadRequest, "recurring template is inactive")
		return
	}
	result, err := h.executeRecurring(r.Context(), t)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	nextDate, err := advanceDate(t.NextDate, t.Frequency)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := h.DB.Exec(r.Context(), `
		UPDATE recurring_templates SET next_date=$1, last_run_at=now() WHERE id=$2`, nextDate, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "run", "recurring_template", id, t.Kind)
	writeJSON(w, http.StatusOK, map[string]any{"executed": true, "result": result})
}
