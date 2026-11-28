package models

import "time"

// ---------- Sales receipts ----------

type SalesReceiptLine struct {
	ID             int64     `json:"id"`
	SalesReceiptID int64     `json:"sales_receipt_id"`
	ItemID         *int64    `json:"item_id"`
	ItemName       string    `json:"item_name"`
	Description    string    `json:"description"`
	Quantity       float64   `json:"quantity"`
	Rate           float64   `json:"rate"`
	Amount         float64   `json:"amount"`
	TaxCodeID      *int64    `json:"tax_code_id"`
	TaxCodeName    string    `json:"tax_code_name"`
	TaxRate        float64   `json:"tax_rate"`
	CreatedAt      time.Time `json:"created_at"`
}

type SalesReceipt struct {
	ID                 int64              `json:"id"`
	CustomerID         int64              `json:"customer_id"`
	CustomerName       string             `json:"customer_name"`
	TxnDate            string             `json:"txn_date"`
	Number             string             `json:"number"`
	PaymentMethod      string             `json:"payment_method"`
	DepositToAccountID *int64             `json:"deposit_to_account_id"`
	BankTransactionID  *int64             `json:"bank_transaction_id"`
	TaxCodeID          *int64             `json:"tax_code_id"`
	Memo               string             `json:"memo"`
	Subtotal           float64            `json:"subtotal"`
	TaxAmount          float64            `json:"tax_amount"`
	Total              float64            `json:"total"`
	Lines              []SalesReceiptLine `json:"lines"`
	CreatedAt          time.Time          `json:"created_at"`
}

// ---------- Credit memos ----------

type CreditMemoLine struct {
	ID           int64     `json:"id"`
	CreditMemoID int64     `json:"credit_memo_id"`
	ItemID       *int64    `json:"item_id"`
	ItemName     string    `json:"item_name"`
	Description  string    `json:"description"`
	Quantity     float64   `json:"quantity"`
	Rate         float64   `json:"rate"`
	Amount       float64   `json:"amount"`
	TaxCodeID    *int64    `json:"tax_code_id"`
	TaxCodeName  string    `json:"tax_code_name"`
	TaxRate      float64   `json:"tax_rate"`
	CreatedAt    time.Time `json:"created_at"`
}

type CreditMemoApplication struct {
	ID           int64     `json:"id"`
	CreditMemoID int64     `json:"credit_memo_id"`
	InvoiceID    int64     `json:"invoice_id"`
	Amount       float64   `json:"amount"`
	AppliedDate  string    `json:"applied_date"`
	CreatedAt    time.Time `json:"created_at"`
}

type CreditMemo struct {
	ID            int64                   `json:"id"`
	CustomerID    int64                   `json:"customer_id"`
	CustomerName  string                  `json:"customer_name"`
	TxnDate       string                  `json:"txn_date"`
	Number        string                  `json:"number"`
	TaxCodeID     *int64                  `json:"tax_code_id"`
	Memo          string                  `json:"memo"`
	Subtotal      float64                 `json:"subtotal"`
	TaxAmount     float64                 `json:"tax_amount"`
	Total         float64                 `json:"total"`
	AppliedAmount float64                 `json:"applied_amount"`
	Lines         []CreditMemoLine        `json:"lines"`
	Applications  []CreditMemoApplication `json:"applications"`
	CreatedAt     time.Time               `json:"created_at"`
}

// ---------- Journal entries ----------

type JournalEntryLine struct {
	ID             int64     `json:"id"`
	JournalEntryID int64     `json:"journal_entry_id"`
	AccountID      int64     `json:"account_id"`
	AccountCode    string    `json:"account_code"`
	AccountName    string    `json:"account_name"`
	Debit          float64   `json:"debit"`
	Credit         float64   `json:"credit"`
	Memo           string    `json:"memo"`
	CreatedAt      time.Time `json:"created_at"`
}

type JournalEntry struct {
	ID        int64              `json:"id"`
	TxnDate   string             `json:"txn_date"`
	Number    string             `json:"number"`
	Memo      string             `json:"memo"`
	Total     float64            `json:"total"`
	Lines     []JournalEntryLine `json:"lines"`
	CreatedAt time.Time          `json:"created_at"`
}

// ---------- Reports ----------

type SalesReceiptsReportRow struct {
	CustomerID   int64   `json:"customer_id"`
	CustomerName string  `json:"customer_name"`
	Subtotal     float64 `json:"subtotal"`
	TaxAmount    float64 `json:"tax_amount"`
	Total        float64 `json:"total"`
	ReceiptCount int64   `json:"receipt_count"`
}

type SalesReceiptsReportTotals struct {
	Subtotal     float64 `json:"subtotal"`
	TaxAmount    float64 `json:"tax_amount"`
	Total        float64 `json:"total"`
	ReceiptCount int64   `json:"receipt_count"`
}

type SalesReceiptsReport struct {
	From   string                    `json:"from"`
	To     string                    `json:"to"`
	Rows   []SalesReceiptsReportRow  `json:"rows"`
	Totals SalesReceiptsReportTotals `json:"totals"`
}

type CreditMemosReportRow struct {
	CustomerID    int64   `json:"customer_id"`
	CustomerName  string  `json:"customer_name"`
	Subtotal      float64 `json:"subtotal"`
	TaxAmount     float64 `json:"tax_amount"`
	Total         float64 `json:"total"`
	AppliedAmount float64 `json:"applied_amount"`
	MemoCount     int64   `json:"memo_count"`
}

type CreditMemosReportTotals struct {
	Subtotal      float64 `json:"subtotal"`
	TaxAmount     float64 `json:"tax_amount"`
	Total         float64 `json:"total"`
	AppliedAmount float64 `json:"applied_amount"`
	MemoCount     int64   `json:"memo_count"`
}

type CreditMemosReport struct {
	From   string                  `json:"from"`
	To     string                  `json:"to"`
	Rows   []CreditMemosReportRow  `json:"rows"`
	Totals CreditMemosReportTotals `json:"totals"`
}

type GeneralJournalRow struct {
	ID          int64   `json:"id"`
	TxnDate     string  `json:"txn_date"`
	Number      string  `json:"number"`
	Memo        string  `json:"memo"`
	AccountCode string  `json:"account_code"`
	AccountName string  `json:"account_name"`
	Debit       float64 `json:"debit"`
	Credit      float64 `json:"credit"`
}

type GeneralJournalReportTotals struct {
	Debit  float64 `json:"debit"`
	Credit float64 `json:"credit"`
}

type GeneralJournalReport struct {
	From   string                     `json:"from"`
	To     string                     `json:"to"`
	Rows   []GeneralJournalRow        `json:"rows"`
	Totals GeneralJournalReportTotals `json:"totals"`
}
