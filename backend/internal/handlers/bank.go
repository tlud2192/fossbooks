package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/tlud/fossboooks/backend/internal/models"
)

const bankAccountSelect = `ba.id, ba.name, ba.account_number, ba.bank_name, ba.type, ba.opening_balance,
	ba.opening_balance + COALESCE((SELECT SUM(CASE WHEN bt.type='deposit' THEN bt.amount ELSE -bt.amount END)
		FROM bank_transactions bt WHERE bt.bank_account_id=ba.id), 0) AS current_balance,
	ba.cash_account_id, ba.created_at`

const bankTransactionColumns = `id, bank_account_id, date::text, type, payee, memo, amount, account_id, cleared, created_at`

func scanBankAccount(row interface{ Scan(...any) error }) (models.BankAccount, error) {
	var ba models.BankAccount
	err := row.Scan(&ba.ID, &ba.Name, &ba.AccountNumber, &ba.BankName, &ba.Type,
		&ba.OpeningBalance, &ba.CurrentBalance, &ba.CashAccountID, &ba.CreatedAt)
	return ba, err
}

func scanBankTransaction(row interface{ Scan(...any) error }) (models.BankTransaction, error) {
	var bt models.BankTransaction
	err := row.Scan(&bt.ID, &bt.BankAccountID, &bt.Date, &bt.Type, &bt.Payee, &bt.Memo,
		&bt.Amount, &bt.AccountID, &bt.Cleared, &bt.CreatedAt)
	return bt, err
}

// ---------- Bank accounts ----------

func (h *Handler) ListBankAccounts(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query(r.Context(), `SELECT `+bankAccountSelect+` FROM bank_accounts ba ORDER BY ba.id`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	out := []models.BankAccount{}
	for rows.Next() {
		ba, err := scanBankAccount(rows)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		out = append(out, ba)
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) getBankAccount(ctx context.Context, id int64) (models.BankAccount, error) {
	return scanBankAccount(h.DB.QueryRow(ctx, `SELECT `+bankAccountSelect+` FROM bank_accounts ba WHERE ba.id=$1`, id))
}

func (h *Handler) GetBankAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	ba, err := h.getBankAccount(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "bank account not found")
		return
	}
	writeJSON(w, http.StatusOK, ba)
}

func (h *Handler) CreateBankAccount(w http.ResponseWriter, r *http.Request) {
	var ba models.BankAccount
	if !decodeJSON(w, r, &ba) {
		return
	}
	if ba.Name == "" {
		writeError(w, http.StatusBadRequest, "name required")
		return
	}
	if ba.Type == "" {
		ba.Type = "checking"
	}
	if !h.validateCashAccount(w, r, ba.CashAccountID) {
		return
	}
	var id int64
	err := h.DB.QueryRow(r.Context(), `
		INSERT INTO bank_accounts (name, account_number, bank_name, type, opening_balance, cash_account_id)
		VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`,
		ba.Name, ba.AccountNumber, ba.BankName, ba.Type, ba.OpeningBalance, ba.CashAccountID,
	).Scan(&id)
	if err != nil {
		dbError(w, err)
		return
	}
	created, err := h.getBankAccount(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "create", "bank_account", id, ba.Name)
	writeJSON(w, http.StatusCreated, created)
}

func (h *Handler) validateCashAccount(w http.ResponseWriter, r *http.Request, id *int64) bool {
	if id == nil {
		return true
	}
	ok, err := exists(r.Context(), h.DB, `SELECT EXISTS (SELECT 1 FROM accounts WHERE id=$1)`, *id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return false
	}
	if !ok {
		writeError(w, http.StatusBadRequest, "cash account not found")
		return false
	}
	return true
}

