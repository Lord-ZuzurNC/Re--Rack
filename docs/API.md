# Re::Rack — API reference

The JSON API under `/api/v1`, as implemented. [`SPEC.md`](SPEC.md) is the source of
truth for the rules; this file says how to call them. Deployment and configuration are in
the [README](../README.md).

## Accounts and login

There are no passwords. Logging in exchanges a single-use login token mailed to the
account's email for a session. The default exchange sets the HttpOnly
`rerack_session` cookie and a readable `rerack_csrf` cookie. The JSON response contains
`expires_at`. API clients can instead request `"client":"api"` to get a bearer token in the
JSON response without setting cookies. Bearer credentials and browser cookies are issued
separately.

```sh
curl -X POST localhost:2463/api/v1/auth/request-link -d '{"email":"admin@example.com"}'
curl -X POST localhost:2463/api/v1/auth/verify -d '{"token":"<login token>","client":"api"}'
# {"token":"<API bearer token>","expires_at":"..."}
curl -H 'Authorization: Bearer <API bearer token>' localhost:2463/api/v1/buildings
```

- Public `GET /api/v1/auth/mail-mode` returns only `{"mail":true}` or `{"mail":false}`.
  The flag matches `reports/allowed` and reflects whether SMTP is configured.
- `request-link` answers `200` `{"status"}` whether or not the email has an account (plus
  `"delivery":"log"` when the server runs with `MAIL_DEV_LOG=true`: the token is on its
  stderr, never in the reply), and `429` with `Retry-After` when the same
  address asked less than a minute ago or the same client IP already asked 30 times in the
  last minute. The IP is the connection's: behind a reverse proxy every user shares the
  proxy's IP, and so its 30. While the in-memory limiter is full (4096 recent addresses and
  IPs), a new one also gets `429` until an entry expires. The mail carries a link to
  `<PUBLIC_URL>/login/?token=…` (when `PUBLIC_URL` is set) and the token. A login token is
  valid 15 minutes and works once. Asking again keeps only the newest earlier token that
  is still unexpired, so at most two tokens work at a time. A session lasts 7
  days from its last use. Renewal happens at most once an hour and refreshes the browser cookies.
  Cookies are scoped to `/` with `SameSite=Lax` and are `Secure` over HTTPS. A TLS-terminating
  proxy should set `X-Forwarded-Proto: https` and preserve the public Host.
- A browser `verify` (no `"client"`) needs a same-origin `Origin`, or a same-origin `Referer`
  when `Origin` is absent (`403` otherwise). An address matching `PUBLIC_URL` counts as the
  same origin. `"client":"api"` skips that check; any other `client` value is `400`.
- A JSON request body with anything after its JSON value is refused (`400`).
- A `{id}` path segment must be a decimal integer from 0 to 9223372036854775807
  (PostgreSQL `bigint`; 4294967295 on a 32-bit build), as must `to_stock_area` on a rack
  `DELETE`: anything else is `400` (`invalid id`).
- Past the session check, a path or method no route takes gets Go's router answer in
  plain text, not the `{"error"}` JSON: an unknown `GET` path `404`, any other method `405`
  with `Allow` (`GET, HEAD` on an unknown path).
- Timestamps (reservation windows, milestone `from`/`to`, scheduled-report `alerts_from`/
  `alerts_to`) must be in year 1 or later with a zone offset within ±14:00, else `422`.
- Every response carries `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`,
  `Content-Security-Policy: frame-ancestors 'none'; object-src 'none'; base-uri 'none'` and `Referrer-Policy: same-origin`.
- `POST /api/v1/auth/logout` revokes the presented session and clears both cookies (`204`).
  Cookie-authenticated logout requires the same CSRF checks as other writes.
- A deactivated account cannot verify a token (`401`) and its sessions stop working.
- Mail goes through the SMTP relay set by `SMTP_HOST` (see the README). Without one, the
  server refuses to start, before any migration, unless `MAIL_DEV_LOG=true`. On an
  isolated test stack, that mode sends nothing, sets `mail-mode` to `false`, and
  prints subject and body, login token included, on stderr: anyone
  who can read that output can log in as any account that requests a link. Never forward
  it to a collector or SIEM.
- **First admin:** on boot, if the `accounts` table is empty and `ADMIN_BOOTSTRAP_EMAIL`
  is set, that email becomes an `admin` account. After that only an admin creates
  accounts, in two steps, and creating one mails its first login token:
  - `POST /api/v1/accounts` `{"email", "global_role"}` creates **no** account: it stores a
    pending one and mails its address a random 6-digit code, valid 15 minutes. Reply `202`
    `{"id", "email", "global_role", "expires_at"}`; `409` if the account exists, `422` for
    a bad email or role. Asking again for the same email replaces the code.
  - `POST /api/v1/accounts/confirm` `{"id", "code"}`, with the code the new user passes
    on, creates the account (`201`, the account) and mails its first login token. A wrong
    code is `422` and counts an attempt; the fifth wrong one, like expiry, drops the
    pending account (`404` thereafter): start over. If the account cannot be created or
    its login mail fails, nothing is kept: the invitation and its code stay as they were.
  - `GET /api/v1/accounts/pending` lists unexpired invitations by email. Each entry
    contains `id`, `email`, `global_role` and `expires_at`.
  - `DELETE /api/v1/accounts/pending/{id}` cancels a live invitation and invalidates its
    code (`204`). An unknown or expired invitation returns `404`. Both pending invitation
    routes require an admin (`403` for other signed-in roles).

Protected `/api/v1/*` routes require a valid session cookie or
`Authorization: Bearer <API bearer token>` (`401` without either). `GET /api/v1/me`
returns the signed-in account. When both credentials are sent, the session cookie takes
precedence. `PUT /api/v1/me` lets every role set its own `display_name`. A viewer
sends only that field. Technicians and admins can also update `mute_mail` and
`mute_in_app`. Each mute changes only when its field contains a boolean, including
`false` to unmute.

