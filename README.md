# Re::Rack

<img src="docs/assets/wordmark-dark.png" alt="Re::Rack" width="390">

**Plan. Reserve. Deploy.**

Reserve and visualize datacenter room and rack space before the hardware arrives.
One Go binary serves the API and the web UI, backed by PostgreSQL.

<img src="docs/assets/interface-mockup.png" alt="Concept mockup: occupancy cards above four racks with reserved units highlighted" width="720">

*Brand concept mockup from [`docs/IDENTITY.md`](docs/IDENTITY.md), not a screenshot of
the current app. Its figures and racks are fictional.*

## What it does

- **Plan** buildings, floor plans and rooms, then racks and their U positions.
- **Reserve** space ahead of delivery, through requests approved within the target project.
- **Track** projects, tags, power, project milestones and alerts.
- **Report** on demand or on a schedule, as PDF or by mail.

Read more:

- [`docs/SPEC.md`](docs/SPEC.md): what the app does and why. This is the source of truth.
- [`docs/API.md`](docs/API.md): the HTTP API, route by route.
- [`docs/ROADMAP.md`](docs/ROADMAP.md): milestone history, M0 to M11, all done.

## Deploy with Docker Compose

You need Docker with Compose. No Go or Node toolchain is required.

```sh
cp .env.example .env          # set POSTGRES_PASSWORD and ADMIN_BOOTSTRAP_EMAIL
docker compose up -d          # pulls the published image
curl localhost:2463/healthz   # {"status":"ok","db":"ok"}
```

Open `http://localhost:2463`, or the `PORT` you set.

Two services run and restart unless stopped:

- `re-rack`: the app, on a distroless image.
- `re-rack-db`: PostgreSQL 18, with data in the `pgdata` volume.

The app creates and updates its tables on boot.

To build from source instead of pulling the image:

```sh
docker compose up -d --build
```

Stop with `docker compose down`. **`docker compose down -v` also deletes the database.**

