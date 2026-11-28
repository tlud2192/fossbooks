package handlers

import (
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/tlud/fossboooks/backend/internal/models"
)

// APAging buckets outstanding bill balances by due date relative to as_of.
func (h *Handler) APAging(w http.ResponseWriter, r *http.Request) {
	asOf, ok := dateParam(w, r, "as_of", "2100-12-31")
	if !ok {
		return
	}
	rows, err := h.DB.Query(r.Context(), `
		SELECT b.vendor_id, COALESCE(v.name, ''), b.due_date::text, b.total - b.amount_paid
		FROM bills b JOIN vendors v ON v.id=b.vendor_id
		WHERE b.status <> 'draft' AND b.bill_date <= $1::date AND (b.total - b.amount_paid) > 0
		ORDER BY v.name, b.due_date`, asOf)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	end, _ := time.Parse("2006-01-02", asOf)
	byVendor := map[int64]*models.APAgingRow{}
	for rows.Next() {
		var id int64
		var name, due string
		var balance float64
		if err := rows.Scan(&id, &name, &due, &balance); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		entry := byVendor[id]
		if entry == nil {
			entry = &models.APAgingRow{VendorID: id, Vendor: name}
			byVendor[id] = entry
		}
		dueDate, err := time.Parse("2006-01-02", due)
		if err != nil {
			continue
		}
		days := int(end.Sub(dueDate).Hours() / 24)
		switch {
		case days <= 0:
			entry.Current += balance
		case days <= 30:
			entry.Days30 += balance
		case days <= 60:
			entry.Days60 += balance
		case days <= 90:
			entry.Days90 += balance
		default:
			entry.Over90 += balance
		}
		entry.Total += balance
	}
	rep := models.APAgingReport{AsOf: asOf, Rows: []models.APAgingRow{}}
	for _, row := range byVendor {
		rep.Rows = append(rep.Rows, *row)
		rep.Totals.Current += row.Current
		rep.Totals.Days30 += row.Days30
		rep.Totals.Days60 += row.Days60
		rep.Totals.Days90 += row.Days90
		rep.Totals.Over90 += row.Over90
		rep.Totals.Total += row.Total
	}
	sort.Slice(rep.Rows, func(i, j int) bool { return rep.Rows[i].Vendor < rep.Rows[j].Vendor })
	writeJSON(w, http.StatusOK, rep)
}

func reportRange(w http.ResponseWriter, r *http.Request) (string, string, bool) {
	from, ok := dateParam(w, r, "from", "1900-01-01")
	if !ok {
		return "", "", false
	}
	to, ok := dateParam(w, r, "to", "2100-12-31")
	if !ok {
		return "", "", false
	}
	return from, to, true
}

func (h *Handler) SalesByCustomer(w http.ResponseWriter, r *http.Request) {
	from, to, ok := reportRange(w, r)
	if !ok {
		return
	}
	rows, err := h.DB.Query(r.Context(), `
		SELECT i.customer_id, COALESCE(c.name, ''), COALESCE(SUM(i.total), 0)
		FROM invoices i LEFT JOIN customers c ON c.id=i.customer_id
		WHERE i.status <> 'draft' AND i.issue_date BETWEEN $1::date AND $2::date
		GROUP BY i.customer_id, c.name ORDER BY 3 DESC, 2`, from, to)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	rep := models.SalesByCustomerReport{From: from, To: to, Rows: []models.SalesByCustomerRow{}}
	for rows.Next() {
		var row models.SalesByCustomerRow
		if err := rows.Scan(&row.CustomerID, &row.Customer, &row.Amount); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		rep.Rows = append(rep.Rows, row)
		rep.Total += row.Amount
	}
	writeJSON(w, http.StatusOK, rep)
}

