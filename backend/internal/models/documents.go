package models

import "time"

// Attachment is metadata only: file bytes are served by the download handler
// and are deliberately never included in JSON responses.
type Attachment struct {
	ID           int64     `json:"id"`
	EntityType   string    `json:"entity_type"`
	EntityID     int64     `json:"entity_id"`
	FileName     string    `json:"file_name"`
	ContentType  string    `json:"content_type"`
	SizeBytes    int64     `json:"size_bytes"`
	UploadedBy   *int64    `json:"uploaded_by"`
	UploaderName string    `json:"uploader_name"`
	CreatedAt    time.Time `json:"created_at"`
}

// ReconciliationSummary compares the cleared ledger balance with the statement.
type ReconciliationSummary struct {
	OpeningBalance   float64 `json:"opening_balance"`
	ClearedBalance   float64 `json:"cleared_balance"`
	StatementBalance float64 `json:"statement_balance"`
	Difference       float64 `json:"difference"`
}

// ReconciliationTransaction is a bank transaction shown on a reconciliation.
type ReconciliationTransaction struct {
	ID               int64   `json:"id"`
	Date             string  `json:"date"`
	Type             string  `json:"type"`
	Payee            string  `json:"payee"`
	Memo             string  `json:"memo"`
	Amount           float64 `json:"amount"`
	Cleared          bool    `json:"cleared"`
	ReconciliationID *int64  `json:"reconciliation_id"`
}

// BankReconciliation carries its summary and account transactions so one GET
// can render the full reconciliation screen.
type BankReconciliation struct {
	ID              int64                       `json:"id"`
	BankAccountID   int64                       `json:"bank_account_id"`
	BankAccountName string                      `json:"bank_account_name"`
	StatementDate   string                      `json:"statement_date"`
	EndingBalance   float64                     `json:"ending_balance"`
	Status          string                      `json:"status"`
	Notes           string                      `json:"notes"`
	CreatedAt       time.Time                   `json:"created_at"`
	Summary         ReconciliationSummary       `json:"summary"`
	Transactions    []ReconciliationTransaction `json:"transactions"`
}

// ---------- Payroll filing reports ----------

type PayrollFilingRow struct {
	Month                  string  `json:"month"`
	Gross                  float64 `json:"gross"`
	Federal                float64 `json:"federal"`
	State                  float64 `json:"state"`
	SocialSecurity         float64 `json:"social_security"`
	Medicare               float64 `json:"medicare"`
	Additional             float64 `json:"additional"`
	EmployerSocialSecurity float64 `json:"employer_social_security"`
	EmployerMedicare       float64 `json:"employer_medicare"`
	NetPay                 float64 `json:"net_pay"`
	CheckCount             int     `json:"check_count"`
}

type PayrollFilingTotals struct {
	Gross                  float64 `json:"gross"`
	Federal                float64 `json:"federal"`
	State                  float64 `json:"state"`
	SocialSecurity         float64 `json:"social_security"`
	Medicare               float64 `json:"medicare"`
	Additional             float64 `json:"additional"`
	EmployerSocialSecurity float64 `json:"employer_social_security"`
	EmployerMedicare       float64 `json:"employer_medicare"`
	NetPay                 float64 `json:"net_pay"`
	CheckCount             int     `json:"check_count"`
}

type PayrollFilingReport struct {
	From   string              `json:"from"`
	To     string              `json:"to"`
	Rows   []PayrollFilingRow  `json:"rows"`
	Totals PayrollFilingTotals `json:"totals"`
}

// ---------- Employee earnings report ----------

type EmployeeEarningsRow struct {
	EmployeeID   int64   `json:"employee_id"`
	EmployeeName string  `json:"employee_name"`
	Gross        float64 `json:"gross"`
	Taxes        float64 `json:"taxes"`
	Deductions   float64 `json:"deductions"`
	Net          float64 `json:"net"`
	CheckCount   int     `json:"check_count"`
}

type EmployeeEarningsTotals struct {
	Gross      float64 `json:"gross"`
	Taxes      float64 `json:"taxes"`
	Deductions float64 `json:"deductions"`
	Net        float64 `json:"net"`
	CheckCount int     `json:"check_count"`
}

type EmployeeEarningsReport struct {
	From   string                 `json:"from"`
	To     string                 `json:"to"`
	Rows   []EmployeeEarningsRow  `json:"rows"`
	Totals EmployeeEarningsTotals `json:"totals"`
}
