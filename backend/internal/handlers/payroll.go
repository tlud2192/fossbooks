package handlers

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/tlud/fossboooks/backend/internal/models"
)

const payrollEmployeeSelect = `e.id, e.employee_number, e.full_name, e.title, e.email, e.phone,
	e.address, e.pay_type, e.rate, e.pay_frequency, e.hire_date::text, e.active, e.created_at`

const paycheckSelect = `p.id, p.employee_id, COALESCE(e.full_name, ''), p.pay_period_start::text,
	p.pay_period_end::text, p.check_date::text, p.number, p.gross, p.taxes, p.deductions, p.net,
	p.status, p.memo, p.created_at`

const paycheckLineColumns = `id, paycheck_id, kind, name, hours, rate, amount, liability_account_id`

const payrollSettingsColumns = `id, federal_rate, state_rate, social_security_rate,
	medicare_rate, additional_withholding, liability_account_id, created_at`

type payrollEmployeeInput struct {
	EmployeeNumber string  `json:"employee_number"`
	FullName       string  `json:"full_name"`
	Title          string  `json:"title"`
	Email          string  `json:"email"`
	Phone          string  `json:"phone"`
	Address        string  `json:"address"`
	PayType        string  `json:"pay_type"`
	Rate           float64 `json:"rate"`
	PayFrequency   string  `json:"pay_frequency"`
	HireDate       string  `json:"hire_date"`
	Active         *bool   `json:"active"`
}

type paycheckLineInput struct {
	ID                 int64   `json:"id"`
	PaycheckID         int64   `json:"paycheck_id"`
	Kind               string  `json:"kind"`
	Name               string  `json:"name"`
	Hours              float64 `json:"hours"`
	Rate               float64 `json:"rate"`
	Amount             float64 `json:"amount"`
	LiabilityAccountID *int64  `json:"liability_account_id"`
}

type paycheckInput struct {
	EmployeeID     int64               `json:"employee_id"`
	PayPeriodStart string              `json:"pay_period_start"`
	PayPeriodEnd   string              `json:"pay_period_end"`
	CheckDate      string              `json:"check_date"`
	Number         string              `json:"number"`
	Status         string              `json:"status"`
	Memo           string              `json:"memo"`
	Lines          []paycheckLineInput `json:"lines"`
}

type paycheckFromTimeInput struct {
	EmployeeID int64  `json:"employee_id"`
	From       string `json:"from"`
	To         string `json:"to"`
}

func roundPayrollMoney(v float64) float64 {
	return math.Round(v*100) / 100
}

func validPayType(s string) bool {
	return s == "salary" || s == "hourly"
}

func validPayFrequency(s string) bool {
	switch s {
	case "weekly", "biweekly", "semimonthly", "monthly":
		return true
	}
	return false
}

// ---------- Employees ----------

func scanPayrollEmployee(row interface{ Scan(...any) error }) (models.PayrollEmployee, error) {
	var e models.PayrollEmployee
	err := row.Scan(&e.ID, &e.EmployeeNumber, &e.FullName, &e.Title, &e.Email, &e.Phone,
		&e.Address, &e.PayType, &e.Rate, &e.PayFrequency, &e.HireDate, &e.Active, &e.CreatedAt)
	return e, err
}

