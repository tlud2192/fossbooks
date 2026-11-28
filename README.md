# FOSSBoooks

A Docker-first, FOSS QuickBooks Desktop-inspired accounting app built with **Go + Vue 3 + PostgreSQL + Caddy**. It keeps the dense QBD workflow (menu bar, icon rail, workspace tabs, toolbars, modal data-entry dialogs) with a Windows-like visual style.

Full documentation is in [`docs/`](docs/README.md): [getting started](docs/getting-started.md), [architecture](docs/architecture.md), [API reference](docs/api.md), [workflows](docs/workflows.md), and [contributing](docs/contributing.md).

## What works

- **Authentication & permissions** — HMAC-signed bearer tokens, bcrypt password hashes, per-request user reload, token invalidation, and `admin` / `bookkeeper` / `readonly` roles.
- **Sales** — customers, invoices, estimates, sales receipts, credit memos, time tracking, recurring transactions, and Receive Payments that apply one payment across multiple invoices with void/reversal support.
- **Purchases** — vendors, purchase orders, bills, bill payments, expenses, vendor credits, and check writing.
- **Banking** — bank accounts and registers, deposits, checks with check numbers, linked two-sided transfers, bank feeds (OFX/CSV staging with dedupe/add/match/ignore), and bank reconciliation.
- **Inventory** — tracked products, cost, quantity on hand, reorder points, inventory adjustments, PO receiving, and sale-based COGS postings for invoices and sales receipts.
- **Payroll** — employees, paychecks (including from time entries), withholding configuration, and payroll filings.
- **Company** — chart of accounts, tax codes, items, budgets, users, reminders, attachments, and an audit log.
- **Reports** — company snapshot, P&L, balance sheet, general ledger, trial balance, A/R and A/P aging, sales by customer/item, sales receipts, credit memos, general journal, purchases by vendor, budget vs. actual, cash flow, sales tax liability (with payments and net liability), payroll summary, and payroll taxes.

Sales receipts, credit memos, journal entries, and sale COGS postings feed the shared ledger used by the GL, trial balance, balance sheet, and P&L.

## Quick start

```bash
cp .env.example .env
docker compose up --build
```

- Frontend: http://localhost:5173
- Backend API: http://localhost:8080/api/health
- PostgreSQL: `localhost:5432`

Default seeded sign-in: **admin** / **admin123**. Change it under Company → Preferences → Change Password.

## Project layout

```text
.
├── backend/
│   ├── cmd/api/             # API entrypoint
│   ├── internal/            # Config, DB, handlers, models, router
│   └── migrations/          # Numbered, apply-once SQL migrations
├── frontend/                # Vue 3 + Vite app served by Caddy
├── docs/                    # Getting started, architecture, API, workflows, contributing
├── docker-compose.yml
├── LICENSE                  # GNU GPL v3
├── NOTICE                   # Project copyright notice
└── .env.example
```

Migrations are embedded and applied once in filename order (`001_init.sql` … `011_receive_payments.sql`). Add new schema through a new numbered migration; never edit an applied migration.

## API notes

- All `/api` endpoints except `/api/health` and `/api/auth/login` require `Authorization: Bearer <token>`.
- The frontend stores the token in `fossboooks-token` and the user record in `fossboooks-user`.
- Existing response shapes are kept additive; new fields are added rather than replacing old keys.

## Known limitations

This is a functional demo, not a production accounting system. Reports use a derived SQL ledger rather than a strict double-entry posting engine; inventory valuation is cost-based rather than FIFO/average; bank feeds are staged file imports, not live bank aggregation. Multi-company, printable/email delivery, and tax filing forms are not implemented.

## License

FOSSBoooks is free software released under the [GNU General Public License v3.0](LICENSE). See [NOTICE](NOTICE) for the project copyright notice.
