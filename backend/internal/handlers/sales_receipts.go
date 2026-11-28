package handlers

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/tlud/fossboooks/backend/internal/models"
)

const salesReceiptSelect = `sr.id, sr.customer_id, COALESCE(c.name,''), sr.txn_date::text,
	sr.number, sr.payment_method, sr.deposit_to_account_id, sr.bank_transaction_id,
	sr.tax_code_id, sr.memo, sr.subtotal, sr.tax_amount, sr.total, sr.created_at`

// coreLineInput is shared by sales receipt and credit memo editors. "rate" is
// the canonical field; "unit_price" is accepted as an alias for existing
// front-end editors. An explicit amount wins over quantity * rate.
type coreLineInput struct {
	ItemID      *int64  `json:"item_id"`
	Description string  `json:"description"`
	Quantity    float64 `json:"quantity"`
	Rate        float64 `json:"rate"`
	UnitPrice   float64 `json:"unit_price"`
	Amount      float64 `json:"amount"`
	TaxCodeID   *int64  `json:"tax_code_id"`
}

type salesReceiptInput struct {
	CustomerID         int64           `json:"customer_id"`
	TxnDate            string          `json:"txn_date"`
	Number             string          `json:"number"`
	PaymentMethod      string          `json:"payment_method"`
	DepositToAccountID *int64          `json:"deposit_to_account_id"`
	TaxCodeID          *int64          `json:"tax_code_id"`
	Memo               string          `json:"memo"`
	Lines              []coreLineInput `json:"lines"`
	Items              []coreLineInput `json:"items"`
}

func roundMoney(v float64) float64 {
	return math.Round(v*100) / 100
}

func inputCoreLines(lines, items []coreLineInput) []coreLineInput {
	if len(lines) > 0 {
		return lines
	}
	return items
}

func nullableID(id int64) *int64 {
	if id <= 0 {
		return nil
	}
	return &id
}

// prepareCoreLines validates lines and computes subtotal/tax. A line tax code
// takes precedence; when a line has none the header tax code is used instead.
func (h *Handler) prepareCoreLines(ctx context.Context, in []coreLineInput, headerTaxCodeID *int64) ([]coreLineInput, float64, float64, string) {
	rates := map[int64]float64{}
	if headerTaxCodeID != nil {
		if *headerTaxCodeID <= 0 {
			return nil, 0, 0, "invalid tax_code_id"
		}
		var rate float64
		if err := h.DB.QueryRow(ctx, `SELECT rate FROM tax_codes WHERE id=$1`, *headerTaxCodeID).Scan(&rate); err != nil {
			return nil, 0, 0, "tax code not found"
		}
		rates[*headerTaxCodeID] = rate
	}

	lines := make([]coreLineInput, 0, len(in))
	subtotal, tax := 0.0, 0.0
	for _, line := range in {
		rate := line.Rate
		if rate == 0 && line.UnitPrice != 0 {
			rate = line.UnitPrice
		}
		if line.Description == "" && line.ItemID == nil && line.Quantity <= 0 && line.Amount == 0 && rate == 0 {
			continue
		}
		if line.ItemID != nil {
			if *line.ItemID <= 0 {
				return nil, 0, 0, "invalid item_id"
			}
			if line.Description == "" {
				var name string
				if err := h.DB.QueryRow(ctx, `SELECT name FROM items WHERE id=$1`, *line.ItemID).Scan(&name); err != nil {
					return nil, 0, 0, fmt.Sprintf("item %d not found", *line.ItemID)
				}
				line.Description = name
			} else {
				ok, err := exists(ctx, h.DB, `SELECT EXISTS (SELECT 1 FROM items WHERE id=$1)`, *line.ItemID)
				if err != nil {
					return nil, 0, 0, err.Error()
				}
				if !ok {
					return nil, 0, 0, fmt.Sprintf("item %d not found", *line.ItemID)
				}
			}
		}
		if line.Description == "" {
			return nil, 0, 0, "each line needs a description"
		}
		if line.Quantity <= 0 {
			return nil, 0, 0, "each line needs quantity>0"
		}
		if rate < 0 {
			return nil, 0, 0, "rate must not be negative"
		}
		amount := line.Amount
		if amount == 0 {
			amount = line.Quantity * rate
		} else if amount < 0 {
			return nil, 0, 0, "line amount must not be negative"
		}
		amount = roundMoney(amount)
		line.Rate = rate
		line.Amount = amount

		taxID := line.TaxCodeID
		if taxID == nil {
			taxID = headerTaxCodeID
		}
		if taxID != nil {
			if *taxID <= 0 {
				return nil, 0, 0, "invalid tax_code_id"
			}
			taxRate, ok := rates[*taxID]
			if !ok {
				if err := h.DB.QueryRow(ctx, `SELECT rate FROM tax_codes WHERE id=$1`, *taxID).Scan(&taxRate); err != nil {
					return nil, 0, 0, fmt.Sprintf("tax code %d not found", *taxID)
				}
				rates[*taxID] = taxRate
			}
			tax += roundMoney(amount * taxRate)
		}
		subtotal += amount
		lines = append(lines, line)
	}
	return lines, roundMoney(subtotal), roundMoney(tax), ""
}