func (h *Handler) loadPayrollEmployees(ctx context.Context, where string, args ...any) ([]models.PayrollEmployee, error) {
	rows, err := h.DB.Query(ctx, `SELECT `+payrollEmployeeSelect+` FROM payroll_employees e `+
		where+` ORDER BY e.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.PayrollEmployee{}
	for rows.Next() {
		e, err := scanPayrollEmployee(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (h *Handler) getPayrollEmployee(ctx context.Context, id int64) (models.PayrollEmployee, error) {
	list, err := h.loadPayrollEmployees(ctx, "WHERE e.id=$1", id)
	if err != nil {
		return models.PayrollEmployee{}, err
	}
	if len(list) == 0 {
		return models.PayrollEmployee{}, fmt.Errorf("employee not found")
	}
	return list[0], nil
}

func (h *Handler) ListEmployees(w http.ResponseWriter, r *http.Request) {
	where := ""
	args := []any{}
	if raw := r.URL.Query().Get("active"); raw != "" {
		active, err := strconv.ParseBool(raw)
		if err != nil {
			writeError(w, http.StatusBadRequest, "invalid active filter")
			return
		}
		args = append(args, active)
		where = "WHERE e.active=$1"
	}
	list, err := h.loadPayrollEmployees(r.Context(), where, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) GetEmployee(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	e, err := h.getPayrollEmployee(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "employee not found")
		return
	}
	writeJSON(w, http.StatusOK, e)
}

func (h *Handler) validatePayrollEmployee(w http.ResponseWriter, in *payrollEmployeeInput) bool {
	if in.FullName == "" {
		writeError(w, http.StatusBadRequest, "full_name required")
		return false
	}
	if in.PayType == "" {
		in.PayType = "salary"
	}
	if in.PayFrequency == "" {
		in.PayFrequency = "biweekly"
	}
	if !validPayType(in.PayType) || !validPayFrequency(in.PayFrequency) {
		writeError(w, http.StatusBadRequest, "invalid pay_type or pay_frequency")
		return false
	}
	if in.Rate < 0 {
		writeError(w, http.StatusBadRequest, "rate must not be negative")
		return false
	}
	if in.HireDate == "" {
		in.HireDate = time.Now().UTC().Format("2006-01-02")
	}
	if !validDate(in.HireDate) {
		writeError(w, http.StatusBadRequest, "invalid hire_date")
		return false
	}
	return true
}

func (h *Handler) CreateEmployee(w http.ResponseWriter, r *http.Request) {
	var in payrollEmployeeInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if !h.validatePayrollEmployee(w, &in) {
		return
	}
	var id int64
	err := h.DB.QueryRow(r.Context(), `
		INSERT INTO payroll_employees (employee_number, full_name, title, email, phone, address,
			pay_type, rate, pay_frequency, hire_date, active)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id`,
		in.EmployeeNumber, in.FullName, in.Title, in.Email, in.Phone, in.Address,
		in.PayType, in.Rate, in.PayFrequency, in.HireDate, activeOrDefault(in.Active),
	).Scan(&id)
	if err != nil {
		dbError(w, err)
		return
	}
	created, err := h.getPayrollEmployee(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "create", "employee", id, in.FullName)
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) UpdateEmployee(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in payrollEmployeeInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if !h.validatePayrollEmployee(w, &in) {
		return
	}
	tag, err := h.DB.Exec(r.Context(), `
		UPDATE payroll_employees SET employee_number=$1, full_name=$2, title=$3, email=$4,
			phone=$5, address=$6, pay_type=$7, rate=$8, pay_frequency=$9, hire_date=$10,
			active=$11 WHERE id=$12`,
		in.EmployeeNumber, in.FullName, in.Title, in.Email, in.Phone, in.Address,
		in.PayType, in.Rate, in.PayFrequency, in.HireDate, activeOrDefault(in.Active), id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "employee not found")
		return
	}
	updated, err := h.getPayrollEmployee(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "update", "employee", id, in.FullName)
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) DeleteEmployee(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	tag, err := h.DB.Exec(r.Context(), `DELETE FROM payroll_employees WHERE id=$1`, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "employee not found")
		return
	}
	h.audit(r.Context(), "delete", "employee", id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// ---------- Paychecks ----------

func scanPaycheck(row interface{ Scan(...any) error }) (models.Paycheck, error) {
	var p models.Paycheck
	err := row.Scan(&p.ID, &p.EmployeeID, &p.EmployeeName, &p.PayPeriodStart, &p.PayPeriodEnd,
		&p.CheckDate, &p.Number, &p.Gross, &p.Taxes, &p.Deductions, &p.Net, &p.Status,
		&p.Memo, &p.CreatedAt)
	p.Lines = []models.PaycheckLine{}
	return p, err
}

func scanPaycheckLine(row interface{ Scan(...any) error }) (models.PaycheckLine, error) {
	var l models.PaycheckLine
	err := row.Scan(&l.ID, &l.PaycheckID, &l.Kind, &l.Name, &l.Hours, &l.Rate, &l.Amount,
		&l.LiabilityAccountID)
	return l, err
}

func (h *Handler) loadPaycheckLines(ctx context.Context, paycheckID int64) ([]models.PaycheckLine, error) {
	rows, err := h.DB.Query(ctx, `SELECT `+paycheckLineColumns+` FROM paycheck_lines
		WHERE paycheck_id=$1 ORDER BY id`, paycheckID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.PaycheckLine{}
	for rows.Next() {
		l, err := scanPaycheckLine(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// loadPaychecks accepts a trusted, internally constructed WHERE clause.
func (h *Handler) loadPaychecks(ctx context.Context, where string, args ...any) ([]models.Paycheck, error) {
	rows, err := h.DB.Query(ctx, `SELECT `+paycheckSelect+` FROM paychecks p
		LEFT JOIN payroll_employees e ON e.id=p.employee_id `+where+
		` ORDER BY p.check_date DESC, p.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	list := []models.Paycheck{}
	for rows.Next() {
		p, err := scanPaycheck(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		list = append(list, p)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for i := range list {
		lines, err := h.loadPaycheckLines(ctx, list[i].ID)
		if err != nil {
			return nil, err
		}
		list[i].Lines = lines
	}
	return list, nil
}

func (h *Handler) getPaycheck(ctx context.Context, id int64) (models.Paycheck, error) {
	list, err := h.loadPaychecks(ctx, "WHERE p.id=$1", id)
	if err != nil {
		return models.Paycheck{}, err
	}
	if len(list) == 0 {
		return models.Paycheck{}, fmt.Errorf("paycheck not found")
	}
	return list[0], nil
}

func (h *Handler) ListPaychecks(w http.ResponseWriter, r *http.Request) {
	conditions := []string{}
	args := []any{}
	q := r.URL.Query()
	if raw := q.Get("employee_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			writeError(w, http.StatusBadRequest, "invalid employee_id")
			return
		}
		args = append(args, id)
		conditions = append(conditions, fmt.Sprintf("p.employee_id=$%d", len(args)))
	}
	if raw := q.Get("status"); raw != "" {
		if raw != "draft" && raw != "paid" {
			writeError(w, http.StatusBadRequest, "invalid status")
			return
		}
		args = append(args, raw)
		conditions = append(conditions, fmt.Sprintf("p.status=$%d", len(args)))
	}
	for _, key := range []string{"from", "to"} {
		raw := q.Get(key)
		if raw == "" {
			continue
		}
		if !validDate(raw) {
			writeError(w, http.StatusBadRequest, "invalid "+key+" date")
			return
		}
		args = append(args, raw)
		op := ">="
		if key == "to" {
			op = "<="
		}
		conditions = append(conditions, fmt.Sprintf("p.check_date %s $%d::date", op, len(args)))
	}
	where := ""
	if len(conditions) > 0 {
		where = "WHERE " + joinConditions(conditions)
	}
	list, err := h.loadPaychecks(r.Context(), where, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) GetPaycheck(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	p, err := h.getPaycheck(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "paycheck not found")
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// normalizePaycheckLines validates lines and derives the header totals from
// them. An explicit amount wins (fixed lines such as insurance or a generated
// earning from time entries); otherwise hours * rate supplies the amount.
func normalizePaycheckLines(lines []paycheckLineInput) ([]paycheckLineInput, float64, float64, float64, string) {
	out := make([]paycheckLineInput, 0, len(lines))
	var gross, taxes, deductions float64
	for _, line := range lines {
		switch line.Kind {
		case "earning", "tax", "deduction":
		default:
			return nil, 0, 0, 0, "invalid line kind"
		}
		if line.Hours < 0 || line.Rate < 0 {
			return nil, 0, 0, 0, "line hours and rate must not be negative"
		}
		if line.Name == "" {
			switch line.Kind {
			case "earning":
				line.Name = "Regular Pay"
			case "tax":
				line.Name = "Withholding"
			default:
				line.Name = "Deduction"
			}
		}
		amount := line.Amount
		if amount == 0 && (line.Hours != 0 || line.Rate != 0) {
			amount = line.Hours * line.Rate
		}
		amount = roundPayrollMoney(amount)
		if amount < 0 {
			return nil, 0, 0, 0, "line amount must not be negative"
		}
		line.Amount = amount
		switch line.Kind {
		case "earning":
			gross += amount
		case "tax":
			taxes += amount
		case "deduction":
			deductions += amount
		}
		out = append(out, line)
	}
	return out, roundPayrollMoney(gross), roundPayrollMoney(taxes), roundPayrollMoney(deductions), ""
}

func (h *Handler) validatePaycheckLiabilityAccounts(ctx context.Context, lines []paycheckLineInput) string {
	for _, line := range lines {
		if line.LiabilityAccountID == nil {
			continue
		}
		ok, err := exists(ctx, h.DB, `SELECT EXISTS (SELECT 1 FROM accounts WHERE id=$1)`, *line.LiabilityAccountID)
		if err != nil {
			return err.Error()
		}
		if !ok {
			return "liability account not found"
		}
	}
	return ""
}

func (h *Handler) validatePaycheckInput(ctx context.Context, in *paycheckInput) ([]paycheckLineInput, float64, float64, float64, float64, string) {
	if in.EmployeeID <= 0 || !validDate(in.PayPeriodStart) || !validDate(in.PayPeriodEnd) || !validDate(in.CheckDate) {
		return nil, 0, 0, 0, 0, "employee_id and valid dates required"
	}
	if in.PayPeriodEnd < in.PayPeriodStart {
		return nil, 0, 0, 0, 0, "pay_period_end must not precede pay_period_start"
	}
	if in.Status == "" {
		in.Status = "draft"
	}
	if in.Status != "draft" && in.Status != "paid" {
		return nil, 0, 0, 0, 0, "invalid status"
	}
	ok, err := exists(ctx, h.DB, `SELECT EXISTS (SELECT 1 FROM payroll_employees WHERE id=$1)`, in.EmployeeID)
	if err != nil {
		return nil, 0, 0, 0, 0, err.Error()
	}
	if !ok {
		return nil, 0, 0, 0, 0, "employee not found"
	}
	lines, gross, taxes, deductions, msg := normalizePaycheckLines(in.Lines)
	if msg != "" {
		return nil, 0, 0, 0, 0, msg
	}
	if len(lines) == 0 {
		return nil, 0, 0, 0, 0, "at least one paycheck line required"
	}
	if msg := h.validatePaycheckLiabilityAccounts(ctx, lines); msg != "" {
		return nil, 0, 0, 0, 0, msg
	}
	net := roundPayrollMoney(gross - taxes - deductions)
	return lines, gross, taxes, deductions, net, ""
}

func insertPaycheckLines(ctx context.Context, tx pgx.Tx, paycheckID int64, lines []paycheckLineInput) error {
	for _, line := range lines {
		_, err := tx.Exec(ctx, `
			INSERT INTO paycheck_lines (paycheck_id, kind, name, hours, rate, amount, liability_account_id)
			VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			paycheckID, line.Kind, line.Name, line.Hours, line.Rate, line.Amount, line.LiabilityAccountID)
		if err != nil {
			return err
		}
	}
	return nil
}

func (h *Handler) CreatePaycheck(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in paycheckInput
	if !decodeJSON(w, r, &in) {
		return
	}
	lines, gross, taxes, deductions, net, msg := h.validatePaycheckInput(ctx, &in)
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	tx, err := h.DB.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback(ctx)
	var id int64
	err = tx.QueryRow(ctx, `
		INSERT INTO paychecks (employee_id, pay_period_start, pay_period_end, check_date, number,
			gross, taxes, deductions, net, status, memo)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id`,
		in.EmployeeID, in.PayPeriodStart, in.PayPeriodEnd, in.CheckDate, in.Number,
		gross, taxes, deductions, net, in.Status, in.Memo,
	).Scan(&id)
	if err != nil {
		dbError(w, err)
		return
	}
	if err := insertPaycheckLines(ctx, tx, id, lines); err != nil {
		dbError(w, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	created, err := h.getPaycheck(ctx, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(ctx, "create", "paycheck", id, in.Memo)
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) UpdatePaycheck(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	ok, err := exists(ctx, h.DB, `SELECT EXISTS (SELECT 1 FROM paychecks WHERE id=$1)`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, "paycheck not found")
		return
	}
	var in paycheckInput
	if !decodeJSON(w, r, &in) {
		return
	}
	lines, gross, taxes, deductions, net, msg := h.validatePaycheckInput(ctx, &in)
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	tx, err := h.DB.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `
		UPDATE paychecks SET employee_id=$1, pay_period_start=$2, pay_period_end=$3,
			check_date=$4, number=$5, gross=$6, taxes=$7, deductions=$8, net=$9,
			status=$10, memo=$11 WHERE id=$12`,
		in.EmployeeID, in.PayPeriodStart, in.PayPeriodEnd, in.CheckDate, in.Number,
		gross, taxes, deductions, net, in.Status, in.Memo, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if _, err := tx.Exec(ctx, `DELETE FROM paycheck_lines WHERE paycheck_id=$1`, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := insertPaycheckLines(ctx, tx, id, lines); err != nil {
		dbError(w, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	updated, err := h.getPaycheck(ctx, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(ctx, "update", "paycheck", id, in.Memo)
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) DeletePaycheck(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	tag, err := h.DB.Exec(r.Context(), `DELETE FROM paychecks WHERE id=$1`, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "paycheck not found")
		return
	}
	h.audit(r.Context(), "delete", "paycheck", id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

func (h *Handler) PayPaycheck(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	p, err := h.getPaycheck(ctx, id)
	if err != nil {
		writeError(w, http.StatusNotFound, "paycheck not found")
		return
	}
	if p.Status == "paid" {
		writeError(w, http.StatusConflict, "paycheck already paid")
		return
	}
	tag, err := h.DB.Exec(ctx, `UPDATE paychecks SET status='paid' WHERE id=$1 AND status<>'paid'`, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusConflict, "paycheck already paid")
		return
	}
	updated, err := h.getPaycheck(ctx, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(ctx, "pay", "paycheck", id, p.Number)
	writeJSON(w, http.StatusOK, updated)
}

// ---------- Payroll settings and withholding ----------

func scanPayrollSettings(row interface{ Scan(...any) error }) (models.PayrollSettings, error) {
	var s models.PayrollSettings
	err := row.Scan(&s.ID, &s.FederalRate, &s.StateRate, &s.SocialSecurityRate, &s.MedicareRate,
		&s.AdditionalWithholding, &s.LiabilityAccountID, &s.CreatedAt)
	return s, err
}

func defaultPayrollSettings() models.PayrollSettings {
	return models.PayrollSettings{
		ID: 1, FederalRate: 0.10, StateRate: 0.03, SocialSecurityRate: 0.062,
		MedicareRate: 0.0145,
	}
}

func (h *Handler) currentPayrollSettings(ctx context.Context) (models.PayrollSettings, error) {
	s, err := scanPayrollSettings(h.DB.QueryRow(ctx,
		`SELECT `+payrollSettingsColumns+` FROM payroll_settings WHERE id=1`))
	if errors.Is(err, pgx.ErrNoRows) {
		return defaultPayrollSettings(), nil
	}
	return s, err
}

func (h *Handler) GetPayrollSettings(w http.ResponseWriter, r *http.Request) {
	s, err := h.currentPayrollSettings(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s)
}

func (h *Handler) UpdatePayrollSettings(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in models.PayrollSettings
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.FederalRate < 0 || in.StateRate < 0 || in.SocialSecurityRate < 0 ||
		in.MedicareRate < 0 || in.AdditionalWithholding < 0 {
		writeError(w, http.StatusBadRequest, "rates and withholding must not be negative")
		return
	}
	if in.LiabilityAccountID != nil {
		ok, err := exists(ctx, h.DB, `SELECT EXISTS (SELECT 1 FROM accounts WHERE id=$1)`, *in.LiabilityAccountID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if !ok {
			writeError(w, http.StatusBadRequest, "liability account not found")
			return
		}
	}
	var id int64
	err := h.DB.QueryRow(ctx, `
		INSERT INTO payroll_settings (id, federal_rate, state_rate, social_security_rate,
			medicare_rate, additional_withholding, liability_account_id)
		VALUES (1,$1,$2,$3,$4,$5,$6)
		ON CONFLICT (id) DO UPDATE SET federal_rate=EXCLUDED.federal_rate,
			state_rate=EXCLUDED.state_rate, social_security_rate=EXCLUDED.social_security_rate,
			medicare_rate=EXCLUDED.medicare_rate,
			additional_withholding=EXCLUDED.additional_withholding,
			liability_account_id=EXCLUDED.liability_account_id
		RETURNING id`,
		in.FederalRate, in.StateRate, in.SocialSecurityRate, in.MedicareRate,
		in.AdditionalWithholding, in.LiabilityAccountID,
	).Scan(&id)
	if err != nil {
		dbError(w, err)
		return
	}
	updated, err := h.currentPayrollSettings(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(ctx, "update", "payroll_settings", id, "")
	writeJSON(w, http.StatusOK, updated)
}

// computePayroll builds the standard withholding lines for a gross amount.
// It is shared by manual paycheck creation and time-based paycheck creation.
func computePayroll(gross float64, s models.PayrollSettings) []paycheckLineInput {
	lines := []paycheckLineInput{}
	add := func(name string, rate float64) {
		lines = append(lines, paycheckLineInput{
			Kind: "tax", Name: name, Amount: roundPayrollMoney(gross * rate),
			LiabilityAccountID: s.LiabilityAccountID,
		})
	}
	add("Federal Withholding", s.FederalRate)
	add("State Withholding", s.StateRate)
	add("Social Security", s.SocialSecurityRate)
	add("Medicare", s.MedicareRate)
	if s.AdditionalWithholding > 0 {
		lines = append(lines, paycheckLineInput{
			Kind: "tax", Name: "Additional Withholding",
			Amount:             roundPayrollMoney(s.AdditionalWithholding),
			LiabilityAccountID: s.LiabilityAccountID,
		})
	}
	return lines
}

// CreatePaycheckFromTime turns unbilled time entries for one employee in a
// date range into a draft paycheck, locking the entries so they cannot be
// paid twice.
func (h *Handler) CreatePaycheckFromTime(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in paycheckFromTimeInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.EmployeeID <= 0 || !validDate(in.From) || !validDate(in.To) || in.From > in.To {
		writeError(w, http.StatusBadRequest, "employee_id and valid from/to dates required")
		return
	}
	ok, err := exists(ctx, h.DB, `SELECT EXISTS (SELECT 1 FROM payroll_employees WHERE id=$1)`, in.EmployeeID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !ok {
		writeError(w, http.StatusBadRequest, "employee not found")
		return
	}
	settings, err := h.currentPayrollSettings(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	tx, err := h.DB.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, `
		SELECT id, hours, rate FROM time_entries
		WHERE employee_id=$1 AND date BETWEEN $2::date AND $3::date AND payroll_paycheck_id IS NULL
		ORDER BY date, id FOR UPDATE`, in.EmployeeID, in.From, in.To)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	entryIDs := []int64{}
	var totalHours, gross float64
	for rows.Next() {
		var id int64
		var hours, rate float64
		if err := rows.Scan(&id, &hours, &rate); err != nil {
			rows.Close()
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		entryIDs = append(entryIDs, id)
		totalHours += hours
		gross += hours * rate
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	rows.Close()
	if len(entryIDs) == 0 {
		writeError(w, http.StatusBadRequest, "no unprocessed time entries found for this employee and range")
		return
	}
	gross = roundPayrollMoney(gross)
	totalHours = roundPayrollMoney(totalHours)
	rate := 0.0
	if totalHours > 0 {
		rate = roundPayrollMoney(gross / totalHours)
	}
	lines := []paycheckLineInput{{
		Kind: "earning", Name: "Regular Pay", Hours: totalHours, Rate: rate, Amount: gross,
	}}
	lines = append(lines, computePayroll(gross, settings)...)
	lines, earningTotal, taxes, deductions, msg := normalizePaycheckLines(lines)
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	net := roundPayrollMoney(earningTotal - taxes - deductions)
	var paycheckID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO paychecks (employee_id, pay_period_start, pay_period_end, check_date, number,
			gross, taxes, deductions, net, status, memo)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,'draft',$10) RETURNING id`,
		in.EmployeeID, in.From, in.To, in.To, fmt.Sprintf("TIME-%d", in.EmployeeID),
		earningTotal, taxes, deductions, net,
		fmt.Sprintf("Generated from %d time entries", len(entryIDs)),
	).Scan(&paycheckID)
	if err != nil {
		dbError(w, err)
		return
	}
	if err := insertPaycheckLines(ctx, tx, paycheckID, lines); err != nil {
		dbError(w, err)
		return
	}
	if _, err := tx.Exec(ctx, `
		UPDATE time_entries SET payroll_paycheck_id=$1
		WHERE id = ANY($2::bigint[]) AND payroll_paycheck_id IS NULL`, paycheckID, entryIDs); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	created, err := h.getPaycheck(ctx, paycheckID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(ctx, "create_from_time", "paycheck", paycheckID,
		fmt.Sprintf("%d time entries", len(entryIDs)))
	writeJSON(w, http.StatusCreated, created)
}
