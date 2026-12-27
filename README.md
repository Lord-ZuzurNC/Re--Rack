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
- **Forecast** capacity: search racks with free U over a period and a power headroom,
  simulate a 7-day delay and see alternative placements before approving. Advisory only.
- **Track** projects, tags, power, project milestones and alerts, and compare a rack's
  planned load with the latest draw pushed by monitoring.
- **Report** on demand or on a schedule, as PDF or by mail.

Read more:

- [`docs/SPEC.md`](docs/SPEC.md): what the app does and why. This is the source of truth.
- [`docs/API.md`](docs/API.md): the HTTP API, route by route.
- [`docs/integrations.openapi.yaml`](docs/integrations.openapi.yaml): the integrations API
  and alert webhook, as OpenAPI 3.1.
- [`docs/ROADMAP.md`](docs/ROADMAP.md): milestone history, M0 to M12 (v0.10.0 Enterprise
  Integration), all done.

## Deploy with Docker Compose

You need Docker with Compose. No Go or Node toolchain is required.

```sh
cp .env.example .env          # set POSTGRES_PASSWORD, ADMIN_BOOTSTRAP_EMAIL,
                              # and SMTP_HOST + SMTP_FROM (or MAIL_DEV_LOG=true, isolated test stack only)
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
app. `POSTGRES_PASSWORD` is required, and so is mail: `SMTP_HOST` with `SMTP_FROM`, or
`MAIL_DEV_LOG=true` on an isolated test stack. With neither, the app refuses to start,
before touching the database.

| Variable | Default | What it does |
| -------- | ------- | ------------ |
| `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB` | `rerack`, none, `rerack` | Database credentials, shared by both services. |
| `PORT` | `2463` | Port the app listens on, in the container and on the host. |
| `ADMIN_BOOTSTRAP_EMAIL` | none | First admin, created only while no account exists. `.env.example` pre-fills `admin@example.com`: replace it. |
| `PUBLIC_URL` | none | Address people open the app at, e.g. `https://rerack.example.com`. Login mails then link to `<PUBLIC_URL>/login/?token=…`. Unset, they carry only the token. It is never taken from the request host. Requests from it count as same-origin for login and CSRF checks. |
| `SMTP_HOST` | none | SMTP relay for login tokens, alerts and reports. Required: unset, the app refuses to start (`startup failed`, step `mail settings`) unless `MAIL_DEV_LOG=true`. |
| `SMTP_PORT` | `587` | Relay port. Default: STARTTLS with a certificate valid for `SMTP_HOST`, else refused before any login or message. Cleartext only to loopback (`127.0.0.1`, `::1`), or under `SMTP_ALLOW_PLAINTEXT_LAN`. No implicit TLS on 465. |
| `SMTP_FROM` | none | Sender address. Required with `SMTP_HOST`. One bare address such as `rack@example.com`, no display name or angle brackets. Messages carry the generic header `To: undisclosed-recipients:;`; the recipient's address goes only in the SMTP envelope. |
| `SMTP_USERNAME`, `SMTP_PASSWORD` | none | PLAIN auth, used when the username is set. |
| `SMTP_ALLOW_PLAINTEXT_LAN` | `false` | Loopback unchanged. `true` skips STARTTLS only if the connected IP is private (RFC 1918, ULA `fc00::/7`), with `SMTP_HOST` set, `SMTP_PORT=25` explicit and no `SMTP_USERNAME` or `SMTP_PASSWORD`. If offered, STARTTLS still runs with a verified certificate, no cleartext fallback. **Risk: login tokens cross the LAN in cleartext.** |
| `MAIL_DEV_LOG` | `false` | `true` only with `SMTP_HOST` unset (else the app refuses to start). Writes each mail's subject and body, login tokens included, in plain text to stderr, without the recipient. Anything else than `true` or `false` refuses to start. **For an isolated test stack only. Never on a stack whose logs reach a collector or SIEM: anyone reading them can log in as any account.** |
| `ALERT_INTERVAL` | `5m` | How often reservation, power and milestone alerts run (Go duration). |
| `REPORT_DAILY_SPEC`, `REPORT_WEEKLY_SPEC`, `REPORT_MONTHLY_SPEC` | `@daily`, `@weekly`, `@monthly` | Cron specs (UTC) for scheduled reports. |
| `METRICS_TOKEN` | none (off) | Enables `GET /metrics` for this Bearer token: at least 32 bytes, no whitespace. See [Supervision](#supervision). |
| `SYSLOG_ADDR` | none (off) | `host:port` of a syslog collector over TLS (RFC 5425, usually `6514`). Refused with `MAIL_DEV_LOG=true`. |
| `SYSLOG_CA_FILE` | none | PEM file of an internal CA added to the system roots, mounted read-only. Requires `SYSLOG_ADDR`. |
| `SNMP_ADDR`, `SNMP_USERNAME`, `SNMP_AUTH_PASSWORD`, `SNMP_PRIV_PASSWORD`, `SNMP_OID_PREFIX` | none (off) | SNMPv3 Informs for alert episodes. All five or none: receiver `host:port`, USM user (≤ 32 bytes), two passphrases (≥ 8 bytes, spaces kept as typed), enterprise OID prefix under `1.3.6.1.4.1.`. |
| `SERVICE_ACCOUNTS` | none (off) | JSON list of integration service accounts, each with its own token, project and scopes. See [Integrations](#integrations). |
| `WEBHOOK_URL`, `WEBHOOK_SECRET` | none (off) | HTTPS endpoint for signed alert webhooks, and its HMAC secret (≥ 32 bytes). Both or neither. |

Outside Compose, the binary reads the same variables, plus:

- the database from `DATABASE_URL`, or from `PGHOST`, `PGPORT`, `PGUSER`, `PGPASSWORD`,
  `PGDATABASE` and `PGSSLMODE`.
- the built frontend from `STATIC_DIR` (default `frontend/build`).

## First access

There are no passwords. Every login uses a single-use token, valid for 15 minutes. A
session lasts 7 days from its last use.

1. On boot, if no account exists, `ADMIN_BOOTSTRAP_EMAIL` becomes an `admin`.
2. On the login page, enter that email and click **Get a login link**. Under `MAIL_DEV_LOG=true` the
   button reads **Get a login token**.
3. Open the mailed link, or paste its token, then click **Log in**.

The token only reaches you through one of two paths:

- **SMTP configured** (`SMTP_HOST`, `SMTP_FROM`): the only option for real data.
- **`MAIL_DEV_LOG=true`**, `SMTP_HOST` unset, on an isolated test stack: read the token in
  the dev mail block with `docker compose logs re-rack`. Never forward those logs to a
  collector or SIEM.

With neither, the app refuses to start and logs `startup failed`, step `mail settings`,
naming both options. It stops before any migration, so the database is untouched.

### Migrating from 0.9.x

Earlier versions wrote every mail, login tokens included, to the app log when `SMTP_HOST`
was unset. That is gone, and a stack without `SMTP_HOST` no longer starts at all. Before
upgrading, set `SMTP_HOST` and `SMTP_FROM`, or, on an isolated test stack only,
`MAIL_DEV_LOG=true`. Otherwise the upgraded container exits at boot (`startup failed`,
step `mail settings`) without migrating, and starts once either is set. Old log files and anything
already shipped from them may still hold tokens: they expire after 15 minutes, but purge
those logs according to your policy.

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

### Field check

A rack page's *Field check* card helps on site, without changing the plan:

- **Rack label.** Print a QR code of the rack's link and stick it on the rack. A phone
  camera opens the rack page; the reader must still sign in. The link holds only the rack
  id, no token.
- **Asset check.** Tag mounted items `asset-<id>` (for example `asset-SN1234`). On site,
  paste the IDs you read, one per line, to see what is matched, missing, unexpected,
  duplicated or untagged.
- **Report.** *Download report* saves a text file with the rack, location, link, time,
  your note and the check. Re::Rack sends nothing: hand the file to support yourself. It
  names the rack, its place, item names and asset IDs, so keep it internal.

[SPEC §10](docs/SPEC.md#10-views) gives the limits.

## Logs, audit and retention

**Logs.** Application logs are JSON lines with UTC timestamps. Each HTTP request logs its
method, route pattern (never the URL or query string), status, duration and a request id,
also returned as `X-Request-ID`; a client-sent id is ignored. Login requests and token
checks log a `security` event with its outcome and, once known, the account id. Database,
mail and report errors are logged by kind (`timeout`, `smtp_550`, `database_23505`, …),
not by message. Logs aim to exclude bodies, cookies, tokens, mail addresses and SQL. `MAIL_DEV_LOG=true` is the one exception: its
dev mail blocks go to stderr and hold login tokens.

**Audit.** Business changes are recorded in the `audit_events` table, in the same
transaction as the change: if the audit write fails, the change is rolled back. Admins
read it with `GET /api/v1/audit` (see the [API reference](docs/API.md#audit-log)). Covered:
creating, updating, moving and deleting inventory, projects, milestones, accounts and
project memberships, closing or reopening a project, and deleting, approving or rejecting
a request. Each event keeps the actor id, action, target kind and id, project id and only
placement, ownership, role and decision fields before and after. Names, emails, notes,
reasons and payloads never enter it. Not covered: filing a request, account creation from
an invitation, templates, tags, reports, settings and logins. Ids are kept after the
actor or target is deleted.

**Alert mail recovery.** Alert mails go through a database outbox written with the alert
itself, so a relay outage or restart does not lose them. Each scheduler tick
(`ALERT_INTERVAL`) sends the due ones; a failure is retried after 5 minutes, doubling up
to 6 hours, for at most 6 attempts, then abandoned with an error log (`alert mail
abandoned`). The first failure ends that tick's sending. A mail whose alert ended, or
whose recipient was deactivated, muted mail or lost the role, is dropped unsent. A crash
right after the relay accepts can send one mail twice. The in-app notification does not
depend on mail. Login links and scheduled reports are not retried.

**Retention.** The app never purges `audit_events`: it grows until you remove rows
yourself, and every dump includes it. Define a retention period, export a copy outside
the database if your policy needs one, then delete older rows with SQL on `at`.
Expired sessions and login tokens are purged each tick; outbox rows are deleted once
sent, dropped or abandoned. Log retention is up to your collector.

**Deployment.** Collect `docker compose logs re-rack` stdout and stderr per service with
your existing collector. Keep `MAIL_DEV_LOG` at `false` on any stack whose logs leave the
host. Monitor `/healthz` from another machine, and alert on `alert mail abandoned` and
repeated `will retry` lines.

## Supervision

Metrics, syslog and SNMP are optional and off by default: each starts only when its
variables are set in `.env` (listed in `.env.example`, passed by `docker-compose.yml`).
A partial or invalid setting stops the app before the database is touched, with
`startup failed`, step `observability settings`, and an error naming the variable, never
its value. Fix the variable and start again.

### Metrics

1. Generate a token used for nothing else, e.g. `openssl rand -hex 32`, and set
   `METRICS_TOKEN`. It is not a user session or an API bearer token, and neither of those
   opens `/metrics`. Changing it takes a restart.
2. `/metrics` is served on `PORT`, the same plain-HTTP listener as the app. Scrape it
   only through your HTTPS reverse proxy (see [Exposing it](#exposing-it)): over plain
   HTTP the token crosses the network in clear.
3. Check: `curl -H "Authorization: Bearer <token>" https://rerack.example.com/metrics`
   returns Prometheus text with `rerack_db_up 1`. Without the token: `401`. With
   `METRICS_TOKEN` unset: `404`. Any method but `GET` and `HEAD`: `405`, token or not.

Prometheus can read the token from a file (`authorization: { credentials_file: … }`).
Each scrape pings the database and counts the alert queues, bounded to 2 seconds. Series:
Go runtime and process start, `rerack_http_requests_total{code}` by status class and
`rerack_http_request_duration_seconds`, `rerack_scheduler_last_success_timestamp_seconds`
and `rerack_scheduler_tick_failures_total`, `rerack_db_up` and pool stats,
`rerack_alert_mail_pending`, `rerack_alert_snmp_pending`, `rerack_alert_webhook_pending`
and `rerack_alert_queue_up`, and
`rerack_log_dropped_total` when syslog is on. No label carries a name, route or error text.

### Syslog

1. Set `SYSLOG_ADDR` to the collector's TLS port, e.g. `syslog.example.com:6514`. The app
   verifies its certificate (TLS 1.2 or later) against that host name, using the image's
   system roots. No client certificate is sent.
2. For an internal CA, mount its PEM file read-only and point `SYSLOG_CA_FILE` at it (the
   commented `volumes` lines in `docker-compose.yml`). The container runs as a non-root
   user, so the file must be world-readable. It is read once at startup.
3. Check: the collector receives RFC 5424 messages with app name `re-rack`, facility
   `user`, severity from the log level, and the same JSON line as stdout as the message.
   On failure, test the chain from the host with `openssl s_client -connect
   syslog.example.com:6514 -CAfile syslog-ca.pem`.

What it covers: only this app's own log lines, from the moment syslog starts, still also
written to stdout. PostgreSQL and every other container are not forwarded: collect them,
and the app's stdout if you want everything, with your external collector or a Docker
logging driver. `MAIL_DEV_LOG=true` with `SYSLOG_ADDR` refuses to start, since dev mail
prints login tokens.

Limits: lines wait in an in-memory queue of 1024. When the collector is slow or down and
the queue is full, new lines are dropped and counted in `rerack_log_dropped_total`; the
app never blocks on syslog. It reconnects after 1 second, doubling up to 30 seconds, with
10-second connect and write deadlines, and resends the line that failed. The queue is lost
on restart or crash, and TLS syslog has no acknowledgement, so lines written just before
a connection breaks can be lost or, rarely, sent twice. Keep stdout collection if you need
every line.

### SNMP Informs

Re::Rack sends SNMPv3 InformRequests (RFC 3416 §4.2.7) to one receiver, `authPriv` with
SHA-256 authentication and AES-128 privacy, over UDP. An Inform counts as delivered only
when the receiver answers with an error-free Response PDU.

1. On the receiver, create a USM user for Informs (`authPriv`) with SHA-256
   authentication, AES-128 privacy and both passphrases, as your receiver's documentation
   describes. The user name is at most 32 bytes; each passphrase at least 8 bytes, used
   byte for byte (leading, trailing and inner spaces included), so enter it identically
   on both sides.
2. Set all five `SNMP_*` variables. `SNMP_OID_PREFIX` is a subtree of your organisation's
   own IANA enterprise number (`1.3.6.1.4.1.<enterprise>…`, each arc at most 2^32 − 1);
   `32473` in `.env.example` is the documentation example (RFC 5612).
3. Check: when an alert becomes true (see the triggers in
   [API.md](docs/API.md#milestones-and-alerts-spec-11)), an Inform is queued at the next
   scheduler tick and, with an idle queue and a reachable receiver, usually arrives within
   `ALERT_INTERVAL` plus 30 seconds; `rerack_alert_snmp_pending` then returns to 0. A busy
   queue or a receiver outage delays it. Failures log `snmp trap failed, will retry` or
   `snmp trap abandoned`, by ids and error kind only.

Every OID is relative to `SNMP_OID_PREFIX`:

| OID | Name | Type | Value |
| --- | ---- | ---- | ----- |
| `<prefix>.0.1` | `reRackAlert` | notification | value of `snmpTrapOID.0` |
| `<prefix>.1.1` | `eventID` | Gauge32 | episode id, the same in its open and close |
| `<prefix>.1.2` | `trigger` | OctetString | trigger code, e.g. `power-alert` |
| `<prefix>.1.3` | `kind` | OctetString | object kind code, e.g. `server`, `power-supply`, `request` |
| `<prefix>.1.4` | `objectID` | Gauge32 | object id |
| `<prefix>.1.5` | `state` | Integer | `1` open, `2` cleared |

Only ids and codes are sent, never names, emails or notes. Each Inform starts with
`sysUpTime.0` (TimeTicks: hundredths of a second since the app started, wrapping at
2^32) then `snmpTrapOID.0`. `eventID` and `objectID` are Gauge32: an id above 2^32 − 1
cannot be sent, so its Inform fails each attempt and is abandoned.

**Episodes.** An episode opens at the first scheduler tick where an alert (trigger and
object) is true, and closes at the first tick where it is not, its object deleted
included. Each sends one Inform: `state` 1, then 2 with the same `eventID`. Recipients,
mutes and mail play no part. Episodes are stored in the database, so a restart neither
re-announces nor forgets them. They are tracked only while SNMP is set: after it was off,
the first tick closes the episodes that ended meanwhile and opens one for each alert
true without one, and Informs still queued from before are sent then.

**Delivery.** Informs go through a database queue, checked every 30 seconds, apart from
the alert tick, oldest first. One attempt waits 2 seconds for the Response and resends
once (30 seconds at most). A failed attempt becomes due again 5, 10, 20, 40 and 80
minutes later; it is sent at the first check after that, behind any older queued Informs,
so a busy queue or a long outage pushes it later. After the sixth failed attempt the
Inform is abandoned with an error log: delivery is not guaranteed. The first failure ends
that round. A close is never sent before its open; if the open is abandoned, the close is
still sent. An Inform can also arrive twice (a lost Response or a crash mid-send repeats
it), so deduplicate on `eventID` and `state`.

**No polling.** Re::Rack is not an SNMP agent: it answers no Get, Walk or Set, and there
is no table of open episodes to read. A receiver knows the current state only from the
Informs it acknowledged. An abandoned open is never repeated; watch `snmp trap abandoned`
and `rerack_alert_snmp_pending`.

## Integrations

An ITSM or monitoring tool can read a project's requests and alerts, link a request to
its ticket, push a rack's measured power, and receive alert webhooks. Both parts are optional and off by default, each
started by its variables in `.env` (passed by `docker-compose.yml`). The full contract is
[`docs/integrations.openapi.yaml`](docs/integrations.openapi.yaml); routes are summarised
in [API.md](docs/API.md#integrations-api).

### Service accounts

`SERVICE_ACCOUNTS` is a JSON list, on one line in `.env` inside single quotes:

```sh
SERVICE_ACCOUNTS='[{"name":"itsm","token":"<openssl rand -hex 32>","project_id":3,"scopes":["requests:read","tickets:write"]},{"name":"nms","token":"<another>","project_id":3,"scopes":["alerts:read"]}]'
```

- `name`: 1 to 63 of `a-z 0-9 _ -`, starting with a letter or digit, unique. Stored on
  each ticket link as `service`.
- `token`: at least 32 random bytes, as 64 hex digits (`openssl rand -hex 32`) or 43 to
  512 base64url characters, unique across accounts. Only its SHA-256 is kept in memory.
- `project_id`: the one project this account sees. Not checked at startup: an unknown id
  just finds nothing. One account per project; give each tool its own.
- `scopes`: one or more of `requests:read` (`GET /integrations/v1/requests`),
  `alerts:read` (`GET /integrations/v1/alerts`), `tickets:write`
  (`PUT /integrations/v1/requests/{id}/ticket`) and `power:write`
  (`PUT /integrations/v1/racks/{id}/power`).

Unknown fields, an empty list, a repeated name, token or scope, or an invalid value stop
the app at startup; errors name the account, never the token. `.env` now holds these
tokens: keep it private, like `POSTGRES_PASSWORD`.

Clients send `Authorization: Bearer <token>`. It is not a user session or a user API
token, and neither of those opens these routes. Serve them only through the HTTPS
reverse proxy (see [Exposing it](#exposing-it)).

**Rotation.** Accounts are read once at startup. To rotate without a gap, add a second
account (new name, new token, same project and scopes), restart, switch the client, then
remove the old entry and restart again. Replacing the token in place also works, with a
short outage for that client. Ticket links survive either way.

### ITSM ticket link

`PUT /integrations/v1/requests/{id}/ticket` with `{"reference":"CHG-1024","url":"https://itsm.example.com/change/CHG-1024"}`
links a request of the account's project to one ticket: `201` when linked, `200` when
the same reference and URL were already linked (safe to retry), `409` for another ticket
or a closed project, `404` for any other project's request. There is no update or unlink:
the link lives until its request is deleted. Requests list it as `ticket`. The web UI does
not show it yet, and linking is not audited.

### Rack power telemetry

A monitoring tool (DCIM, PDU collector, NMS script) pushes the draw it measured on a rack
with a `power:write` account:

```sh
curl -X PUT -H "Authorization: Bearer <token>" -H "Content-Type: application/json" \
  -d '{"watts":3120.5,"source":"pdu-a.rack12","measured_at":"2026-12-27T09:15:00+01:00"}' \
  https://rerack.example.com/integrations/v1/racks/12/power
```

`200` returns the stored measurement with `measured_at` in UTC. The rack must belong to
the account's open project (`404` for an `internal` or another project's rack, `409` once
the project is closed). Each rack keeps only its latest measurement: an identical replay
is `200` (safe to retry), an older one or a different one at the same instant `409`, and
one more than 5 minutes ahead of the server clock `400`. Push in time order and keep
clocks in sync.

The rack page shows the planned cabled load next to the measurement, its source and time,
marks it stale after 15 minutes and reloads it only on *Refresh*. Signed-in readers get
the same value from `GET /api/v1/racks/{id}/power`.

Limits: Re::Rack stores no history and polls nothing (no SNMP Get); send history to your
monitoring system. The measurement changes no planned load, power alert, threshold,
report or capacity search.

### Alert webhook

Set `WEBHOOK_URL` to an absolute `https://` URL without credentials, query or fragment,
and `WEBHOOK_SECRET` to at least 32 bytes used byte for byte, e.g. `openssl rand -hex 32`.
Each alert episode (the same open and clear as [SNMP](#snmp-informs), with its own ids)
is one `POST`:

```http
POST /hooks/rerack HTTP/1.1
Content-Type: application/json
User-Agent: Re-Rack-Webhook/1
Idempotency-Key: alert-31-open
X-ReRack-Timestamp: 1798270200
X-ReRack-Signature: sha256=<hex HMAC-SHA256(secret, timestamp + "." + body)>

{"version":1,"event_id":"alert-31-open","episode_id":31,"trigger":"reservation-expired","object_kind":"server","object_id":118,"state":"open"}
```

The receiver should:

1. Recompute the HMAC over the timestamp header, a `.` and the raw body bytes, and compare
   it in constant time. Reject otherwise.
2. Reject a timestamp more than 5 minutes from its clock (replay). Each retry is signed
   again with a fresh timestamp.
3. Deduplicate on `Idempotency-Key` (= `event_id`, identical on every retry), keeping keys
   at least a day.
4. Answer any `2xx` within 10 seconds. The body is ignored.

The body carries only ids and codes, for every project and `internal` objects alike, with
no project id: Re::Rack has one webhook endpoint per instance.

**TLS.** TLS 1.2 or later, verified against the image's system roots (no custom CA),
HTTP/2 when offered. No proxy from the environment, no redirects followed: a `3xx` counts
as a failure.

**Delivery.** Webhooks have their own database queue, checked every 30 seconds apart from
the alert tick, so neither SNMP nor mail delays them. Retries, ordering and limits are
those of SNMP Informs: 5, 10, 20, 40 and 80 minutes, abandoned after the sixth attempt
(`webhook trap abandoned`; failures log `webhook trap failed, will retry`), first failure
ends the round, a close never before its open. Episodes are tracked only while the webhook
is set. Watch `rerack_alert_webhook_pending` and those log lines.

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

`docker-compose.yml` follows `latest`, which the publish workflow moves on every push to
`main`, not on tags. To pin a release, set the `re-rack` image to the git tag exactly,
`v` included: `ghcr.io/lord-zuzurnc/re--rack:v0.10.0`, not `:0.10.0`. Each tag pushed
gets that image only after CI passes, so check that it exists before pulling. The
PostgreSQL image is pinned to 18.x: a new major version needs a dump and restore, not
just a new tag.

### Upgrading to 0.10.0

Starting from 0.9.28b or earlier 0.9.x (see also [Migrating from 0.9.x](#migrating-from-09x)
for mail):

1. Take and check a dump as in [Backup and restore](#backup-and-restore), app running.
   The first 0.10.0 boot adds tables (audit, outboxes, alert episodes, ticket links, rack
   power) and rewrites old report failure details (below); there is no downgrade, so that dump is the way back to 0.9.x.
2. Pin `image: ghcr.io/lord-zuzurnc/re--rack:v0.10.0` in `docker-compose.yml`, then
   `docker compose pull re-rack` and `docker compose up -d`, and check `/healthz`.
3. If it exits with `startup failed` at a `... settings` step, nothing was migrated:
   0.10.0 checks `PORT` (1 to 65535), `PUBLIC_URL` (an `http(s)` address, now refused
   with `user:password@`), `ALERT_INTERVAL`, `REPORT_*_SPEC` and the optional supervision
   and integration variables before touching the database. Fix the named variable and
   start again. At a later step (`db connect`, a `migrate ...` step, `redact report
   details` or after), part of the migration may already have run: fix the cause and
   start 0.10.0 again, or restore the step 1 dump to go back to 0.9.x.

The audit trail, the alert-mail queue and the new view and rack tools are on after the
upgrade. Only supervision, integrations and the webhook stay off until their variables are
set, so an unchanged `.env` (with mail set) starts as before.

**Old report failure details.** Before 0.10.0, a failed scheduled-report run stored the raw
error as its *last run* sentence: it could quote database errors or the mail relay's
reply, recipient addresses included, to everyone who sees that schedule. 0.10.0 stores
only the error kind, and on every boot, after migrating, rewrites any older failed-run
sentence to `report not generated (redacted)` or, when the report was stored,
`report <id> stored, but not mailed to everyone (redacted)`. Status, times and stored
reports are unchanged; a sentence already in the new form is kept. The step 1 dump, and
older dumps, still hold the old sentences: keep them as private as before, and purge them
under your retention policy.

## For contributors

### Tests

```sh
make test            # go vet + Go unit tests with coverage
make tools           # installs Gremlins v0.6.0
make test-mutation   # Gremlins, fails below 97% efficacy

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
- SMTP attempts have a 30-second deadline to connect and send. Alert mails get at most
  6 attempts.
- `GET /api/v1/audit` returns at most 200 events per page.
- Syslog queues at most 1024 lines in memory. SNMP Informs and webhooks get at most 6
  attempts; a metrics scrape's database probes are bounded to 2 seconds.
- Integration lists return at most 200 rows per page; a ticket body is at most 4096 bytes.

## License

MIT. See [`LICENSE`](LICENSE).
