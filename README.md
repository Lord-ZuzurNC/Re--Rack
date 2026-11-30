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

Project roles gate the decision on reservation requests only, see
[Reservation requests](#reservation-requests).

## API

Every entity of DESIGN §2 has the same JSON CRUD routes under `/api/v1/<resource>`:
`POST` (create), `GET` (list), `GET /{id}`, `PUT /{id}` (full replace), `DELETE /{id}`.

Resources: `buildings`, `floors`, `rooms`, `rack-spaces`, `tables`, `stock-areas`,
`power-sockets`, `racks`, `servers`, `equipment`, `non-rack-equipment`, `power-supplies`,
`projects`, `power-cables`.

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

### Rack mounting (DESIGN §7)

A `server` has a `size` (1-5 U); `equipment` and `power-supply` have a `size_u` (at least
1). In a rack they also carry:

| Item                   | Fields                                                                    |
| ---------------------- | ------------------------------------------------------------------------- |
| `server`, `equipment`  | `u_position` (required) and `rail` (`front` / `rear`, required when `depth` is `front`) |
| `power-supply`         | `mount_mode`: `rack-u` with a `u_position` (always on the rear rail, so no `rail` field), or `0u` (on the frame, no `u_position`) |

`u_position` is the human U value of the item's bottom unit, from `1`, in steps of `0.5`
(`12.5` is U12.5). A `front-to-rear` item takes both rails: its `rail` is ignored and
stored `null`, as is a `0u` power-supply's `u_position`. Anywhere but a rack (stock-area,
power-socket) these fields mean nothing and are stored `null` whatever is sent.

Every create or update of an item in a rack is checked against the rack and its other
contents: `422` for a `front-to-rear` item or the rear rail on a `2-posts` rack, or a
position outside the rack; `409` for an overlap with an item on a shared rail (`conflict:
U4.5-U6.5 overlaps server 2 "web-01"`). Changing a rack's `height` or `shape` is refused
(`409`) when something it holds would no longer fit.

**Moves** are plain `PUT`s of the item with a new parent (and, into a rack, a new mount).
A `PUT` that changes an item's parent, mount (`u_position`, `rail`, `mount_mode`) or
`project_id` is a move: it takes a `system-engineer` or `project-manager` of the project the
item belongs to now (its stored `project_id`), else `403`. Into a new rack, that rack's
project must be the item's own too, or the rack is tagged `internal` and carries
`<item's project tag>::srv`; else `403` naming both projects. Any other container
(rack-space, stock-area, table, power-socket) belongs to no project and takes the item. An
`admin` may move anything anywhere, and any `tech` may move an `internal` rack or server
(it has no project), anywhere. Other edits only need `tech`.

| Move                                   | Request                                                             |
| -------------------------------------- | ------------------------------------------------------------------- |
| rack to another rack-space             | `PUT /racks/{id}`, `parent_type: rack-space`; the rack-space must be empty (`409`) |
| server/equipment/power-supply to a rack | `PUT /<items>/{id}`, `parent_type: rack` + `u_position`/`rail` (or `mount_mode`) |
| power-supply to a power-socket         | `PUT /power-supplies/{id}`, `parent_type: power-socket`             |
| any item to a stock-area               | `PUT /<items>/{id}`, `parent_type: stock-area`                      |

**Deleting a rack** that still holds something needs a choice for its contents:

- `DELETE /racks/{id}?to_stock_area={stockAreaID}`: moves them to that stock-area,
  unmounted, then deletes the rack (`422` if the stock-area does not exist).
- `DELETE /racks/{id}?cascade=true`: deletes the rack and everything in it.
- Neither: `409`, as for any non-empty container. An empty rack deletes without either.

A rack-space holding a rack is emptied by moving or deleting that rack first. Every other
container (`building`, `floor`, `room`, `table`, `stock-area`, `power-socket`) still
refuses deletion while it holds anything, and ignores these parameters.

### Power (DESIGN §8)

`server`, `equipment`, `non-rack-equipment` and `power-supply` carry `power_mode`,
`single` (the default when left out) or `redundant`. The three objects may declare
`power_usage`, a `power-supply` `maximum_draw`, both
`{"value": <positive>, "unit": "W|kW|VA|kVA|A|V"}` or `null`.

