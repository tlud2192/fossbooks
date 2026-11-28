package handlers

import (
	"context"
	"fmt"
	"math"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/tlud/fossboooks/backend/internal/models"
)

const journalEntrySelect = `je.id, je.txn_date::text, je.number, je.memo, je.total, je.created_at`

type journalLineInput struct {
	AccountID *int64  `json:"account_id"`
	Debit     float64 `json:"debit"`
	Credit    float64 `json:"credit"`
	Memo      string  `json:"memo"`
}

type journalEntryInput struct {
	TxnDate string             `json:"txn_date"`
	Number  string             `json:"number"`
	Memo    string             `json:"memo"`
	Lines   []journalLineInput `json:"lines"`
	Items   []journalLineInput `json:"items"`
}

func inputJournalLines(lines, items []journalLineInput) []journalLineInput {
	if len(lines) > 0 {
		return lines
	}
	return items
}

// validateJournalLines enforces a balanced, single-sided-per-line entry.
func (h *Handler) validateJournalLines(ctx context.Context, in []journalLineInput) ([]journalLineInput, float64, string) {
	lines := make([]journalLineInput, 0, len(in))
	debitTotal, creditTotal := 0.0, 0.0
	for _, line := range in {
		if line.AccountID == nil && line.Debit == 0 && line.Credit == 0 && line.Memo == "" {
			continue
		}
		if line.AccountID == nil || *line.AccountID <= 0 {
			return nil, 0, "each line requires account_id"
		}
		ok, err := exists(ctx, h.DB, `SELECT EXISTS (SELECT 1 FROM accounts WHERE id=$1)`, *line.AccountID)
		if err != nil {
			return nil, 0, err.Error()
		}
		if !ok {
			return nil, 0, fmt.Sprintf("account %d not found", *line.AccountID)
		}
		line.Debit = roundMoney(line.Debit)
		line.Credit = roundMoney(line.Credit)
		if line.Debit < 0 || line.Credit < 0 {
			return nil, 0, "debit and credit must not be negative"
		}
		if line.Debit > 0 && line.Credit > 0 {
			return nil, 0, "a line cannot have both debit and credit"
		}
		if line.Debit <= 0 && line.Credit <= 0 {
			return nil, 0, "each line needs debit>0 or credit>0"
		}
		debitTotal += line.Debit
		creditTotal += line.Credit
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return nil, 0, "at least one line required"
	}
	if math.Abs(debitTotal-creditTotal) > 0.005 {
		return nil, 0, "debits and credits must balance"
	}
	return lines, roundMoney(debitTotal), ""
}

func insertJournalLines(ctx context.Context, tx pgx.Tx, entryID int64, lines []journalLineInput) error {
	for _, line := range lines {
		if _, err := tx.Exec(ctx, `
			INSERT INTO journal_entry_lines (journal_entry_id, account_id, debit, credit, memo)
			VALUES ($1,$2,$3,$4,$5)`,
			entryID, *line.AccountID, line.Debit, line.Credit, line.Memo,
		); err != nil {
			return err
		}
	}
	return nil
}

