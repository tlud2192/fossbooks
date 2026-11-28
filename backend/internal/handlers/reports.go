package handlers

import (
	"context"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/tlud/fossboooks/backend/internal/models"
)

// ledgerSQL is the shared double-entry-ish activity source. Invoices debit AR
// and credit income, payments debit cash and credit AR, expenses debit their
// expense account and credit cash, and bank transactions hit the bank account.
const ledgerSQL = `
SELECT l.ref_id, l.account_id, COALESCE(a.name, l.account_name) AS account,
       COALESCE(a.code, '') AS code, l.date::date AS date, l.type, l.description, l.debit, l.credit
FROM (
  SELECT i.id AS ref_id, i.issue_date AS date,
         (SELECT id FROM accounts WHERE code='4000' ORDER BY id LIMIT 1) AS account_id,
         'Sales Revenue' AS account_name, 'invoice' AS type,
         'Invoice #' || i.id::text AS description, i.total AS debit, 0::numeric AS credit
  FROM invoices i WHERE i.status <> 'draft'
  UNION ALL
  SELECT i.id, i.issue_date, NULL::bigint, 'Accounts Receivable', 'invoice',
         'Invoice #' || i.id::text, 0::numeric, i.total
  FROM invoices i WHERE i.status <> 'draft'
  UNION ALL
  SELECT p.id, p.date,
         COALESCE((SELECT ba.cash_account_id FROM bank_accounts ba WHERE ba.cash_account_id IS NOT NULL ORDER BY ba.id LIMIT 1),
                  (SELECT id FROM accounts WHERE code='1000' ORDER BY id LIMIT 1)),
         'Cash', 'payment', 'Payment #' || p.id::text, p.amount, 0::numeric
  FROM payments p
  UNION ALL
  SELECT p.id, p.date, NULL::bigint, 'Accounts Receivable', 'payment',
         'Payment #' || p.id::text, 0::numeric, p.amount
  FROM payments p
  UNION ALL
  SELECT cp.id, cp.txn_date,
         COALESCE((SELECT ba.cash_account_id FROM bank_accounts ba WHERE ba.cash_account_id IS NOT NULL ORDER BY ba.id LIMIT 1),
                  (SELECT id FROM accounts WHERE code='1000' ORDER BY id LIMIT 1)),
         'Cash', 'customer_payment', 'Payment #' || cp.id::text, cp.amount, 0::numeric
  FROM customer_payments cp WHERE NOT cp.voided
  UNION ALL
  SELECT pa.id, cp.txn_date, NULL::bigint, 'Accounts Receivable', 'customer_payment_application',
         'Payment #' || cp.id::text || ' - Invoice #' || pa.invoice_id::text, 0::numeric, pa.amount
  FROM payment_applications pa JOIN customer_payments cp ON cp.id=pa.payment_id
  WHERE NOT cp.voided
  UNION ALL
  SELECT e.id, e.expense_date, e.account_id, 'General Expense', 'expense',
         CASE WHEN e.description <> '' THEN e.description ELSE 'Expense #' || e.id::text END,
         e.amount, 0::numeric
  FROM expenses e
  UNION ALL
  SELECT e.id, e.expense_date, (SELECT id FROM accounts WHERE code='1000' ORDER BY id LIMIT 1),
         'Cash', 'expense',
         CASE WHEN e.description <> '' THEN e.description ELSE 'Expense #' || e.id::text END,
         0::numeric, e.amount
  FROM expenses e
  UNION ALL
  SELECT bt.id, bt.date, COALESCE(bt.account_id, ba.cash_account_id), 'Bank', 'bank_' || bt.type,
         CASE WHEN bt.memo <> '' THEN bt.memo WHEN bt.payee <> '' THEN bt.payee
              ELSE 'Bank transaction #' || bt.id::text END,
         CASE WHEN bt.type='deposit' THEN bt.amount ELSE 0::numeric END,
         CASE WHEN bt.type<>'deposit' THEN bt.amount ELSE 0::numeric END
  FROM bank_transactions bt LEFT JOIN bank_accounts ba ON ba.id=bt.bank_account_id
  WHERE bt.id NOT IN (SELECT bank_transaction_id FROM sales_tax_payments WHERE bank_transaction_id IS NOT NULL)
  UNION ALL
  SELECT stp.id, stp.payment_date,
         (SELECT id FROM accounts WHERE code='2100' ORDER BY id LIMIT 1),
         'Sales Tax Payable', 'sales_tax_payment',
         'Sales tax payment #' || stp.id::text, stp.amount, 0::numeric
  FROM sales_tax_payments stp
  UNION ALL
  SELECT stp.id, stp.payment_date,
         COALESCE((SELECT ba.cash_account_id FROM bank_accounts ba WHERE ba.cash_account_id IS NOT NULL ORDER BY ba.id LIMIT 1),
                  (SELECT id FROM accounts WHERE code='1000' ORDER BY id LIMIT 1)),
         'Cash', 'sales_tax_payment',
         'Sales tax payment #' || stp.id::text, 0::numeric, stp.amount
  FROM sales_tax_payments stp
  UNION ALL
  SELECT sr.id, sr.txn_date,
         (SELECT id FROM accounts WHERE code='4000' ORDER BY id LIMIT 1),
         'Sales Revenue', 'sales_receipt',
         'Sales Receipt #' || COALESCE(NULLIF(sr.number, ''), sr.id::text), sr.total, 0::numeric
  FROM sales_receipts sr
  UNION ALL
  SELECT sr.id, sr.txn_date, NULL::bigint, 'Sales Receipt Clearing', 'sales_receipt',
         'Sales Receipt #' || COALESCE(NULLIF(sr.number, ''), sr.id::text), 0::numeric, sr.total
  FROM sales_receipts sr
  UNION ALL
  SELECT cm.id, cm.txn_date,
         (SELECT id FROM accounts WHERE code='4000' ORDER BY id LIMIT 1),
         'Sales Revenue', 'credit_memo',
         'Credit Memo #' || COALESCE(NULLIF(cm.number, ''), cm.id::text), 0::numeric, cm.total
  FROM credit_memos cm
  UNION ALL
  SELECT cm.id, cm.txn_date, NULL::bigint, 'Sales Returns', 'credit_memo',
         'Credit Memo #' || COALESCE(NULLIF(cm.number, ''), cm.id::text), cm.total, 0::numeric
  FROM credit_memos cm
  UNION ALL
  SELECT je.id, je.txn_date, jel.account_id, 'Journal Entry', 'journal_entry',
         'Journal Entry #' || COALESCE(NULLIF(je.number, ''), je.id::text)
           || CASE WHEN je.memo <> '' THEN ': ' || je.memo ELSE '' END
           || CASE WHEN jel.memo <> '' THEN ' (' || jel.memo || ')' ELSE '' END,
         jel.debit, jel.credit
  FROM journal_entry_lines jel JOIN journal_entries je ON je.id=jel.journal_entry_id
) l
LEFT JOIN accounts a ON a.id=l.account_id`

type queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func fetchLedger(ctx context.Context, q queryer, from, to string, accountID *int64) ([]models.LedgerEntry, error) {
	sql := `SELECT ref_id, account, date::text, type, description, debit, credit FROM (` + ledgerSQL + `) x
		WHERE date BETWEEN $1::date AND $2::date`
	args := []any{from, to}
	if accountID != nil {
		sql += ` AND account_id=$3`
		args = append(args, *accountID)
	}
	sql += ` ORDER BY date, ref_id`
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.LedgerEntry{}
	balance := 0.0
	for rows.Next() {
		var e models.LedgerEntry
		if err := rows.Scan(&e.ID, &e.Account, &e.Date, &e.Type, &e.Description, &e.Debit, &e.Credit); err != nil {
			return nil, err
		}
		balance += e.Debit - e.Credit
		e.Balance = balance
		out = append(out, e)
	}
	return out, rows.Err()
}

func dateParam(w http.ResponseWriter, r *http.Request, key, fallback string) (string, bool) {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return fallback, true
	}
	if !validDate(raw) {
		writeError(w, http.StatusBadRequest, "invalid "+key+" date")
		return "", false
	}
	return raw, true
}

func (h *Handler) SummaryReport(w http.ResponseWriter, r *http.Request) {
	var s models.SummaryReport
	err := h.DB.QueryRow(r.Context(), `SELECT COUNT(*), COALESCE(SUM(total),0) FROM invoices`).Scan(&s.InvoiceCount, &s.InvoiceTotal)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	err = h.DB.QueryRow(r.Context(), `SELECT COUNT(*), COALESCE(SUM(amount),0) FROM expenses`).Scan(&s.ExpenseCount, &s.ExpenseTotal)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Net = s.InvoiceTotal - s.ExpenseTotal

	if err := h.DB.QueryRow(r.Context(), `
		SELECT COALESCE(SUM(ba.opening_balance + COALESCE((
			SELECT SUM(CASE WHEN bt.type='deposit' THEN bt.amount ELSE -bt.amount END)
			FROM bank_transactions bt WHERE bt.bank_account_id=ba.id), 0)), 0)
		FROM bank_accounts ba`).Scan(&s.CashBalance); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := h.DB.QueryRow(r.Context(), `
		SELECT COALESCE(SUM(total - amount_paid), 0) FROM invoices WHERE status <> 'draft'
	`).Scan(&s.AccountsReceivable); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// Accounts payable is the sum of unpaid balances on non-draft bills.
	if err := h.DB.QueryRow(r.Context(), `
		SELECT COALESCE(SUM(total - amount_paid), 0) FROM bills WHERE status <> 'draft'
	`).Scan(&s.AccountsPayable); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s)
}

