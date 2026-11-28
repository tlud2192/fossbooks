package handlers

import (
	"net/http"
	"strconv"

	"github.com/tlud/fossboooks/backend/internal/models"
)

// PayrollFilingsReport groups paid paycheck withholding lines by check month.
// Paycheck lines are aggregated per check first so gross and net are not
// multiplied by the number of lines on a check.
func (h *Handler) PayrollFilingsReport(w http.ResponseWriter, r *http.Request) {
	from, to, ok := reportRange(w, r)
	if !ok {
		return
	}
	rows, err := h.DB.Query(r.Context(), `
		SELECT to_char(p.check_date, 'YYYY-MM') AS month,
		       COALESCE(SUM(p.gross), 0),
		       COALESCE(SUM(COALESCE(l.federal, 0)), 0),
		       COALESCE(SUM(COALESCE(l.state, 0)), 0),
		       COALESCE(SUM(COALESCE(l.social_security, 0)), 0),
		       COALESCE(SUM(COALESCE(l.medicare, 0)), 0),
		       COALESCE(SUM(COALESCE(l.additional, 0)), 0),
		       COALESCE(SUM(COALESCE(l.social_security, 0)), 0),
		       COALESCE(SUM(COALESCE(l.medicare, 0)), 0),
		       COALESCE(SUM(p.net), 0),
		       COUNT(*)::int
		FROM paychecks p
		LEFT JOIN (
			SELECT paycheck_id,
			       SUM(CASE WHEN name='Federal Withholding' THEN amount ELSE 0 END) AS federal,
			       SUM(CASE WHEN name='State Withholding' THEN amount ELSE 0 END) AS state,
			       SUM(CASE WHEN name='Social Security' THEN amount ELSE 0 END) AS social_security,
			       SUM(CASE WHEN name='Medicare' THEN amount ELSE 0 END) AS medicare,
			       SUM(CASE WHEN name='Additional Withholding' THEN amount ELSE 0 END) AS additional
			FROM paycheck_lines WHERE kind='tax' GROUP BY paycheck_id
		) l ON l.paycheck_id=p.id
		WHERE p.status='paid' AND p.check_date BETWEEN $1::date AND $2::date
		GROUP BY 1 ORDER BY 1`, from, to)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()

	rep := models.PayrollFilingReport{
		From: from, To: to, Rows: []models.PayrollFilingRow{},
	}
	for rows.Next() {
		var row models.PayrollFilingRow
		if err := rows.Scan(&row.Month, &row.Gross, &row.Federal, &row.State,
			&row.SocialSecurity, &row.Medicare, &row.Additional,
			&row.EmployerSocialSecurity, &row.EmployerMedicare,
			&row.NetPay, &row.CheckCount); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		rep.Rows = append(rep.Rows, row)
		rep.Totals.Gross += row.Gross
		rep.Totals.Federal += row.Federal
		rep.Totals.State += row.State
		rep.Totals.SocialSecurity += row.SocialSecurity
		rep.Totals.Medicare += row.Medicare
		rep.Totals.Additional += row.Additional
		rep.Totals.EmployerSocialSecurity += row.EmployerSocialSecurity
		rep.Totals.EmployerMedicare += row.EmployerMedicare
		rep.Totals.NetPay += row.NetPay
		rep.Totals.CheckCount += row.CheckCount
	}
	writeJSON(w, http.StatusOK, rep)
}

// EmployeeEarningsReport totals paid paychecks by employee over a check-date
// range, optionally restricted to one employee.
func (h *Handler) EmployeeEarningsReport(w http.ResponseWriter, r *http.Request) {
	from, to, ok := reportRange(w, r)
	if !ok {
		return
	}
	var employeeID any
	if raw := r.URL.Query().Get("employee_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			writeError(w, http.StatusBadRequest, "invalid employee_id")
			return
		}
		employeeID = id
	}
	rows, err := h.DB.Query(r.Context(), `
		SELECT p.employee_id, COALESCE(NULLIF(e.full_name, ''), e.employee_number, ''),
		       COALESCE(SUM(p.gross), 0), COALESCE(SUM(p.taxes), 0),
		       COALESCE(SUM(p.deductions), 0), COALESCE(SUM(p.net), 0),
		       COUNT(*)::int
		FROM paychecks p LEFT JOIN payroll_employees e ON e.id=p.employee_id
		WHERE p.status='paid' AND p.check_date BETWEEN $1::date AND $2::date
		  AND ($3::bigint IS NULL OR p.employee_id=$3)
		GROUP BY p.employee_id, e.full_name, e.employee_number
		ORDER BY 2, 1`, from, to, employeeID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()

	rep := models.EmployeeEarningsReport{
		From: from, To: to, Rows: []models.EmployeeEarningsRow{},
	}
	for rows.Next() {
		var row models.EmployeeEarningsRow
		if err := rows.Scan(&row.EmployeeID, &row.EmployeeName, &row.Gross,
			&row.Taxes, &row.Deductions, &row.Net, &row.CheckCount); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		rep.Rows = append(rep.Rows, row)
		rep.Totals.Gross += row.Gross
		rep.Totals.Taxes += row.Taxes
		rep.Totals.Deductions += row.Deductions
		rep.Totals.Net += row.Net
		rep.Totals.CheckCount += row.CheckCount
	}
	writeJSON(w, http.StatusOK, rep)
}
