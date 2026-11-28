package handlers

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/tlud/fossboooks/backend/internal/models"
)

// reconciliationSelect is shared by the list and detail queries. Cleared
// balance is the account's opening balance plus all cleared activity.
const reconciliationSelect = `
SELECT r.id, r.bank_account_id, ba.name, r.statement_date::text, r.ending_balance,
       r.status, r.notes, r.created_at, ba.opening_balance,
       COALESCE((SELECT SUM(CASE WHEN bt.cleared
                   THEN CASE WHEN bt.type='deposit' THEN bt.amount ELSE -bt.amount END
                   ELSE 0 END)
                 FROM bank_transactions bt WHERE bt.bank_account_id=r.bank_account_id), 0) AS cleared_delta
FROM bank_reconciliations r
JOIN bank_accounts ba ON ba.id=r.bank_account_id`

type reconciliationCore struct {
	ID              int64
	BankAccountID   int64
	BankAccountName string
	StatementDate   string
	EndingBalance   float64
	Status          string
	Notes           string
	CreatedAt       time.Time
	OpeningBalance  float64
	ClearedDelta    float64
}

func scanReconciliationCore(row interface{ Scan(...any) error }) (reconciliationCore, error) {
	var c reconciliationCore
	err := row.Scan(&c.ID, &c.BankAccountID, &c.BankAccountName, &c.StatementDate,
		&c.EndingBalance, &c.Status, &c.Notes, &c.CreatedAt,
		&c.OpeningBalance, &c.ClearedDelta)
	return c, err
}

func (c reconciliationCore) clearedBalance() float64 {
	return c.OpeningBalance + c.ClearedDelta
}

func (c reconciliationCore) detail(transactions []models.ReconciliationTransaction) models.BankReconciliation {
	cleared := c.clearedBalance()
	return models.BankReconciliation{
		ID:              c.ID,
		BankAccountID:   c.BankAccountID,
		BankAccountName: c.BankAccountName,
		StatementDate:   c.StatementDate,
		EndingBalance:   c.EndingBalance,
		Status:          c.Status,
		Notes:           c.Notes,
		CreatedAt:       c.CreatedAt,
		Summary: models.ReconciliationSummary{
			OpeningBalance:   c.OpeningBalance,
			ClearedBalance:   cleared,
			StatementBalance: c.EndingBalance,
			Difference:       c.EndingBalance - cleared,
		},
		Transactions: transactions,
	}
}

func (h *Handler) getReconciliationCore(ctx context.Context, id int64) (reconciliationCore, error) {
	return scanReconciliationCore(h.DB.QueryRow(ctx,
		reconciliationSelect+` WHERE r.id=$1`, id))
}