func (h *Handler) ProfitAndLoss(w http.ResponseWriter, r *http.Request) {
	from, ok := dateParam(w, r, "from", "1900-01-01")
	if !ok {
		return
	}
	to, ok := dateParam(w, r, "to", "2100-12-31")
	if !ok {
		return
	}
	rep := models.ProfitAndLossReport{
		From: from, To: to,
		Income: []models.ReportLine{}, Expenses: []models.ReportLine{},
	}
	var accountID int64
	var accountName string
	err := h.DB.QueryRow(r.Context(), `
		SELECT COALESCE((SELECT id FROM accounts WHERE code='4000' ORDER BY id LIMIT 1), 0),
		       COALESCE((SELECT name FROM accounts WHERE code='4000' ORDER BY id LIMIT 1), 'Sales Revenue')`,
	).Scan(&accountID, &accountName)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var income float64
	err = h.DB.QueryRow(r.Context(), `
		SELECT (SELECT COALESCE(SUM(total),0) FROM invoices
		        WHERE status <> 'draft' AND issue_date BETWEEN $1::date AND $2::date)
		     + (SELECT COALESCE(SUM(total),0) FROM sales_receipts
		        WHERE txn_date BETWEEN $1::date AND $2::date)
		     - (SELECT COALESCE(SUM(total),0) FROM credit_memos
		        WHERE txn_date BETWEEN $1::date AND $2::date)
		     + (SELECT COALESCE(SUM(jel.credit - jel.debit),0)
		        FROM journal_entry_lines jel
		        JOIN journal_entries je ON je.id=jel.journal_entry_id
		        JOIN accounts a ON a.id=jel.account_id
		        WHERE a.type='income' AND je.txn_date BETWEEN $1::date AND $2::date)`, from, to).Scan(&income)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	rep.Income = append(rep.Income, models.ReportLine{AccountID: accountID, AccountName: accountName, Amount: income})
	rep.TotalIncome = income

	rows, err := h.DB.Query(r.Context(), `
		SELECT account_id, account_name, SUM(amount) FROM (
		  SELECT COALESCE(a.id, (SELECT id FROM accounts WHERE code='6000' ORDER BY id LIMIT 1), 0) AS account_id,
		         COALESCE(a.name, 'General Expense') AS account_name, COALESCE(SUM(e.amount),0) AS amount
		  FROM expenses e LEFT JOIN accounts a ON a.id=e.account_id
		  WHERE e.expense_date BETWEEN $1::date AND $2::date
		  GROUP BY 1,2
		  UNION ALL
		  SELECT a.id AS account_id, a.name AS account_name, COALESCE(SUM(jel.debit - jel.credit),0) AS amount
		  FROM journal_entry_lines jel
		  JOIN journal_entries je ON je.id=jel.journal_entry_id
		  JOIN accounts a ON a.id=jel.account_id
		  WHERE a.type='expense' AND je.txn_date BETWEEN $1::date AND $2::date
		  GROUP BY a.id, a.name
		) x GROUP BY account_id, account_name ORDER BY account_name`, from, to)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	for rows.Next() {
		var line models.ReportLine
		if err := rows.Scan(&line.AccountID, &line.AccountName, &line.Amount); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		rep.Expenses = append(rep.Expenses, line)
		rep.TotalExpenses += line.Amount
	}
	rep.NetIncome = rep.TotalIncome - rep.TotalExpenses
	writeJSON(w, http.StatusOK, rep)
}

