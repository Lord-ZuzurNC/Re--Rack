# Re::Rack — Design

Rack Reservation app. Web-based, default port `:2463`.

## 1. Context & Scope

The organization operating this system is a systems integrator: equipment is purchased,
configured, tested, repackaged, then shipped to and set up at the client site. While
equipment sits in-house before delivery, there is no reliable way to know which room/rack
space is actually free.

**Re::Rack does not replace existing asset tracking** (kept in separate internal
documents/files). Its sole purpose: reserve and visualize room/rack space occupancy
**before delivery**. Consequences of this scope:

- No tracking of the business lifecycle (purchase/configuration/testing/repackaging) — an
  item exists in the app only while physically present in a tracked building.
- No delivery history: once an item permanently leaves, it is deleted. No `archived` state.
- No audit trail of changes.

## 2. Entities

- **building**: a physical location.
- **floor**: a floor within a building.
- **room**: a defined space within a floor.
- **rack-space**: a slot that can hold *one* rack. May stay empty.
- **rack**: physical cabinet. Height 6U-48U. Shape `2-posts` (front rails only) or
  `4-posts` (front + rear rails).
- **table**: a surface within a room holding `non-rack-equipment`. No capacity limit
  enforced by the app (intentional human fact-check).
- **stock-area**: a receiving zone within a room for any item not mounted in a rack/table
  (unopened box, rack not yet placed in a rack-space...).
- **equipment**: generic rack-mounted equipment (neither server nor power supply — network,
  RF...). Depth `front` or `front-to-rear`.
- **server**: a compute machine. Size 1U-5U. Depth `front` or `front-to-rear`.
- **non-rack-equipment**: workstation, monitor, etc. — never rack-mounted, placed on a
  `table` or in a `stock-area`.
- **power-socket**: a power source within a room. Type: `IEC 60320 C13`, `IEC 60320 C19`,
  `CEE 7/5 Type E+F`, `IEC 60309 32/30 3+E`, `IEC 60309 32/30 4+E`.
- **power-supply**: a PDU/UPS connected to one or more power-socket(s), feeding equipment.
  Carries an outlet count + socket type (to track fill level).
- **project**: the owning entity. Carries a `project_code` (internal alpha-numeric code,
  free manual entry) and a `project_name`. Automatically generates a tag
  (lowercase name, spaces → `_`).

## 3. Item Genealogy

An item inherits by default the project of the container that holds it along this chain,
unless explicitly assigned at a given level.

**Containers:**

```text
building → floor → room
room → rack-space | table | stock-area | power-socket
rack-space → rack
```

**Items:**

```text
server/equipment in rack:      building → floor → room → rack-space → rack → position
                                (front | front-to-rear) → height (U position)
power-supply in rack:          building → floor → room → rack-space → rack → position
                                (rear | 0U) → (if not 0U) → height (U position)
power-supply out of rack:      building → floor → room → power-socket
non-rack-equipment on table:    building → floor → room → table
any item in stock:              building → floor → room → stock-area
```

## 4. Projects, Tags & Relations

- Each project has its own auto-generated tag (from `project_name`).
- A shared `internal` tag applies to internally-owned projects (e.g. `it`, `noc`, `soc`).
  Tagging a *project* `internal` is unrestricted, like any other tag.
- Tagging a **rack** `internal` is restricted: only an `admin` may do it, and only on a
  rack (not on any other entity kind). This marks the rack as shared infrastructure for
  organizational/filtering purposes; it does not by itself change who may file a request
  (that's governed by the project's own tag, §5).