A power cable is `{"consumer_kind","consumer_id","provider_kind","provider_id"}` under
`/api/v1/power-cables`: an object (`server`/`equipment`/`non-rack-equipment`) into a
`power-supply` or straight into a `power-socket`, or a `power-supply` into a
`power-socket` (`422` otherwise). A consumer takes 1 cable when `single`, 2 when
`redundant`, whatever they land on: one more, or a second cable between the same two
ends, is `409`, and so is turning a consumer `single` while it has 2. A `power-supply`
takes at most `outlet_count` object cables: one more is `409`, and so is lowering
`outlet_count` below them; its own cable to a socket is not an outlet. Unplug with
`DELETE /power-cables/{id}`; deleting either end drops its cables.

Read-only, computed on every read, never refusing a write:

- `power-socket`: `shared_socket`, true with 2+ cables on it, objects and power-supplies
  alike.
- `power-supply`: `load_watts` (the `power_usage` of every object cabled to it, in watts;
  an object cabled straight to a socket is in no load),
  `maximum_watts` (`maximum_draw` in watts), `power_alert` (`load_watts` strictly over
  `maximum_watts`), `load_uncomputed` (why no alert is computed: no `maximum_draw`, or
  one in `V`; `""` otherwise) and `incomparable_loads` (`[{kind,id,name}]`: loads whose
  `power_usage` is in `V`, left out of `load_watts`).

Conversion assumes **230 V single-phase mains, always** (`A` × 230), `VA` = `W`, and treats
`V` as not convertible: see DESIGN §8.

```sh
curl -H "$AUTH" -X POST localhost:2463/api/v1/power-cables \
  -d '{"consumer_kind":"server","consumer_id":4,"provider_kind":"power-supply","provider_id":2}'
```

### Projects, ownership and tags (DESIGN §3-4)

Every resource but `projects` carries `tags`, a sorted, deduplicated list of free-form
tags. Only the five object kinds (`rack`, `server`, `equipment`, `non-rack-equipment`,
`power-supply`) also carry `project_id`, their owning project:

- It is mandatory (`422` when `null` or left out), except on a `rack` or `server` tagged
  `internal`, which has none: an object has exactly one of the two, never both, never
  neither. It must exist (`422`).
- A `server`, `equipment` or `power-supply` written into a rack with no `project_id`, and
  not tagged `internal`, gets the rack's, stored on the item: the only inheritance there is.
  An `internal` rack has nothing to hand down, so an item mounted there needs its
  own. A `PUT` that leaves `project_id` out of a rack-mounted item resets it to the rack's.
- Containers (`building`, `floor`, `room`, `rack-space`, `table`, `stock-area`,
  `power-socket`) have no project at all: a body sending `project_id` to one is refused
  (`422`), `null` included.

`projects` carry shared `tags` too (never `internal`), next to their own `tag` derived
from `project_name`.

Tags are written with the item: `tags` in a `POST`/`PUT` replaces the stored list (`[]`
clears it); leaving `tags` out of a `PUT` keeps it. A plain tag (no `::`) is accepted
anywhere and added or removed by anyone who may write. Tags the item keeps unchanged are
never re-judged, whoever saves it. Two kinds of tag are special:

- `internal` marks a `rack` or `server` as shared infrastructure no project owns: `422` on
  any other kind, and `422` while the item has a `project_id` of its own, both ways (clear
  the one before setting the other, in two writes). Only an `admin` may add or remove it
  (`403` otherwise).
