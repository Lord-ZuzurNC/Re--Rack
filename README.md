# Re::Rack

<img src="docs/assets/wordmark-dark.png" alt="Re::Rack" width="390">

**Plan. Reserve. Deploy.**

Rack Reservation app: reserve and visualize room and rack space before delivery. A single
Go binary serves the API and the web UI, backed by PostgreSQL.

- [`docs/SPEC.md`](docs/SPEC.md): what the app does and why, the source of truth.
- [`docs/API.md`](docs/API.md): the HTTP API, route by route.
- [`docs/ROADMAP.md`](docs/ROADMAP.md): the milestone history (M0 to M11, all done).

## Run it

Needs Docker with Compose.

```sh
cp .env.example .env     # set POSTGRES_PASSWORD and ADMIN_BOOTSTRAP_EMAIL at least
docker compose up -d     # pulls the published image, no Go/Node toolchain needed
curl localhost:2463/healthz   # {"status":"ok","db":"ok"}
```

Open `http://localhost:2463` (or the `PORT` you set). Two services run: `re-rack` (the
distroless application image, about 33 MB) and `re-rack-db` (data in the `pgdata` volume).
Both restart unless stopped. The app creates and updates its tables itself on boot.

The `re-rack` image is published to [GHCR](https://github.com/Lord-ZuzurNC/Re--Rack/pkgs/container/re--rack)
on every push to `main` (tag `latest`) and on every version tag (e.g. `v0.1.0b`, tagged
identically). See the [Releases](https://github.com/Lord-ZuzurNC/Re--Rack/releases) page for
notes per version. To build from source instead of pulling, add `--build`:

```sh
docker compose up -d --build
```

Stop with `docker compose down`. `docker compose down -v` also deletes the database.

### First login

On boot, if no account exists yet, `ADMIN_BOOTSTRAP_EMAIL` becomes an `admin` account.
On the login page, enter that email and **Get a login link** (**Get a login token** without
SMTP), then open the link or paste the token from the mail (or, without SMTP, from
`docker compose logs re-rack`) and **Log in**. There are no passwords: every login is a
single-use token, valid 15 minutes; a session lasts 7 days from its last use.

The admin then invites the other accounts by email under **Settings**: the invitee gets
a 6-digit code by mail and passes it on to the admin, and confirming that code creates the
account and mails its first login token. The admin gives project roles there too. SPEC §5
says what each role may do.

### Configuration

Everything below is listed in `.env.example` and passed from `.env` to the app by
`docker-compose.yml`. Only `POSTGRES_PASSWORD` is required.

| Variable | Default | What it does |
| -------- | ------- | ------------ |
| `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB` | `rerack`, none, `rerack` | Database credentials, shared by both services. |
| `PORT` | `2463` | The port the app listens on, in the container and on the host. |
| `ADMIN_BOOTSTRAP_EMAIL` | none (but `.env.example` pre-fills `admin@example.com` — replace it with your own address) | The first admin, created only while no account exists. |
| `PUBLIC_URL` | none | The address people open the app at, e.g. `https://rerack.example.com`: login mails link to `<PUBLIC_URL>/login/?token=…`. Unset, they carry the token alone, to paste on the login page. Never taken from the request's host. Requests from this address also count as same-origin for login and CSRF checks. |
| `SMTP_HOST` | none | SMTP relay for login tokens, alerts and report mails. **Unset, mail is written to the app log instead**, login tokens included: fine on a trusted test box, not beyond. |
| `SMTP_PORT` | `587` | Relay port. STARTTLS is used when the relay offers it (no implicit TLS on 465). |
| `SMTP_FROM` | none | Sender address, required with `SMTP_HOST`. |
| `SMTP_USERNAME`, `SMTP_PASSWORD` | none | PLAIN auth, when the username is set. |
| `ALERT_INTERVAL` | `5m` | How often reservation, power and milestone alerts are checked (a Go duration). |
| `REPORT_DAILY_SPEC`, `REPORT_WEEKLY_SPEC`, `REPORT_MONTHLY_SPEC` | `@daily`, `@weekly`, `@monthly` | Cron specs (UTC) of the scheduled-report cadences. |

Outside Compose the binary reads the same variables, plus the database from `DATABASE_URL`
or the libpq-style `PGHOST`, `PGPORT`, `PGUSER`, `PGPASSWORD`, `PGDATABASE`, `PGSSLMODE`,
and the built frontend from `STATIC_DIR` (default `frontend/build`).

The app speaks plain HTTP. Put it behind a TLS-terminating reverse proxy before exposing
it beyond a trusted network. Login-link requests are limited to one per email and 30 per
client IP per minute, kept in the app's memory. The app sees the proxy's IP, so behind a
proxy all users share those 30.

## Using it

The left sidebar reaches every page: the inventory (buildings, racks, projects and the tags in use; a building
opens its plan editor, a rack its page), the three views (global visual, rack view, device
list, sharing one filter), reservation requests and the milestone calendar, reports,
settings (alert preferences per channel; account management for admins), the color
theme (one of the four Catppuccin flavors) and about (version), then the signed-in account's name and role with Log out. SPEC.md describes each.

The notification bell shows the latest 200 alerts, newest first. The JSON API supports
gzip and optional parent and project filters on supported resource lists. See
[the API reference](docs/API.md#api) for the query parameters.

The PostgreSQL pool allows 25 open connections, keeps up to 10 idle connections, and
recycles connections after 30 minutes. SMTP attempts have a 30-second deadline for
connecting and sending.

## Development

```sh
make test            # go vet + Go unit tests with coverage
make tools           # installs Gremlins v0.6.0
make test-mutation   # Gremlins; fails if any covered mutant lives

cd frontend
npm ci
npm run dev             # Vite on :5173, proxying /api to a backend on :2463
npm test                # Vitest
npm run test:mutation   # Stryker on src/lib/**/*.ts; fails below 100%
```

`internal/pdf`'s test renders a report and measures it with `pdftoppm` and `pdftotext`
(poppler-utils); without them it is skipped. CI (`.github/workflows/ci.yml`) runs the Go
tests and the frontend tests, mutation target and build on every push and pull request.
Backend mutation testing (`make tools test-mutation`, Gremlins) got too slow for every
push and moved to its own manually-triggered workflow
(`.github/workflows/mutation.yml`, "Run workflow" on GitHub, or `gh workflow run
mutation.yml`) — run it locally before committing backend changes instead.

The version shown on the About page is injected at build time by
`frontend/vite.config.ts`: `RERACK_VERSION` when set (the publish workflow passes the git
tag), else `git describe --tags --abbrev=0`, else `0.0.0-dev`. Nothing is bumped by hand.

## License

MIT, see [`LICENSE`](LICENSE).
