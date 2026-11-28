# API reference

Base URL: `http://localhost:8080/api`. All endpoints except `/api/health` and `/api/auth/login` require `Authorization: Bearer <token>`.

Requests and responses use JSON. Validation errors return HTTP 400 with a plain-text or `{"error": "..."}` body; authorization failures return 403; missing records return 404. Successful writes normally return the created/updated object with 200 or 201, while deletes return `{"success": true}`.

## Authentication and company

| Method | Path | Notes |
| --- | --- | --- |
| GET | `/health` | Public health check |
| POST | `/auth/login` | `{username, password}` → `{token, user}` |
| GET | `/auth/me` | Current user |
| POST | `/auth/change-password` | `{current_password, new_password}` |
| GET/PUT | `/company` | Company profile and preferences |

## Lists and contacts

Most list resources support `GET /` and `POST /`, plus `GET /{id}`, `PUT /{id}`, and `DELETE /{id}` where the UI offers editing:

`/accounts`, `/customers`, `/vendors`, `/items`, `/tax-codes`, `/users`, `/employees`, `/attachments`, `/budgets`, `/recurring`. The audit log is available at `GET /audit-log`.

Customer and vendor detail endpoints (for example `/customers/{id}`) include related invoices, payments, bills, and transactions in addition to the contact fields.

## Sales

| Resource | Notes |
| --- | --- |
| `/invoices` | Lines via `items`; supports `/{id}`, estimate conversion, and time-entry invoicing |
| `/estimates` | Supports `/{id}` and `POST /{id}/convert` |
| `/sales-receipts` | Lines, payment method, deposit account; creates a linked bank deposit |
| `/credit-memos` | Lines and tax; `POST /{id}/apply` with `{invoice_id, amount}` |
| `/payments` | Legacy single-invoice payment (`invoice_id` required) |
| `/customer-payments` | Receive Payments header with multiple invoice applications; `POST /{id}/void` |
| `/time-entries` | `POST /{id}/invoice` turns tracked time into an invoice |

`POST /customer-payments` body:

```json
{
  "customer_id": 1,
  "txn_date": "2026-11-28",
  "amount": 150.00,
  "method": "Check",
  "memo": "Payment received",
  "applications": [
    { "invoice_id": 10, "amount": 100.00 },
    { "invoice_id": 11, "amount": 50.00 }
  ]
}
```

The sum of `applications` must equal `amount`. Invoices are locked during posting, and applications that exceed an invoice's open balance are rejected.

## Purchases

`/purchase-orders` (including receive), `/bills`, `/bill-payments`, `/vendor-credits`, `/expenses`.

Vendor credits use `POST /vendor-credits/{id}/apply` with `{bill_id, amount}`. Deleting a credit reverses its bill applications.

## Banking

`/bank-accounts`, `/bank-transactions`, `POST /bank-transfers`, `POST /bank-checks`, `/bank-feeds`, `/reconciliations`.

Bank transfers create two linked rows (`transfer_pair_id`) and bank checks persist `check_number`. Bank feeds stage OFX/CSV rows before they are added, matched, or ignored.

## Inventory and payroll

`/inventory/valuation`, `/inventory/transactions`, `POST /inventory/adjustments`.

`/employees`, `/payroll/paychecks`, `POST /payroll/paychecks/from-time`, `/payroll/filings`. Payroll uses configurable withholding rates and paycheck lines.

## Reports

`GET /reports/summary`, `/profit-and-loss`, `/balance-sheet`, `/general-ledger`, `/trial-balance`, `/ar-aging`, `/ap-aging`, `/sales-by-customer`, `/sales-by-item`, `/purchases-by-vendor`, `/budget-vs-actual`, `/sales-tax-liability`, `/sales-receipts`, `/credit-memos`, `/general-journal`, `/cash-flow`, `/payroll-summary`, `/payroll-taxes`, `/payroll-filings`, `/employee-earnings`.

Range reports accept `?from=YYYY-MM-DD&to=YYYY-MM-DD`; as-of reports accept `?as_of=YYYY-MM-DD`; budget vs. actual accepts `?year=YYYY`. The Sales Tax Liability report exposes additive `payments_amount` and `net_tax` columns alongside the original taxable amount and tax amount fields.

## Compatibility

Existing response keys are preserved. New features add fields (for example `check_number`, `transfer_pair_id`, `remaining_amount`, `payments_amount`, and `customer_payments`) rather than changing existing ones.