func (h *Handler) accountBalance(ctx context.Context, accountID int64, asOf string) (float64, error) {
	var balance float64
	err := h.DB.QueryRow(ctx, `SELECT COALESCE(SUM(x.debit - x.credit),0) FROM (`+ledgerSQL+`) x
		WHERE x.account_id=$1 AND x.date <= $2::date`, accountID, asOf).Scan(&balance)
	return balance, err
}

func (h *Handler) BalanceSheet(w http.ResponseWriter, r *http.Request) {
	asOf, ok := dateParam(w, r, "as_of", "2100-12-31")
	if !ok {
		return
	}
	rep := models.BalanceSheetReport{
		AsOf: asOf, Assets: []models.BalanceSheetLine{},
		Liabilities: []models.BalanceSheetLine{}, Equity: []models.BalanceSheetLine{},
	}
	rows, err := h.DB.Query(r.Context(), `SELECT id, code, name FROM accounts ORDER BY code, id`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	type acct struct {
		id, code, name, typ string
	}
	accounts := []acct{}
	for rows.Next() {
		var a acct
		var id int64
		if err := rows.Scan(&id, &a.code, &a.name); err != nil {
			rows.Close()
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		a.id = strconv.FormatInt(id, 10)
		accounts = append(accounts, a)
	}
	rows.Close()

	for _, a := range accounts {
		id, _ := strconv.ParseInt(a.id, 10, 64)
		balance, err := h.accountBalance(r.Context(), id, asOf)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		var opening float64
		if err := h.DB.QueryRow(r.Context(),
			`SELECT COALESCE(SUM(opening_balance),0) FROM bank_accounts WHERE cash_account_id=$1`, id,
		).Scan(&opening); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		var typ string
		if err := h.DB.QueryRow(r.Context(), `SELECT type FROM accounts WHERE id=$1`, id).Scan(&typ); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		line := models.BalanceSheetLine{AccountID: id, Code: a.code, Account: a.name, AccountName: a.name}
		switch typ {
		case "asset":
			line.Amount = balance + opening
			rep.Assets = append(rep.Assets, line)
			rep.TotalAssets += line.Amount
		case "liability":
			line.Amount = -balance
			rep.Liabilities = append(rep.Liabilities, line)
			rep.TotalLiabilities += line.Amount
		case "equity":
			line.Amount = -balance
			rep.Equity = append(rep.Equity, line)
			rep.TotalEquity += line.Amount
		}
	}

	var ar float64
	if err := h.DB.QueryRow(r.Context(), `
		SELECT COALESCE(SUM(total - amount_paid),0) FROM invoices
		WHERE status <> 'draft' AND issue_date <= $1::date`, asOf).Scan(&ar); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if ar != 0 {
		line := models.BalanceSheetLine{Code: "1100", Account: "Accounts Receivable", AccountName: "Accounts Receivable", Amount: ar}
		rep.Assets = append(rep.Assets, line)
		rep.TotalAssets += ar
	}

	// Retained earnings balances the sheet against current activity.
	retained := rep.TotalAssets - rep.TotalLiabilities - rep.TotalEquity
	rep.Equity = append(rep.Equity, models.BalanceSheetLine{
		Code: "3900", Account: "Retained Earnings", AccountName: "Retained Earnings", Amount: retained,
	})
	rep.TotalEquity += retained
	rep.TotalLiabilitiesAndEquity = rep.TotalLiabilities + rep.TotalEquity
	writeJSON(w, http.StatusOK, rep)
}

func (h *Handler) GeneralLedger(w http.ResponseWriter, r *http.Request) {
	from, ok := dateParam(w, r, "from", "1900-01-01")
	if !ok {
		return
	}
	to, ok := dateParam(w, r, "to", "2100-12-31")
	if !ok {
		return
	}
	var filter *int64
	if raw := r.URL.Query().Get("account_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			writeError(w, http.StatusBadRequest, "invalid account_id")
			return
		}
		filter = &id
	}
	entries, err := fetchLedger(r.Context(), h.DB, from, to, filter)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	rows := []models.GeneralLedgerRow{}
	for _, e := range entries {
		rows = append(rows, models.GeneralLedgerRow{
			Date: e.Date, Account: e.Account, Type: e.Type,
			Description: e.Description, Debit: e.Debit, Credit: e.Credit, Balance: e.Balance,
		})
	}
	writeJSON(w, http.StatusOK, models.GeneralLedgerReport{From: from, To: to, Rows: rows})
}

func (h *Handler) TrialBalance(w http.ResponseWriter, r *http.Request) {
	asOf, ok := dateParam(w, r, "as_of", "2100-12-31")
	if !ok {
		return
	}
	rep := models.TrialBalanceReport{AsOf: asOf, Rows: []models.TrialBalanceRow{}}
	type sums struct {
		debit, credit float64
	}
	totals := map[int64]sums{}
	rows, err := h.DB.Query(r.Context(), `
		SELECT x.account_id, COALESCE(SUM(x.debit),0), COALESCE(SUM(x.credit),0)
		FROM (`+ledgerSQL+`) x WHERE x.date <= $1::date GROUP BY x.account_id`, asOf)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	for rows.Next() {
		var id *int64
		var s sums
		if err := rows.Scan(&id, &s.debit, &s.credit); err != nil {
			rows.Close()
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		key := int64(0)
		if id != nil {
			key = *id
		}
		totals[key] = s
	}
	rows.Close()

	accounts, err := h.DB.Query(r.Context(), `SELECT id, code, name, type FROM accounts ORDER BY code, id`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer accounts.Close()
	seen := map[int64]bool{}
	for accounts.Next() {
		var a models.TrialBalanceRow
		if err := accounts.Scan(&a.AccountID, &a.Code, &a.Account, &a.Type); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if s, ok := totals[a.AccountID]; ok {
			a.Debit, a.Credit = s.debit, s.credit
		}
		seen[a.AccountID] = true
		rep.Rows = append(rep.Rows, a)
		rep.TotalDebit += a.Debit
		rep.TotalCredit += a.Credit
	}
	// Synthetic accounts (for example Accounts Receivable) have no row in accounts.
	for id, s := range totals {
		if seen[id] || (s.debit == 0 && s.credit == 0) {
			continue
		}
		a := models.TrialBalanceRow{AccountID: id, Account: "Accounts Receivable", Type: "asset"}
		a.Debit, a.Credit = s.debit, s.credit
		rep.Rows = append(rep.Rows, a)
		rep.TotalDebit += a.Debit
		rep.TotalCredit += a.Credit
	}
	sort.Slice(rep.Rows, func(i, j int) bool { return rep.Rows[i].Code < rep.Rows[j].Code })
	writeJSON(w, http.StatusOK, rep)
}

func (h *Handler) ARAging(w http.ResponseWriter, r *http.Request) {
	asOf, ok := dateParam(w, r, "as_of", "2100-12-31")
	if !ok {
		return
	}
	rows, err := h.DB.Query(r.Context(), `
		SELECT i.customer_id, c.name, i.due_date::text, i.total - i.amount_paid
		FROM invoices i JOIN customers c ON c.id=i.customer_id
		WHERE i.status <> 'draft' AND i.issue_date <= $1::date AND (i.total - i.amount_paid) > 0
		ORDER BY c.name, i.due_date`, asOf)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	end, _ := time.Parse("2006-01-02", asOf)
	byCustomer := map[int64]*models.ARAgingRow{}
	for rows.Next() {
		var id int64
		var name, due string
		var balance float64
		if err := rows.Scan(&id, &name, &due, &balance); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		entry := byCustomer[id]
		if entry == nil {
			entry = &models.ARAgingRow{CustomerID: id, Customer: name}
			byCustomer[id] = entry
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
	rep := models.ARAgingReport{AsOf: asOf, Rows: []models.ARAgingRow{}}
	for _, row := range byCustomer {
		rep.Rows = append(rep.Rows, *row)
		rep.Totals.Current += row.Current
		rep.Totals.Days30 += row.Days30
		rep.Totals.Days60 += row.Days60
		rep.Totals.Days90 += row.Days90
		rep.Totals.Over90 += row.Over90
		rep.Totals.Total += row.Total
	}
	sort.Slice(rep.Rows, func(i, j int) bool { return rep.Rows[i].Customer < rep.Rows[j].Customer })
	writeJSON(w, http.StatusOK, rep)
}
