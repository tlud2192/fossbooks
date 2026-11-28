package handlers

import (
	"net/http"

	"github.com/tlud/fossboooks/backend/internal/models"
)

func (h *Handler) SalesReceiptsReport(w http.ResponseWriter, r *http.Request) {
	from, to, ok := reportRange(w, r)
	if !ok {
		return
	}
	rows, err := h.DB.Query(r.Context(), `
		SELECT sr.customer_id, COALESCE(c.name,''), COALESCE(SUM(sr.subtotal),0),
		       COALESCE(SUM(sr.tax_amount),0), COALESCE(SUM(sr.total),0), COUNT(*)
		FROM sales_receipts sr
		LEFT JOIN customers c ON c.id=sr.customer_id
		WHERE sr.txn_date BETWEEN $1::date AND $2::date
		GROUP BY sr.customer_id, c.name
		ORDER BY 5 DESC, 2`, from, to)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	rep := models.SalesReceiptsReport{
		From: from, To: to, Rows: []models.SalesReceiptsReportRow{},
	}
	for rows.Next() {
		var row models.SalesReceiptsReportRow
		if err := rows.Scan(&row.CustomerID, &row.CustomerName, &row.Subtotal,
			&row.TaxAmount, &row.Total, &row.ReceiptCount); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		rep.Rows = append(rep.Rows, row)
		rep.Totals.Subtotal += row.Subtotal
		rep.Totals.TaxAmount += row.TaxAmount
		rep.Totals.Total += row.Total
		rep.Totals.ReceiptCount += row.ReceiptCount
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (h *Handler) CreditMemosReport(w http.ResponseWriter, r *http.Request) {
	from, to, ok := reportRange(w, r)
	if !ok {
		return
	}
	rows, err := h.DB.Query(r.Context(), `
		SELECT cm.customer_id, COALESCE(c.name,''), COALESCE(SUM(cm.subtotal),0),
		       COALESCE(SUM(cm.tax_amount),0), COALESCE(SUM(cm.total),0),
		       COALESCE(SUM(cm.applied_amount),0), COUNT(*)
		FROM credit_memos cm
		LEFT JOIN customers c ON c.id=cm.customer_id
		WHERE cm.txn_date BETWEEN $1::date AND $2::date
		GROUP BY cm.customer_id, c.name
		ORDER BY 5 DESC, 2`, from, to)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	rep := models.CreditMemosReport{
		From: from, To: to, Rows: []models.CreditMemosReportRow{},
	}
	for rows.Next() {
		var row models.CreditMemosReportRow
		if err := rows.Scan(&row.CustomerID, &row.CustomerName, &row.Subtotal,
			&row.TaxAmount, &row.Total, &row.AppliedAmount, &row.MemoCount); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		rep.Rows = append(rep.Rows, row)
		rep.Totals.Subtotal += row.Subtotal
		rep.Totals.TaxAmount += row.TaxAmount
		rep.Totals.Total += row.Total
		rep.Totals.AppliedAmount += row.AppliedAmount
		rep.Totals.MemoCount += row.MemoCount
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rep)
}

func (h *Handler) GeneralJournalReport(w http.ResponseWriter, r *http.Request) {
	from, to, ok := reportRange(w, r)
	if !ok {
		return
	}
	rows, err := h.DB.Query(r.Context(), `
		SELECT je.id, je.txn_date::text, je.number, je.memo, COALESCE(a.code,''),
		       COALESCE(a.name,''), jel.debit, jel.credit
		FROM journal_entries je
		JOIN journal_entry_lines jel ON jel.journal_entry_id=je.id
		LEFT JOIN accounts a ON a.id=jel.account_id
		WHERE je.txn_date BETWEEN $1::date AND $2::date
		ORDER BY je.txn_date, je.id, jel.id`, from, to)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	rep := models.GeneralJournalReport{
		From: from, To: to, Rows: []models.GeneralJournalRow{},
	}
	for rows.Next() {
		var row models.GeneralJournalRow
		if err := rows.Scan(&row.ID, &row.TxnDate, &row.Number, &row.Memo,
			&row.AccountCode, &row.AccountName, &row.Debit, &row.Credit); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		rep.Rows = append(rep.Rows, row)
		rep.Totals.Debit += row.Debit
		rep.Totals.Credit += row.Credit
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rep)
}
