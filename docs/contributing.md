# Contributing

## Development commands

Backend:

```bash
cd backend
go mod tidy
go build ./...
go vet ./...
gofmt -l .
```

Frontend:

```bash
cd frontend
npm install
npm run build
```

Full stack:

```bash
docker compose up -d --build
```

Reload the backend after Go changes with `docker compose up -d --build backend`. The frontend is rebuilt the same way with `docker compose up -d --build frontend`.

## Schema changes

- Add a new numbered file in `backend/migrations/`; never edit an applied migration.
- Keep statements idempotent so the file applies cleanly on fresh databases and existing ones.
- The runner embeds `*.sql` and records applied filenames in `schema_migrations`.
- Prefer additive schema changes. Keep existing API response keys stable; add new fields instead of renaming or removing them.

## Code conventions

- Go handlers live in `backend/internal/handlers/` and use the shared helpers for JSON responses, decoding, path IDs, validation, auditing, and transactions.
- New frontend screens live in `frontend/src/views/` and use `QbdWindow`, `QbdDialog`, and `NavIcon`. Keep the dense QuickBooks Desktop-style tables and toolbars; do not introduce a new UI dependency.
- Wire new screens into `frontend/src/router/index.js`, the icon rail and menus in `App.vue`, and the Home shortcuts in `Dashboard.vue`.
- Wire new API routes in `backend/internal/router/router.go`.

## Verification checklist

Before considering a change complete:

1. Backend build, vet, and formatting clean.
2. Frontend build clean.
3. New integration checks for the feature, including create/update/delete reversal.
4. Route sweep: every signed-in route renders with no console errors or warnings.
5. Existing regression suites still pass.
6. Final data check: no smoke-test users, invoices, bank accounts, or documents remain.

## License

FOSSBoooks is released under the [GNU General Public License v3.0](../LICENSE). See [NOTICE](../NOTICE) for the project copyright notice.
