package models

import (
	"encoding/json"
	"time"
)

type Account struct {
	ID          int64     `json:"id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Type        string    `json:"type"` // asset, liability, equity, income, expense
	ParentID    *int64    `json:"parent_id"`
	Description string    `json:"description"`
	Active      bool      `json:"active"`
	CreatedAt   time.Time `json:"created_at"`
}

type Customer struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	CompanyName string    `json:"company_name"`
	Email       string    `json:"email"`
	Phone       string    `json:"phone"`
	Address     string    `json:"address"`
	City        string    `json:"city"`
	State       string    `json:"state"`
	Zip         string    `json:"zip"`
	Balance     float64   `json:"balance"`
	CreatedAt   time.Time `json:"created_at"`
}

type Vendor struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	CompanyName string    `json:"company_name"`
	Email       string    `json:"email"`
	Phone       string    `json:"phone"`
	Address     string    `json:"address"`
	City        string    `json:"city"`
	State       string    `json:"state"`
	Zip         string    `json:"zip"`
	Balance     float64   `json:"balance"`
	CreatedAt   time.Time `json:"created_at"`
}

type Item struct {
	ID                   int64     `json:"id"`
	Name                 string    `json:"name"`
	Type                 string    `json:"type"` // service or product
	Description          string    `json:"description"`
	Price                float64   `json:"price"`
	IncomeAccountID      *int64    `json:"income_account_id"`
	Active               bool      `json:"active"`
	SKU                  string    `json:"sku"`
	TrackInventory       bool      `json:"track_inventory"`
	QuantityOnHand       float64   `json:"quantity_on_hand"`
	ReorderPoint         float64   `json:"reorder_point"`
	Cost                 float64   `json:"cost"`
	InventoryAccountID   *int64    `json:"inventory_account_id"`
	PreferredVendorID    *int64    `json:"preferred_vendor_id"`
	InventoryAccountName string    `json:"inventory_account_name"`
	PreferredVendorName  string    `json:"preferred_vendor_name"`
	CreatedAt            time.Time `json:"created_at"`
}

type InvoiceItem struct {
	ID          int64   `json:"id"`
	InvoiceID   int64   `json:"invoice_id"`
	ItemID      *int64  `json:"item_id"`
	ItemName    string  `json:"item_name"`
	Description string  `json:"description"`
	Quantity    float64 `json:"quantity"`
	UnitPrice   float64 `json:"unit_price"`
	Amount      float64 `json:"amount"`
}

type Invoice struct {
	ID           int64         `json:"id"`
	CustomerID   int64         `json:"customer_id"`
	CustomerName string        `json:"customer_name"`
	IssueDate    string        `json:"issue_date"`
	DueDate      string        `json:"due_date"`
	Status       string        `json:"status"` // draft, sent, paid, overdue
	Memo         string        `json:"memo"`
	Total        float64       `json:"total"` // pre-tax sum of line items
	TaxCodeID    *int64        `json:"tax_code_id"`
	TaxCodeName  string        `json:"tax_code_name"`
	TaxRate      float64       `json:"tax_rate"`
	TaxAmount    float64       `json:"tax_amount"`
	TotalWithTax float64       `json:"total_with_tax"`
	AmountPaid   float64       `json:"amount_paid"`
	Balance      float64       `json:"balance"`
	Items        []InvoiceItem `json:"items"`
	CreatedAt    time.Time     `json:"created_at"`
}

type Expense struct {
	ID            int64     `json:"id"`
	AccountID     *int64    `json:"account_id"`
	AccountName   string    `json:"account_name"`
	VendorID      *int64    `json:"vendor_id"`
	Vendor        string    `json:"vendor"`
	Description   string    `json:"description"`
	Amount        float64   `json:"amount"`
	ExpenseDate   string    `json:"expense_date"`
	PaymentMethod string    `json:"payment_method"`
	CreatedAt     time.Time `json:"created_at"`
}

type Payment struct {
	ID         int64     `json:"id"`
	CustomerID int64     `json:"customer_id"`
	InvoiceID  int64     `json:"invoice_id"`
	Date       string    `json:"date"`
	Amount     float64   `json:"amount"`
	Method     string    `json:"method"`
	Memo       string    `json:"memo"`
	CreatedAt  time.Time `json:"created_at"`
}

// PaymentApplication links a customer payment to one invoice it pays.
type PaymentApplication struct {
	ID          int64     `json:"id"`
	PaymentID   int64     `json:"payment_id"`
	InvoiceID   int64     `json:"invoice_id"`
	Amount      float64   `json:"amount"`
	AppliedDate string    `json:"applied_date"`
	CreatedAt   time.Time `json:"created_at"`
}

// CustomerPayment is a single receipt that can be split across invoices.
type CustomerPayment struct {
	ID           int64                `json:"id"`
	CustomerID   int64                `json:"customer_id"`
	CustomerName string               `json:"customer_name"`
	TxnDate      string               `json:"txn_date"`
	Amount       float64              `json:"amount"`
	Method       string               `json:"method"`
	Memo         string               `json:"memo"`
	Voided       bool                 `json:"voided"`
	Applications []PaymentApplication `json:"applications"`
	CreatedAt    time.Time            `json:"created_at"`
}

type BankAccount struct {
	ID             int64     `json:"id"`
	Name           string    `json:"name"`
	AccountNumber  string    `json:"account_number"`
	BankName       string    `json:"bank_name"`
	Type           string    `json:"type"`
	OpeningBalance float64   `json:"opening_balance"`
	CurrentBalance float64   `json:"current_balance"`
	CashAccountID  *int64    `json:"cash_account_id"`
	CreatedAt      time.Time `json:"created_at"`
}

type BankTransaction struct {
	ID             int64     `json:"id"`
	BankAccountID  int64     `json:"bank_account_id"`
	Date           string    `json:"date"`
	Type           string    `json:"type"` // deposit, check, transfer, adjustment
	Payee          string    `json:"payee"`
	Memo           string    `json:"memo"`
	Amount         float64   `json:"amount"`
	AccountID      *int64    `json:"account_id"`
	CheckNumber    string    `json:"check_number"`
	TransferPairID *int64    `json:"transfer_pair_id"`
	Cleared        bool      `json:"cleared"`
	CreatedAt      time.Time `json:"created_at"`
}

type Company struct {
	ID              int64     `json:"id"`
	Name            string    `json:"name"`
	Address         string    `json:"address"`
	City            string    `json:"city"`
	State           string    `json:"state"`
	Zip             string    `json:"zip"`
	Phone           string    `json:"phone"`
	Email           string    `json:"email"`
	FiscalYearStart string    `json:"fiscal_year_start"`
	CreatedAt       time.Time `json:"created_at"`
}

// LedgerEntry is a generic account activity row used by account registers and
// the general ledger.
type LedgerEntry struct {
	ID          int64   `json:"id,omitempty"`
	Date        string  `json:"date"`
	Account     string  `json:"account,omitempty"`
	Type        string  `json:"type"`
	Description string  `json:"description"`
	Debit       float64 `json:"debit"`
	Credit      float64 `json:"credit"`
	Balance     float64 `json:"balance"`
}

type CustomerTransaction struct {
	ID          int64   `json:"id"`
	Date        string  `json:"date"`
	Type        string  `json:"type"`
	Description string  `json:"description"`
	Amount      float64 `json:"amount"`
	Balance     float64 `json:"balance"`
}

type CustomerDetail struct {
	Customer
	Invoices            []Invoice             `json:"invoices"`
	Payments            []Payment             `json:"payments"`
	Transactions        []CustomerTransaction `json:"transactions"`
	CustomerPayments    []CustomerPayment     `json:"customer_payments"`
	PaymentApplications []PaymentApplication  `json:"payment_applications"`
}

type VendorDetail struct {
	Vendor
	Expenses     []Expense     `json:"expenses"`
	Bills        []Bill        `json:"bills"`
	BillPayments []BillPayment `json:"bill_payments"`
}

type SummaryReport struct {
	InvoiceCount       int64   `json:"invoice_count"`
	InvoiceTotal       float64 `json:"invoice_total"`
	ExpenseCount       int64   `json:"expense_count"`
	ExpenseTotal       float64 `json:"expense_total"`
	Net                float64 `json:"net"`
	CashBalance        float64 `json:"cash_balance"`
	AccountsReceivable float64 `json:"accounts_receivable"`
	AccountsPayable    float64 `json:"accounts_payable"`
}

type ReportLine struct {
	AccountID   int64   `json:"account_id"`
	AccountName string  `json:"account_name"`
	Amount      float64 `json:"amount"`
}

type ProfitAndLossReport struct {
	From          string       `json:"from"`
	To            string       `json:"to"`
	Income        []ReportLine `json:"income"`
	TotalIncome   float64      `json:"total_income"`
	Expenses      []ReportLine `json:"expenses"`
	TotalExpenses float64      `json:"total_expenses"`
	NetIncome     float64      `json:"net_income"`
}

type BalanceSheetLine struct {
	AccountID   int64   `json:"account_id"`
	Code        string  `json:"code"`
	Account     string  `json:"account"`
	AccountName string  `json:"account_name"`
	Amount      float64 `json:"amount"`
}

type BalanceSheetReport struct {
	AsOf                      string             `json:"as_of"`
	Assets                    []BalanceSheetLine `json:"assets"`
	TotalAssets               float64            `json:"total_assets"`
	Liabilities               []BalanceSheetLine `json:"liabilities"`
	TotalLiabilities          float64            `json:"total_liabilities"`
	Equity                    []BalanceSheetLine `json:"equity"`
	TotalEquity               float64            `json:"total_equity"`
	TotalLiabilitiesAndEquity float64            `json:"total_liabilities_and_equity"`
}

type GeneralLedgerRow struct {
	Date        string  `json:"date"`
	Account     string  `json:"account"`
	Type        string  `json:"type"`
	Description string  `json:"description"`
	Debit       float64 `json:"debit"`
	Credit      float64 `json:"credit"`
	Balance     float64 `json:"balance"`
}

type GeneralLedgerReport struct {
	From string             `json:"from"`
	To   string             `json:"to"`
	Rows []GeneralLedgerRow `json:"rows"`
}

type TrialBalanceRow struct {
	AccountID int64   `json:"account_id"`
	Code      string  `json:"code"`
	Account   string  `json:"account"`
	Type      string  `json:"type"`
	Debit     float64 `json:"debit"`
	Credit    float64 `json:"credit"`
}

type TrialBalanceReport struct {
	AsOf        string            `json:"as_of"`
	Rows        []TrialBalanceRow `json:"rows"`
	TotalDebit  float64           `json:"total_debit"`
	TotalCredit float64           `json:"total_credit"`
}

type ARAgingRow struct {
	CustomerID int64   `json:"customer_id"`
	Customer   string  `json:"customer"`
	Current    float64 `json:"current"`
	Days30     float64 `json:"days_30"`
	Days60     float64 `json:"days_60"`
	Days90     float64 `json:"days_90"`
	Over90     float64 `json:"over_90"`
	Total      float64 `json:"total"`
}

type ARAgingTotals struct {
	Current float64 `json:"current"`
	Days30  float64 `json:"days_30"`
	Days60  float64 `json:"days_60"`
	Days90  float64 `json:"days_90"`
	Over90  float64 `json:"over_90"`
	Total   float64 `json:"total"`
}

type ARAgingReport struct {
	AsOf   string        `json:"as_of"`
	Rows   []ARAgingRow  `json:"rows"`
	Totals ARAgingTotals `json:"totals"`
}

// ---------- Estimates ----------

type EstimateItem struct {
	ID          int64   `json:"id"`
	EstimateID  int64   `json:"estimate_id"`
	ItemID      *int64  `json:"item_id"`
	ItemName    string  `json:"item_name"`
	Description string  `json:"description"`
	Quantity    float64 `json:"quantity"`
	UnitPrice   float64 `json:"unit_price"`
	Amount      float64 `json:"amount"`
}

type Estimate struct {
	ID             int64          `json:"id"`
	CustomerID     int64          `json:"customer_id"`
	CustomerName   string         `json:"customer_name"`
	EstimateDate   string         `json:"estimate_date"`
	ExpirationDate string         `json:"expiration_date"`
	Status         string         `json:"status"` // draft, sent, accepted, rejected, converted
	Memo           string         `json:"memo"`
	Message        string         `json:"message"`
	Total          float64        `json:"total"`
	Items          []EstimateItem `json:"items"`
	CreatedAt      time.Time      `json:"created_at"`
}

// ---------- Purchase orders ----------

type PurchaseOrderItem struct {
	ID              int64   `json:"id"`
	PurchaseOrderID int64   `json:"purchase_order_id"`
	ItemID          *int64  `json:"item_id"`
	ItemName        string  `json:"item_name"`
	Description     string  `json:"description"`
	Quantity        float64 `json:"quantity"`
	UnitPrice       float64 `json:"unit_price"`
	Amount          float64 `json:"amount"`
}

type PurchaseOrder struct {
	ID           int64               `json:"id"`
	VendorID     int64               `json:"vendor_id"`
	VendorName   string              `json:"vendor_name"`
	PODate       string              `json:"po_date"`
	ExpectedDate string              `json:"expected_date"`
	Status       string              `json:"status"` // draft, sent, received, closed
	Memo         string              `json:"memo"`
	Total        float64             `json:"total"`
	Items        []PurchaseOrderItem `json:"items"`
	CreatedAt    time.Time           `json:"created_at"`
}

// ---------- Bills ----------

type BillItem struct {
	ID               int64   `json:"id"`
	BillID           int64   `json:"bill_id"`
	ItemID           *int64  `json:"item_id"`
	ItemName         string  `json:"item_name"`
	Description      string  `json:"description"`
	Quantity         float64 `json:"quantity"`
	UnitPrice        float64 `json:"unit_price"`
	Amount           float64 `json:"amount"`
	ExpenseAccountID *int64  `json:"expense_account_id"`
	AccountName      string  `json:"account_name"`
	AccountCode      string  `json:"account_code"`
}

type Bill struct {
	ID         int64      `json:"id"`
	VendorID   int64      `json:"vendor_id"`
	VendorName string     `json:"vendor_name"`
	BillDate   string     `json:"bill_date"`
	DueDate    string     `json:"due_date"`
	Status     string     `json:"status"` // draft, open, paid, overdue
	Memo       string     `json:"memo"`
	Total      float64    `json:"total"`
	AmountPaid float64    `json:"amount_paid"`
	Balance    float64    `json:"balance"`
	Items      []BillItem `json:"items"`
	CreatedAt  time.Time  `json:"created_at"`
}

type BillPayment struct {
	ID         int64     `json:"id"`
	VendorID   int64     `json:"vendor_id"`
	VendorName string    `json:"vendor_name"`
	BillID     int64     `json:"bill_id"`
	Date       string    `json:"date"`
	Amount     float64   `json:"amount"`
	Method     string    `json:"method"`
	Memo       string    `json:"memo"`
	CreatedAt  time.Time `json:"created_at"`
}

// ---------- Inventory ----------

type InventoryTransaction struct {
	ID        int64     `json:"id"`
	ItemID    int64     `json:"item_id"`
	ItemName  string    `json:"item_name"`
	Date      string    `json:"date"`
	Type      string    `json:"type"` // receipt, sale, adjustment
	Quantity  float64   `json:"quantity"`
	UnitCost  float64   `json:"unit_cost"`
	Reference string    `json:"reference"`
	Memo      string    `json:"memo"`
	CreatedAt time.Time `json:"created_at"`
}

type InventoryValuationRow struct {
	ItemID     int64   `json:"item_id"`
	ItemName   string  `json:"item_name"`
	SKU        string  `json:"sku"`
	Quantity   float64 `json:"quantity"`
	Cost       float64 `json:"cost"`
	TotalValue float64 `json:"total_value"`
}

type InventoryValuationReport struct {
	Rows  []InventoryValuationRow `json:"rows"`
	Total float64                 `json:"total"`
}

// ---------- Tax codes ----------

type TaxCode struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Rate        float64   `json:"rate"`
	Description string    `json:"description"`
	Active      bool      `json:"active"`
	CreatedAt   time.Time `json:"created_at"`
}

// ---------- Time tracking ----------

type TimeEntry struct {
	ID           int64     `json:"id"`
	CustomerID   int64     `json:"customer_id"`
	CustomerName string    `json:"customer_name"`
	ItemID       *int64    `json:"item_id"`
	ItemName     string    `json:"item_name"`
	Employee     string    `json:"employee"`
	Date         string    `json:"date"`
	Hours        float64   `json:"hours"`
	Rate         float64   `json:"rate"`
	Amount       float64   `json:"amount"`
	Billable     bool      `json:"billable"`
	Invoiced     bool      `json:"invoiced"`
	Description  string    `json:"description"`
	CreatedAt    time.Time `json:"created_at"`
}

// ---------- Budgets ----------

type Budget struct {
	ID          int64     `json:"id"`
	Year        int       `json:"year"`
	Month       int       `json:"month"`
	AccountID   int64     `json:"account_id"`
	AccountName string    `json:"account_name"`
	AccountCode string    `json:"account_code"`
	Amount      float64   `json:"amount"`
	CreatedAt   time.Time `json:"created_at"`
}

// ---------- Recurring templates ----------

type RecurringTemplate struct {
	ID        int64           `json:"id"`
	Kind      string          `json:"kind"`
	Payload   json.RawMessage `json:"payload"`
	Frequency string          `json:"frequency"`
	NextDate  string          `json:"next_date"`
	Active    bool            `json:"active"`
	LastRunAt *time.Time      `json:"last_run_at"`
	CreatedAt time.Time       `json:"created_at"`
}

// ---------- Users and audit ----------

type User struct {
	ID        int64     `json:"id"`
	Username  string    `json:"username"`
	FullName  string    `json:"full_name"`
	Role      string    `json:"role"` // admin, bookkeeper, readonly
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"created_at"`
}