func (h *Handler) UpdateBankAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var ba models.BankAccount
	if !decodeJSON(w, r, &ba) {
		return
	}
	if ba.Name == "" {
		writeError(w, http.StatusBadRequest, "name required")
		return
	}
	if ba.Type == "" {
		ba.Type = "checking"
	}
	if !h.validateCashAccount(w, r, ba.CashAccountID) {
		return
	}
	tag, err := h.DB.Exec(r.Context(), `
		UPDATE bank_accounts SET name=$1, account_number=$2, bank_name=$3, type=$4,
			opening_balance=$5, cash_account_id=$6 WHERE id=$7`,
		ba.Name, ba.AccountNumber, ba.BankName, ba.Type, ba.OpeningBalance, ba.CashAccountID, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "bank account not found")
		return
	}
	updated, err := h.getBankAccount(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "update", "bank_account", id, ba.Name)
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) DeleteBankAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	tag, err := h.DB.Exec(r.Context(), `DELETE FROM bank_accounts WHERE id=$1`, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "bank account not found")
		return
	}
	h.audit(r.Context(), "delete", "bank_account", id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}

func (h *Handler) BankAccountTransactions(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := h.getBankAccount(r.Context(), id); err != nil {
		writeError(w, http.StatusNotFound, "bank account not found")
		return
	}
	rows, err := h.DB.Query(r.Context(), `SELECT `+bankTransactionWorkflowColumns+`
		FROM bank_transactions WHERE bank_account_id=$1 ORDER BY date DESC, id DESC`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	out := []models.BankTransaction{}
	for rows.Next() {
		bt, err := scanBankTransactionWorkflow(rows)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		out = append(out, bt)
	}
	writeJSON(w, http.StatusOK, out)
}

// ---------- Bank transactions ----------

func (h *Handler) ListBankTransactions(w http.ResponseWriter, r *http.Request) {
	query := `SELECT ` + bankTransactionWorkflowColumns + ` FROM bank_transactions`
	args := []any{}
	if raw := r.URL.Query().Get("bank_account_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			writeError(w, http.StatusBadRequest, "invalid bank_account_id")
			return
		}
		query += ` WHERE bank_account_id=$1`
		args = append(args, id)
	}
	query += ` ORDER BY date DESC, id DESC`
	rows, err := h.DB.Query(r.Context(), query, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	out := []models.BankTransaction{}
	for rows.Next() {
		bt, err := scanBankTransactionWorkflow(rows)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		out = append(out, bt)
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) getBankTransaction(ctx context.Context, id int64) (models.BankTransaction, error) {
	return scanBankTransactionWorkflow(h.DB.QueryRow(ctx,
		`SELECT `+bankTransactionWorkflowColumns+` FROM bank_transactions WHERE id=$1`, id))
}

func (h *Handler) GetBankTransaction(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	bt, err := h.getBankTransaction(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "bank transaction not found")
		return
	}
	writeJSON(w, http.StatusOK, bt)
}

type bankTransactionInput struct {
	BankAccountID  int64   `json:"bank_account_id"`
	Date           string  `json:"date"`
	Type           string  `json:"type"`
	Payee          string  `json:"payee"`
	Memo           string  `json:"memo"`
	Amount         float64 `json:"amount"`
	AccountID      *int64  `json:"account_id"`
	CheckNumber    string  `json:"check_number"`
	TransferPairID *int64  `json:"transfer_pair_id"`
	Cleared        *bool   `json:"cleared"`
}

func validBankTransactionType(t string) bool {
	switch t {
	case "deposit", "check", "transfer", "adjustment":
		return true
	}
	return false
}

// bankTxInputError carries the HTTP status used by the existing handlers when
// input validation fails.
type bankTxInputError struct {
	status int
	msg    string
}

func (e bankTxInputError) Error() string { return e.msg }

func (h *Handler) checkBankTxInput(ctx context.Context, in bankTransactionInput) error {
	if in.BankAccountID <= 0 || !validDate(in.Date) || !validBankTransactionType(in.Type) || in.Amount <= 0 {
		return bankTxInputError{http.StatusBadRequest, "bank_account_id, valid date, type and positive amount required"}
	}
	ok, err := exists(ctx, h.DB, `SELECT EXISTS (SELECT 1 FROM bank_accounts WHERE id=$1)`, in.BankAccountID)
	if err != nil {
		return bankTxInputError{http.StatusInternalServerError, err.Error()}
	}
	if !ok {
		return bankTxInputError{http.StatusBadRequest, "bank account not found"}
	}
	if in.AccountID != nil {
		ok, err = exists(ctx, h.DB, `SELECT EXISTS (SELECT 1 FROM accounts WHERE id=$1)`, *in.AccountID)
		if err != nil {
			return bankTxInputError{http.StatusInternalServerError, err.Error()}
		}
		if !ok {
			return bankTxInputError{http.StatusBadRequest, "account not found"}
		}
	}
	return nil
}

func (h *Handler) validateBankTxInput(w http.ResponseWriter, r *http.Request, in bankTransactionInput) bool {
	err := h.checkBankTxInput(r.Context(), in)
	if err == nil {
		return true
	}
	var inputErr bankTxInputError
	if errors.As(err, &inputErr) {
		writeError(w, inputErr.status, inputErr.msg)
	} else {
		writeError(w, http.StatusInternalServerError, err.Error())
	}
	return false
}

func (h *Handler) CreateBankTransaction(w http.ResponseWriter, r *http.Request) {
	var in bankTransactionInput
	if !decodeJSON(w, r, &in) {
		return
	}
	h.insertBankTransaction(w, r, in)
}

// insertBankTransactionRow is the shared, audit-free insert path. tx may be a
// pgx.Tx so callers can include the bank row in a larger transaction.
func (h *Handler) insertBankTransactionRow(ctx context.Context, tx rowQuerier, in bankTransactionInput) (models.BankTransaction, error) {
	if err := h.checkBankTxInput(ctx, in); err != nil {
		return models.BankTransaction{}, err
	}
	cleared := false
	if in.Cleared != nil {
		cleared = *in.Cleared
	}
	return scanBankTransactionWorkflow(tx.QueryRow(ctx, `
		INSERT INTO bank_transactions (bank_account_id, date, type, payee, memo, amount,
			account_id, check_number, transfer_pair_id, cleared)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING `+bankTransactionWorkflowColumns,
		in.BankAccountID, in.Date, in.Type, in.Payee, in.Memo, in.Amount, in.AccountID,
		in.CheckNumber, in.TransferPairID, cleared,
	))
}

// insertBankTransaction is the shared insert path for generic transaction
// creation and the dedicated check endpoint.
func (h *Handler) insertBankTransaction(w http.ResponseWriter, r *http.Request, in bankTransactionInput) {
	bt, err := h.insertBankTransactionRow(r.Context(), h.DB, in)
	if err != nil {
		var inputErr bankTxInputError
		if errors.As(err, &inputErr) {
			writeError(w, inputErr.status, inputErr.msg)
		} else {
			dbError(w, err)
		}
		return
	}
	h.audit(r.Context(), "create", "bank_transaction", bt.ID, in.Memo)
	writeJSON(w, http.StatusCreated, bt)
}

func (h *Handler) UpdateBankTransaction(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in bankTransactionInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if !h.validateBankTxInput(w, r, in) {
		return
	}
	cleared := false
	if in.Cleared != nil {
		cleared = *in.Cleared
	}
	tag, err := h.DB.Exec(r.Context(), `
		UPDATE bank_transactions SET bank_account_id=$1, date=$2, type=$3, payee=$4,
			memo=$5, amount=$6, account_id=$7, check_number=$8, transfer_pair_id=$9,
			cleared=$10 WHERE id=$11`,
		in.BankAccountID, in.Date, in.Type, in.Payee, in.Memo, in.Amount, in.AccountID,
		in.CheckNumber, in.TransferPairID, cleared, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, "bank transaction not found")
		return
	}
	updated, err := h.getBankTransaction(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "update", "bank_transaction", id, in.Memo)
	writeJSON(w, http.StatusOK, updated)
}

func (h *Handler) DeleteBankTransaction(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	tag, err := h.DB.Exec(r.Context(), `DELETE FROM bank_transactions WHERE id=$1`, id)
	if err != nil {
		dbError(w, err)
		return
	}
	if tag.RowsAffected() == 0 {
		writeError(w, http.StatusNotFound, fmt.Sprintf("bank transaction %d not found", id))
		return
	}
	h.audit(r.Context(), "delete", "bank_transaction", id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}
