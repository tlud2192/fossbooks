package router

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tlud/fossboooks/backend/internal/config"
	"github.com/tlud/fossboooks/backend/internal/handlers"
)

func New(cfg config.Config, pool *pgxpool.Pool) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.RealIP, middleware.Logger, middleware.Recoverer)
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   []string{cfg.CORSOrigin},
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	h := handlers.New(pool, cfg)
	r.Use(h.AuthRequired)
	r.Use(h.RoleGuard)

	r.Get("/api/health", h.Health)
	r.Post("/api/auth/login", h.Login)
	r.Get("/api/auth/me", h.Me)
	r.Post("/api/auth/change-password", h.ChangePassword)

	r.Route("/api/accounts", func(r chi.Router) {
		r.Get("/", h.ListAccounts)
		r.Post("/", h.CreateAccount)
		r.Get("/{id}", h.GetAccount)
		r.Put("/{id}", h.UpdateAccount)
		r.Delete("/{id}", h.DeleteAccount)
		r.Get("/{id}/register", h.AccountRegister)
	})

	r.Route("/api/customers", func(r chi.Router) {
		r.Get("/", h.ListCustomers)
		r.Post("/", h.CreateCustomer)
		r.Get("/{id}", h.GetCustomer)
		r.Put("/{id}", h.UpdateCustomer)
		r.Delete("/{id}", h.DeleteCustomer)
		r.Get("/{id}/transactions", h.CustomerTransactions)
	})

	r.Route("/api/vendors", func(r chi.Router) {
		r.Get("/", h.ListVendors)
		r.Post("/", h.CreateVendor)
		r.Get("/{id}", h.GetVendor)
		r.Put("/{id}", h.UpdateVendor)
		r.Delete("/{id}", h.DeleteVendor)
	})

	r.Route("/api/items", func(r chi.Router) {
		r.Get("/", h.ListItems)
		r.Post("/", h.CreateItem)
		r.Get("/{id}", h.GetItem)
		r.Put("/{id}", h.UpdateItem)
		r.Delete("/{id}", h.DeleteItem)
	})

	r.Route("/api/invoices", func(r chi.Router) {
		r.Get("/", h.ListInvoices)
		r.Post("/", h.CreateInvoice)
		r.Get("/{id}", h.GetInvoice)
		r.Put("/{id}", h.UpdateInvoice)
		r.Delete("/{id}", h.DeleteInvoice)
	})

	r.Route("/api/estimates", func(r chi.Router) {
		r.Get("/", h.ListEstimates)
		r.Post("/", h.CreateEstimate)
		r.Get("/{id}", h.GetEstimate)
		r.Put("/{id}", h.UpdateEstimate)
		r.Delete("/{id}", h.DeleteEstimate)
		r.Post("/{id}/accept", h.AcceptEstimate)
		r.Post("/{id}/convert", h.ConvertEstimate)
	})

	r.Route("/api/purchase-orders", func(r chi.Router) {
		r.Get("/", h.ListPurchaseOrders)
		r.Post("/", h.CreatePurchaseOrder)
		r.Get("/{id}", h.GetPurchaseOrder)
		r.Put("/{id}", h.UpdatePurchaseOrder)
		r.Delete("/{id}", h.DeletePurchaseOrder)
		r.Post("/{id}/receive", h.ReceivePurchaseOrder)
	})

	r.Route("/api/bills", func(r chi.Router) {
		r.Get("/", h.ListBills)
		r.Post("/", h.CreateBill)
		r.Get("/{id}", h.GetBill)
		r.Put("/{id}", h.UpdateBill)
		r.Delete("/{id}", h.DeleteBill)
	})

	r.Route("/api/bill-payments", func(r chi.Router) {
		r.Get("/", h.ListBillPayments)
		r.Post("/", h.CreateBillPayment)
		r.Delete("/{id}", h.DeleteBillPayment)
	})

	r.Route("/api/vendor-credits", func(r chi.Router) {
		r.Get("/", h.ListVendorCredits)
		r.Post("/", h.CreateVendorCredit)
		r.Get("/{id}", h.GetVendorCredit)
		r.Put("/{id}", h.UpdateVendorCredit)
		r.Delete("/{id}", h.DeleteVendorCredit)
		r.Post("/{id}/apply", h.ApplyVendorCredit)
	})

	r.Route("/api/inventory", func(r chi.Router) {
		r.Get("/valuation", h.InventoryValuation)
		r.Get("/transactions", h.ListInventoryTransactions)
		r.Post("/adjustments", h.InventoryAdjustment)
	})

	r.Route("/api/tax-codes", func(r chi.Router) {
		r.Get("/", h.ListTaxCodes)
		r.Post("/", h.CreateTaxCode)
		r.Put("/{id}", h.UpdateTaxCode)
		r.Delete("/{id}", h.DeleteTaxCode)
	})

	r.Route("/api/sales-tax-payments", func(r chi.Router) {
		r.Get("/", h.ListSalesTaxPayments)
		r.Post("/", h.CreateSalesTaxPayment)
		r.Get("/{id}", h.GetSalesTaxPayment)
		r.Delete("/{id}", h.DeleteSalesTaxPayment)
	})

	r.Route("/api/time-entries", func(r chi.Router) {
		r.Get("/", h.ListTimeEntries)
		r.Post("/", h.CreateTimeEntry)
		r.Put("/{id}", h.UpdateTimeEntry)
		r.Delete("/{id}", h.DeleteTimeEntry)
		r.Post("/{id}/invoice", h.InvoiceTimeEntry)
	})

	r.Route("/api/budgets", func(r chi.Router) {
		r.Get("/", h.ListBudgets)
		r.Post("/", h.CreateBudget)
		r.Put("/{id}", h.UpdateBudget)
		r.Delete("/{id}", h.DeleteBudget)
	})

	r.Route("/api/recurring", func(r chi.Router) {
		r.Get("/", h.ListRecurring)
		r.Post("/", h.CreateRecurring)
		r.Put("/{id}", h.UpdateRecurring)
		r.Delete("/{id}", h.DeleteRecurring)
		r.Post("/{id}/run", h.RunRecurring)
	})

	r.Route("/api/users", func(r chi.Router) {
		r.Get("/", h.ListUsers)
		r.Post("/", h.CreateUser)
		r.Put("/{id}", h.UpdateUser)
		r.Delete("/{id}", h.DeleteUser)
		r.Put("/{id}/password", h.ResetUserPassword)
	})

	r.Route("/api/employees", func(r chi.Router) {
		r.Get("/", h.ListEmployees)
		r.Post("/", h.CreateEmployee)
		r.Get("/{id}", h.GetEmployee)
		r.Put("/{id}", h.UpdateEmployee)
		r.Delete("/{id}", h.DeleteEmployee)
	})

	r.Route("/api/payroll", func(r chi.Router) {
		r.Route("/paychecks", func(r chi.Router) {
			r.Get("/", h.ListPaychecks)
			r.Post("/", h.CreatePaycheck)
			r.Post("/from-time", h.CreatePaycheckFromTime)
			r.Get("/{id}", h.GetPaycheck)
			r.Put("/{id}", h.UpdatePaycheck)
			r.Delete("/{id}", h.DeletePaycheck)
			r.Post("/{id}/pay", h.PayPaycheck)
		})
		r.Get("/settings", h.GetPayrollSettings)
		r.Put("/settings", h.UpdatePayrollSettings)
	})

	r.Route("/api/bank-feeds", func(r chi.Router) {
		r.Get("/", h.ListBankFeeds)
		r.Post("/", h.CreateBankFeed)
		r.Get("/{id}", h.GetBankFeed)
		r.Put("/{id}", h.UpdateBankFeed)
		r.Delete("/{id}", h.DeleteBankFeed)
		r.Post("/{id}/download", h.DownloadBankFeed)
		r.Get("/{id}/transactions", h.ListBankFeedTransactions)
		r.Post("/transactions/{id}/add", h.AddBankFeedTransaction)
		r.Post("/transactions/{id}/match", h.MatchBankFeedTransaction)
		r.Post("/transactions/{id}/ignore", h.IgnoreBankFeedTransaction)
		r.Delete("/transactions/{id}", h.DeleteBankFeedTransaction)
	})

	r.Route("/api/attachments", func(r chi.Router) {
		r.Get("/", h.ListAttachments)
		r.Post("/", h.UploadAttachment)
		r.Get("/{id}", h.GetAttachment)
		r.Get("/{id}/download", h.DownloadAttachment)
		r.Delete("/{id}", h.DeleteAttachment)
	})

	r.Route("/api/reconciliations", func(r chi.Router) {
		r.Get("/", h.ListReconciliations)
		r.Post("/", h.CreateReconciliation)
		r.Get("/{id}", h.GetReconciliation)
		r.Put("/{id}", h.UpdateReconciliation)
		r.Delete("/{id}", h.DeleteReconciliation)
		r.Post("/{id}/clear", h.ClearReconciliationTransactions)
		r.Post("/{id}/unclear", h.UnclearReconciliationTransactions)
		r.Post("/{id}/complete", h.CompleteReconciliation)
	})

	r.Get("/api/audit-log", h.AuditLog)

	r.Route("/api/expenses", func(r chi.Router) {
		r.Get("/", h.ListExpenses)
		r.Post("/", h.CreateExpense)
		r.Get("/{id}", h.GetExpense)
		r.Put("/{id}", h.UpdateExpense)
		r.Delete("/{id}", h.DeleteExpense)
	})

	r.Route("/api/payments", func(r chi.Router) {
		r.Get("/", h.ListPayments)
		r.Post("/", h.CreatePayment)
		r.Get("/{id}", h.GetPayment)
		r.Delete("/{id}", h.DeletePayment)
	})

	r.Route("/api/customer-payments", func(r chi.Router) {
		r.Get("/", h.ListCustomerPayments)
		r.Post("/", h.CreateCustomerPayment)
		r.Get("/{id}", h.GetCustomerPayment)
		r.Put("/{id}", h.UpdateCustomerPayment)
		r.Delete("/{id}", h.DeleteCustomerPayment)
		r.Post("/{id}/void", h.VoidCustomerPayment)
	})

	r.Route("/api/bank-accounts", func(r chi.Router) {
		r.Get("/", h.ListBankAccounts)
		r.Post("/", h.CreateBankAccount)
		r.Get("/{id}", h.GetBankAccount)
		r.Put("/{id}", h.UpdateBankAccount)
		r.Delete("/{id}", h.DeleteBankAccount)
		r.Get("/{id}/transactions", h.BankAccountTransactions)
	})

	r.Route("/api/bank-transactions", func(r chi.Router) {
		r.Get("/", h.ListBankTransactions)
		r.Post("/", h.CreateBankTransaction)
		r.Get("/{id}", h.GetBankTransaction)
		r.Put("/{id}", h.UpdateBankTransaction)
		r.Delete("/{id}", h.DeleteBankTransaction)
	})

	r.Post("/api/bank-transfers", h.CreateBankTransfer)
	r.Post("/api/bank-checks", h.CreateBankCheck)

	r.Route("/api/company", func(r chi.Router) {
		r.Get("/", h.GetCompany)
		r.Put("/", h.UpdateCompany)
	})

	r.Route("/api/sales-receipts", func(r chi.Router) {
		r.Get("/", h.ListSalesReceipts)
		r.Post("/", h.CreateSalesReceipt)
		r.Get("/{id}", h.GetSalesReceipt)
		r.Put("/{id}", h.UpdateSalesReceipt)
		r.Delete("/{id}", h.DeleteSalesReceipt)
	})

	r.Route("/api/credit-memos", func(r chi.Router) {
		r.Get("/", h.ListCreditMemos)
		r.Post("/", h.CreateCreditMemo)
		r.Get("/{id}", h.GetCreditMemo)
		r.Put("/{id}", h.UpdateCreditMemo)
		r.Delete("/{id}", h.DeleteCreditMemo)
		r.Post("/{id}/apply", h.ApplyCreditMemo)
	})

	r.Route("/api/journal-entries", func(r chi.Router) {
		r.Get("/", h.ListJournalEntries)
		r.Post("/", h.CreateJournalEntry)
		r.Get("/{id}", h.GetJournalEntry)
		r.Put("/{id}", h.UpdateJournalEntry)
		r.Delete("/{id}", h.DeleteJournalEntry)
	})

	r.Get("/api/reports/summary", h.SummaryReport)
	r.Get("/api/reports/profit-and-loss", h.ProfitAndLoss)
	r.Get("/api/reports/balance-sheet", h.BalanceSheet)
	r.Get("/api/reports/general-ledger", h.GeneralLedger)
	r.Get("/api/reports/trial-balance", h.TrialBalance)
	r.Get("/api/reports/ar-aging", h.ARAging)
	r.Get("/api/reports/ap-aging", h.APAging)
	r.Get("/api/reports/sales-by-customer", h.SalesByCustomer)
	r.Get("/api/reports/sales-by-item", h.SalesByItem)
	r.Get("/api/reports/purchases-by-vendor", h.PurchasesByVendor)
	r.Get("/api/reports/budget-vs-actual", h.BudgetVsActual)
	r.Get("/api/reports/sales-tax-liability", h.SalesTaxLiability)
	r.Get("/api/reports/sales-receipts", h.SalesReceiptsReport)
	r.Get("/api/reports/credit-memos", h.CreditMemosReport)
	r.Get("/api/reports/general-journal", h.GeneralJournalReport)
	r.Get("/api/reports/cash-flow", h.CashFlow)
	r.Get("/api/reports/payroll-summary", h.PayrollSummaryReport)
	r.Get("/api/reports/payroll-taxes", h.PayrollTaxesReport)
	r.Get("/api/reports/payroll-filings", h.PayrollFilingsReport)
	r.Get("/api/reports/employee-earnings", h.EmployeeEarningsReport)

	return r
}