type AuditLog struct {
	ID        int64     `json:"id"`
	UserID    *int64    `json:"user_id"`
	Action    string    `json:"action"`
	Entity    string    `json:"entity"`
	EntityID  *int64    `json:"entity_id"`
	Detail    string    `json:"detail"`
	CreatedAt time.Time `json:"created_at"`
}

// ---------- Additional reports ----------

type APAgingRow struct {
	VendorID int64   `json:"vendor_id"`
	Vendor   string  `json:"vendor"`
	Current  float64 `json:"current"`
	Days30   float64 `json:"days_30"`
	Days60   float64 `json:"days_60"`
	Days90   float64 `json:"days_90"`
	Over90   float64 `json:"over_90"`
	Total    float64 `json:"total"`
}

type APAgingTotals struct {
	Current float64 `json:"current"`
	Days30  float64 `json:"days_30"`
	Days60  float64 `json:"days_60"`
	Days90  float64 `json:"days_90"`
	Over90  float64 `json:"over_90"`
	Total   float64 `json:"total"`
}

type APAgingReport struct {
	AsOf   string        `json:"as_of"`
	Rows   []APAgingRow  `json:"rows"`
	Totals APAgingTotals `json:"totals"`
}

type SalesByCustomerRow struct {
	CustomerID int64   `json:"customer_id"`
	Customer   string  `json:"customer"`
	Amount     float64 `json:"amount"`
}