func (h *Handler) SalesByItem(w http.ResponseWriter, r *http.Request) {
	from, to, ok := reportRange(w, r)
	if !ok {
		return
	}
	rows, err := h.DB.Query(r.Context(), `
		SELECT COALESCE(it.id, 0), COALESCE(NULLIF(it.name, ''), 'Unspecified'),
		       COALESCE(SUM(ii.quantity), 0), COALESCE(SUM(ii.amount), 0)
		FROM invoice_items ii
		JOIN invoices i ON i.id=ii.invoice_id
		LEFT JOIN items it ON it.id=ii.item_id
		WHERE i.status <> 'draft' AND i.issue_date BETWEEN $1::date AND $2::date
		GROUP BY 1, 2 ORDER BY 4 DESC, 2`, from, to)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	rep := models.SalesByItemReport{From: from, To: to, Rows: []models.SalesByItemRow{}}
	for rows.Next() {
		var row models.SalesByItemRow
		if err := rows.Scan(&row.ItemID, &row.Item, &row.Quantity, &row.Amount); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		rep.Rows = append(rep.Rows, row)
		rep.Total += row.Amount
	}
	writeJSON(w, http.StatusOK, rep)
}

// PurchasesByVendor combines expenses with non-draft bills.
func (h *Handler) PurchasesByVendor(w http.ResponseWriter, r *http.Request) {
	from, to, ok := reportRange(w, r)
	if !ok {
		return
	}
	rows, err := h.DB.Query(r.Context(), `
		SELECT vendor_id, vendor, COALESCE(SUM(amount), 0) FROM (
			SELECT COALESCE(e.vendor_id, 0) AS vendor_id,
			       COALESCE(NULLIF(v.name, ''), e.vendor, 'Unspecified') AS vendor,
			       e.amount, e.expense_date AS date
			FROM expenses e LEFT JOIN vendors v ON v.id=e.vendor_id
			UNION ALL
			SELECT b.vendor_id, COALESCE(NULLIF(v.name, ''), 'Unspecified'), b.total, b.bill_date
			FROM bills b LEFT JOIN vendors v ON v.id=b.vendor_id
			WHERE b.status <> 'draft'
		) x
		WHERE date BETWEEN $1::date AND $2::date
		GROUP BY vendor_id, vendor ORDER BY 3 DESC, 2`, from, to)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	rep := models.PurchasesByVendorReport{From: from, To: to, Rows: []models.PurchasesByVendorRow{}}
	for rows.Next() {
		var row models.PurchasesByVendorRow
		if err := rows.Scan(&row.VendorID, &row.Vendor, &row.Amount); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		rep.Rows = append(rep.Rows, row)
		rep.Total += row.Amount
	}
	writeJSON(w, http.StatusOK, rep)
}

