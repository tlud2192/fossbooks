package handlers

import (
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/tlud/fossboooks/backend/internal/models"
)

// bankTransactionWorkflowColumns adds the check number and transfer link to
// list/get responses while bankTransactionColumns remains unchanged for feeds.
const bankTransactionWorkflowColumns = `id, bank_account_id, date::text, type, payee, memo, amount, account_id,
	cleared, created_at, check_number, transfer_pair_id`

func scanBankTransactionWorkflow(row interface{ Scan(...any) error }) (models.BankTransaction, error) {
	var bt models.BankTransaction
	err := row.Scan(&bt.ID, &bt.BankAccountID, &bt.Date, &bt.Type, &bt.Payee, &bt.Memo,
		&bt.Amount, &bt.AccountID, &bt.Cleared, &bt.CreatedAt, &bt.CheckNumber, &bt.TransferPairID)
	return bt, err
}

type bankTransferInput struct {
	Date              string  `json:"date"`
	FromBankAccountID int64   `json:"from_bank_account_id"`
	ToBankAccountID   int64   `json:"to_bank_account_id"`
	Amount            float64 `json:"amount"`
	Memo              string  `json:"memo"`
}

// CreateBankTransfer records both sides of a transfer between two bank
// accounts in a single transaction and links the rows to each other.
func (h *Handler) CreateBankTransfer(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in bankTransferInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Amount <= 0 {
		writeError(w, http.StatusBadRequest, "amount must be greater than zero")
		return
	}
	if !validDate(in.Date) {
		writeError(w, http.StatusBadRequest, "valid date required")
		return
	}
	if in.FromBankAccountID <= 0 || in.ToBankAccountID <= 0 {
		writeError(w, http.StatusBadRequest, "from_bank_account_id and to_bank_account_id required")
		return
	}
	if in.FromBankAccountID == in.ToBankAccountID {
		writeError(w, http.StatusBadRequest, "from and to bank accounts must be different")
		return
	}

	tx, err := h.DB.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback(ctx)

	var fromName, toName string
	if err := tx.QueryRow(ctx, `SELECT name FROM bank_accounts WHERE id=$1`, in.FromBankAccountID).Scan(&fromName); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusBadRequest, "from bank account not found")
		} else {
			dbError(w, err)
		}
		return
	}
	if err := tx.QueryRow(ctx, `SELECT name FROM bank_accounts WHERE id=$1`, in.ToBankAccountID).Scan(&toName); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusBadRequest, "to bank account not found")
		} else {
			dbError(w, err)
		}
		return
	}

	sourceMemo := "Transfer to " + toName
	destMemo := "Transfer from " + fromName
	if callerMemo := strings.TrimSpace(in.Memo); callerMemo != "" {
		sourceMemo += ": " + callerMemo
		destMemo += ": " + callerMemo
	}

	// Non-deposit rows reduce the bank balance, deposit rows increase it.
	var sourceID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO bank_transactions (bank_account_id, date, type, payee, memo, amount, account_id, cleared)
		SELECT ba.id, $1, 'transfer', $2, $3, $4,
			COALESCE(ba.cash_account_id, (SELECT id FROM accounts WHERE code='1000' ORDER BY id LIMIT 1)),
			false
		FROM bank_accounts ba WHERE ba.id=$5
		RETURNING id`,
		in.Date, toName, sourceMemo, in.Amount, in.FromBankAccountID,
	).Scan(&sourceID); err != nil {
		dbError(w, err)
		return
	}

	var destID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO bank_transactions (bank_account_id, date, type, payee, memo, amount, account_id, cleared)
		SELECT ba.id, $1, 'deposit', $2, $3, $4,
			COALESCE(ba.cash_account_id, (SELECT id FROM accounts WHERE code='1000' ORDER BY id LIMIT 1)),
			false
		FROM bank_accounts ba WHERE ba.id=$5
		RETURNING id`,
		in.Date, fromName, destMemo, in.Amount, in.ToBankAccountID,
	).Scan(&destID); err != nil {
		dbError(w, err)
		return
	}

	if _, err := tx.Exec(ctx, `UPDATE bank_transactions SET transfer_pair_id=$1 WHERE id=$2`, destID, sourceID); err != nil {
		dbError(w, err)
		return
	}
	if _, err := tx.Exec(ctx, `UPDATE bank_transactions SET transfer_pair_id=$1 WHERE id=$2`, sourceID, destID); err != nil {
		dbError(w, err)
		return
	}

	source, err := scanBankTransactionWorkflow(tx.QueryRow(ctx,
		`SELECT `+bankTransactionWorkflowColumns+` FROM bank_transactions WHERE id=$1`, sourceID))
	if err != nil {
		dbError(w, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	h.audit(ctx, "create", "bank_transaction", sourceID, sourceMemo)
	writeJSON(w, http.StatusCreated, source)
}

type bankCheckInput struct {
	BankAccountID int64   `json:"bank_account_id"`
	Date          string  `json:"date"`
	Payee         string  `json:"payee"`
	Amount        float64 `json:"amount"`
	CheckNumber   string  `json:"check_number"`
	Memo          string  `json:"memo"`
	AccountID     *int64  `json:"account_id"`
	Cleared       *bool   `json:"cleared"`
}

// CreateBankCheck validates the check-specific fields and reuses the shared
// bank transaction insert path, so there is only one insert SQL statement.
func (h *Handler) CreateBankCheck(w http.ResponseWriter, r *http.Request) {
	var in bankCheckInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.Payee) == "" || strings.TrimSpace(in.CheckNumber) == "" {
		writeError(w, http.StatusBadRequest, "payee and check_number required")
		return
	}
	if in.Amount <= 0 {
		writeError(w, http.StatusBadRequest, "amount must be greater than zero")
		return
	}
	h.insertBankTransaction(w, r, bankTransactionInput{
		BankAccountID: in.BankAccountID,
		Date:          in.Date,
		Type:          "check",
		Payee:         in.Payee,
		Memo:          in.Memo,
		Amount:        in.Amount,
		AccountID:     in.AccountID,
		CheckNumber:   in.CheckNumber,
		Cleared:       in.Cleared,
	})
}