type SalesByCustomerReport struct {
	From  string               `json:"from"`
	To    string               `json:"to"`
	Rows  []SalesByCustomerRow `json:"rows"`
	Total float64              `json:"total"`
}

type SalesByItemRow struct {
	ItemID   int64   `json:"item_id"`
	Item     string  `json:"item"`
	Quantity float64 `json:"quantity"`
	Amount   float64 `json:"amount"`
}

type SalesByItemReport struct {
	From  string           `json:"from"`
	To    string           `json:"to"`
	Rows  []SalesByItemRow `json:"rows"`
	Total float64          `json:"total"`
}

type PurchasesByVendorRow struct {
	VendorID int64   `json:"vendor_id"`
	Vendor   string  `json:"vendor"`
	Amount   float64 `json:"amount"`
}

type PurchasesByVendorReport struct {
	From  string                 `json:"from"`
	To    string                 `json:"to"`
	Rows  []PurchasesByVendorRow `json:"rows"`
	Total float64                `json:"total"`
}

type BudgetVsActualRow struct {
	AccountID int64   `json:"account_id"`
	Code      string  `json:"code"`
	Account   string  `json:"account"`
	Month     int     `json:"month"`
	Budget    float64 `json:"budget"`
	Actual    float64 `json:"actual"`
	Variance  float64 `json:"variance"`
}

