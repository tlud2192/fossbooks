package models

import "time"

// ---------- Vendor credits ----------

type VendorCreditLine struct {
	ID                 int64     `json:"id"`
	VendorCreditID     int64     `json:"vendor_credit_id"`
	ItemID             *int64    `json:"item_id"`
	ItemName           string    `json:"item_name"`
	Description        string    `json:"description"`
	Quantity           float64   `json:"quantity"`
	Rate               float64   `json:"rate"`
	Amount             float64   `json:"amount"`
	ExpenseAccountID   *int64    `json:"expense_account_id"`
	ExpenseAccountName string    `json:"expense_account_name"`
	CreatedAt          time.Time `json:"created_at"`
}

type VendorCreditApplication struct {
	ID             int64     `json:"id"`
	VendorCreditID int64     `json:"vendor_credit_id"`
	BillID         int64     `json:"bill_id"`
	BillNumber     string    `json:"bill_number"`
	Amount         float64   `json:"amount"`
	AppliedDate    string    `json:"applied_date"`
	CreatedAt      time.Time `json:"created_at"`
}

type VendorCredit struct {
	ID              int64                     `json:"id"`
	VendorID        int64                     `json:"vendor_id"`
	VendorName      string                    `json:"vendor_name"`
	TxnDate         string                    `json:"txn_date"`
	Number          string                    `json:"number"`
	Memo            string                    `json:"memo"`
	Subtotal        float64                   `json:"subtotal"`
	TaxAmount       float64                   `json:"tax_amount"`
	Total           float64                   `json:"total"`
	AppliedAmount   float64                   `json:"applied_amount"`
	RemainingAmount float64                   `json:"remaining_amount"`
	Lines           []VendorCreditLine        `json:"lines"`
	Applications    []VendorCreditApplication `json:"applications"`
	CreatedAt       time.Time                 `json:"created_at"`
}