- A relation tag marks `internal` material as used by a project without being owned by it.
  Checked in this order: the prefix must be an existing project's `tag`, the item must be
  tagged `internal` (`422` otherwise, also when clearing `internal` would leave it behind),
  then `<project tag>::srv` only on a `rack` (that project's hardware may be placed there),
  `<project tag>::vm` only on a `server` (it hosts that project's VMs); any other `::`
  suffix is refused. Only a `system-engineer` or `project-manager` of the project it names,
  or an `admin`, may add or remove it (`403` otherwise); relations of several projects
  may sit on one item.

`GET /api/v1/<resource>?tag=<tag>` lists only the items carrying that tag, e.g.
`/servers?tag=acme::vm` for the servers hosting the `acme` project's VMs.

```sh
curl -H "$AUTH" -X PUT localhost:2463/api/v1/servers/4 -d '{"name":"web-01","parent_type":"rack",
  "parent_id":2,"size":1,"depth":"front","u_position":1,"rail":"front",
  "tags":["internal","acme::vm"]}'
```

Deleting a project is refused (`409`) while an object has it as `project_id` or a relation
tag names it. For the same reason, renaming a project so that its `tag` changes
is refused while relation tags name it. Deleting an item deletes its tags.

### Reservation requests

`rack`, `server`, `equipment`, `non-rack-equipment` and `power-supply` carry
`reservation_from` / `reservation_to` (RFC 3339 timestamps, both nullable). `to` is
required once `from` is set and cannot precede it (`422`). On a non-rack-equipment they
are plain fields: no request type creates one.

A request asks for rack room for a project (DESIGN §5). Once approved it creates a
placeholder item for hardware still to arrive, owned by that project and carrying the
request's window:

- `rack-space`: `{"type":"rack-space","rack_space_id","item_kind":"rack","item":{"name","height","shape"}}`
  creates a rack in that empty rack-space.
- `rack-position`: `{"type":"rack-position","rack_id","item_kind":"server|equipment|power-supply","item":{...}}`
  creates that item in the rack; `item` holds the same fields as a `POST` of that kind
  (`size`/`size_u`, `depth`, `rail`, `u_position`, `mount_mode`...).

Both also take `project_id`, `reservation_from` (not in the past) and `reservation_to`.
`item` cannot set the parent, project, window, id or tags: the request does.

| Route | Who |
| ----- | --- |
| `POST /api/v1/requests` | a `tech` / `admin` holding any role on the target project, no exception |
| `GET /api/v1/requests`, `GET /api/v1/requests/{id}` | everyone; `can_approve` says whether the reader may decide it now (an override included) |
| `POST /api/v1/requests/{id}/approve`, `.../reject` | a `system-engineer` or `project-manager` of the request's project, no one else (`admin` included); a `system-engineer` never on a request they filed |
| `GET /api/v1/me` | everyone: the logged-in account |

Filing checks the placeholder exactly as a `POST` of it would (fields, container,
project, placement against the rack's current contents), so an impossible request is
refused at once (`422` / `409`). A pending request occupies nothing: two may ask for the
same slot. Approving re-checks against the current contents; the first approved wins and
the other's approval is a `409` naming the item in the way (it stays pending, to be
rejected). Either role decides alone; there is no sign-off chain. The decision records
`decided_by`, `decided_at` and `decided_by_role`. A `project-manager` of the project may
redo a decision whose `decided_by_role` is `system-engineer`: rejecting an approved request
deletes its placeholder (a `409` if anything was placed in it since, and nothing changes),
approving a rejected one creates it as a first approval would. Any other decision on a
request that is not pending is a `409`, a project-manager's decision being final. Moving
the resulting item is the ordinary move of any item.

### Milestones and alerts (DESIGN §11)

`milestone-events` (`{"project_id", "name", "from", "to", "advance_days"}`, RFC 3339 dates,
both ends counted as whole UTC days, `to` not before `from`, `advance_days` at least 0)
use the CRUD routes above. Writing one (create, update, delete) takes an `admin` or a
`system-engineer` / `project-manager` of its project, of both projects when an update
moves it (`403` otherwise); everyone reads them. A project with events cannot be deleted
(`409`).

A scheduler in the app checks every `ALERT_INTERVAL` (a Go duration, `5m` by default):

| Trigger | True while |
| ------- | ---------- |
| `reservation-near-expiration` | `reservation_to` is today or within the next 7 days (`scheduler.NearExpirationDays`) |
| `reservation-expired` | `reservation_to`'s day is past |
| `power-alert` | a power-supply's `power_alert` (DESIGN §8) is set |
| `milestone-advance` | from `advance_days` before a milestone's `from` to the end of its `to` |

Each newly true trigger reaches every `admin` and every account holding a project role on
the object's project (admins only for an `internal` rack or server), once per account: a
tick that finds the same condition already alerted does not re-send it, and a condition
that clears and comes back alerts again. Each recipient gets it in-app, by mail (the app
log, until a mailer is wired), and as a `POST` of `{"trigger", "object_kind",
"object_id", "project_id", "message"}` to the account's `webhook_url` when it has one (an
`http`/`https` URL, set by an admin on `accounts`). A failed mail or webhook is logged,
not retried.

| Route | Who |
| ----- | --- |
| `GET /api/v1/notifications` | the logged-in account: its own in-app alerts, newest first |
| `POST /api/v1/notifications/{id}/read` | the same, on one of its own (`404` for anyone else's) |

### Reports (DESIGN §12)

A report is a PDF: a summary (projects in use vs. inventory only, ongoing alerts), then a
chapter per project in scope with its items, its milestones, a plan of each floor holding
something in its scope and an elevation of each rack in it. Plans and elevations are
vector SVG drawn server-side, with their labels as real, selectable PDF text.

| Route | Who |
| ----- | --- |
| `POST /api/v1/reports` `{"type": "global-report"}` | an `admin` |
| `POST /api/v1/reports` `{"type": "project-report", "project_id"}` | an `admin`, or any role on that project |
| `GET /api/v1/reports` | everyone: the reports they may view (same rule), newest first, each with `created_by` |
| `GET /api/v1/reports/{id}/pdf` | the same rule, else `403` |
| `GET /api/v1/reports/allowed` | everyone: the project ids (`0`: global) they may report on and schedule |
| `GET /api/v1/scheduled-reports` | everyone: the schedules they may view, each with its computed `recipients` |
| `POST /api/v1/scheduled-reports` `{"project_id", "cadence", "last_alerts"}` or `{..., "alerts_from", "alerts_to"}` | an `admin` (any scope, `project_id` null for global), a `system-engineer` / `project-manager` (their project) |
| `DELETE /api/v1/scheduled-reports/{id}` | the same as scheduling it |

A viewer generates and schedules nothing. `cadence` is `daily` (midnight UTC), `weekly`
(Sunday) or `monthly` (the 1st). A run stores a `scheduled` report of the schedule's scope,
bundling the last `last_alerts` alerts or those fired from `alerts_from`'s day to
`alerts_to`'s, and mails each recipient where to fetch it. Recipients are never given:
they are the accounts that may view the report and have logged in at least once
(`last_login_at` on `accounts`, set by `auth/verify`).

### View export (DESIGN §14)

`GET /api/v1/views/{view}/export?format=...` exports a view as the account sees it, so
every role may call it, a `viewer` included. The query carries the view's state as its
URL does: the filter (`project`, `tag`, `name`, `free_u`, `power`, `reservation`),
`building` and `floor` for `global-visual`, `sort` (a device-list column: `name`, `kind`,
`rack`, `height`, `rackSpace`, `room`, `building`, `project`) and `desc=1` for
`device-list`.

| View | `format` |
| ---- | -------- |
| `global-visual` | `svg`: the floor's plan, in scope lit, the rest dimmed; `pdf`: what is in scope on the floor, then the plan |
| `rack-view` | `svg`: the racks in scope side by side; `pdf`: what is in scope outside any rack, then the racks two to a page |
| `device-list` | `pdf` only: the rows in scope, sorted, as a native table (`svg` is `422`) |

Errors return `{"error": "..."}` with `400` (malformed request), `404` (unknown id), `422`
(invalid field, container, placement, project or tag) or `409` (rack-space already holds a
rack, an overlapping placement, deleting a container that still holds something or a
project still referenced, or a duplicate).
Auth errors are `401` and `403`, see above.

## Frontend

- `/login/`: request a login token for an email, paste the token from the app log, log in.
  The session token is kept in `localStorage` and sent as `Authorization: Bearer` on every
  API call; a `401` drops it and goes back to the login page.
- `/global-visual/`, `/rack-view/`, `/device-list/`: the three views of DESIGN §10, linked
  from the home page, sharing one filter bar (project, tag, name, free U, power, reservation
  status) kept in the URL. global-visual has building tabs and floor sub-tabs over the
  read-only plan, with what is in scope lit, and hovering a rack-space previews its rack.
  rack-view puts the racks in scope side by side (front and rear), and hovering an object
  shows its details. device-list is a sortable table, and a row opens the rack page, or
  the building plan on the object's room. DESIGN §10 says what each filter means. Each
  view has **Export SVG** / **Export PDF** buttons (device-list: PDF only) exporting what
  it shows under the current filter, floor and sort.
- `/calendar/?month=YYYY-MM`: the month's milestone-events, each highlighted in its
  project's color over its window, with a form to add one and a delete per event. While a
  window is on today, global-visual and rack-view pulse that project's objects (and the
  rack-spaces, tables and stock-areas holding them) in its color. The home page, the views
  and the calendar show the in-app notifications, unread count first, each markable read.
- `/reports/`: generate a global-report or a project-report (only what the account may),
  every report it may view with who created it, each opened as a PDF; the scheduled
  reports with their computed recipients, and a form to schedule one.
- `/building/?id=<id>&floor=<id>[&room=<id>]`: the plan editor. Floors are tabs. Tools: draw walls
  (click grid points, then **Save walls**), add a room / table / stock area (click to drop a
  default rectangle), move / deform (drag a corner freely, `Ctrl`+drag to resize keeping the
  ratio around the opposite corner, `Shift`+drag to move one face; drag a rack-space, click
  it to rotate it), add a rack-space, and power-socket line (pick a count and a type, click
  the two ends; one socket is created per point, both ends included). Apart from walls,
  every change is saved as soon as it is made. A selected rack-space links to its rack, or
  offers a form to add one. Below the plan, the current room's non-rack equipment (on its
  tables) is listed with its cables, and a form places one on a table with its project,
  power input and power usage.