- **Non-owning relations**, expressed as tag suffixes:
  - `<project_tag>::vm` on a **server**: this server hosts VMs belonging to that project,
    without being owned by it (e.g. an internal IT server hosting a client project's VMs).
  - `<project_tag>::srv` on a **rack**: this rack hosts physical servers belonging to
    that project without being owned by it (e.g. an internal rack hosting the bare servers
    of a project that did not ship its own rack).
  - Deliberately simple: no dedicated `vm` entity, just a declarative tag relation.
- An item/container can carry multiple tags (its owning project + any shared tags).

## 5. Accounts & Permissions

**Global roles** (app-wide permissions):
- `viewer`, `tech`, `admin`.

**Project roles** (scope: only items tagged with that project):
- `engineer`: can file requests against their own project.
- `system engineer`: can file and approve requests against their own project, and move an
  item of their own project.
- `project manager`: can file and approve requests against their own project, and move an
  item of their own project. May approve their **own** request (no conflict-of-interest
  restriction, unlike `system engineer` — see below). May **bypass** a `system engineer`'s
  prior decision on the same project: redo an approval, a rejection, or a move that a
  `system engineer` made. There is no bypass of another `project manager`'s decision.
- A `system engineer` may **not** approve a request they themselves filed — someone else
  (another `system engineer`, or a `project manager`) must decide it.
- A viewer can never hold a project role and never interacts with anything — no requests,
  no moves, view only.
- **Filing scope:** a request may only be filed against (a) a project the filer holds a
  role on, or (b) **any** project that carries the shared `internal` tag, regardless of
  membership. No other cross-project filing is allowed.
- **Approval scope:** only a `system engineer` or `project manager` **of the targeted
  project** may approve or reject — never a member of a different project, `admin`
  included.
- **Move scope:** moving an item (a new container, a new U position, rail or mount mode,
  or a new explicit project) takes a `system engineer` or `project manager` of the item's
  effective project where it is now. Into a new container, the container must belong to
  that same project, or be a **rack** of an `internal`-tagged project carrying the
  relation `<item's project tag>::srv`; no other container kind has such a relation.
  Changing only the mount or the project lands nowhere new: no destination check.
  An `admin` may move anything anywhere. An item no project owns, up its whole chain, may
  be moved anywhere by any `tech`. Editing an item's other fields is no move: any `tech`
  may.

**Request workflow (tech):**
- Request a specific set of U positions on an existing rack belonging to a project the
  account has access to (own project, or any `internal`-tagged project).
- Request a rack-space of their choice, same scope rule.

**Account management:**
- Only `admin` creates/manages accounts.
- The initial MagicLink is sent by the admin at account creation. Afterwards, the user
  generates their own MagicLink/OTP at each login. No password.


## 6. Placement & Spatial Model

- Background grid: **1 cell = 100×100 mm**.
- **building**: footprint defined by walls drawn along the grid, connecting grid points;
  angled/diagonal walls are allowed as long as the line still runs point-to-point.
- **floor**: one plan per floor, navigated as a sub-tab of the building.
- **room, table, stock-area**: deformable rectangle —
  - dragging one corner deforms freely (loses ratio);
  - dragging all 4 corners together, or holding `Ctrl` while dragging a corner, resizes
    while keeping the ratio;
  - holding `Shift` while dragging resizes by moving a single face only.
- **rack-space**: positioned (x/y + orientation) within a room, able to hold a rack. Can
  stay empty indefinitely.
- **power-socket**: placed by drawing a line within a room; `n` sockets distributed evenly
  along that line.
- **Coordinate frames**: walls and room corners are on the building plan. Everything inside
  a room (table/stock-area corners, rack-space and power-socket x/y) is stored relative to
  the room's origin, its first corner, so moving a room carries its contents unchanged.

## 7. Mounting Equipment

- **rack**: `2-posts` (front rails only) or `4-posts` (front + rear rails). A
  `front-to-rear` item is **forbidden** in a `2-posts` rack (requires a `4-posts`). A
  `front`-only item is allowed in a `4-posts` rack without restriction.
- **U position**: from bottom (U1) to top (Un), **half-U** granularity (`Un.5`), minimum
  U1. A 1+U item occupies multiple U. `front-to-rear` occupies both front and rear.
- **power-supply**: two mounting modes —
  - like any equipment, at a U position on the rear rail;
  - or **0U**, placed directly on the rack's own frame (rendered over the frame shape
    rather than in a U slot) — the only item with this alternate mount.
- **non-rack-equipment**: always on a `table`, never rack-mounted.
- **Supported moves**: rack → another rack-space; server/equipment/power-supply → another
  rack; power-supply → another power-socket; any item → stock-area.
- **Cascading deletion**: deleting a non-empty container offers to move its contents to a
  `stock-area` (default behavior) or delete everything.

## 8. Power

- `power-socket` is typed (see §2). `power-supply` (PDU/UPS) has an outlet count + socket
  type, to track its fill level.
- **Power input mode `single` or `redundant`** (toggled when placing the item, also applies
  to server/equipment) — `redundant` allows 1 to 2 cables.