Cookie-authenticated requests other than `GET`, `HEAD` and `OPTIONS` must echo the
`rerack_csrf` cookie in `X-CSRF-Token`. They must also send a same-origin `Origin` header
(or a same-origin `Referer` when `Origin` is absent). Missing or mismatched CSRF information
returns `403`. The pre-session `request-link` and `verify` exchanges and bearer-only calls
do not need a CSRF header.

The global role then decides which routes the account can use (`403` when refused).

| Global role | Entities (`GET`) | Entities (`POST`/`PUT`/`DELETE`) | `accounts` (every `/api/v1/accounts*` route) | `project-memberships` |
| ----------- | ---------------- | -------------------------------- | -------------------------------------------- | --------------------- |
| `viewer`    | yes              | no                               | no, `GET` included                           | `GET` only            |
| `tech`      | yes              | yes                              | no, `GET` included                           | `GET`; writes as below |
| `admin`     | yes              | yes                              | yes                                          | yes                   |

A `viewer` or `tech` lists people through `GET /api/v1/people` instead (below).

`POST /api/v1/buildings` (and applying a template) takes an `admin` (`403` otherwise); a
building name already taken, case and surrounding spaces aside, is `409` and the error
names the building. This also applies to renames and concurrent writes. On upgrade, existing
duplicates keep their IDs. The lowest ID keeps its name and later copies receive available
suffixes such as ` (2)` and ` (3)`.
`POST /api/v1/building-templates/{id}/apply` takes `{"name", "rack_prefix"}`: the new
building's name, and an optional prefix put before each created rack's name.
A template's `POST` and `PUT` validate the complete `layout` with the Apply checks before
saving, with a named error for the first rejected entity. Names are trimmed before saving
and must contain 1–80 characters after trimming (`422` otherwise). The library imports only `name`
and `layout` from the portable file. Export metadata belongs to the file envelope (SPEC §15).
`GET /api/v1/people` lists every account (`id`, `email`, `display_name`, `global_role`,
`deactivated`) to any logged-in role, for naming people and teams.

