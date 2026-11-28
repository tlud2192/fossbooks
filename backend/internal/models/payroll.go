package models

import "time"

// ---------- Payroll ----------

// PayrollEmployee is a person on the payroll. Rate is the annual salary for
// salary employees and the hourly rate for hourly employees.
type PayrollEmployee struct {
	ID             int64     `json:"id"`
	EmployeeNumber string    `json:"employee_number"`
	FullName       string    `json:"full_name"`
	Title          string    `json:"title"`
	Email          string    `json:"email"`
	Phone          string    `json:"phone"`
	Address        string    `json:"address"`
	PayType        string    `json:"pay_type"` // salary or hourly
	Rate           float64   `json:"rate"`
	PayFrequency   string    `json:"pay_frequency"` // weekly, biweekly, semimonthly, monthly
	HireDate       string    `json:"hire_date"`
	Active         bool      `json:"active"`
	CreatedAt      time.Time `json:"created_at"`
}

// PaycheckLine is an earning, tax or deduction line on a paycheck.
type PaycheckLine struct {
	ID                 int64   `json:"id"`
	PaycheckID         int64   `json:"paycheck_id"`
	Kind               string  `json:"kind"` // earning, tax or deduction
	Name               string  `json:"name"`
	Hours              float64 `json:"hours"`
	Rate               float64 `json:"rate"`
	Amount             float64 `json:"amount"`
	LiabilityAccountID *int64  `json:"liability_account_id"`
}

// Paycheck carries its lines so a single GET can render the full document.
type Paycheck struct {
	ID             int64          `json:"id"`
	EmployeeID     int64          `json:"employee_id"`
	EmployeeName   string         `json:"employee_name"`
	PayPeriodStart string         `json:"pay_period_start"`
	PayPeriodEnd   string         `json:"pay_period_end"`
	CheckDate      string         `json:"check_date"`
	Number         string         `json:"number"`
	Gross          float64        `json:"gross"`
	Taxes          float64        `json:"taxes"`
	Deductions     float64        `json:"deductions"`
	Net            float64        `json:"net"`
	Status         string         `json:"status"` // draft or paid
	Memo           string         `json:"memo"`
	Lines          []PaycheckLine `json:"lines"`
	CreatedAt      time.Time      `json:"created_at"`
}

// PayrollSettings is the single-row (id=1) withholding configuration. Rates
// are fractions (0.10 = 10%) while additional_withholding is a dollar amount.
type PayrollSettings struct {
	ID                    int64     `json:"id"`
	FederalRate           float64   `json:"federal_rate"`
	StateRate             float64   `json:"state_rate"`
	SocialSecurityRate    float64   `json:"social_security_rate"`
	MedicareRate          float64   `json:"medicare_rate"`
	AdditionalWithholding float64   `json:"additional_withholding"`
	LiabilityAccountID    *int64    `json:"liability_account_id"`
	CreatedAt             time.Time `json:"created_at"`
}

// ---------- Payroll reports ----------

type PayrollSummaryRow struct {
	EmployeeID   int64   `json:"employee_id"`
	EmployeeName string  `json:"employee_name"`
	Gross        float64 `json:"gross"`
	Taxes        float64 `json:"taxes"`
	Deductions   float64 `json:"deductions"`
	Net          float64 `json:"net"`
	CheckCount   int     `json:"check_count"`
}

type PayrollSummaryTotals struct {
	Gross      float64 `json:"gross"`
	Taxes      float64 `json:"taxes"`
	Deductions float64 `json:"deductions"`
	Net        float64 `json:"net"`
	CheckCount int     `json:"check_count"`
}

type PayrollSummaryReport struct {
	From   string               `json:"from"`
	To     string               `json:"to"`
	Rows   []PayrollSummaryRow  `json:"rows"`
	Totals PayrollSummaryTotals `json:"totals"`
}

type PayrollTaxRow struct {
	Name   string  `json:"name"`
	Amount float64 `json:"amount"`
}

type PayrollTaxTotals struct {
	Amount float64 `json:"amount"`
}

type PayrollTaxesReport struct {
	From   string           `json:"from"`
	To     string           `json:"to"`
	Rows   []PayrollTaxRow  `json:"rows"`
	Totals PayrollTaxTotals `json:"totals"`
}

// ---------- Bank feeds ----------

type BankFeed struct {
	ID            int64      `json:"id"`
	Name          string     `json:"name"`
	Institution   string     `json:"institution"`
	BankAccountID *int64     `json:"bank_account_id"`
	AccountMask   string     `json:"account_mask"`
	Status        string     `json:"status"` // connected or disconnected
	LastSyncAt    *time.Time `json:"last_sync_at"`
	CreatedAt     time.Time  `json:"created_at"`
}

// BankFeedTransaction is a staged download awaiting add, match or ignore.
type BankFeedTransaction struct {
	ID                int64     `json:"id"`
	BankFeedID        int64     `json:"bank_feed_id"`
	ExternalID        string    `json:"external_id"`
	Date              string    `json:"date"`
	Payee             string    `json:"payee"`
	Memo              string    `json:"memo"`
	Amount            float64   `json:"amount"`
	Type              string    `json:"type"`
	Status            string    `json:"status"` // new, added, matched or ignored
	BankTransactionID *int64    `json:"bank_transaction_id"`
	CreatedAt         time.Time `json:"created_at"`
}