func (h *Handler) reconciliationTransactions(ctx context.Context, bankAccountID int64) ([]models.ReconciliationTransaction, error) {
	rows, err := h.DB.Query(ctx, `
		SELECT id, date::text, type, payee, memo, amount, cleared, reconciliation_id
		FROM bank_transactions WHERE bank_account_id=$1
		ORDER BY date DESC, id DESC`, bankAccountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.ReconciliationTransaction{}
	for rows.Next() {
		var t models.ReconciliationTransaction
		if err := rows.Scan(&t.ID, &t.Date, &t.Type, &t.Payee, &t.Memo,
			&t.Amount, &t.Cleared, &t.ReconciliationID); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (h *Handler) getReconciliation(ctx context.Context, id int64) (models.BankReconciliation, error) {
	core, err := h.getReconciliationCore(ctx, id)
	if err != nil {
		return models.BankReconciliation{}, err
	}
	transactions, err := h.reconciliationTransactions(ctx, core.BankAccountID)
	if err != nil {
		return models.BankReconciliation{}, err
	}
	return core.detail(transactions), nil
}

type reconciliationInput struct {
	BankAccountID int64   `json:"bank_account_id"`
	StatementDate string  `json:"statement_date"`
	EndingBalance float64 `json:"ending_balance"`
	Notes         string  `json:"notes"`
	Status        string  `json:"status"`
}

type reconciliationUpdateInput struct {
	StatementDate *string  `json:"statement_date"`
	EndingBalance *float64 `json:"ending_balance"`
	Notes         *string  `json:"notes"`
	Status        *string  `json:"status"`
}

type reconciliationIDsInput struct {
	IDs []int64 `json:"ids"`
}

// ListReconciliations returns reconciliation summaries with an empty
// transactions array; use GetReconciliation for the full detail.
func (h *Handler) ListReconciliations(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query(r.Context(), reconciliationSelect+` ORDER BY r.statement_date DESC, r.id DESC`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	out := []models.BankReconciliation{}
	for rows.Next() {
		core, err := scanReconciliationCore(rows)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		out = append(out, core.detail([]models.ReconciliationTransaction{}))
	}
	writeJSON(w, http.StatusOK, out)
}

// GetReconciliation includes the summary and all account transactions.
func (h *Handler) GetReconciliation(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	rec, err := h.getReconciliation(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "reconciliation not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

// CreateReconciliation starts a draft reconciliation for a bank account.
func (h *Handler) CreateReconciliation(w http.ResponseWriter, r *http.Request) {
	var in reconciliationInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Status != "" && in.Status != "draft" {
		writeError(w, http.StatusBadRequest, "new reconciliations start as draft")
		return
	}
	if in.BankAccountID <= 0 || !validDate(in.StatementDate) {
		writeError(w, http.StatusBadRequest, "bank_account_id and valid statement_date required")
		return
	}
	ok, err := exists(r.Context(), h.DB, `SELECT EXISTS (SELECT 1 FROM bank_accounts WHERE id=$1)`, in.BankAccountID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !ok {
		writeError(w, http.StatusBadRequest, "bank account not found")
		return
	}

	var id int64
	err = h.DB.QueryRow(r.Context(), `
		INSERT INTO bank_reconciliations (bank_account_id, statement_date, ending_balance, notes, status)
		VALUES ($1,$2,$3,$4,'draft') RETURNING id`,
		in.BankAccountID, in.StatementDate, in.EndingBalance, in.Notes,
	).Scan(&id)
	if err != nil {
		dbError(w, err)
		return
	}
	rec, err := h.getReconciliation(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "create", "bank_reconciliation", id, in.StatementDate)
	writeJSON(w, http.StatusCreated, rec)
}

// UpdateReconciliation edits statement details while the reconciliation is draft.
func (h *Handler) UpdateReconciliation(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in reconciliationUpdateInput
	if !decodeJSON(w, r, &in) {
		return
	}
	current, err := h.getReconciliationCore(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "reconciliation not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if current.Status != "draft" {
		writeError(w, http.StatusBadRequest, "only draft reconciliations can be updated")
		return
	}

	statementDate := current.StatementDate
	if in.StatementDate != nil {
		if !validDate(*in.StatementDate) {
			writeError(w, http.StatusBadRequest, "invalid statement_date")
			return
		}
		statementDate = *in.StatementDate
	}
	endingBalance := current.EndingBalance
	if in.EndingBalance != nil {
		endingBalance = *in.EndingBalance
	}
	notes := current.Notes
	if in.Notes != nil {
		notes = *in.Notes
	}
	status := current.Status
	if in.Status != nil {
		if *in.Status != "draft" && *in.Status != "completed" {
			writeError(w, http.StatusBadRequest, "invalid status")
			return
		}
		status = *in.Status
	}
	if status == "completed" {
		difference := endingBalance - current.clearedBalance()
		if math.Abs(difference) >= 0.005 {
			writeError(w, http.StatusBadRequest,
				fmt.Sprintf("cannot complete reconciliation: difference %.2f must be zero", difference))
			return
		}
	}

	tag, err := h.DB.Exec(r.Context(), `
		UPDATE bank_reconciliations SET statement_date=$1, ending_balance=$2, notes=$3, status=$4
		WHERE id=$5 AND status='draft'`,
		statementDate, endingBalance, notes, status, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusBadRequest, "only draft reconciliations can be updated")
		return
	}
	rec, err := h.getReconciliation(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "update", "bank_reconciliation", id, statementDate)
	writeJSON(w, http.StatusOK, rec)
}

// DeleteReconciliation unclears and unlinks its transactions before deleting.
func (h *Handler) DeleteReconciliation(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	tx, err := h.DB.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		UPDATE bank_transactions SET cleared=false, reconciliation_id=NULL
		WHERE reconciliation_id=$1`, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	tag, err := tx.Exec(ctx, `DELETE FROM bank_reconciliations WHERE id=$1`, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "reconciliation not found")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(ctx, "delete", "bank_reconciliation", id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

// reconciliationsToClear validates the ids body and drops non-positive ids.
func reconciliationsToClear(w http.ResponseWriter, r *http.Request) ([]int64, bool) {
	var in reconciliationIDsInput
	if !decodeJSON(w, r, &in) {
		return nil, false
	}
	ids := make([]int64, 0, len(in.IDs))
	for _, id := range in.IDs {
		if id > 0 {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		writeError(w, http.StatusBadRequest, "ids required")
		return nil, false
	}
	return ids, true
}

// ClearReconciliationTransactions marks the given account transactions as
// cleared and links them to a draft reconciliation.
func (h *Handler) ClearReconciliationTransactions(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	ids, ok := reconciliationsToClear(w, r)
	if !ok {
		return
	}
	core, err := h.getReconciliationCore(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "reconciliation not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if core.Status != "draft" {
		writeError(w, http.StatusBadRequest, "only draft reconciliations can be cleared")
		return
	}
	if _, err := h.DB.Exec(r.Context(), `
		UPDATE bank_transactions SET cleared=true, reconciliation_id=$1
		WHERE bank_account_id=$2 AND id = ANY($3::bigint[])`,
		id, core.BankAccountID, ids); err != nil {
		dbError(w, err)
		return
	}
	rec, err := h.getReconciliation(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "clear", "bank_reconciliation", id,
		fmt.Sprintf("%d transactions", len(ids)))
	writeJSON(w, http.StatusOK, rec)
}

// UnclearReconciliationTransactions reverses the cleared flag and link.
func (h *Handler) UnclearReconciliationTransactions(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	ids, ok := reconciliationsToClear(w, r)
	if !ok {
		return
	}
	core, err := h.getReconciliationCore(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "reconciliation not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err := h.DB.Exec(r.Context(), `
		UPDATE bank_transactions SET cleared=false, reconciliation_id=NULL
		WHERE bank_account_id=$1 AND id = ANY($2::bigint[])`,
		core.BankAccountID, ids); err != nil {
		dbError(w, err)
		return
	}
	rec, err := h.getReconciliation(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "unclear", "bank_reconciliation", id,
		fmt.Sprintf("%d transactions", len(ids)))
	writeJSON(w, http.StatusOK, rec)
}

// CompleteReconciliation requires the cleared balance to match the statement.
func (h *Handler) CompleteReconciliation(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	core, err := h.getReconciliationCore(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "reconciliation not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	difference := core.EndingBalance - core.clearedBalance()
	if math.Abs(difference) >= 0.005 {
		writeError(w, http.StatusBadRequest,
			fmt.Sprintf("cannot complete reconciliation: difference %.2f must be zero", difference))
		return
	}
	tag, err := h.DB.Exec(r.Context(), `
		UPDATE bank_reconciliations SET status='completed' WHERE id=$1 AND status='draft'`, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusBadRequest, "only draft reconciliations can be completed")
		return
	}
	rec, err := h.getReconciliation(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "complete", "bank_reconciliation", id, core.StatementDate)
	writeJSON(w, http.StatusOK, rec)
}
