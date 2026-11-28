# Architecture

## Stack

- **Backend** — Go, `chi` router, `pgx` PostgreSQL driver. Code lives in `backend/internal/`: `config`, `db`, `auth`, `models`, `handlers`, `router`.
- **Frontend** — Vue 3 + Vite with `vue-router`. Screens live in `frontend/src/views/` and share `QbdWindow`, `QbdDialog`, and `NavIcon` components. There are no UI component-library dependencies.
- **Database** — PostgreSQL. Schema changes are numbered SQL files embedded with `go:embed` and applied once, in filename order, by `backend/migrations/embed.go`.
- **Web server** — Caddy serves the built frontend and proxies `/api` to the Go service.

## Database and migrations

`001_init.sql` through `010_pay_sales_tax_vendor_credits.sql` and `011_receive_payments.sql` are applied once and recorded in `schema_migrations`. Never edit an already-applied migration. Add a new numbered file instead and keep every statement idempotent (`IF NOT EXISTS`, guarded inserts) so it works on both fresh and existing databases.

Core tables include `accounts`, `customers`, `vendors`, `items`, `invoices`, `payments`, `customer_payments`, `payment_applications`, `bills`, `expenses`, `bank_accounts`, `bank_transactions`, `sales_receipts`, `credit_memos`, `vendor_credits`, `journal_entries`, `inventory_transactions`, and payroll/banking feed tables.

## Authentication and authorization

`POST /api/auth/login` returns an HMAC-signed bearer token. Every request except health and login reloads the user from the database and checks `token_version`, so password changes and role changes invalidate old tokens. Passwords are stored as bcrypt hashes. The frontend stores the token in `fossboooks-token` and the user record in `fossboooks-user`.

Middleware enforces roles: `readonly` can only issue GET requests, while `bookkeeper` may change business data but not users, company settings, or the audit log.

## Accounting model

Reports use a shared, derived SQL ledger (`ledgerSQL` in `backend/internal/handlers/reports.go`) that combines invoices, payments, customer-payment applications, expenses, bank transactions, sales receipts, credit memos, sales tax payments, inventory COGS journal entries, and manual journal entries. General Ledger, Trial Balance, Balance Sheet, and related reports read from it.

Sale-based COGS is posted when tracked products are sold on invoices or sales receipts: the app decrements quantity on hand, writes a `sale` inventory transaction, and posts a balanced journal entry debiting `5000 Cost of Goods Sold` and crediting the item's inventory account. Reversing or editing the source document reverses the posting.

Receive Payments uses a header (`customer_payments`) plus application rows (`payment_applications`). Cash is debited once per header and Accounts Receivable is credited once per application; voiding a payment reverses the invoice balances and suppresses both ledger sides. Legacy single-invoice `payments` rows remain supported for compatibility.

## Known limitations

The ledger is "double-entry-ish" rather than a strict GAAP posting engine. Inventory valuation is cost-based, not FIFO or average. Bank feeds are staged OFX/CSV imports rather than live bank aggregation. Multi-company, tax filing forms, and printable/email document delivery are not implemented.