- `/rack/?id=<id>`: a rack's contents per rail (front, rear, off the U grid), a form to
  place a new server / equipment / power-supply, a move action per item (to another rack at
  a U position, to a stock-area, or a power-supply to a power-socket), moving the rack to
  an empty rack-space or a stock-area, and deleting it (a non-empty rack asks: move its
  contents to a stock-area, pre-selected when its room has exactly one, or delete
  everything). The form keeps to the U range and greys out what a `2-posts` rack cannot
  take; anything else the API refuses is shown as it says it. The home page lists racks.
  Placing an item also sets its power input (`single`/`redundant`) and an optional
  power usage (maximum draw for a power-supply). Each item lists its cables with
  **Unplug**, and while its mode allows another, a **Plug into** picker (power-supplies and
  power-sockets for an object, a full power-supply greyed out; power-sockets for a
  power-supply) previewing the power-supply's load after the cable, or warning that the
  socket is already in use. A power-supply shows its load against its maximum draw, its
  outlets in use, the power alert, any load left out (in `V`), and a shared-socket warning
  on a socket cable. The building plan rings a shared power-socket in red with a `Y`, and
  lists the floor's.
- Projects: the home page lists them and creates one (code, name, optional shared tags).
  The rack page (for the rack and each item in it) shows each object's project on one line
  (`Project: Acme (acme)` / `none (internal)`), its shared tags, and its relation tags
  apart (`Hosts for: acme::vm`); **Edit project/tags** sets the project and replaces the
  tags (comma-separated), and says up front when the pair would be refused. The building
  page shows and edits the tags of the building, the current room and the selected
  rack-space (**Edit tags**, no project). Adding a rack asks for its project (or
  `internal`, admin only); placing an item defaults to the rack's project, and makes the
  pick required on an `internal` rack.
- `/requests/` (linked from the home page): requests to decide (Approve / Reject, or
  Override: Approve / Override: Reject on a system-engineer's decision), the reader's own, and all of them; a form per request type (rack positions on an existing
  rack, a new rack in an empty rack-space).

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

`internal/pdf`'s test renders a report and measures it with `pdftoppm` and `pdftotext`
(poppler-utils): every label's glyph box must sit centred in its box, every rack item's
color where the layout puts it. Without those tools it is skipped.

Gremlins only mutates code covered by tests, so its "Not covered" mutants point at code
without unit tests. CI (`.github/workflows/ci.yml`) runs both targets and the frontend
build on every push and pull request.