// BudgetVsActual treats expense account spend and invoice revenue as actuals.
// Variance is budget minus actual (favourable when income exceeds plan and
// spend stays under plan).
func (h *Handler) BudgetVsActual(w http.ResponseWriter, r *http.Request) {
	year := currentYear()
	if raw := r.URL.Query().Get("year"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 {
			writeError(w, http.StatusBadRequest, "invalid year")
			return
		}
		year = parsed
	}
	budgets, err := h.loadBudgets(r.Context(), "WHERE b.year=$1", year)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	type key struct {
		accountID int64
		month     int
	}
	actuals := map[key]float64{}
	expenseRows, err := h.DB.Query(r.Context(), `
		SELECT account_id, EXTRACT(MONTH FROM expense_date)::int, COALESCE(SUM(amount),0)
		FROM expenses
		WHERE account_id IS NOT NULL AND EXTRACT(YEAR FROM expense_date)=$1
		GROUP BY 1,2`, year)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	for expenseRows.Next() {
		var accountID int64
		var month int
		var amount float64
		if err := expenseRows.Scan(&accountID, &month, &amount); err != nil {
			expenseRows.Close()
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		actuals[key{accountID, month}] += amount
	}
	expenseRows.Close()
	incomeRows, err := h.DB.Query(r.Context(), `
		SELECT COALESCE((SELECT id FROM accounts WHERE code='4000' ORDER BY id LIMIT 1),0),
		       EXTRACT(MONTH FROM issue_date)::int, COALESCE(SUM(total),0)
		FROM invoices
		WHERE status <> 'draft' AND EXTRACT(YEAR FROM issue_date)=$1
		GROUP BY 2`, year)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	for incomeRows.Next() {
		var accountID int64
		var month int
		var amount float64
		if err := incomeRows.Scan(&accountID, &month, &amount); err != nil {
			incomeRows.Close()
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		actuals[key{accountID, month}] += amount
	}
	incomeRows.Close()

	rep := models.BudgetVsActualReport{Year: year, Rows: []models.BudgetVsActualRow{}}
	for _, b := range budgets {
		row := models.BudgetVsActualRow{
			AccountID: b.AccountID, Code: b.AccountCode, Account: b.AccountName,
			Month: b.Month, Budget: b.Amount, Actual: actuals[key{b.AccountID, b.Month}],
		}
		row.Variance = row.Budget - row.Actual
		rep.Rows = append(rep.Rows, row)
		rep.TotalBudget += row.Budget
		rep.TotalActual += row.Actual
		rep.TotalVariance += row.Variance
	}
	writeJSON(w, http.StatusOK, rep)
}

func (h *Handler) SalesTaxLiability(w http.ResponseWriter, r *http.Request) {
	from, to, ok := reportRange(w, r)
	if !ok {
		return
	}
	rows, err := h.DB.Query(r.Context(), `
		SELECT tax_code_id, tax_code, rate,
		       SUM(taxable_amount), SUM(tax_amount), SUM(payments_amount)
		FROM (
			SELECT COALESCE(i.tax_code_id, 0) AS tax_code_id,
			       COALESCE(tc.name, 'None') AS tax_code,
			       COALESCE(tc.rate, 0) AS rate,
			       i.total AS taxable_amount, i.tax_amount AS tax_amount,
			       0::numeric AS payments_amount
			FROM invoices i LEFT JOIN tax_codes tc ON tc.id=i.tax_code_id
			WHERE i.status <> 'draft' AND i.issue_date BETWEEN $1::date AND $2::date
			UNION ALL
			SELECT tc.id, tc.name, tc.rate, 0::numeric, 0::numeric, stp.amount
			FROM sales_tax_payments stp JOIN tax_codes tc ON tc.id=stp.tax_code_id
			WHERE stp.payment_date BETWEEN $1::date AND $2::date
		) x
		GROUP BY 1,2,3 ORDER BY 2`, from, to)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	rep := models.SalesTaxReport{From: from, To: to, Rows: []models.SalesTaxRow{}}
	for rows.Next() {
		var row models.SalesTaxRow
		if err := rows.Scan(&row.TaxCodeID, &row.TaxCode, &row.Rate, &row.TaxableAmount, &row.TaxAmount, &row.PaymentsAmount); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		row.NetTax = roundMoney(row.TaxAmount - row.PaymentsAmount)
		rep.Rows = append(rep.Rows, row)
		rep.TotalTaxable += row.TaxableAmount
		rep.TotalTax += row.TaxAmount
		rep.TotalPayments += row.PaymentsAmount
		rep.TotalNetTax += row.NetTax
	}
	writeJSON(w, http.StatusOK, rep)
}

// CashFlow classifies bank transactions: deposits are operating inflows,
// checks are operating outflows, transfers investing and adjustments financing.
// Beginning cash includes opening balances and all activity before "from".
func (h *Handler) CashFlow(w http.ResponseWriter, r *http.Request) {
	from, to, ok := reportRange(w, r)
	if !ok {
		return
	}
	rep := models.CashFlowReport{From: from, To: to}
	var checks, transfers, adjustments, netChange float64
	err := h.DB.QueryRow(r.Context(), `
		SELECT
			COALESCE(SUM(CASE WHEN type='deposit' THEN amount ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN type='check' THEN amount ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN type='transfer' THEN amount ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN type='adjustment' THEN amount ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN type='deposit' THEN amount ELSE -amount END), 0)
		FROM bank_transactions WHERE date BETWEEN $1::date AND $2::date`, from, to,
	).Scan(&rep.OperatingInflow, &checks, &transfers, &adjustments, &netChange)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	rep.OperatingOutflow = checks
	rep.NetOperating = rep.OperatingInflow - checks
	rep.Investing = -transfers
	rep.Financing = -adjustments
	rep.NetChange = netChange
	err = h.DB.QueryRow(r.Context(), `
		SELECT COALESCE(SUM(ba.opening_balance), 0) + COALESCE((
			SELECT SUM(CASE WHEN bt.type='deposit' THEN bt.amount ELSE -bt.amount END)
			FROM bank_transactions bt WHERE bt.date < $1::date), 0)
		FROM bank_accounts ba`, from,
	).Scan(&rep.BeginningCash)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	rep.EndingCash = rep.BeginningCash + rep.NetChange
	writeJSON(w, http.StatusOK, rep)
}
