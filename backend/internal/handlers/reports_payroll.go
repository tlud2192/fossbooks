package handlers

import (
	"net/http"

	"github.com/tlud/fossboooks/backend/internal/models"
)

// PayrollSummaryReport groups paid paychecks by employee over a check-date range.
func (h *Handler) PayrollSummaryReport(w http.ResponseWriter, r *http.Request) {
	from, to, ok := reportRange(w, r)
	if !ok {
		return
	}
	rows, err := h.DB.Query(r.Context(), `
		SELECT p.employee_id, COALESCE(e.full_name, ''), COALESCE(SUM(p.gross), 0),
		       COALESCE(SUM(p.taxes), 0), COALESCE(SUM(p.deductions), 0),
		       COALESCE(SUM(p.net), 0), COUNT(*)::int
		FROM paychecks p LEFT JOIN payroll_employees e ON e.id=p.employee_id
		WHERE p.status='paid' AND p.check_date BETWEEN $1::date AND $2::date
		GROUP BY p.employee_id, e.full_name ORDER BY 2`, from, to)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	rep := models.PayrollSummaryReport{From: from, To: to, Rows: []models.PayrollSummaryRow{}}
	for rows.Next() {
		var row models.PayrollSummaryRow
		if err := rows.Scan(&row.EmployeeID, &row.EmployeeName, &row.Gross, &row.Taxes,
			&row.Deductions, &row.Net, &row.CheckCount); err != nil {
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

// PayrollTaxesReport groups withholding lines from paid paychecks by name.
func (h *Handler) PayrollTaxesReport(w http.ResponseWriter, r *http.Request) {
	from, to, ok := reportRange(w, r)
	if !ok {
		return
	}
	rows, err := h.DB.Query(r.Context(), `
		SELECT l.name, COALESCE(SUM(l.amount), 0)
		FROM paycheck_lines l JOIN paychecks p ON p.id=l.paycheck_id
		WHERE l.kind='tax' AND p.status='paid' AND p.check_date BETWEEN $1::date AND $2::date
		GROUP BY l.name ORDER BY 1`, from, to)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	rep := models.PayrollTaxesReport{From: from, To: to, Rows: []models.PayrollTaxRow{}}
	for rows.Next() {
		var row models.PayrollTaxRow
		if err := rows.Scan(&row.Name, &row.Amount); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		rep.Rows = append(rep.Rows, row)
		rep.Totals.Amount += row.Amount
	}
	writeJSON(w, http.StatusOK, rep)
}
