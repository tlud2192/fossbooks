package handlers

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/tlud/fossboooks/backend/internal/models"
)

const salesTaxPaymentSelect = `stp.id, stp.tax_code_id, COALESCE(tc.name, ''), COALESCE(tc.rate, 0),
	stp.payment_date::text, stp.amount, stp.method, stp.check_number, stp.memo,
	stp.bank_transaction_id, stp.created_at::text`

const salesTaxPaymentFrom = ` FROM sales_tax_payments stp
	LEFT JOIN tax_codes tc ON tc.id=stp.tax_code_id `

type salesTaxPaymentInput struct {
	TaxCodeID     int64   `json:"tax_code_id"`
	Date          string  `json:"date"`
	PaymentDate   string  `json:"payment_date"`
	Amount        float64 `json:"amount"`
	Method        string  `json:"method"`
	CheckNumber   string  `json:"check_number"`
	Memo          string  `json:"memo"`
	BankAccountID int64   `json:"bank_account_id"`
	CreateCheck   bool    `json:"create_check"`
}

func scanSalesTaxPayment(row interface{ Scan(...any) error }) (models.SalesTaxPayment, error) {
	var p models.SalesTaxPayment
	err := row.Scan(&p.ID, &p.TaxCodeID, &p.TaxCodeName, &p.Rate, &p.Date, &p.Amount,
		&p.Method, &p.CheckNumber, &p.Memo, &p.BankTransactionID, &p.CreatedAt)
	return p, err
}

func (h *Handler) getSalesTaxPayment(ctx context.Context, id int64) (models.SalesTaxPayment, error) {
	return scanSalesTaxPayment(h.DB.QueryRow(ctx,
		`SELECT `+salesTaxPaymentSelect+salesTaxPaymentFrom+`WHERE stp.id=$1`, id))
}

func (h *Handler) ListSalesTaxPayments(w http.ResponseWriter, r *http.Request) {
	rows, err := h.DB.Query(r.Context(), `SELECT `+salesTaxPaymentSelect+salesTaxPaymentFrom+
		`ORDER BY stp.payment_date DESC, stp.id DESC`)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer rows.Close()
	out := []models.SalesTaxPayment{}
	for rows.Next() {
		p, err := scanSalesTaxPayment(rows)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) GetSalesTaxPayment(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	p, err := h.getSalesTaxPayment(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "sales tax payment not found")
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// CreateSalesTaxPayment records a tax payment and, when requested, writes the
// matching check in the same transaction.
func (h *Handler) CreateSalesTaxPayment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in salesTaxPaymentInput
	if !decodeJSON(w, r, &in) {
		return
	}
	date := in.Date
	if date == "" {
		date = in.PaymentDate
	}
	amount := roundMoney(in.Amount)
	if in.TaxCodeID <= 0 || !validDate(date) || amount <= 0 {
		writeError(w, http.StatusBadRequest, "tax_code_id, valid date and amount>0 required")
		return
	}
	method := in.Method
	checkNumber := strings.TrimSpace(in.CheckNumber)
	if in.CreateCheck && (in.BankAccountID <= 0 || checkNumber == "") {
		writeError(w, http.StatusBadRequest, "bank_account_id and check_number required when create_check is true")
		return
	}

	tx, err := h.DB.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback(ctx)

	var taxCodeName string
	if err := tx.QueryRow(ctx, `SELECT name FROM tax_codes WHERE id=$1`, in.TaxCodeID).Scan(&taxCodeName); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusBadRequest, "tax code not found")
		} else {
			writeError(w, http.StatusInternalServerError, err.Error())
		}
		return
	}

	var bankTxID *int64
	if in.CreateCheck {
		var liabilityID int64
		if err := tx.QueryRow(ctx, `SELECT id FROM accounts WHERE code='2100' ORDER BY id LIMIT 1`).Scan(&liabilityID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				writeError(w, http.StatusInternalServerError, "sales tax payable account (2100) not found")
			} else {
				writeError(w, http.StatusInternalServerError, err.Error())
			}
			return
		}
		payee := taxCodeName + " Tax Payment"
		if memo := strings.TrimSpace(in.Memo); memo != "" {
			payee = memo
		}
		if method == "" {
			method = "check"
		}
		cleared := false
		bt, err := h.insertBankTransactionRow(ctx, tx, bankTransactionInput{
			BankAccountID: in.BankAccountID,
			Date:          date,
			Type:          "check",
			Payee:         payee,
			Memo:          in.Memo,
			Amount:        amount,
			AccountID:     &liabilityID,
			CheckNumber:   checkNumber,
			Cleared:       &cleared,
		})
		if err != nil {
			var inputErr bankTxInputError
			if errors.As(err, &inputErr) {
				writeError(w, inputErr.status, inputErr.msg)
			} else {
				dbError(w, err)
			}
			return
		}
		bankTxID = &bt.ID
	}

	var id int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO sales_tax_payments (tax_code_id, payment_date, amount, method, check_number, memo, bank_transaction_id)
		VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`,
		in.TaxCodeID, date, amount, method, checkNumber, in.Memo, bankTxID,
	).Scan(&id); err != nil {
		dbError(w, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	p, err := h.getSalesTaxPayment(ctx, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(ctx, "create", "sales_tax_payment", id, in.Memo)
	writeJSON(w, http.StatusCreated, p)
}

func (h *Handler) DeleteSalesTaxPayment(w http.ResponseWriter, r *http.Request) {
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
	defer tx.Rollback(ctx)

	found, err := exists(ctx, tx, `SELECT EXISTS (SELECT 1 FROM sales_tax_payments WHERE id=$1)`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "sales tax payment not found")
		return
	}
	var bankTxID *int64
	if err := tx.QueryRow(ctx, `
		SELECT bank_transaction_id FROM sales_tax_payments WHERE id=$1`, id,
	).Scan(&bankTxID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if bankTxID != nil && *bankTxID > 0 {
		if _, err := tx.Exec(ctx, `DELETE FROM bank_transactions WHERE id=$1`, *bankTxID); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM sales_tax_payments WHERE id=$1`, id); err != nil {
		dbError(w, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(ctx, "delete", "sales_tax_payment", id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}