func (h *Handler) loadJournalEntryLines(ctx context.Context, entryID int64) ([]models.JournalEntryLine, error) {
	rows, err := h.DB.Query(ctx, `
		SELECT jel.id, jel.journal_entry_id, jel.account_id, COALESCE(a.code,''),
		       COALESCE(a.name,''), jel.debit, jel.credit, jel.memo, jel.created_at
		FROM journal_entry_lines jel
		LEFT JOIN accounts a ON a.id=jel.account_id
		WHERE jel.journal_entry_id=$1 ORDER BY jel.id`, entryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.JournalEntryLine{}
	for rows.Next() {
		var line models.JournalEntryLine
		if err := rows.Scan(&line.ID, &line.JournalEntryID, &line.AccountID, &line.AccountCode,
			&line.AccountName, &line.Debit, &line.Credit, &line.Memo, &line.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, line)
	}
	return out, rows.Err()
}

// loadJournalEntries accepts a trusted, internally constructed WHERE clause.
func (h *Handler) loadJournalEntries(ctx context.Context, where string, args ...any) ([]models.JournalEntry, error) {
	rows, err := h.DB.Query(ctx, `SELECT `+journalEntrySelect+` FROM journal_entries je `+where+`
		ORDER BY je.txn_date DESC, je.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	list := []models.JournalEntry{}
	for rows.Next() {
		var je models.JournalEntry
		if err := rows.Scan(&je.ID, &je.TxnDate, &je.Number, &je.Memo, &je.Total, &je.CreatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		je.Lines = []models.JournalEntryLine{}
		list = append(list, je)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for i := range list {
		lines, err := h.loadJournalEntryLines(ctx, list[i].ID)
		if err != nil {
			return nil, err
		}
		list[i].Lines = lines
	}
	return list, nil
}

func (h *Handler) getJournalEntry(ctx context.Context, id int64) (models.JournalEntry, error) {
	list, err := h.loadJournalEntries(ctx, "WHERE je.id=$1", id)
	if err != nil {
		return models.JournalEntry{}, err
	}
	if len(list) == 0 {
		return models.JournalEntry{}, fmt.Errorf("journal entry not found")
	}
	return list[0], nil
}

func (h *Handler) ListJournalEntries(w http.ResponseWriter, r *http.Request) {
	list, err := h.loadJournalEntries(r.Context(), "")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) GetJournalEntry(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	je, err := h.getJournalEntry(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "journal entry not found")
		return
	}
	writeJSON(w, http.StatusOK, je)
}

func (h *Handler) saveJournalEntry(w http.ResponseWriter, r *http.Request, id int64) {
	creating := id == 0
	var in journalEntryInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if !validDate(in.TxnDate) {
		writeError(w, http.StatusBadRequest, "valid txn_date required")
		return
	}
	lines, total, msg := h.validateJournalLines(r.Context(), inputJournalLines(in.Lines, in.Items))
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

	var existingNumber string
	if creating {
		err = tx.QueryRow(r.Context(), `
			INSERT INTO journal_entries (txn_date, number, memo, total)
			VALUES ($1,$2,$3,$4) RETURNING id`,
			in.TxnDate, in.Number, in.Memo, total,
		).Scan(&id)
		if err != nil {
			dbError(w, err)
			return
		}
	} else {
		found, err := exists(r.Context(), tx, `SELECT EXISTS (SELECT 1 FROM journal_entries WHERE id=$1)`, id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if !found {
			writeError(w, http.StatusNotFound, "journal entry not found")
			return
		}
		if err := tx.QueryRow(r.Context(), `SELECT number FROM journal_entries WHERE id=$1`, id).
			Scan(&existingNumber); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}

	number := in.Number
	if number == "" {
		if existingNumber != "" {
			number = existingNumber
		} else {
			number = fmt.Sprintf("JE-%d", id)
		}
	}
	if creating {
		_, err = tx.Exec(r.Context(), `UPDATE journal_entries SET number=$1 WHERE id=$2`, number, id)
	} else {
		_, err = tx.Exec(r.Context(), `
			UPDATE journal_entries SET txn_date=$1, number=$2, memo=$3, total=$4 WHERE id=$5`,
			in.TxnDate, number, in.Memo, total, id)
	}
	if err != nil {
		dbError(w, err)
		return
	}

	if _, err := tx.Exec(r.Context(), `DELETE FROM journal_entry_lines WHERE journal_entry_id=$1`, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := insertJournalLines(r.Context(), tx, id, lines); err != nil {
		dbError(w, err)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	je, err := h.getJournalEntry(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	action := "update"
	if creating {
		action = "create"
	}
	h.audit(r.Context(), action, "journal_entry", id, in.Memo)
	if creating {
		writeJSON(w, http.StatusCreated, je)
	} else {
		writeJSON(w, http.StatusOK, je)
	}
}

func (h *Handler) CreateJournalEntry(w http.ResponseWriter, r *http.Request) {
	h.saveJournalEntry(w, r, 0)
}

func (h *Handler) UpdateJournalEntry(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	h.saveJournalEntry(w, r, id)
}

func (h *Handler) DeleteJournalEntry(w http.ResponseWriter, r *http.Request) {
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

	found, err := exists(r.Context(), tx, `SELECT EXISTS (SELECT 1 FROM journal_entries WHERE id=$1)`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "journal entry not found")
		return
	}
	if _, err := tx.Exec(r.Context(), `DELETE FROM journal_entry_lines WHERE journal_entry_id=$1`, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err := tx.Exec(r.Context(), `DELETE FROM journal_entries WHERE id=$1`, id); err != nil {
		dbError(w, err)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "delete", "journal_entry", id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}
