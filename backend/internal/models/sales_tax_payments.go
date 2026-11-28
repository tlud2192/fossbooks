package models

// SalesTaxPayment records a payment made against a tax code liability.
type SalesTaxPayment struct {
	ID                int64   `json:"id"`
	TaxCodeID         int64   `json:"tax_code_id"`
	TaxCodeName       string  `json:"tax_code_name"`
	Rate              float64 `json:"rate"`
	Date              string  `json:"date"`
	Amount            float64 `json:"amount"`
	Method            string  `json:"method"`
	CheckNumber       string  `json:"check_number"`
	Memo              string  `json:"memo"`
	BankTransactionID *int64  `json:"bank_transaction_id"`
	CreatedAt         string  `json:"created_at"`
}