func insertSalesReceiptLines(ctx context.Context, tx pgx.Tx, receiptID int64, lines []coreLineInput) ([]saleCOGSLine, error) {
	cogsLines := make([]saleCOGSLine, 0, len(lines))
	for _, line := range lines {
		var id int64
		if err := tx.QueryRow(ctx, `
			INSERT INTO sales_receipt_lines (sales_receipt_id, item_id, description, quantity, rate, amount, tax_code_id)
			VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`,
			receiptID, line.ItemID, line.Description, line.Quantity, line.Rate, line.Amount, line.TaxCodeID,
		).Scan(&id); err != nil {
			return nil, err
		}
		cogsLines = append(cogsLines, saleCOGSLine{ItemID: line.ItemID, Quantity: line.Quantity, LineID: id})
	}
	return cogsLines, nil
}

func (h *Handler) loadSalesReceiptLines(ctx context.Context, receiptID int64) ([]models.SalesReceiptLine, error) {
	rows, err := h.DB.Query(ctx, `
		SELECT sl.id, sl.sales_receipt_id, sl.item_id, COALESCE(it.name,''), sl.description,
		       sl.quantity, sl.rate, sl.amount, sl.tax_code_id, COALESCE(tc.name,''),
		       COALESCE(tc.rate,0), sl.created_at
		FROM sales_receipt_lines sl
		LEFT JOIN items it ON it.id=sl.item_id
		LEFT JOIN tax_codes tc ON tc.id=sl.tax_code_id
		WHERE sl.sales_receipt_id=$1 ORDER BY sl.id`, receiptID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.SalesReceiptLine{}
	for rows.Next() {
		var line models.SalesReceiptLine
		if err := rows.Scan(&line.ID, &line.SalesReceiptID, &line.ItemID, &line.ItemName,
			&line.Description, &line.Quantity, &line.Rate, &line.Amount, &line.TaxCodeID,
			&line.TaxCodeName, &line.TaxRate, &line.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, line)
	}
	return out, rows.Err()
}

// loadSalesReceipts accepts a trusted, internally constructed WHERE clause.
func (h *Handler) loadSalesReceipts(ctx context.Context, where string, args ...any) ([]models.SalesReceipt, error) {
	rows, err := h.DB.Query(ctx, `SELECT `+salesReceiptSelect+` FROM sales_receipts sr
		LEFT JOIN customers c ON c.id=sr.customer_id `+where+` ORDER BY sr.txn_date DESC, sr.id DESC`, args...)
	if err != nil {
		return nil, err
	}
	list := []models.SalesReceipt{}
	for rows.Next() {
		var sr models.SalesReceipt
		if err := rows.Scan(&sr.ID, &sr.CustomerID, &sr.CustomerName, &sr.TxnDate, &sr.Number,
			&sr.PaymentMethod, &sr.DepositToAccountID, &sr.BankTransactionID, &sr.TaxCodeID,
			&sr.Memo, &sr.Subtotal, &sr.TaxAmount, &sr.Total, &sr.CreatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		sr.Lines = []models.SalesReceiptLine{}
		list = append(list, sr)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	for i := range list {
		lines, err := h.loadSalesReceiptLines(ctx, list[i].ID)
		if err != nil {
			return nil, err
		}
		list[i].Lines = lines
	}
	return list, nil
}

func (h *Handler) getSalesReceipt(ctx context.Context, id int64) (models.SalesReceipt, error) {
	list, err := h.loadSalesReceipts(ctx, "WHERE sr.id=$1", id)
	if err != nil {
		return models.SalesReceipt{}, err
	}
	if len(list) == 0 {
		return models.SalesReceipt{}, fmt.Errorf("sales receipt not found")
	}
	return list[0], nil
}

func (h *Handler) ListSalesReceipts(w http.ResponseWriter, r *http.Request) {
	from, ok := dateParam(w, r, "from", "1900-01-01")
	if !ok {
		return
	}
	to, ok := dateParam(w, r, "to", "2100-12-31")
	if !ok {
		return
	}
	where := `WHERE sr.txn_date BETWEEN $1::date AND $2::date`
	args := []any{from, to}
	if raw := r.URL.Query().Get("customer_id"); raw != "" {
		customerID, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || customerID <= 0 {
			writeError(w, http.StatusBadRequest, "invalid customer_id")
			return
		}
		where += fmt.Sprintf(" AND sr.customer_id=$%d", len(args)+1)
		args = append(args, customerID)
	}
	list, err := h.loadSalesReceipts(r.Context(), where, args...)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (h *Handler) GetSalesReceipt(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	sr, err := h.getSalesReceipt(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "sales receipt not found")
		return
	}
	writeJSON(w, http.StatusOK, sr)
}

func (h *Handler) validateSalesReceiptInput(ctx context.Context, in *salesReceiptInput) ([]coreLineInput, float64, float64, string) {
	if in.CustomerID <= 0 || !validDate(in.TxnDate) {
		return nil, 0, 0, "customer_id and valid txn_date required"
	}
	ok, err := exists(ctx, h.DB, `SELECT EXISTS (SELECT 1 FROM customers WHERE id=$1)`, in.CustomerID)
	if err != nil {
		return nil, 0, 0, err.Error()
	}
	if !ok {
		return nil, 0, 0, "customer not found"
	}
	if in.DepositToAccountID != nil {
		if *in.DepositToAccountID <= 0 {
			return nil, 0, 0, "invalid deposit_to_account_id"
		}
		ok, err = exists(ctx, h.DB, `SELECT EXISTS (SELECT 1 FROM bank_accounts WHERE id=$1)`, *in.DepositToAccountID)
		if err != nil {
			return nil, 0, 0, err.Error()
		}
		if !ok {
			return nil, 0, 0, "bank account not found"
		}
	}
	return h.prepareCoreLines(ctx, inputCoreLines(in.Lines, in.Items), in.TaxCodeID)
}

// syncSalesReceiptBank keeps the single deposit row linked to a receipt in
// step with the receipt header. A zero id means "no linked bank transaction".
func (h *Handler) syncSalesReceiptBank(ctx context.Context, tx pgx.Tx, customerID, oldBankID int64,
	accountID *int64, txnDate, number string, total float64) (int64, error) {
	if accountID == nil {
		if oldBankID > 0 {
			if _, err := tx.Exec(ctx, `DELETE FROM bank_transactions WHERE id=$1`, oldBankID); err != nil {
				return 0, err
			}
		}
		return 0, nil
	}

	var cashAccountID *int64
	var payee string
	if err := tx.QueryRow(ctx, `
		SELECT ba.cash_account_id, c.name
		FROM bank_accounts ba CROSS JOIN customers c
		WHERE ba.id=$1 AND c.id=$2`, *accountID, customerID).Scan(&cashAccountID, &payee); err != nil {
		return 0, fmt.Errorf("bank account or customer not found")
	}
	memo := "Sales receipt " + number
	if oldBankID > 0 {
		var updatedID int64
		err := tx.QueryRow(ctx, `
			UPDATE bank_transactions SET bank_account_id=$1, date=$2, type='deposit',
				payee=$3, memo=$4, amount=$5, account_id=$6
			WHERE id=$7 RETURNING id`,
			*accountID, txnDate, payee, memo, total, cashAccountID, oldBankID,
		).Scan(&updatedID)
		if err == nil {
			return updatedID, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return 0, err
		}
	}
	var newID int64
	err := tx.QueryRow(ctx, `
		INSERT INTO bank_transactions (bank_account_id, date, type, payee, memo, amount, account_id, cleared)
		VALUES ($1,$2,'deposit',$3,$4,$5,$6,false) RETURNING id`,
		*accountID, txnDate, payee, memo, total, cashAccountID,
	).Scan(&newID)
	return newID, err
}

func (h *Handler) saveSalesReceipt(w http.ResponseWriter, r *http.Request, id int64) {
	creating := id == 0
	var in salesReceiptInput
	if !decodeJSON(w, r, &in) {
		return
	}
	lines, subtotal, tax, msg := h.validateSalesReceiptInput(r.Context(), &in)
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	total := roundMoney(subtotal + tax)

	tx, err := h.DB.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer tx.Rollback(r.Context())

	var oldBankID int64
	var existingNumber string
	if creating {
		err = tx.QueryRow(r.Context(), `
			INSERT INTO sales_receipts (customer_id, txn_date, number, payment_method,
				deposit_to_account_id, tax_code_id, memo, subtotal, tax_amount, total)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id`,
			in.CustomerID, in.TxnDate, in.Number, in.PaymentMethod, in.DepositToAccountID,
			in.TaxCodeID, in.Memo, subtotal, tax, total,
		).Scan(&id)
		if err != nil {
			dbError(w, err)
			return
		}
	} else {
		found, err := exists(r.Context(), tx, `SELECT EXISTS (SELECT 1 FROM sales_receipts WHERE id=$1)`, id)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if !found {
			writeError(w, http.StatusNotFound, "sales receipt not found")
			return
		}
		if err := tx.QueryRow(r.Context(), `
			SELECT COALESCE(bank_transaction_id,0), number FROM sales_receipts WHERE id=$1`, id,
		).Scan(&oldBankID, &existingNumber); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}

	number := in.Number
	if number == "" {
		if existingNumber != "" {
			number = existingNumber
		} else {
			number = fmt.Sprintf("SR-%d", id)
		}
	}
	bankID, err := h.syncSalesReceiptBank(r.Context(), tx, in.CustomerID, oldBankID,
		in.DepositToAccountID, in.TxnDate, number, total)
	if err != nil {
		dbError(w, err)
		return
	}

	if creating {
		_, err = tx.Exec(r.Context(), `
			UPDATE sales_receipts SET number=$1, bank_transaction_id=$2 WHERE id=$3`,
			number, nullableID(bankID), id)
	} else {
		_, err = tx.Exec(r.Context(), `
			UPDATE sales_receipts SET customer_id=$1, txn_date=$2, number=$3, payment_method=$4,
				deposit_to_account_id=$5, tax_code_id=$6, memo=$7, subtotal=$8, tax_amount=$9,
				total=$10, bank_transaction_id=$11 WHERE id=$12`,
			in.CustomerID, in.TxnDate, number, in.PaymentMethod, in.DepositToAccountID,
			in.TaxCodeID, in.Memo, subtotal, tax, total, nullableID(bankID), id)
	}
	if err != nil {
		dbError(w, err)
		return
	}

	if !creating {
		if err := reverseSaleCOGS(r.Context(), tx, saleCOGSDocSalesReceipt, id); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if _, err := tx.Exec(r.Context(), `DELETE FROM sales_receipt_lines WHERE sales_receipt_id=$1`, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	cogsLines, err := insertSalesReceiptLines(r.Context(), tx, id, lines)
	if err != nil {
		dbError(w, err)
		return
	}
	if err := postSaleCOGS(r.Context(), tx, saleCOGSDocSalesReceipt, id, in.TxnDate, number, cogsLines); err != nil {
		dbError(w, err)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	sr, err := h.getSalesReceipt(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	action := "update"
	if creating {
		action = "create"
	}
	h.audit(r.Context(), action, "sales_receipt", id, in.Memo)
	if creating {
		writeJSON(w, http.StatusCreated, sr)
	} else {
		writeJSON(w, http.StatusOK, sr)
	}
}

func (h *Handler) CreateSalesReceipt(w http.ResponseWriter, r *http.Request) {
	h.saveSalesReceipt(w, r, 0)
}

func (h *Handler) UpdateSalesReceipt(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	h.saveSalesReceipt(w, r, id)
}

func (h *Handler) DeleteSalesReceipt(w http.ResponseWriter, r *http.Request) {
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

	found, err := exists(r.Context(), tx, `SELECT EXISTS (SELECT 1 FROM sales_receipts WHERE id=$1)`, id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "sales receipt not found")
		return
	}
	if err := reverseSaleCOGS(r.Context(), tx, saleCOGSDocSalesReceipt, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var bankID int64
	if err := tx.QueryRow(r.Context(), `
		SELECT COALESCE(bank_transaction_id,0) FROM sales_receipts WHERE id=$1`, id,
	).Scan(&bankID); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if bankID > 0 {
		if _, err := tx.Exec(r.Context(), `DELETE FROM bank_transactions WHERE id=$1`, bankID); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}
	if _, err := tx.Exec(r.Context(), `DELETE FROM sales_receipt_lines WHERE sales_receipt_id=$1`, id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if _, err := tx.Exec(r.Context(), `DELETE FROM sales_receipts WHERE id=$1`, id); err != nil {
		dbError(w, err)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	h.audit(r.Context(), "delete", "sales_receipt", id, "")
	writeJSON(w, http.StatusOK, map[string]bool{"success": true})
}
