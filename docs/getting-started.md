# Getting started

## Run the stack

```bash
cp .env.example .env
docker compose up --build
```

Services:

| Service | URL |
| --- | --- |
| Frontend | http://localhost:5173 |
| Backend health check | http://localhost:8080/api/health |
| PostgreSQL | `localhost:5432` |

The frontend is served through Caddy and talks to the Go API at `/api`. On first start, migrations `001_init.sql` through the latest numbered file are applied automatically, and a small demo company is seeded.

## Sign in

Use **admin** / **admin123**. Change the password under **Company → Preferences → Change Password** before using the app with anyone else.

Roles:

- **admin** — full access, including users, company settings, and the audit log.
- **bookkeeper** — day-to-day CRUD and reports; no user/company administration.
- **readonly** — GET requests only.

## Find your way around

- The icon rail and **View** menu open the main centers.
- **Lists** contains the named lists (accounts, customers, vendors, items, tax codes, and so on).
- **Activities** contains data-entry tasks such as invoices, bills, checks, transfers, vendor credits, sales tax payments, and journal entries.
- **Reports** opens the Report Center. Use the report dropdown and date controls at the top of the page.
- **Home** has shortcut tiles grouped the same way as QuickBooks Desktop.

Workspace tabs open as you navigate, so you can keep several screens available at once.