type BudgetVsActualReport struct {
	Year          int                 `json:"year"`
	Rows          []BudgetVsActualRow `json:"rows"`
	TotalBudget   float64             `json:"total_budget"`
	TotalActual   float64             `json:"total_actual"`
	TotalVariance float64             `json:"total_variance"`
}

type SalesTaxRow struct {
	TaxCodeID      int64   `json:"tax_code_id"`
	TaxCode        string  `json:"tax_code"`
	Rate           float64 `json:"rate"`
	TaxableAmount  float64 `json:"taxable_amount"`
	TaxAmount      float64 `json:"tax_amount"`
	PaymentsAmount float64 `json:"payments_amount"`
	NetTax         float64 `json:"net_tax"`
}

type SalesTaxReport struct {
	From          string        `json:"from"`
	To            string        `json:"to"`
	Rows          []SalesTaxRow `json:"rows"`
	TotalTaxable  float64       `json:"total_taxable"`
	TotalTax      float64       `json:"total_tax"`
	TotalPayments float64       `json:"total_payments"`
	TotalNetTax   float64       `json:"total_net_tax"`
}

type CashFlowReport struct {
	From             string  `json:"from"`
	To               string  `json:"to"`
	OperatingInflow  float64 `json:"operating_inflow"`
	OperatingOutflow float64 `json:"operating_outflow"`
	NetOperating     float64 `json:"net_operating"`
	Investing        float64 `json:"investing"`
	Financing        float64 `json:"financing"`
	NetChange        float64 `json:"net_change"`
	BeginningCash    float64 `json:"beginning_cash"`
	EndingCash       float64 `json:"ending_cash"`
}