- Multiple `power-supply` units may connect to the **same** `power-socket` (real-world Y
  cable case) — allowed, triggers a visual warning only, no hard block.
- **Optional overload calculation**: if a `power-supply` has a defined `maximum draw`
  (`W`/`V`/`A`/`kVA`/`kW`) and connected items have a declared `power-usage`, the app
  computes the load and can raise a `power-alert`.

## 9. Reservations & Dates

- `reservation date` (`from`, optional, future) and `release date` (`to`, **mandatory if
  `from` is set**).
- Applies to rack, server, equipment, non-rack-equipment, and power-supply.

## 10. Views

Filtering shared across all 3 views: **project, tag, name, free-U, power-usage, reservation
status**.

- **global-visual**: one tab per building, one sub-tab per floor. Architect-style plan
  showing room, rack-space, power-socket. Hovering a rack expands a quick preview
  (rack-view).
- **rack-view**: all racks by default, filterable. 1 rack = 1 front view + 1 rear view, all
  racks side by side with horizontal scrolling. Hovering an item shows name, project,
  color, extra dedicated info.
- **device-list**: table, one row per item. Columns: name, rack, rack height, rack-space,
  room, building, project. Clicking a row opens the item's detail page.
- **Milestone**: in the calendar view, the event is highlighted. In the visual views
  (global-visual/rack-view), items belonging to the project pulse ("breathing") in the
  project's color during the milestone window.

## 11. Alerts & Notifications

- **account**: creation, OTP, report, alert — by mail.
- **reservation-alert**: near-expiration, expired — by push, webhook, mail.
- **power-alert**: computed power overload (see §8) — same channels, optional.
- **milestone-event**: advance alert before a project milestone's `from` date.

## 12. Reports

Reports are generated as **PDF**, viewable and exportable from within the app. The reports
list view carries a **Created by** column.

- **global-report**: only an `admin` can generate one, and only admins can view it.
  - Number of projects currently in use (items placed) vs. in inventory only.
  - Any ongoing alerts, with their description and the project concerned.
  - One chapter per project: a brief (non-detailed) list of items in use, every milestone
    (past/ongoing/future), and a screenshot of the building view filtered to that project's
    rooms/equipment only — including racks carrying `::vm`/`::srv` relations to it.
- **project-report**: same structure as `global-report`, scoped to a single project.
  Generatable by anyone with a role on that project (not `admin`-only); a `viewer` cannot
  generate one (view-only). Visible to admins and to accounts with a role on that project.
- **scheduled**: a report scheduled on a daily/weekly/monthly cadence, bundling other
  reports plus the last `n` alerts or alerts within a `from`-`to` range. Can be scheduled by
  an `admin` (targets anything) or by an account holding the `system engineer`/
  `project manager` role on a project (targets only that project's items). Recipients: a
  list of accounts that have logged in at least once.

## 13. Navigation

Collapsible left sidebar:
- **Views**: the 3 views (§10).
- **Report**: list of available reports (§12).
- **Settings**: account and alert settings.

## 14. Technology Stack

- **Backend**: Go. ORM: GORM. Database: PostgreSQL.
- **Frontend**: SvelteKit, built as a static SPA served directly by the backend binary (no
  separate web server container).
- **Spatial views**: Konva.js (via `svelte-konva`) renders the interactive canvas described
  in §6-§7 — deformable rectangles, drag/resize with ratio-lock and single-face modes, rack
  front/rear views.
- **Diagram export**: building and rack-view diagrams are rendered server-side as SVG — a
  single source reused for (a) standalone SVG export and (b) the visual chapters of PDF
  reports (§12), embedded as true vector graphics (PDF Form XObject) via `gpdf`. Text labels
  (room/rack/item names) are drawn as a separate native PDF text pass at matching coordinates
  rather than relying on SVG-embedded text, keeping labels selectable and searchable in the
  exported PDF.
- **PDF export**: available for all 3 views (§10) — `global-visual` and `rack-view` through
  the SVG+text pipeline above, `device-list` as a native PDF table.
- **Scheduling**: drives scheduled reports (§12) and reservation/milestone alerts (§11).
- **Mail**: SMTP for MagicLink/OTP delivery and mail-channel alerts.
- **Deployment**: `docker-compose`, two services (application + PostgreSQL). A multi-stage
  build (frontend build stage, then Go build stage) produces a single application image.