`accounts` (`{"email", "global_role", "deactivated"}`, created as above) and `project-memberships` (`{"account_id",
"project_id", "role"}`, role `engineer` / `system-engineer` / `project-manager`) use the
same CRUD routes as the entities below. Writing a membership, or a `PUT`/`DELETE` of a
project, takes an `admin` or a `project-manager` of that project (`403`); a second role
for the same account on the same project is `409`. Demoting, deactivating or deleting the
last active `admin` is `409`. A `PUT /api/v1/accounts/{id}` changing the email of an
account with history (see [Settings](#settings-and-deletion)) is `409`; emails are stored
lowercased, so a change of case alone is no change. A `viewer` cannot hold a project role, so the API
rejects a membership for a viewer (`422`) and refuses to turn a member into a viewer
(`409`). An account or project that still has memberships cannot be deleted (`409`).
An account carries its own alert settings too, see [Settings](#settings-and-deletion).

Project roles gate the decision on reservation requests, see
[Reservation requests](#reservation-requests), and creating, moving or deleting an object
(rack, server, equipment, non-rack-equipment, power-supply): a `system-engineer` or
`project-manager` of its project, or an `admin`, else `403` (SPEC §5). A create runs
the usual validation first (`422`), then this check on the project it ends up with, set
or inherited, and the move's landing rule into a rack. An `internal` one needs an
`admin` to create; any `tech` may delete it, and any `tech` may delete a `power-socket`.
A `building`, `floor`, `room`, `rack-space`, `table` or `stock-area` is deleted by an
`admin` only (`403` otherwise; the editor history below also lets its creator undo the
creation), and only once empty (`409`).

## API

Every entity of SPEC §2 has the same JSON CRUD routes under `/api/v1/<resource>`:
`POST` (create), `GET` (list), `GET /{id}`, `PUT /{id}` (full replace), `DELETE /{id}`.
Before replacing an object, the browser fetches its current state and applies the
edited fields to it.

Resources: `buildings`, `floors`, `rooms`, `rack-spaces`, `tables`, `stock-areas`,
`power-sockets`, `racks`, `servers`, `equipment`, `non-rack-equipment`, `power-supplies`,
`projects`, `power-cables`, `milestone-events`, `building-templates`, plus `accounts`
(no plain `POST`, see above) and `project-memberships`. `power-cables` has no `PUT`
(`405`): unplug and replace a cable.

Generic resource lists accept `parent_type` and `parent_id` together, for example
`GET /api/v1/servers?parent_type=rack&parent_id=3`. The same pair works for entities
with a fixed parent, such as `GET /api/v1/rooms?parent_type=floor&parent_id=2`.
On racks, servers, equipment, non-rack equipment, power supplies, milestone events
and project memberships, `project_id` filters by the stored project ID. The filters
combine with each other and with `tag` where applicable. IDs are positive integers.
Incomplete, malformed or unsupported filters return `400`. A valid filter with no
matches returns `[]`. List permissions and ID order are the same with or without a filter.

Send `Accept-Encoding: gzip` to receive compressed JSON with `Content-Encoding: gzip`.
JSON responses include `Vary: Accept-Encoding`.

Containers with a single possible parent reference it by id (`building_id`, `floor_id`,
`room_id`). Anything that can sit in several kinds of container uses `parent_type` +
`parent_id`, e.g. a server: `{"parent_type": "rack", "parent_id": 3}` or
`{"parent_type": "stock-area", ...}`; a stock-area: `{"parent_type": "room", ...}`, or
`{"parent_type": "floor", ...}` for one on a floor outside any room. Following these references with `GET` walks any item
up to its building.

```sh
AUTH='Authorization: Bearer <API bearer token>'
curl -H "$AUTH" -X POST localhost:2463/api/v1/buildings -d '{"name":"HQ"}'
curl -H "$AUTH" -X POST localhost:2463/api/v1/floors -d '{"name":"F1","building_id":1}'
```

Plan fields (SPEC §6) are in millimetres on one floor-plan coordinate system and are
`null` until the thing is drawn: a building's `walls` (ordered `[{"x","y"}, ...]`, at least
2 finite points, no point repeating the previous one), the `corners` of a
room, table or stock-area (4 points or more, in order around the shape; a stock-area's on the floor plan when it sits
on a floor, relative to its room's first corner when in a room, as a table's), and the `x`/`y` of a rack-space or
power-socket (set together). A rack-space also has an `orientation` in degrees, `[0, 360)`,
default `0`.

A `PUT /api/v1/buildings/{id}` changing walls must keep every drawn room on every
floor inside the wall footprint. Rooms can share the boundary. An open outline with
three or more points uses the closing edge for containment. A two-point diagonal
retains its legacy rectangular footprint. Clearing the walls (`null`) removes the
boundary. A refused save returns `409` and names the room and floor.

`POST /api/v1/buildings/{id}/origin` takes the current `walls` and the `from` and
`to` positions of one wall corner. An optional `draft` supplies the editor's
unsaved outline when the corner is a draft vertex. The endpoint translates the
stored plan by the difference in a single transaction. The response includes `walls`, `rooms` and `stock_areas` with
translated building-relative coordinates. The editor sends `to: {"x":0,"y":0}` to
set the origin, and reverses the translation to undo it. A stale wall list returns
`409`.

`POST /api/v1/power-sockets/batch` accepts either `{"sockets":[...]}` to create a line
or `{"remove":[...]}` with socket IDs to undo one. The transaction rolls back on
validation or deletion conflict, including an attempt to remove connected cables.

For the building editor's create and delete history, spatial entities and templates
accept `?editor_history=create` on POST and return the new `item` and `undo_token`.
`DELETE ?editor_history=protect` accepts that token in `X-Editor-Undo` to undo
creation of that item in the same authenticated session. It refuses to delete
connected cables, requests or alerts. Explicit `DELETE ?editor_history=report`
uses ordinary delete permissions and returns the pre-delete item and its
`effects`, with flags for removed cables and related requests or alerts.

### Rack mounting (SPEC §7)

A `server` has a `size` (1-5 U); `equipment` and `power-supply` have a `size_u` (at least
1). In a rack they also carry:

| Item                   | Fields                                                                    |
| ---------------------- | ------------------------------------------------------------------------- |
| `server`, `equipment`  | `u_position` (required) and `rail` (`front` / `rear`, required when `depth` is `half`) |
| `power-supply`         | `mount_mode`: `rack-u` with a `u_position` (always on the rear rail, so no `rail` field), or `0u` (on the frame, no `u_position`) |

`u_position` is the human U value of the item's bottom unit, from `1`, in steps of `0.5`
(`12.5` is U12.5). `depth` is `full` (the whole rack depth) or `half` (one rail's). A `full` item takes both rails: its `rail` is ignored and
stored `null`, as is a `0u` power-supply's `u_position`. Anywhere but a rack (stock-area,
power-socket) these fields mean nothing and are stored `null` whatever is sent.

Every create or update of an item in a rack is checked against the rack and its other
contents: `422` for a `full`-depth item or the rear rail on a `2-posts` rack, or a
position outside the rack; `409` for an overlap with an item on a shared rail (`conflict:
U4.5-U6.5 overlaps server 2 "web-01"`). Writes into one rack or rack-space lock it first,
so of two concurrent writes taking overlapping U, or a second rack in one rack-space, the
second gets `409`. Changing a rack's `height` or `shape` is refused
(`409`) when something it holds would no longer fit.

The rack and object pages check affected inventory, requests, milestone events and
power cables before changes. Acknowledgment is local to the UI. No confirmation
field is sent with a move, project change or deletion. Failed reads do not imply
empty results, and the UI withholds Plug until cable capacity is known.

**Moves** are plain `PUT`s of the item with a new parent (and, into a rack, a new mount).
A `PUT` that changes an item's parent, mount (`u_position`, `rail`, `mount_mode`) or
`project_id` is a move: it takes a `system-engineer` or `project-manager` of the project the
item belongs to now (its stored `project_id`), else `403`. Into a new rack, that rack's
project must be the item's own too, or the rack is tagged `internal` and carries
`<item's project tag>::srv`; else `403` naming both projects. Any other container
(rack-space, stock-area, table, power-socket) belongs to no project and takes the item. An
`admin` may move anything anywhere, and any `tech` may move an `internal` object (it has
no project), anywhere. Other edits only need `tech`.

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
- Either choice moves or deletes each item in it, so needs the right to (`403` naming
  the first project in the way).

A rack-space holding a rack is emptied by moving or deleting that rack first.
The editor checks known occupancy before confirmation. The server still returns
`409` with the blocking rack if the plan is stale. Every other
container (`building`, `floor`, `room`, `table`, `stock-area`, `power-socket`) still
refuses deletion while it holds anything, and ignores these parameters.
The `409` response includes `blockers`, an array of direct contents with `kind`,
`id` and `name`, alongside `error` with recovery instructions. A mounted item
overlapping another returns `409` naming both the destination rack and the blocker
and suggests the nearest position on the selected rail when one fits.

### Power (SPEC §8)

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
`DELETE /power-cables/{id}`; deleting either end drops its cables. A cable has no update:
`PUT /power-cables/{id}` is `405`, so unplug it and plug a new one.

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
`V` as not convertible: see SPEC §8.

`GET /api/v1/racks/{id}/power` returns the rack's latest measured power, pushed by a
service account (Integrations API below), to anyone who may read the rack: `200` with
`{"watts", "source", "measured_at"}` (`measured_at` in UTC), or `200` with `null` when
the rack's current project pushed none (always so for an `internal` rack; a value pushed
under a former project is not shown); `404` when the rack does not exist. Read-only, latest value only,
no history. It changes no planned load, alert or capacity computation.

```sh
curl -H "$AUTH" -X POST localhost:2463/api/v1/power-cables \
  -d '{"consumer_kind":"server","consumer_id":4,"provider_kind":"power-supply","provider_id":2}'
```

### Projects, ownership and tags (SPEC §3-4)

The containers, the objects and `projects` carry `tags`, a sorted, deduplicated list of
free-form tags; `power-cables`, `milestone-events`, `accounts`, `project-memberships` and
`building-templates` carry none. Only the five object kinds (`rack`, `server`, `equipment`, `non-rack-equipment`,
`power-supply`) also carry `project_id`, their owning project:

- It is mandatory (`422` when `null` or left out), except on an object tagged
  `internal`, which has none: an object has exactly one of the two, never both, never
  neither. It must exist (`422`).
- A `server`, `equipment` or `power-supply` written into a rack with no `project_id`, and
  not tagged `internal`, gets the rack's, stored on the item: the only inheritance there is.
  An `internal` rack has nothing to hand down, so an item mounted there needs its
  own. An update never inherits: a `PUT` that leaves `project_id` out keeps the stored
  project, unless it moves the item to another container, where leaving it out clears it
  (`422` unless the item is tagged `internal`).
- Containers (`building`, `floor`, `room`, `rack-space`, `table`, `stock-area`,
  `power-socket`) have no project at all: a body sending `project_id` to one is refused
  (`422`), `null` included.

`projects` carry shared `tags` too (never `internal`), next to their own `tag`: the one the
body sends, else derived from `project_name`, on every write (so a `PUT` leaving `tag` out
re-derives it). Either way it is trimmed and lowercased, each whitespace character turned
into `_`; one containing `::`, or one that would be `internal`, is refused (`422`). A `PUT` changing a project's `tag`
renames the `<tag>::srv` / `<tag>::vm` relation tags naming it in the same transaction;
`project_code` and `project_name` are stored nowhere else (everything holds `project_id`).
A duplicate project code or tag returns `409` naming the project that uses it and
asking for a different value. Under `/api/v1/projects`, admins and the project's
managers receive a read-only `delete_blockers` array of `{kind, count}` entries.
An empty array means no references block deletion. Other readers receive `null`.

Projects expose a read-only boolean `closed` field. Existing and newly created
projects start open. `GET /api/v1/projects` lists open projects by default. Pass
`?include_closed=true` to include closed projects. `GET /api/v1/projects/{id}`
returns either state. A `tech` who creates a project is granted its
`project-manager` membership in the same transaction.

`PATCH /api/v1/projects/{id}/closed` takes `{"closed":true}` to close the project
or `{"closed":false}` to reopen it, and returns the updated project (`200`).
It requires an admin or that project's project manager (`403` otherwise).
Missing or invalid `closed` is refused (`400`). Closed projects remain readable.
Writes to their details, inventory, team, milestones or requests are refused
(`409`) with a message naming the project. Changing or deleting items checks
the stored owner as well as any new owner. `GET /api/v1/me/projects` only
returns open projects.

No tag ever contains whitespace: a space separates tags, so a tag holding one is refused
(`422`).

Tags are written with the item: `tags` in a `POST`/`PUT` replaces the stored list (`[]`
clears it); leaving `tags` out of a `PUT` keeps it. A plain tag (no `::`) is accepted
anywhere and added or removed by anyone who may write. Tags the item keeps unchanged are
never re-judged, whoever saves it. Two kinds of tag are special:

- `internal` marks an object as the organization's own, owned by no project: `422` on a
  container or a project, and `422` while the item has a `project_id` of its own, both ways (clear
  the one before setting the other, in two writes). Only an `admin` may add or remove it
  (`403` otherwise).
- A relation tag marks `internal` material as used by a project without being owned by it:
  `<project tag>::srv` on a `rack` (that project's hardware may be placed there),
  `<project tag>::vm` on a `server` (it hosts that project's VMs). Relations of several
  projects may sit on one item. They are written only by approving a request (below):
  a `POST`/`PUT` that adds or removes one is refused (`403`) for everyone, an `admin`
  included, so a `PUT` sending `tags` must keep the item's relation tags as they are. One
  exception: a `PUT` of a `server` may drop (never add) a `<project tag>::vm` when sent by
  an `admin` or a `system-engineer`/`project-manager` of that project.
  Before that, a `::` tag is checked (`422`): the prefix must be an existing project's
  `tag`, the item must be tagged `internal` (also when clearing `internal` would leave one
  behind), `::srv` only on a rack, `::vm` only on a server, no other suffix.

`GET /api/v1/<resource>?tag=<tag>` lists only the items carrying that tag, e.g.
`/servers?tag=acme::vm` for the servers hosting the `acme` project's VMs.

`GET /api/v1/tags` lists every stored tag as an array of `{"tag","kind","count"}` entries
grouped by tag and the kind carrying it. `GET /api/v1/tags?matches=1` returns
`{"uses":[...],"matches":[...]}`. `uses` is the same stored-tag list. `matches` counts
devices by tag and kind across exact stored tags, own and shared tags of a device's owning
project, and the project tags named by its relations. Each device counts once per tag.
Counts omit zero rows and racks shown only as context for a matching device.
Unused project own tags are available from `GET /api/v1/projects`.

`POST /api/v1/tags/rename` and `POST /api/v1/tags/merge` accept
`{"from","to","apply"}` from an `admin`. Rename requires an unused target (`409` for
an existing free tag). Merge requires an existing free target (`422` if missing).
Both return `{"from","to","renamed","merged","by_kind","items"}`. Each entry in
`by_kind` contains `{"renamed","merged"}`. `renamed` counts items where the name is
replaced. `merged` counts items that already carry `to` and lose only `from`. Omitting
`apply` or sending `false` previews the counts and the affected items, each with
`kind`, `item_id` and `name`. Sending `true` applies all changes in one transaction
and returns the counts from that operation. Blank or spaced names, equal names, relation
tags, `internal`, project own tags and a source tag no item carries return `422`.
A rename target is also compared without case: `internal` and a project's own tag in any
case return `422` (naming the project), another stored tag differing only by case returns
`409`; a tag may change its own case. A target holding a comma or more than 64 characters
returns `422`.

`POST /api/v1/tags/remove` accepts `{"tag","apply","expected"}` from an `admin` and
removes a free tag from every item carrying it. It returns
`{"tag","removed","by_kind","items"}`: `by_kind` counts the items per kind and `items`
lists them as for a rename. Without `apply` it only previews. With `"apply": true`,
`expected` must be the `removed` count of the preview: the items are read again in the
same transaction and a different count returns `409` and removes nothing. Relation tags,
`internal`, project own tags and a tag no item carries return `422`.

Rename, merge and remove change nothing in a closed project: when an affected item is a
closed project or an object owned by one, applying returns `409` naming each closed
project. A preview lists their names in `closed_projects` (left out when there are none).

Deleting a project is refused (`409`) while an object has it as `project_id`; the relation
tags naming it are deleted with it. Renaming a project so that its `tag` changes renames
the relation tags naming it. Deleting an item deletes its tags.

### Reservation requests

`rack`, `server`, `equipment`, `non-rack-equipment` and `power-supply` carry
`reservation_from` / `reservation_to` (RFC 3339 timestamps, both nullable). `to` is
required once `from` is set and cannot precede it (`422`). On a non-rack-equipment they
are plain fields: no request type creates one, though an `item-reservation` request may set
its window.

A request asks for rack room for a project (SPEC §5). Once approved it creates a
placeholder item for hardware still to arrive, owned by that project and carrying the
request's window (`item-reservation` instead puts the window on an existing item):

- `rack-space`: `{"type":"rack-space","rack_space_id","item_kind":"rack","item":{"name","height","shape"}}`
  creates a rack in that empty rack-space.
- `rack-position`: `{"type":"rack-position","rack_id","item_kind":"server|equipment|power-supply","item":{...}}`
  creates that item in the rack; `item` holds the same fields as a `POST` of that kind
  (`size`/`size_u`, `depth`, `rail`, `u_position`, `mount_mode`...).
- `vm`: `{"type":"vm","server_id"}` asks for the project's workload to run as VMs on that
  server, which must be tagged `internal` (`422` otherwise). It creates no item and takes
  no `item_kind`, and an `item` of at most `{"name"}`, what the filer calls the VMs, kept on
  the request (anything else `422`). Its window stays on the request: once approved, the
  reservation alerts fire on it with `object_kind` `request` and the request's id
  while the server carries the project's `::vm` tag.
- `item-reservation`: `{"type":"item-reservation","item_kind":"rack|server|equipment|non-rack-equipment|power-supply","item_id"}`
  asks for a window on that existing item. It creates nothing and takes no `item` nor
  other target (`422`), and `reservation_to` is required (`422`). The item must exist
  (`422`), be of the request's project (`403`; an `internal` item has none) and carry no
  window that ends today or later in UTC (`409`), at filing and again at approval.
  Approving sets or replaces the item's window; rejecting a pending one changes nothing; a project-manager overriding the
  approval clears the item's window unless its `reservation_to` changed since. Deleting
  the item deletes the requests naming it.

All take `project_id`, `reservation_from` (today or later in UTC for a new request)
and `reservation_to`. An omitted or zero project id returns `422`. `item` cannot set
the parent, project, window, id or tags: the request does.

Approving writes the relation tag of the request's project on an `internal` target that
lacks it: `<project tag>::srv` on the rack of a `rack-position` request,
`<project tag>::vm` on the server of a `vm` one (nothing for a rack-space request, nor
into the project's own rack). A rack loses its project's `::srv` tag when it has
neither an item owned by that project nor an approved rack-position request from it.
The check runs in the same transaction when an item leaves, changes owner or is
deleted, or when an approved request is withdrawn or overridden. Overriding a VM
approval removes its relation if no other approved request of that project targets
the server. Deleting a server deletes the `vm` requests targeting it.

| Route | Who |
| ----- | --- |
| `POST /api/v1/requests` | a `tech` / `admin` holding any role on the target project, no exception |
| `GET /api/v1/requests`, `GET /api/v1/requests/{id}` | everyone; `can_approve` says whether the reader may decide it now (an override included), and `decision_reason` explains when they cannot |
| `POST /api/v1/requests/{id}/approve`, `.../reject` | a `system-engineer` or `project-manager` of the request's project, no one else (`admin` included); a `system-engineer` never on a request they filed |
| `DELETE /api/v1/requests/{id}` | its filer, an `admin`, or a `system-engineer` / `project-manager` of its project; `can_delete` says whether the reader may. An approved request's item stays |
| `GET /api/v1/me` | everyone: the logged-in account, including `last_seen_version` (empty until seen) |
| `PUT /api/v1/me/last-seen-version` | everyone: set the caller's seen version with `{"version":"0.9.22b"}`, returns `204`; only ever forward: a version not after the saved one (by major, minor and patch) leaves it as is |
| `GET /api/v1/support/admins` | everyone: active instance admins, with only `display_name` and `email` on each row |
| `GET /api/v1/me/projects` | everyone: the projects the logged-in account may file a request against (a role on them, never as a `viewer`), the request form's list |

Filing checks the placeholder exactly as a `POST` of it would (fields, container,
project, placement against the rack's current contents), so an impossible request is
refused at once (`422` / `409`). A `rack-position` request also targets only the project's
own rack, or any `internal` rack, relation or not (`403` otherwise, at filing and again at
approval). A pending request occupies nothing: two may ask for the
same slot. Approving re-checks the current contents. A pending request whose target is
occupied by an approved request has `blocked_by` set to that approval's ID, or `null`
when no approved request blocks it. An attempt to approve a blocked request returns
`409` with “Blocked by approved #n”. `can_approve` still reports whether the reader
has permission to decide the request, including rejecting a blocked one.

Reject accepts an optional JSON body `{"reason":"Delivery cancelled"}`. The reason is
trimmed and returned as `rejection_reason` by reads and decisions. It is an empty
string if omitted or after an override to approved. Approve accepts an optional JSON
body `{"reject_ids":[3]}`. Every listed request must still be pending, overlap the
approval's target and window, and be rejectable by the caller. The approval and all
selected rejections commit together with one decision timestamp. The To decide
pair sends the other request in `reject_ids` whichever side is approved. Additional
conflicts are included only when selected. A stale peer rolls back the entire decision. Each selected request records the reason
“Conflicts with approved #n” and the caller's decision. Either endpoint also accepts
an empty body. Either role decides alone. The decision records
`decided_by`, `decided_at` and `decided_by_role`. Each request read also names its filer,
`requester`, and its decider, `approver` (whoever approved or rejected it, `""` while
pending, `(deleted account)` once that account is gone), by the account's `display_name`,
else its email. It names its target too, `target_name`: the rack, rack-space, server or
reserved object's name, `""` once that is deleted. A `project-manager` of the project may
redo a decision whose `decided_by_role` is `system-engineer`: rejecting an approved request
deletes its placeholder (a `409` with `blockers` if it now contains anything), and
approving a rejected one creates it as a first approval would. An otherwise authorized decider
gets `409` for repeating a decision or attempting to change a final decision. Moving the
resulting item is the ordinary move of any item.

After an override, the read-only `previous_decision` object records the system
engineer's `status`, `decided_by`, `decided_at` and `approver`. It is `null` when no
original decision was retained, including overrides made before this field existed.
Approve and reject return the annotated request, with the same fields as a read.
An account's earlier decision still counts as history for account deletion.

### Milestones and alerts (SPEC §11)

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
| `power-alert` | a power-supply's `power_alert` (SPEC §8) is set |
| `milestone-advance` | from `advance_days` before a milestone's `from` to the end of its `to` |

The two reservation triggers watch every object with a `reservation_to`, and every
approved `vm` request with one (`object_kind` `request`, for the request's project).
Overriding that approval or deleting the request drops its alerts.

Each newly true trigger reaches every `admin` and every account holding a project role on
the object's project (admins only for an `internal` object), deactivated accounts left
out, once per account: a
tick that finds the same condition already alerted does not re-send it, and a condition
that clears and comes back alerts again. Each recipient gets it in-app and by mail, minus the channels the account muted
(`PUT /api/v1/me`, below). A muted channel still counts as alerted: unmuting replays
nothing. Alert mail goes through a database outbox: a failed send is logged and retried
after 5 minutes, doubling up to 6 hours, at most 6 attempts, then abandoned with an error
log (README, Alert mail recovery).

| Route | Who |
| ----- | --- |
| `GET /api/v1/notifications` | the logged-in account: its latest 200 in-app alerts, newest first |
| `POST /api/v1/notifications/{id}/read` | the same, on one of its own (`404` for anyone else's) |
| `POST /api/v1/notifications/read` | the same: marks all its own unread ones read (`204`) |
| `DELETE /api/v1/notifications/{id}` | the same: deletes one of its own from its list (`204`; `404` for anyone else's). Each notification has a single recipient, so no one else's list changes |
| `DELETE /api/v1/notifications/read` | the same: deletes all its own read ones (`204`) |

### Reports (SPEC §12)

A report is a PDF: a summary (projects in use vs. inventory only, ongoing alerts), then a
chapter per project in scope with its items, its milestones, a plan of each floor holding
something in its scope and an elevation of each rack in it. Plans and elevations are
vector SVG drawn server-side, with their labels as real, selectable PDF text.

| Route | Who |
| ----- | --- |
| `POST /api/v1/reports` `{"type": "global-report"}` | an `admin` |
| `POST /api/v1/reports` `{"type": "project-report", "project_id"}` | an `admin`, or any role on that project |
| `GET /api/v1/reports` | everyone: the reports they may view (same rule), newest first, each with `created_by`; a scheduled one carries its alert window (`last_alerts`, or `alerts_from` and `alerts_to`), `since_previous` true when it ran from the schedule's previous run, `alerts_from` then being that moment |
| `GET /api/v1/reports/{id}/pdf` | the same rule, else `403` |
| `DELETE /api/v1/reports/{id}` | narrower: its creator, an `admin`, or a `system-engineer` / `project-manager` of its project; `can_delete` on each listed report says whether the reader may |
| `GET /api/v1/reports/allowed` | everyone: the project ids (`0`: global) they may report on and schedule, and `mail`: whether the server can mail (`SMTP_HOST` set; `false` only under `MAIL_DEV_LOG=true`) |
| `GET /api/v1/scheduled-reports` | everyone: the schedules they may view, each with its computed `recipients` and `next_run` |
| `POST /api/v1/scheduled-reports` `{"project_id", "cadence", "paused"}` plus one of `"since_previous": true`, `"last_alerts"`, or `"alerts_from"` and `"alerts_to"` | an `admin` (any scope, `project_id` null for global), a `system-engineer` / `project-manager` (their project) |
| `PUT /api/v1/scheduled-reports/{id}` (the same body) | the same as scheduling it: replaces the cadence, the alert window and `paused`; `project_id`, `created_by` and the run state never change |
| `POST /api/v1/scheduled-reports/{id}/run` | the same as scheduling it: runs it now, paused or not, and answers the schedule; a failed run is `200` with `last_run_status` `failed` |
| `DELETE /api/v1/scheduled-reports/{id}` | the same as scheduling it |

A viewer generates and schedules nothing. `cadence` is `daily` (midnight UTC), `weekly`
(Sunday) or `monthly` (the 1st); `next_run` is the next such time (UTC), `null` while
`paused`, when the cadence is skipped. A run stores a `scheduled` report of the schedule's
scope, bundling one alert window: the alerts fired since the previous run (`since_previous`:
after the last run that stored its report, up to and including the run's own moment; since
the schedule's creation before that), the last `last_alerts` alerts (at most
1000), or those fired from `alerts_from`'s day to `alerts_to`'s. A since-previous report
records both exact moments in `alerts_from` and `alerts_to`, and its PDF titles the alert
table with them. A run that fails to generate stores nothing and does not move the window;
a stored report whose mail then fails does. It then mails each
recipient a link, `<PUBLIC_URL>/reports/?report=<id>` (without `PUBLIC_URL`, the report's
number on the Reports page). Recipients are never given: they are the accounts that may
view the report, are not deactivated and have logged in at least once (`last_login_at` on
`accounts`, set by `auth/verify`).

Each schedule carries its last run: `last_run_at`, `last_run_detail` (a sentence) and
`last_run_status`: `""` before the first run, `sent` (stored and mailed to every
recipient), `not-mailed` (stored; mail is off or there is no recipient) or `failed` (not
generated, or a mail failed). A `failed` detail names the error kind only,
`report not generated (<kind>)` or `report <id> stored, but not mailed to everyone (<kind>)`,
never SQL or relay text; a failed detail stored before 0.10.0 is rewritten on boot with
`redacted` as its kind.

### Settings and deletion

`PUT /api/v1/me` `{"display_name", "mute_mail", "mute_in_app"}` sets the
logged-in account's own display name (optional, trimmed, at most 100 bytes, `422` beyond;
empty names the account by its email) and channel opt-outs, the whole set at once: a field
left out is cleared.
Nothing else of the account goes through it (`400` for any other field, from an `admin`
too). A `viewer` may set its `display_name`, but sending `mute_mail` or `mute_in_app` is
`403`: no alert ever reaches one. An admin also sees and writes the opt-outs on `accounts`.

Deleting is final (SPEC §1): no soft delete, no archive, no restore. The audit log keeps
only the event, with the ids and whitelisted fields of the deleted entity.

- An object, a rack with its contents (`?cascade=true`), a container or a milestone-event
  takes along its tags, its power cables, its in-app notifications and alert history,
  and the requests that created it or target it.
- A project is refused (`409`) while an object, a membership, a milestone-event, a
  request, a report or a schedule names it. The response includes the current
  `delete_blockers` alongside `error`. Deleting the project drops its relation
  tags and the alert history still naming it.
- An account is refused (`409`) while it holds a project role or once it has history
  (a request filed or decided, a report, a schedule, a template). Remove its project
  roles before deleting an account without history. For an account with history, use a
  `PUT` with `"deactivated": true` to end its logins and keep it named in its history.
  Deleting a fresh account ends its sessions and drops its notifications. Demoting,
  deactivating or deleting the last active admin returns `409`, including concurrent attempts.

### Audit log

`GET /api/v1/audit` (admin only: `403` for other roles, `401` without a session) lists
business change events, newest first.

- `limit`: 1 to 200, default 50. `before`: an event id, to page backwards. Anything else
  is `400`.
- Each event: `id`, `at` (UTC), `actor_id`, `action`, `target_kind`, `target_id`,
  `project_id` (`null` when none) and `changes`, a map of field to `{"before", "after"}`
  (`null` on the side where the target did not exist).
- `action` is `create`, `update`, `move` or `delete`, `empty` for a rack `DELETE` that
  moves or deletes its contents (`changes` then holds only `to_stock_area` or `cascade`,
  `before` `null`, outside the list below), or for a request decision the new status
  (`approved`, `rejected`). An update that changes no recorded field writes nothing.
- Only these fields are recorded: `building_id`, `floor_id`, `room_id`, `parent_type`,
  `parent_id`, `u_position`, `rail`, `project_id`, `account_id`, `role`, `global_role`,
  `deactivated`, `status`, `item_kind`, `item_id`, `closed`.
- Written by the generic resources (inventory, projects, milestones, accounts,
  memberships), project close and reopen, and request deletion, approval and rejection,
  in the same transaction: a failed audit write fails the change. An invitation
  confirmation records the account's `create`, its actor the confirming admin. Request
  filing, invitations themselves (request, wrong code, cancel), templates, tags, reports,
  settings and logins are not audited.
- No filter, export or purge endpoint. The server never deletes events; `actor_id` and
  `target_id` have no foreign key and survive deletion.

### Metrics

`GET /metrics` (and `HEAD`) is outside `/api/v1` and outside sessions. It exists only when
`METRICS_TOKEN` is set: otherwise `404`, never the SPA.

- Any other method (`POST` included) is `405` with `Allow: GET, HEAD`, before any token
  check: with or without a token, and even when `METRICS_TOKEN` is unset.
- It requires `Authorization: Bearer <METRICS_TOKEN>`, a dedicated token compared in
  constant time. Session cookies and API bearer tokens are not accepted. A missing or
  wrong token is `401` with `WWW-Authenticate: Bearer realm="metrics"`.
- `200` body: Prometheus text format 0.0.4, `Cache-Control: no-store`. Series and labels
  are listed in the README (Supervision); labels hold only fixed values (status classes).
- Each scrape pings the database and counts the alert queues within 2 seconds.
- The listener is plain HTTP: serve it through HTTPS (README, Exposing it).

### SNMP notifications

With the five `SNMP_*` variables set, the server sends SNMPv3 InformRequests (RFC 3416
§4.2.7), `authPriv`, SHA-256 and AES-128, for alert episodes (the triggers above). The OID
table, episode lifecycle, retry schedule and limits are in the README (Supervision). Only
ids and codes are carried: `eventID`, `trigger`, `kind`, `objectID`, `state` (`1` open,
`2` cleared). The server is not an SNMP agent and answers no requests.

### Integrations API

With `SERVICE_ACCOUNTS` set (README, Integrations), `/integrations/v1/` serves service
accounts, outside `/api/v1` and outside sessions. Full contract:
[`integrations.openapi.yaml`](integrations.openapi.yaml).

- Every request authenticates first with `Authorization: Bearer <token>`: missing or
  unknown is `401` with `WWW-Authenticate: Bearer realm="integrations"`, for any path or
  method. Session cookies, CSRF tokens and user API tokens play no part.
- Each account sees only its `project_id`. A route outside its scopes is `403`.
- Errors are `{"error"}`; every response has `Cache-Control: no-store`.
- Lists take `limit` (1 to 200, default 50) and `after` (an id, default 0), anything else
  or a repeated one `400`, and return `{"items": [...]}` by ascending id. Pass the last id
  as `after`; a short page is the last.

| Route | Scope | Returns |
| ----- | ----- | ------- |
| `GET /integrations/v1/requests` | `requests:read` | each request of the project: `id`, `type`, `status`, `item_kind` (`""` for `vm`), `reservation_from`, `reservation_to`, `created_at`, `decided_at`, `ticket` (`null` or `{reference, url, service, linked_at}`) |
| `GET /integrations/v1/alerts` | `alerts:read` | the project's fired alerts: `id`, `trigger`, `object_kind`, `object_id`, `fired_at`; never `internal` objects |
| `PUT /integrations/v1/requests/{id}/ticket` | `tickets:write` | `{request_id, ticket}`: `201` linked, `200` the same link already there |
| `PUT /integrations/v1/racks/{id}/power` | `power:write` | `{watts, source, measured_at}`: `200`, the stored measurement in UTC |

Neither list carries names, emails, notes, reasons, item contents nor alert messages. A
decision keeps the request's id, so follow status changes by paging again from
`after=0`.

`PUT .../ticket` takes exactly `{"reference","url"}`, at most 4096 bytes (`400`
otherwise). `reference`: 1 to 64 of letters, digits and `. _ : # / -`, starting with a
letter or digit. `url`: `https`, a host, at most 2048 characters, no credentials, query,
fragment or whitespace. A request outside the project, or a non-numeric id, is `404`;
a closed project or a different existing link is `409`. One link per request, set once,
deleted with the request; repeating it from any account of the project returns the
stored one. Not audited.

`PUT .../power` takes exactly `{"watts","source","measured_at"}`, at most 4096 bytes
(`400` otherwise). `watts`: a number from 0
to 10,000,000. `source`: 1 to 64 ASCII characters of letters, digits and `. _ : -`.
`measured_at`: RFC 3339 with `Z` or an offset within ±14:00 (minutes 00 to 59), year 1 or
later (`400` otherwise), stored in UTC at microsecond precision
(PostgreSQL). The rack must belong to the account's project and that project be open: an
`internal` rack, another project's rack or a non-numeric id is `404`, a closed project
`409`. One measurement per rack, the latest:

- a later `measured_at` replaces it (`200`);
- the same `watts`, `source` and `measured_at` again returns it unchanged (`200`, safe to
  retry);
- an earlier `measured_at`, or the same instant with another value or source, is `409`;
- a `measured_at` more than 5 minutes ahead of the server clock is `400`, as is any
  invalid field.

No history is kept, and nothing reads the value but `GET /api/v1/racks/{id}/power` and the
rack page: no alert, threshold, report or capacity search uses it.

### Alert webhook

With `WEBHOOK_URL` and `WEBHOOK_SECRET` set, each alert episode transition (the triggers
above, opened and cleared as for SNMP, with its own episode ids) is one HTTPS `POST` of
`{"version":1, "event_id", "episode_id", "trigger", "object_kind", "object_id",
"state"}`, `state` `open` or `cleared`, `event_id` `alert-<episode_id>-<state>`. Headers:
`Idempotency-Key` (= `event_id`, stable across retries), `X-ReRack-Timestamp` (Unix
seconds of this attempt) and `X-ReRack-Signature`, `sha256=` + hex HMAC-SHA256(secret,
timestamp + `.` + body). A `2xx` within 10 seconds acknowledges; anything else, redirects
included, is retried like SNMP Informs, at most 6 attempts. Receiver checks, TLS and
limits: README, Integrations.

### View export (SPEC §14)

`GET /api/v1/views/{view}/export?format=...` exports a view as the account sees it, so
every role may call it, a `viewer` included. The query carries the view's state as its
URL does: the filter (`project`, `tag`, `name`, `free_u`, `power`, `reservation`),
`building` and `floor` for `global-visual`, `sort` (a device-list column: `name`, `kind`,
`rack`, `position`, `size`, `free`, `rackSpace`, `location`, `room`, `building`, `reservation`,
`power`, `project`) and `desc=1` for `device-list`. Available columns depend on `kind`.
Negative and nonfinite power minima are ignored. The physical `free_u` threshold
includes pending positions. Rack SVG and PDF show all pending position claims on each
visible rack with a key, the requested free capacity and largest unclaimed run.

For device PDF, repeat `selected=<kind>:<id>` to export the matching visible rows.
When no key matches, all visible rows are exported. Zero results retain column headers.
Blanks sort last in either direction and ties use ascending name order.
Bulk actions use the existing item PUT and request POST endpoints once per eligible row.
The `tag` parameter matches exact object tags, the owning project's
own and shared tags, and project tags named by VM-host or shared-rack relations.

| View | `format` |
| ---- | -------- |
| `global-visual` | `svg`: the floor's plan, in scope lit, the rest dimmed; `pdf`: what is in scope on the floor, then the plan |
| `rack-view` | `svg`: the racks in scope side by side; `pdf`: what is in scope outside any rack, then the racks two to a page |
| `device-list` | `pdf` only: the rows in scope, sorted, as a native table (`svg` is `422`) |

Errors include `{"error": "..."}` with `400` (malformed request), `404` (unknown id), `422`
(invalid field, container, placement, project or tag) or `409` (rack-space already holds a
rack, an overlapping placement, deleting a container that still holds something or a
project still referenced, or a duplicate).
Auth errors are `401` and `403`, see above.
