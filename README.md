# Re::Rack

Rack Reservation app. See [`docs/DESIGN.md`](docs/DESIGN.md) for the
design and [`docs/ROADMAP.md`](docs/ROADMAP.md) for the plan.

## Run

```sh
cp .env.example .env   # then set POSTGRES_PASSWORD and ADMIN_BOOTSTRAP_EMAIL
docker compose up -d --build
curl localhost:2463/healthz   # {"status":"ok","db":"ok"}
```

The app serves the frontend and the API on `http://localhost:2463`.

## Accounts and login

There are no passwords. Logging in exchanges a single-use login token, mailed to the
account's email, for a session token:

```sh
curl -X POST localhost:2463/api/v1/auth/request-link -d '{"email":"admin@example.com"}'
curl -X POST localhost:2463/api/v1/auth/verify -d '{"token":"<login token>"}'
# {"token":"<session token>","expires_at":"..."}
curl -H 'Authorization: Bearer <session token>' localhost:2463/api/v1/buildings
```

- `request-link` always answers `200`, whether or not the email has an account. A login
  token is valid 15 minutes and works once; a session lasts 24 hours, then log in again.
- **No mail server is wired yet.** Messages go to the app log (`docker compose logs app`),
  login token included. Anyone who can read that log can log in as any account that
  requests a link. A real mailer implements the `Mailer` interface in `internal/mail`.
- **First admin:** on boot, if the `accounts` table is empty and `ADMIN_BOOTSTRAP_EMAIL`
  is set, that email becomes an `admin` account. After that only an admin creates
  accounts, and creating one mails its first login token.

Every `/api/v1/*` route except `/api/v1/auth/*` needs `Authorization: Bearer <session
token>` (`401` without a valid one). The global role then decides (`403` when refused):

| Global role | Entities (`GET`) | Entities (`POST`/`PUT`/`DELETE`) | `accounts`, `project-memberships` |
| ----------- | ---------------- | -------------------------------- | --------------------------------- |
| `viewer`    | yes              | no                               | no                                |
| `tech`      | yes              | yes                              | no                                |
| `admin`     | yes              | yes                              | yes                               |

`accounts` (`{"email", "global_role"}`) and `project-memberships` (`{"account_id",
"project_id", "role"}`, role `engineer` / `system-engineer` / `project-manager`) use the
same CRUD routes as the entities below. A `viewer` cannot hold a project role, so the API
rejects a membership for a viewer (`422`) and refuses to turn a member into a viewer
(`409`). An account or project that still has memberships cannot be deleted (`409`).

Project roles do not gate any route yet. The rules for filing, approving and moving
requests (DESIGN §5) live in `internal/authz` and get wired in once requests exist.

## API

Every entity of DESIGN §2 has the same JSON CRUD routes under `/api/v1/<resource>`:
`POST` (create), `GET` (list), `GET /{id}`, `PUT /{id}` (full replace), `DELETE /{id}`.

Resources: `buildings`, `floors`, `rooms`, `rack-spaces`, `tables`, `stock-areas`,
`power-sockets`, `racks`, `servers`, `equipment`, `non-rack-equipment`, `power-supplies`,
`projects`.

Containers with a single possible parent reference it by id (`building_id`, `floor_id`,
`room_id`). Items that can sit in several kinds of container use `parent_type` +
`parent_id`, e.g. a server: `{"parent_type": "rack", "parent_id": 3}` or
`{"parent_type": "stock-area", ...}`. Following these references with `GET` walks any item
up to its building.

```sh
AUTH='Authorization: Bearer <session token>'
curl -H "$AUTH" -X POST localhost:2463/api/v1/buildings -d '{"name":"HQ"}'
curl -H "$AUTH" -X POST localhost:2463/api/v1/floors -d '{"name":"F1","building_id":1}'
```

Plan fields (DESIGN §6) are in millimetres on one floor-plan coordinate system and are
`null` until the thing is drawn: a building's `walls` (ordered `[{"x","y"}, ...]`, at least
2 points, all on the 100 mm grid, no point repeating the previous one), the `corners` of a
room, table or stock-area (exactly 4 points), and the `x`/`y` of a rack-space or
power-socket (set together). A rack-space also has an `orientation` in degrees, `[0, 360)`,
default `0`.

Errors return `{"error": "..."}` with `400` (malformed request), `404` (unknown id), `422`
(invalid field or container) or `409` (rack-space already holds a rack, deleting a
container that still holds something, or a duplicate). Auth errors are `401` and `403`, see
above.

## Frontend

- `/login/`: request a login token for an email, paste the token from the app log, log in.
  The session token is kept in `localStorage` and sent as `Authorization: Bearer` on every
  API call; a `401` drops it and goes back to the login page.
- `/building/?id=<id>&floor=<id>`: the plan editor. Floors are tabs. Tools: draw walls
  (click grid points, then **Save walls**), add a room / table / stock area (click to drop a
  default rectangle), move / deform (drag a corner freely, `Ctrl`+drag to resize keeping the
  ratio around the opposite corner, `Shift`+drag to move one face; drag a rack-space, click
  it to rotate it), add a rack-space, and power-socket line (pick a count and a type, click
  the two ends; one socket is created per point, both ends included). Apart from walls,
  every change is saved as soon as it is made.

`npm run dev` in `frontend/` proxies `/api` to a backend on `:2463`.

## Testing

```sh
make test            # go vet + unit tests with coverage
make tools           # installs Gremlins v0.6.0 (github.com/go-gremlins/gremlins)
make test-mutation   # gremlins unleash; fails if any covered mutant lives

cd frontend
npm test                # Vitest
npm run test:mutation   # Stryker on src/lib/**/*.ts; fails below 100%
```

Gremlins only mutates code covered by tests, so its "Not covered" mutants point at code
without unit tests. CI (`.github/workflows/ci.yml`) runs both targets and the frontend
build on every push and pull request.