The `re-rack` image is published to
[GHCR](https://github.com/Lord-ZuzurNC/Re--Rack/pkgs/container/re--rack).
`latest` follows `main`, and each version tag such as `v0.1.0b` gets the same image tag.
Release notes are on the [Releases](https://github.com/Lord-ZuzurNC/Re--Rack/releases) page.

### Exposing it

The app speaks plain HTTP only. Beyond a trusted network:

- **Port.** Compose publishes `PORT` on every host interface. To reach it only through
  a proxy on the same host, change the `ports` entry in `docker-compose.yml` to
  `"127.0.0.1:${PORT:-2463}:${PORT:-2463}"`, or firewall the port.
- **TLS.** Terminate TLS in a reverse proxy and forward to `http://127.0.0.1:2463`.
  Set `PUBLIC_URL` to the `https://` address. The proxy should also send
  `X-Forwarded-Proto: https`. Either one marks session cookies `Secure`.
- **HSTS.** The app does not send `Strict-Transport-Security`. Add it at the proxy, e.g.
  `max-age=31536000`, once HTTPS works for the whole host.
- **Rate limit.** Login-link requests are limited to one per email and 30 per client IP
  per minute, held in memory. The app ignores `X-Forwarded-For`, so behind a proxy all
  users share those 30.

## Configuration

`.env.example` lists every variable. `docker-compose.yml` passes them from `.env` to the
app. Only `POSTGRES_PASSWORD` is required.

| Variable | Default | What it does |
| -------- | ------- | ------------ |
| `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB` | `rerack`, none, `rerack` | Database credentials, shared by both services. |
| `PORT` | `2463` | Port the app listens on, in the container and on the host. |
| `ADMIN_BOOTSTRAP_EMAIL` | none | First admin, created only while no account exists. `.env.example` pre-fills `admin@example.com`: replace it. |
| `PUBLIC_URL` | none | Address people open the app at, e.g. `https://rerack.example.com`. Login mails then link to `<PUBLIC_URL>/login/?token=…`. Unset, they carry only the token. It is never taken from the request host. Requests from it count as same-origin for login and CSRF checks. |
| `SMTP_HOST` | none | SMTP relay for login tokens, alerts and reports. **Unset, mail goes to the app log, login tokens included.** Fine on a trusted test box only. |
| `SMTP_PORT` | `587` | Relay port. STARTTLS with a certificate valid for `SMTP_HOST` is required: a relay that does not offer it is refused before any login or message is sent. Cleartext is allowed only when the connected address is loopback (`127.0.0.1`, `::1`), for local development. A relay on another container or host needs STARTTLS. No implicit TLS on 465. |
| `SMTP_FROM` | none | Sender address. Required with `SMTP_HOST`. One bare address such as `rack@example.com`, no display name or angle brackets. Messages carry the generic header `To: undisclosed-recipients:;`; the recipient's address goes only in the SMTP envelope. |
| `SMTP_USERNAME`, `SMTP_PASSWORD` | none | PLAIN auth, used when the username is set. |
| `ALERT_INTERVAL` | `5m` | How often reservation, power and milestone alerts run (Go duration). |
| `REPORT_DAILY_SPEC`, `REPORT_WEEKLY_SPEC`, `REPORT_MONTHLY_SPEC` | `@daily`, `@weekly`, `@monthly` | Cron specs (UTC) for scheduled reports. |

Outside Compose, the binary reads the same variables, plus:

- the database from `DATABASE_URL`, or from `PGHOST`, `PGPORT`, `PGUSER`, `PGPASSWORD`,
  `PGDATABASE` and `PGSSLMODE`.
- the built frontend from `STATIC_DIR` (default `frontend/build`).

## First access

There are no passwords. Every login uses a single-use token, valid for 15 minutes. A
session lasts 7 days from its last use.

1. On boot, if no account exists, `ADMIN_BOOTSTRAP_EMAIL` becomes an `admin`.
2. On the login page, enter that email and click **Get a login link**. Without SMTP the
   button reads **Get a login token**.
3. Open the mailed link, or paste its token, then click **Log in**. Without SMTP, find the
   token with `docker compose logs re-rack`.

The admin invites other accounts by email under **Settings**:

1. The invitee receives a 6-digit code by mail and passes it to the admin.
2. The admin confirms the code. This creates the account and mails its first login token.

Project roles are also assigned in **Settings**.
[SPEC §5](docs/SPEC.md#5-accounts--permissions) says what each role may do.

## Using it

The left sidebar reaches every page:

- the inventory: buildings, racks, projects and tags in use. A building opens its plan
  editor, a rack opens its page.
- three views sharing one filter: global visual, rack view and device list.
- reservation requests, the milestone calendar and reports.
- settings: alert preferences per channel, plus account management for admins.
- the colour theme (one of four Catppuccin flavours), About (version) and Log out.

The notification bell shows the latest 200 alerts, newest first.

## Backup and restore

All state lives in PostgreSQL. Back up with a custom-format dump, then copy it off the host
together with its `.sha256` file. Dumps hold every account and reservation: `umask 077`
keeps both files private to you, `noclobber` makes the shell refuse to overwrite an
existing file, and `chmod 400` makes both read-only once written.

```sh
umask 077; set -o noclobber
OUT="rerack-$(date -u +%Y%m%dT%H%M%SZ).dump"
docker compose exec -T re-rack-db sh -c 'pg_dump -U "$POSTGRES_USER" -Fc "$POSTGRES_DB"' \
  > "$OUT" &&
sha256sum "$OUT" > "$OUT.sha256" &&
chmod 400 "$OUT" "$OUT.sha256"
```

The `.sha256` file is written only after `pg_dump` succeeds. A dump without one is
incomplete, even if `pg_restore --list` accepts it: a truncated dump can still list.

Restore into the same stack with the app stopped, in one transaction so a failure changes
nothing. `--clean` drops current data first, so the steps below check that `$SRC` matches
the fingerprint recorded for it and is a readable dump, stop the app, save the current data
to a separate `pre-restore-*.dump` with its own fingerprint, then restore. Each step runs
only if the previous one succeeded, so the app restarts only after a successful restore.
On failure it stays stopped: fix the cause, then `docker compose start re-rack`.

```sh
umask 077; set -o noclobber
SRC=rerack-20261201T020000Z.dump   # the dump to restore, next to its .sha256
PRE="pre-restore-$(date -u +%Y%m%dT%H%M%SZ).dump"
echo "$(cut -d' ' -f1 "$SRC.sha256")  $SRC" | sha256sum --check --strict - &&
docker compose exec -T re-rack-db pg_restore --list < "$SRC" > /dev/null &&
docker compose stop re-rack &&
docker compose exec -T re-rack-db sh -c 'pg_dump -U "$POSTGRES_USER" -Fc "$POSTGRES_DB"' \
  > "$PRE" &&
sha256sum "$PRE" > "$PRE.sha256" &&
chmod 400 "$PRE" "$PRE.sha256" &&
docker compose exec -T re-rack-db sh -c 'pg_restore -U "$POSTGRES_USER" -d "$POSTGRES_DB" --clean --if-exists --no-owner --single-transaction' \
  < "$SRC" &&
docker compose start re-rack
```

The check hashes `$SRC` itself and compares it with the hash stored in `$SRC.sha256`, so a
renamed, swapped, truncated or modified dump, or a missing or empty `.sha256`, stops
everything before the app is touched.

Rehearse restores on a throwaway stack, never on live data first. Use a separate Compose
file without fixed `container_name` entries (the ones in `docker-compose.yml` would
collide), run it under its own `-p` project with its own volume and port, and remove it
afterwards with `down -v` using the same file and project flags.

## Updating

1. Read the [release notes](https://github.com/Lord-ZuzurNC/Re--Rack/releases).
2. Take a dump as above. Migrations run on boot and there is no downgrade path, so the
   dump is the rollback.
3. Run `docker compose pull`, then `docker compose up -d`, then check `/healthz`.

`docker-compose.yml` follows `latest`. To pin a release, set the `re-rack` image to
`ghcr.io/lord-zuzurnc/re--rack:<tag>`. The PostgreSQL image is pinned to 18.x: a new
major version needs a dump and restore, not just a new tag.

## For contributors

### Tests

```sh
make test            # go vet + Go unit tests with coverage
make tools           # installs Gremlins v0.6.0
make test-mutation   # Gremlins, fails if any covered mutant lives

cd frontend
npm ci
npm run dev             # Vite on :5173, proxying /api to a backend on :2463
npm test                # Vitest
npm run test:mutation   # Stryker on src/lib/**/*.ts, fails below 100%
```

- `internal/pdf` renders a report and measures it with `pdftoppm` and `pdftotext`
  (poppler-utils). Without them, that test is skipped.
- `internal/handlers/postgres_test.go` runs concurrency tests against real PostgreSQL. Set
  `RERACK_TEST_POSTGRES` to a URL of a disposable server, e.g.
  `postgres://rerack:<password>@localhost:24639/rerack?sslmode=disable`. Each test
  creates and drops its own `rerack_test_*` schema. Unset, these tests are skipped.
- CI (`.github/workflows/ci.yml`) runs on every push and pull request: Go tests, frontend
  tests, the frontend mutation target and the build.
- Backend mutation testing is too slow for every push. It has its own manual workflow,
  `.github/workflows/mutation.yml`: use "Run workflow" on GitHub or
  `gh workflow run mutation.yml`. Run it locally before committing backend changes.

### Versioning

`frontend/vite.config.ts` injects the version shown on the About page at build time:
`RERACK_VERSION` when set (the publish workflow passes the git tag), else
`git describe --tags --abbrev=0`, else `0.0.0-dev`. Nothing is bumped by hand.

### Runtime limits

- The JSON API supports gzip, plus optional parent and project filters on supported
  resource lists. See [the API reference](docs/API.md#api).
- The PostgreSQL pool allows 25 open and 10 idle connections, recycled after 30 minutes.
- SMTP attempts have a 30-second deadline to connect and send.

## License

MIT. See [`LICENSE`](LICENSE).
