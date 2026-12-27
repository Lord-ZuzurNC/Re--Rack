# Re::Rack

Plan datacenter buildings, floor plans, racks, U positions, reservations, approval requests and project milestones. Read `docs/PRODUCT.md` for context.

**Never read or print `.env`. Commit only when asked. Run throwaway tests in their own Compose project, never in the default one.**

## Stack

- Use Go, net/http, GORM and PostgreSQL for the backend.
- Use SvelteKit with Svelte 5, TypeScript and the static adapter for the frontend.
- Serve the API and static build through `main.go`.

## Setup Commands

Run from the root using `Makefile`.

- Run `make tools` to install the pinned Gremlins binary. Put the Go bin directory on PATH.
- Run `make test` for `go vet ./...` and `go test ./... -cover`.
- Run `make test-mutation` for Gremlins. It fails below 97% efficacy (see `Makefile`).
  Still kill every survivor with an observable outcome.

Run from `frontend/` using `frontend/package.json`.

- Run `npm ci` to install locked dependencies.
- Run `npm test` for Vitest.
- Leave the full `npm run test:mutation` to CI. Stryker fails below 100%.
- Locally, run only changed modules. Replace the sample path in
  `node node_modules/@stryker-mutator/core/bin/stryker.js run --mutate src/lib/dates.ts`.
- Run `npm run build` for the static build.

Check `.github/workflows/ci.yml`, `.github/workflows/mutation.yml` and `frontend/stryker.config.mjs` for the gates.

## Code Style

- Register routes on `http.ServeMux` in `internal/handlers/`. Follow `crud.go` for decoding and errors.
- Keep persisted types and invariants in `internal/models/`. Register new tables in
  `models.Tables()` (`internal/models/account.go`). Write data or column migrations as
  functions in `internal/models/` or `internal/db/` and call them in order from `main.go`.
- Keep permission decisions in pure functions in `internal/authz/authz.go`.
- Format Go with gofmt. Follow adjacent files for naming and error handling.
- Put shared TypeScript and components in `frontend/src/lib/`. Import via `#lib/...`.
- Use Svelte runes, scoped component styles and design tokens only.
- Avoid new dependencies for work a few lines can do.

## Testing

- Test every new Go logic path and every new `frontend/src/lib/*.ts` module.
- Place `*_test.go` and `*.test.ts` beside their subjects. Assert outcomes and kill all mutants.
- Use disposable PostgreSQL for `internal/handlers/postgres_test.go`, passed as a DSN in
  `RERACK_TEST_POSTGRES`. Report skipped integration tests.
- Keep dev-only browser E2E scripts in gitignored `.priv/e2e/`.

## Security

- Never read or print `.env`. Supply secrets only via environment variables.
- Keep personal data and credentials out of this public repository.
- Validate at trust boundaries. Check the actor and target project on the server.
- Follow `internal/handlers/auth.go` and `frontend/src/lib/api.ts`.
- Default to the HttpOnly session cookie. For unsafe cookie requests require same-origin
  Origin or Referer and match X-CSRF-Token against the readable CSRF cookie.
- Opt into bearer credentials with `"client":"api"` at verification. Keep browser sessions separate.

## PR & Commit Conventions

- Commit only when asked. Use conventional subjects such as `fix(rack): preserve focus`.
- Start release-note subjects with `feat`, `fix`, `sec` or `perf`, an optional scope and a colon.
- Prepend user-facing changes to `frontend/src/lib/changelog.ts` when tagging.
- Release only by pushing a `vX.Y.Zb` tag when authorized. Keep counting the patch
  (`v0.9.9b` → `v0.9.10b`). Let `.github/workflows/docker-publish.yml` create the GitHub release.

## UI & Design System

Read `docs/DESIGN.md` before any UI work. Treat it as normative.
Take chrome and paper colours from `frontend/src/tokens.css`, imported by `frontend/src/app.css`.
Use the fixed project palette in `frontend/src/lib/scope.ts` for project data.
Check all four Catppuccin flavours (Latte, Frappe, Macchiato, Mocha).

## Project Structure

```text
.github/workflows/  CI, mutation checks and releases
.claude/            project settings, hooks and agents
docs/
  SPEC.md           product specification
  API.md            HTTP contract
  integrations.openapi.yaml  OpenAPI 3.1 for /integrations/v1 and the alert webhook
  PRODUCT.md        product context
  IDENTITY.md       brand identity
  ROADMAP.md        milestone history
  DESIGN.md         normative design system
frontend/           static client, routes, shared modules and tests
internal/           Go packages and tests
main.go             server entry point
```

## Custom Instructions

- Use gitignored `.priv/` for scratch specs, `.priv/<topic>-findings.md` closure tables and `.priv/e2e/`.
- Document environment variable names only. Check `docker-compose.yml`, `main.go` and `internal/db/db.go`.
  - `PORT`, `STATIC_DIR`, `PUBLIC_URL`, `ADMIN_BOOTSTRAP_EMAIL`, `ALERT_INTERVAL`
  - `DATABASE_URL`, or `PGHOST`, `PGPORT`, `PGUSER`, `PGPASSWORD`, `PGDATABASE`, `PGSSLMODE`
  - `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB`
  - `SMTP_HOST`, `SMTP_PORT`, `SMTP_FROM`, `SMTP_USERNAME`, `SMTP_PASSWORD`, `SMTP_ALLOW_PLAINTEXT_LAN`, `MAIL_DEV_LOG`
  - `REPORT_DAILY_SPEC`, `REPORT_WEEKLY_SPEC`, `REPORT_MONTHLY_SPEC`
  - `METRICS_TOKEN`, `SYSLOG_ADDR`, `SYSLOG_CA_FILE`
  - `SNMP_ADDR`, `SNMP_USERNAME`, `SNMP_AUTH_PASSWORD`, `SNMP_PRIV_PASSWORD`, `SNMP_OID_PREFIX`
  - `SERVICE_ACCOUNTS`, `WEBHOOK_URL`, `WEBHOOK_SECRET`
  - Build time: `RERACK_VERSION`, `RERACK_COMMIT`, `RERACK_BUILT` (`frontend/vite.config.ts`)
  - Tests: `RERACK_TEST_POSTGRES`
- Use a separate Compose file without fixed container names, a unique project (`-p`),
  a project-local volume and a separate port such as 24639 for throwaway tests.
  Run `down -v` afterward with the same disposable file and project flags.
- Never read or print `.env`. Commit only when asked.
- On a development machine the default stack (`re-rack`, `re-rack-db`, port 2463, `pgdata`)
  is a disposable test instance. Its fixed container names still collide with other
  projects, so keep e2e and integration runs in their own project as above.
