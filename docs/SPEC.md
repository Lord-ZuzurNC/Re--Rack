# Re::Rack — Specification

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
- Once an item permanently leaves, it is deleted. Projects can be closed and reopened (§5).
- A minimal audit trail, admin-readable: placement, ownership, role and decision changes
  are recorded with the change itself, by ids and whitelisted fields only, never names,
  emails, notes or reasons. It is not a history: nothing is restored from it, and the app
  never purges it (retention is the operator's). Coverage and limits are in
  [API.md](API.md#audit-log).

## 2. Entities

- **building**: a physical location.
- **floor**: a floor within a building.
- **room**: a defined space within a floor.
- **rack-space**: a slot that can hold *one* rack. May stay empty.
- **rack**: physical cabinet. Height 6U-48U. Shape `2-posts` (front rails only) or
  `4-posts` (front + rear rails).
- **table**: a surface within a room holding `non-rack-equipment`. No capacity limit
  enforced by the app (intentional human fact-check).
- **stock-area**: a receiving zone for any item not mounted in a rack/table (unopened box,
  rack not yet placed in a rack-space...), within a room or directly on a floor, outside
  any room (a hallway full of boxes waiting to be sorted).
- **equipment**: generic rack-mounted equipment (neither server nor power supply — network,
  RF...). Depth `full` or `half` (§7).
- **server**: a compute machine. Size 1U-5U. Depth `full` or `half` (§7).
- **non-rack-equipment**: workstation, monitor, etc. — never rack-mounted, placed on a
  `table` or in a `stock-area`.
- **power-socket**: a power source within a room. Type: `IEC 60320 C13`, `IEC 60320 C19`,
  `CEE 7/5 Type E+F`, `IEC 60309 32/30 3+E`, `IEC 60309 32/30 4+E`.
- **power-supply**: a PDU/UPS connected to one or more power-sockets, feeding equipment.
  Carries an outlet count + socket type (to track fill level).
- **project**: the owning entity. Carries a `project_code` (internal alpha-numeric code,
  free manual entry), a `project_name` and a `color` (§10). Automatically generates a tag
  (lowercase name, spaces → `_`), shown live as the name is typed and overridable there;
  an override follows the same rule.

## 3. Item Genealogy

**Ownership lives only on the five "object" kinds** — `rack`, `server`, `equipment`,
`non-rack-equipment`, `power-supply`. `building`, `floor`, `room`, `rack-space`, `table`,
`stock-area`, `power-socket` are pure spatial containers and never carry a `project_id`,
explicit or otherwise.

- **Every object belongs to exactly one of: a project, or `internal`** (§4: that tag
  means "belongs to no project" by construction). Any of the five object kinds may be
  `internal` — an IT department supplying its own PDU, or a server for its internal
  operations, is as common as a shared rack. An object with neither is refused.
- An object left without an explicit `project_id` at creation **inherits its mounting
  rack's** project, if any — the only inheritance link in the whole model, and it only
  ever runs rack → the object mounted in it. A `rack` has nothing above it to inherit
  from (rack-space never owns anything), so a rack always needs its own explicit
  `project_id`, or the `internal` tag. `non-rack-equipment` sits on a `table`/
  `stock-area`, neither of which owns anything either, so it always needs its own
  explicit `project_id` or `internal` too — there is nothing to inherit there. An
  `internal` rack has no project to hand down either.
- An update never inherits: a `PUT` that leaves `project_id` out keeps the stored one.
  An explicit `"project_id": null`, or leaving it out while moving the item to another
  container, clears it — refused unless the object is tagged `internal` in the same
  write.

**Containers (never own anything):**

```text
building → floor → room
floor → stock-area              (outside any room)
room → rack-space | table | stock-area | power-socket
rack-space → rack
```

**Objects (own a project, inherit one from the rack, or are `internal`):**

```text
server/equipment in rack:      rack → depth (full | half → rail: front | rear) → U position → height (U)
power-supply in rack:          rack → position (rear | 0U) → (if not 0U) → height (U)
power-supply out of rack:      power-socket (own project or internal, no inheritance)
non-rack-equipment on table:   table (own project or internal, no inheritance)
any item in stock:             stock-area (own project or internal, no inheritance)
```

## 4. Projects, Tags & Relations

- Each project has its own auto-generated tag (from `project_name`).
- **`internal`**: a special tag valid on any of the five object kinds (`rack`, `server`,
  `equipment`, `non-rack-equipment`, `power-supply`) — never on a container, never on a
  project. Only `admin` may set or clear it. An object tagged `internal` belongs to **no
  project** (the organization's own infrastructure): `project_id` and the `internal` tag
  are mutually exclusive on that item. A project whose own tag would be `internal` is
  refused; a project stored with that tag before this rule refuses every update until an
  admin gives it another tag.
- **Relation tags**, expressed as `<project_tag>::srv` or `<project_tag>::vm`, mark a piece
  of `internal`-tagged shared infrastructure as used by a project without being owned by
  it:
  - `<project_tag>::srv` on an `internal`-tagged **rack**: that project's physical hardware
    (server/equipment/power-supply) may be placed there. The system drops the tag
    when the rack holds no item of that project and has no approved rack-position
    request from it.
  - `<project_tag>::vm` on an `internal`-tagged **server**: purely declarative — that
    shared server hosts VMs belonging to that project. No VM entity exists; nothing is
    physically placed through this relation.
  - A relation tag only ever sits on material tagged `internal` — it cannot be used to
    improvise a landing zone on ordinary, project-owned infrastructure.
  - **Relation tags are written by the system, never by hand**: approving a request adds
    them (§5, request workflow). No one, `admin` included, adds or removes one through an
    ordinary tag edit; an edit must keep the item's relation tags as they are. One
    exception: a server's *VM hosting* zone (§10) drops one `<project tag>::vm` from it, by
    an `admin` or a `system engineer`/`project manager` of that project, who could override
    the approval that wrote it anyway; dropping only, never adding. Renaming a
    project renames the relation tags naming it; deleting a project drops them.
  - A rack/server may carry relation tags from more than one project at once.
- Objects, projects and containers can carry multiple shared tags. A project's own tag
  identifies the project. Its shared tags also match devices it owns in the views (§10).
  Tags on a container describe that container and do not pass to the objects in it.
- Tags are free text. Whitespace and commas separate tags in the editor. The server refuses
  a tag containing whitespace. The editor suggests existing tags and warns about similar
  spellings, including case, spacing, common English plurals and single-character edits.
  A warning leaves the entered text available to save. See **Tags** (§13) for discovery
  and admin rename, merge or removal.
- **Free-tag names.** A free tag is one that is neither `internal`, a project's own tag
  nor a relation tag. A name given by a rename holds no whitespace, no comma and no `::`,
  64 characters at most, and is compared without case against `internal`, every project's
  own tag and every other stored tag: `ORION` is refused as "`orion` is Orion's project
  tag", `Noc` as already existing when `noc` does. A tag may change its own case. The Tags
  page checks the same rules before sending and warns, without refusing, about a close
  spelling of another tag.
- **Removing a free tag.** An `admin` can remove a free tag from every item carrying it
  (§13). The items stay. The server reads the affected items again in the transaction that
  removes the tag and refuses, changing nothing, if their number is no longer the one the
  admin was shown.
- **Closed projects** (§5) block a rename, merge or removal: when an affected item is a
  closed project or an object one owns, nothing changes and the refusal names each closed
  project. The preview names them beforehand.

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
- **Filing scope:** a request may only be filed against the filer's **own** project — no
  cross-project filing of any kind, no exception.
- **Approval scope:** only a `system engineer` or `project manager` **of the targeted
  project** may approve or reject — never a member of a different project, `admin`
  included.
- **Move scope:** moving an item (a new container, a new U position, rail or mount mode,
  or a new explicit project) takes a `system engineer` or `project manager` of the item's
  effective project where it is now. Into a new container, the container must belong to
  that same project, or be an `internal`-tagged **rack** carrying the relation
  `<item's project tag>::srv` (gained by a first approved request into it); no other
  container kind has such a relation. Changing only
  the mount or the project lands nowhere new: no destination check. An `admin` may move
  anything anywhere. An item no project owns, up its whole chain, may be moved anywhere by
  any `tech`. Editing an item's other fields is no move: any `tech` may.
- **Create & delete scope:** creating an object takes the same role on the project it is
  created with (set, or inherited from its rack), and lands under the same rule, as if
  moved into its container. Deleting one takes that role on its project where it is now;
  emptying a rack (moving its contents out or deleting them with it) is judged per item.
  An `internal` object is created by an `admin` only (the tag) and deleted by any
  `tech`, as is a `power-socket`. A `building` is created by an `admin` only (from a
  template or empty, §15), under a name no other building has (case and surrounding
  spaces aside). A `building`, `floor`, `room`, `rack-space`,
  `table` or `stock-area` is deleted by an `admin` only, and only once empty (no cascade:
  the refusal names what it still contains; §7's cascade choice is the rack's alone).

**Request workflow (tech):**
- Request a specific set of U positions on an existing rack: a rack of the filer's own
  project, or any `internal` rack (no relation needed to ask — the approval grants it).
- Request a rack-space of their choice, same scope rule.
- Request **VM hosting** on an `internal` server: the project's workload runs as VMs on
  it. Nothing is placed, no item is created; it is its own request type, since nothing
  about a physical mount says "VM workload". It takes the same reservation window as the
  other requests (§9).
- Request a **reservation window on an existing object** of the filer's own project (an
  `internal` object, which has no project, is not one): nothing is placed or created;
  approving it sets the request's window on that object. An existing window blocks
  filing and approval through its release day in UTC. A new approval can replace it
  starting the following day. It is filed from the object's own page,
  which names the object, not picked in the request modal. A `project manager`
  overriding its approval clears the window again, unless it was changed since; a
  rejection leaves the object as it was. It relates nothing.
- **Approval writes the relation tag** (§4), when the target is `internal` and does not
  carry it yet: an approved rack-position request into an `internal` rack adds
  `<project tag>::srv` to that rack (into the project's own rack, nothing); an approved
  VM-hosting request adds `<project tag>::vm` to the server. A rack-space request relates
  nothing. An override or deletion of a rack-position approval can remove the rack
  relation if the project has no remaining approval or hardware in the rack (§4).
  An override of a VM approval removes the server relation if the project has no other
  approval on that server. Deleting a VM request leaves the relation in place.
- A request names who filed it (**requester**) and who approved or rejected it
  (**approver**). After an override, it also records and shows the system engineer's
  original decision, decider and time. Both decisions belong to the same request (§1).

**Project management:** An `admin` or the project's `project manager` can rename,
recolour, close, reopen or delete the project and manage its team. A `tech` who creates
a project becomes its project manager. An account holds at most one role per project.
Closed projects are read-only and keep their inventory, team, requests and milestones
visible. Reopen a closed project before changing its details, team, inventory, requests
or milestones. Closed projects are hidden behind *Show closed* in Projects and excluded
from forms that pick a project for a new write. The Delete confirmation links to
inventory, memberships, milestones, requests, reports and schedules that block deletion.
Removing or reassigning these references clears the block.

**Account management:**
- Only `admin` creates/manages accounts.
- An account is **deactivated**, not deleted, once it has history (a request filed or
  decided, a report or schedule, a template): it can no longer log in and its sessions end,
  but it stays named in what it did, and an `admin` may reactivate it. Only an account with
  no history is deleted. There is always at least one active `admin`: the last one cannot
  be demoted, deactivated or deleted. The email of an account with history cannot be
  changed (a change of case alone is no change). A deactivated account gets no alert, by
  mail or in-app, and no scheduled-report mail.
- Each account may set its own optional **display name** (Settings): the app names the
  account by it, by its email when unset. Editing the display name through the API
  preserves both alert preferences unless the update supplies new values.
- Creating an account takes a 6-digit code mailed to its address, which the new user gives
  the admin to confirm: nothing is created before. The initial MagicLink is then sent at
  account creation. The admin can resume an unexpired invitation from People or revoke
  it to invalidate its code. Afterwards, the user
  generates their own MagicLink/OTP at each login. No password.
- **Login:** the user gives their email; a link (`/login/?token=…`, on the `PUBLIC_URL`
  host) and its token are mailed, valid 15 minutes and once. Without a configured public
  URL the email carries the token alone. Login asks the public mail-mode flag while it
  loads (a failure offers Retry) and learns the mode again from each request's answer, so
  its button works before the flag arrives: *Continue*, then *Get a login link* with mail,
  *Get a login token* with mail off (`MAIL_DEV_LOG=true` on an isolated test stack, the
  token written to the server's stderr for an existing account, the token step naming the
  address and `docker compose logs re-rack`). With neither SMTP nor `MAIL_DEV_LOG=true` the
  server refuses to start, before any migration, so no form promises an undelivered token.
  One noun per mode (link or token) and one verb (*Get*). Asking again cancels every
  earlier token but the newest unexpired one, so at most two work at a time, each once. An
  address may ask once a minute, and a client IP 30 times a minute (behind a reverse proxy
  every user shares the proxy's IP). The limiter holds at most 4096 recent addresses and
  IPs in memory; while it is full, a new one gets 429 until an entry expires. During the wait the button stays
  focusable (`aria-disabled`); the remaining time sits under it and pressing it says to
  wait. The answer never says whether the address has an account. Following the link logs
  in at once. Opened while the browser is already signed in, it first asks *Switch to the
  account in this link?*, naming the signed-in account: *Switch account* uses the token,
  *Stay signed in* leaves it unused and goes on to the destination. The token can be pasted instead, or the whole link: Login takes the 64 hex
  digits out of what is pasted. The email step always offers *I have a login token*; the
  token step survives a reload in the tab (sessionStorage). A link that fails while the
  browser already has a session (a refused *Switch account*) offers *Stay signed in as …*;
  otherwise it explains why
  links fail, then requests a new one in one click for the remembered address (landing on
  *Check your email*) or offers *Enter your email again*. *Change address* returns to the
  email step with the address selected. Login names the destination in words (a sidebar
  label, or "this item", "this rack", "this building"). The browser receives a host-only HttpOnly session cookie, with `SameSite=Lax`,
  `Path=/` and `Secure` over HTTPS (including HTTPS terminated at the proxy). A session
  lasts 7 days from its last use. Renewal extends the database expiry and refreshes the
  cookies at most once an hour. A failed emailed link is cleared and offers a fresh request.
  The remembered email can be cleared with *Not you? Clear*. Logging out revokes the
  session, clears both cookies and the remembered email, and confirms *You are logged out*.
  Logged-out help refers generically to a Re::Rack admin.
- Cookie-authenticated writes, including logout, require a same-origin `Origin` (or
  `Referer` when absent) and an `X-CSRF-Token` header matching the random, readable
  `rerack_csrf` cookie. Failing either check returns `403`. Requesting and exchanging a
  login token happen before a session is needed; a browser exchange still requires the
  same-origin `Origin` or `Referer` (API clients opt out with `"client":"api"`).
- Every response tells the browser not to sniff content types, never to show the app in
  a frame, and to send the referrer to the same origin only.
- Every protected page, About included, needs a login. The app checks with `GET /me` before
  showing the shell and checks again on visiting About. An expired session sends the user
  back to login. Login names the destination and returns there after sign-in, preserving
  the query and fragment. The browser shares the return path across tabs for 15 minutes.
  Returning to a login tab checks whether sign-in completed elsewhere. An explicit
  `?next=` takes priority and must start with a single slash on this origin. An invalid
  destination goes to Home.


## 6. Placement & Spatial Model

Before changing a placement, the object and rack pages show the effects on reservations,
requests, milestones and hosted VMs (§§7, 10). These checks leave server permissions unchanged.

- Background grid: **1 cell = 100×100 mm**, drawn as a dot on each grid point.
- **building**: its wall outline defines its footprint. Pointer-placed and dragged
  vertices snap to the grid. The first drawn point starts at (0, 0), marked on the plan.
  Every segment shows its length in millimetres. Typing a side length in Walls details
  moves the following corner along the segment's direction.
- **floor**: one plan per floor, navigated as a sub-tab of the building.
- **room, table, stock-area**: deformable polygon, drawn as a rectangle (4 corners) —
  - dragging one corner deforms freely (loses ratio);
  - dragging all its corners together, or holding `Ctrl` while dragging a corner, resizes
    while keeping the ratio: the shape is scaled around an anchor corner that stays put.
    With 4 corners the anchor is the diagonally opposite one. With 5 or more there is no
    opposite corner, so it is the corner farthest from the dragged one (the first in order
    on a tie): the far side stays put and the shape grows toward the pointer, the same
    gesture as on 4 corners (on a rectangle the farthest corner is the opposite one).
    Scaling around the centroid was turned down, as it would move every side at once;
  - holding `Shift` while dragging a corner moves a single face: of the two faces through
    that corner, the one the drag pushes most squarely (largest move along its normal).
    Both corners of that face move together by the same vector, perpendicular to the face;
    every other corner stays fixed. Shift turns a corner handle into a handle on its faces;
  - **adding a corner**: a smaller hollow handle sits mid-way along each side. Dragging it
    adds a corner on that side and drags it freely for the rest of the gesture, growing the
    shape to 5, 6, … corners. A refused drop takes the new corner back out. A rack-space
    keeps its fixed 600×1000 mm outline.
- **rack-space**: positioned (x/y + orientation) within a room, able to hold a rack. Can
  stay empty indefinitely.
- **power-socket**: placed by drawing a line within a room in one gesture: press at its
  start, drag to preview ghost discs and their spacing, then release at its end.
  The editor saves the line of `n` sockets together, distributed
  evenly along that line (a still press-release places a single one; more need a length). Each one can then be dragged on its own, like a rack-space (snapped,
  kept in its room). A mount point for a plug, not floor space: it never blocks anything
  and nothing blocks it (see No overlap). Drawn as a black disc with a yellow lightning
  bolt, unlike any shape's handle; a shared one (§8) gets a red ring and a red "Y".
- **Coordinate frames**: walls, room corners and the corners of a stock-area on a floor
  outside any room are on the building plan. Everything inside a room (table/stock-area
  corners, rack-space and power-socket x/y) is stored relative to the room's origin, its
  first corner, so moving a room carries its contents unchanged.
  **Set origin at this corner** in Walls details translates the saved plan so the
  selected wall corner becomes (0, 0). Draft corners are eligible, and the draft
  remains unsaved after translating. This affects all floors and preserves relative
  distances and the current view. Contents stored in a room's frame follow its corners.
  The translation is one history step. Existing buildings are migrated once so their
  first wall point becomes (0, 0). Applying a template starts the new building at its
  first wall point as well. Buildings without walls keep their original coordinates.
- **Grid snap**: pointer gestures and keyboard nudges start on the 100 mm grid of the
  active frame. Exact wall dimensions, origin translations and polygon clamps can
  yield intermediate coordinates. Room contents snap in their room's frame.
- **Containment**: a room or floor stock-area stays within the wall polygon. Room
  contents stay inside the room polygon, including the outline of a rack-space and the
  point of a power-socket. The editor tests the whole shape, including edges spanning
  a concave notch. A drag can stop at an angled wall. Reshaping a room also checks its
  contents, which follow the first corner. A stock-area body drag can move it to
  another room or onto the floor.
  When saving changed walls, every drawn room on every floor must fit in the footprint.
  The editor reports “Room X crosses a wall” and refuses the save. Open outlines with
  three or more vertices use the closing edge for containment. A two-point diagonal
  retains its rectangular footprint, and clearing the walls removes the boundary.
  A rack uses its rack-space's position, a mounted item its U position, and
  non-rack-equipment its table.
- **Drawing walls**: after the first point, a dashed segment previews the next point.
  The ring around the first point lets a click within two cells close a wall loop with
  three or more points. Select a wall corner and drag it or type its coordinates to
  adjust the outline. Draft walls remain visible across modes. The ribbon shows
  **Unsaved** and leaving the editor prompts while an edit is pending.
- **Drawing a room, table or stock-area**: one gesture, like a socket line: press at one
  corner, drag (a dashed outline previews it), release at the opposite corner. Both
  corners are snapped and clamped in the shape's frame (the walls for a room or a floor
  stock-area, the room the press landed in for the rest), then the rectangle is checked
  against its parent's polygon and neighbouring shapes. A press-release that spans no area (a still click,
  or a drag along one axis) places the default size instead, its first corner there: a
  room 3×2 m, a table 1.6×0.8 m, a stock-area 2×1 m. With the room tool, or the stock-area
  one set to the floor, a press on empty plan draws rather than scrolls (the wheel still
  scrolls). Resizing afterwards is Move / deform's corner drag, as for any shape. A
  rack-space stays a click: its outline is the fixed 600×1000 mm footprint a rack needs,
  not a size to draw, so it is placed by its centre.
- **Placing in a room**: a table, stock-area, rack-space or socket line goes in the room
  the press or click lands in (its footprint polygon), whichever room the panel shows. A
  click outside every room is refused. A drawn shape or socket line ends in the room its
  press started in; released off the plan, it is dropped.
- **No overlap**: shapes sharing a container may touch but not overlap — on a floor, its
  rooms and the stock-areas outside any room; in a room, its tables, stock-areas and
  rack-spaces (a rack-space's 600×1000 mm outline, turned by its orientation). A
  power-socket is never checked, either way: it may sit on or under anything, another
  socket included. A rack-space also keeps a 20 mm margin (2 px at the editor's 100% zoom) all
  round, so it stays at least 40 mm from another one and from a table, never touching; the margin is measured along the shapes' sides, square at
  corners. Rooms and stock-areas keep none: wall to wall is fine. Checked on creation, on
  the drop of a corner, face or body drag, of a rack-space, and on a rotation. During a
  drag a danger outline and label identify a clash. A refusal names the shape in the way ("Overlaps …" or "Too close to …"), and
  a dropped shape goes back where the drag started. Overlap checks use the shape's
  convex hull. The server independently guards wall saves and minimum rack-space
  centre distances.
- **Editor layout**: the ribbon holds building actions, floor navigation, history, zoom,
  and the tool picker with a fixed-height options row. Escape and outside presses
  close menus. Floor actions include Rename and Delete.
  Buildings with walls and an existing floor open in Move / deform. Creating a floor
  switches to Add room and shows the next step. Default numbered names fill the first
  free number in the current building. A mouse or keyboard can open concise gesture
  help and a Keys reference from How to. Rack-spaces show the rack name or Free.
  The thick edge marks the front and uses the rack project's colour. Phones get icon tools with accessible names, 44 px targets on coarse pointers,
  and a canvas at least 55% of the viewport height. History stays outside overflow.
  Measurements and clash labels use solid chips, and editor notices appear above the plan.
- **Details**: opens beside the canvas on wide screens. Closing it returns the space to
  the plan. Phones use a bottom sheet in portrait and a side sheet in landscape.
  Undo, Redo and Fit stay in the sheet header. The Select list
  holds the floor's rooms, tables, stock-areas, rack-spaces and power sockets. X and Y in
  millimetres describe the centre of a rack-space or socket or a polygon's top-left.
  The fields identify their coordinate frame, retain refused input with a nearby
  error and acknowledge saved values. Wall edits stay drafts until Save walls. Shape handles appear for the selected or hovered shape. Selected handles sit
  above the rest of the plan. The first corner is selected initially. Extra vertices
  can be removed while keeping at least four corners and the room origin. Rack-space
  Angle and Rotate controls appear together. The socket type is editable.
- **History and keys**: Undo and Redo replay edits in the current building page session,
  including wall drafts, saved wall outlines, changes to the origin and socket type,
  floor renames, tags, creations and deletions. A socket line is one creation step.
  Undo recreates a deleted entity with its saved fields and tags when possible. A deletion
  that removed connected cables, requests or alerts is refused with a reason. A creator
  can undo creation of a spatial container during their authenticated session.
  Ctrl+Z undoes and Ctrl+Shift+Z or Ctrl+Y redoes, with Command equivalents.
  Successful undo and redo name the edit. In-app navigation asks before discarding
  unsaved changes. With menus closed, Escape cancels a drawing or clears the selection. Delete opens confirmation when
  allowed. On the focused plan, V, W, R, T, S, K and P pick tools. Arrows move the selected
  object or drawing cursor by 100 mm. Ctrl or Alt with an arrow moves it by 1 m.
  Position accepts typed X and Y and an optional wall-segment length. Enter places a
  point at the cursor. Rectangles and socket lines use Enter for each endpoint.
  Shift+arrows pan, as do plain arrows in Move / deform without a selection.
- **View controls**: Fit (F on the focused plan) centres the floor and also runs on
  entry. Normal zoom ranges from 50% to 400%, with 100% showing 10 px per grid cell.
  Fit can go below 50% for a large floor and spaces grid dots farther apart at that zoom.
  Ctrl+wheel and two-finger pinch zoom around the pointer or gesture. The ribbon's
  minus and plus buttons zoom around the plan's middle by a factor of 1.25, and the
  percentage button or 0 resets to 100%. Handle, dot and label sizes stay constant on
  screen. Wheel scrolling and dragging on empty plan pan freely. In tools drawing a
  room or floor stock-area, pressing empty plan starts the shape. A press that travels
  3 px or less counts as a click. Floor plan (§10) shares the plan renderer and viewport
  controls for panning and zooming.

## 7. Mounting Equipment

- **rack**: `2-posts` (front rails only) or `4-posts` (front + rear rails). A
  `full`-depth item is **forbidden** in a `2-posts` rack (requires a `4-posts`). A
  `half`-depth item is allowed in a `4-posts` rack without restriction, on either rail;
  in a `2-posts` rack only on the front one.
- **depth**: a server or equipment is `full` or `half`. `full` occupies the whole rack
  depth, both rails: only a U position is picked, there is no rail choice. `half`
  occupies one rail's depth: picking `half` then asks which rail, `front` or `rear`, and
  the other rail stays free at the same U.
- **U position**: from bottom (U1) to top (Un), **half-U** granularity (`Un.5`), minimum
  U1. A 1+U item occupies multiple U. `full` occupies both front and rear.
- **power-supply**: two mounting modes —
  - like any equipment, at a U position on the rear rail;
  - or **0U**, placed directly on the rack's own frame (rendered over the frame shape
    rather than in a U slot) — the only item with this alternate mount.
- **non-rack-equipment**: always on a `table`, never rack-mounted.
- **Supported moves**: rack → another rack-space; server/equipment/power-supply → a different
  slot in the same rack or another rack; power-supply → another power-socket; any item → stock-area.
  An item move into a rack shows the destination faces and lets the user pick a free slot.
- **Occupied rack-spaces**: the editor blocks deletion before confirmation and links
  to the rack so it can be moved first. The server still checks for a stale plan.
- **Cascading deletion**: deleting a non-empty rack offers to move its contents to a
  `stock-area` (default behavior) or delete everything. Before a rack move or deletion,
  a confirmation names the affected items, live and upcoming milestones and pending
  requests. Moving the rack keeps its contents mounted. Moving the contents to stock
  unmounts them. Cascading deletion removes them and their power connections.
- **Rack page** (`/rack/?id=`): draws the front and rear faces, with half-depth ghosts,
  today's milestone and dashed outlines for pending rack-position requests. The caption
  gives total physical free U across both rails, the largest unclaimed run with its position, and how much of the free space pending requests ask for
  (each half-U counted once even when several requests claim it). Requests that overlap mounted equipment
  have a narrow outline and name the blocking item in the linked request list.
  **Free run** shows each contiguous stretch of physically unoccupied U on the selected
  rail. Choosing a run or clicking a gap selects a position and outlines it as **Picked**.
  The numeric position stays within the run in half-U steps. Switching rails keeps the
  position if it fits. A tap opens actions beside the pick or in a sticky phone bar.
  A solid outline and a single warning identify all pending requests on the pick.
  **Mount** opens creation in place with kind, name, height and project first. **More**
  includes placement and power settings. U-mounted power supplies always use the rear
  rail. A blocked position offers the nearest fit when available.
  The same role that can move the rack can mount there, with an admin required when the
  chosen placement overlaps a pending request. A successful mount stays on the rack
  and focuses the new item. **Reserve a slot** opens the request form for readers who
  can file for the rack's project or for any of their projects on an internal rack.
  It carries the selected U and rail and warns about pending claims before opening the form.
  The power section shows load, known maximum draw, unplugged power supplies and overloads.
  An item move opens under its card with this rack preselected. Pick a position on the compact preview beside the fields for either the current or another rack.
  The rack title is its name, with its kind, height, shape and location below it. A full-depth
  item has one card under Front and a stub under Rear. Items that take no U are grouped
  under **On the frame (0U)**. Cards group ownership and tags under **Project and tags**.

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

**Model.**

- A **power cable** links a consumer to a provider:
  - `server`/`equipment`/`non-rack-equipment` → `power-supply` **or** `power-socket`
    directly (a workstation on a table plugged straight into a room's wall socket is as
    valid as one plugged into a rack's PDU — the user's call, the app doesn't force a
    PDU in between).
  - `power-supply` → `power-socket` (the PDU/UPS drawing from the wall).
  - Any other pairing is refused, as is a second cable between the same two ends. A
    cable has no update: it is unplugged and replaced. It is deleted with either end, and
    stays when either end moves. Placing a `power-supply` *at* a `power-socket` (§3) is
    where it sits, not a cable: only cables count for power.
- **`outlet_count`** caps a `power-supply`'s cables **from objects** (`server`/
  `equipment`/`non-rack-equipment`): at most `outlet_count` such cables at once. Its own
  upstream cable to a `power-socket` is governed by its `power_mode`, not by
  `outlet_count` — the two caps are independent. Lowering `outlet_count` below the number
  of object cables already plugged in is refused, same as switching `power_mode` to
  `single` while 2 are plugged — unplug first. `power-socket` has no count field, so
  nothing caps how many cables (from objects and/or power-supplies, any mix) land on one;
  that's the shared-socket case below, a warning only.
- **`power_mode`** (`single` | `redundant`, `single` when left out) is on every consumer:
  `server`, `equipment`, `non-rack-equipment`, `power-supply`. A consumer takes at most 1
  cable when `single`, 2 when `redundant` — counting ALL its cables regardless of which
  kind of provider they land on; a third cable, or turning `single` while 2 are plugged,
  is refused.
- **`power_usage`** (`server`/`equipment`/`non-rack-equipment`) and **`maximum_draw`**
  (`power-supply`) are optional: a positive value and a unit, `W`, `kW`, `VA`, `kVA`, `A`
  or `V`.

**The two warnings** are computed on every read, never stored, and never refuse a write:

- **Shared socket**: a `power-socket` with 2+ cables on it, **of any kind** (object and/or
  power-supply, any mix) — `shared_socket`.
- **Power alert**: a `power-supply`'s load is the sum of the `power_usage` of every
  `server`/`equipment`/`non-rack-equipment` cabled to it, in watts. `power_alert` is set
  when the load is **strictly** over its `maximum_draw` in watts; exactly at the maximum is
  no alert. A `redundant` item counts in full on each of its power-supplies: either may
  have to carry it alone. An object cabled directly to a `power-socket` contributes to no
  alert — sockets have no `maximum_draw` to check against.

**Unit conversion**, to watts, with fixed assumptions — constants of the model, not
settings:

- **Mains is always 230 V, single-phase.** `A` → `× 230` W. There is no per-site or
  per-socket voltage.
- `kW`/`kVA` → `× 1000`. **`VA` counts as `W`** (apparent power taken as real power,
  power factor 1): an overestimate of the load, the safe side for an overload check.
- **`V` does not convert**: a voltage with no current is no power. A `power_usage` in `V`
  is left out of the sum and listed as incomparable; a `maximum_draw` in `V` means no
  alert is computed for that power-supply at all, and the response says so.
- A connected item with no `power_usage` adds nothing (missing data is no overload).
- Values are summed and compared in whole milliwatts, so decimal inputs add up exactly.

**Measured power.** A monitoring tool may push a rack's measured draw through a service
account with `power:write` (§14), for racks of its own open project only, never `internal`
racks. Each rack keeps one measurement, the latest: `watts` (0 to 10,000,000), a `source`
identifier and `measured_at` (UTC, microsecond precision). An identical replay is
accepted unchanged; an older measurement, or the same instant with different content, is
refused; one more than 5 minutes in the future is invalid. The measurement is shown
beside the plan, never mixed into it: loads, `power_alert`, alert thresholds and capacity
search (§10) still use only declared values. No history, no SNMP polling.

**On the plan.** A rack-space whose rack holds a `power-supply` (0U or rack-u) that is itself
cabled to a `power-socket` gets a yellow **power line**, on the building editor, on
global-visual and in their SVG/PDF exports: from the midpoint of the rack-space's side
facing the socket (top, bottom, left or right of its footprint's bounding box, whichever
the socket lies further off, each axis measured in the box's half-sizes) to the socket,
over the rack-spaces and under the socket's disc, dimmed with its rack-space. Only the
whole rack-space → rack → power-supply → power-socket chain draws one; an object plugged
straight into a wall socket draws none. The yellow is the flavor's (`--power-line`):
Catppuccin's own yellow on the dark flavors, a darker `#a17c00` on Latte, which is also
the exports' color on paper (3:1 or more on the page, where Latte's own yellow is 2.3:1).

**Plugging.** A consumer not yet at its cable cap shows a plug icon (a plug on its cord)
beside its Cables line; clicking it opens a picker under that line, every provider it may
take as one button (power-supplies with their load once this one is on them, sockets
with how many cables they already carry), disabled where the server would refuse it. One
click plugs; Escape, the icon again or the picker's *Cancel* closes it. No permanently
visible dropdown. The power-supplies are grouped by where they are: *In this rack* first,
then *Same room: <rack>*; the rest (*Elsewhere: <rack>*, *Not in a rack*) and the sockets
of other rooms wait behind *Other racks…* and *Other rooms…*. Without a known room
every group shows. A caveat that holds for the whole list (no declared draw, a shared
socket) is said once above it. Plugging and unplugging take effect at once, each with an
*Undo* in its confirmation; neither asks first. A cable to a power-supply links to that
power-supply's page. A power-supply's own rows also say what it
*Feeds* (each consumer, linked, with its declared draw), and its maximum draw is changed
from an *Edit* button there, nowhere else.

## 9. Reservations & Dates

- `reservation date` (`from`, optional, today or later in UTC on a new request) and
  `release date` (`to`, **mandatory if `from` is set**).
- Applies to rack, server, equipment, non-rack-equipment, and power-supply.
- A request carries the window of what it asks for. A rack-space or rack-position request
  hands it to the placeholder item it creates. A **VM-hosting** request creates no item, so
  its window stays on the request: it is the time during which the project's
  `<project tag>::vm` hosting on that server is meant to be in use. Once the request is
  approved, its window appears in the calendar and raises reservation alerts on the
  request itself (§11) while its server carries the project's `::vm` tag. *Stop
  hosting* removes the tag and ends both. The end of the window alone leaves the
  tag in place.
- An **item-reservation** request asks for a window on an existing object (§5):
  approving it sets that window on the object itself.
- Requests are filed from one *File request* modal above the request list. The
  form starts fresh each time, with the type and target from the link when supplied.
  It selects the project automatically when only one applies. The type picker disables
  Rack space when there are no empty rack-spaces and explains that on the tile. The rack picker offers
  racks owned by the filer's projects and internal racks. An object (server,
  equipment, power-supply, non-rack-equipment) whose
  reservation is `none` or `expired` links to it from its own page, opened on an item-reservation
  request for that very object: no type picker, the object named, its project
  pre-picked, only the window left to fill (the release date required). That type is not
  in the picker: choosing the object from a list there would be worse than starting from
  its own page.
  A rack-position request draws the picked rack, front and rear, with the requested
  and other pending slots outlined. The U position starts empty unless prefilled.
  Pick an empty U or activate a free range by keyboard or touch to set the position.
  Rack selection and the face precede the object and date fields. Mounting details
  are collapsed. Cancel returns to the originating rack view when supplied. The form flags pending overlaps and prevents
  filing on a slot that is already occupied. Queue rows offer **Show rack** to see
  the proposed slot alongside the real rack contents and other pending requests. On global-visual, **Request a rack here** in an empty rack-space's preview opens a
  request with that rack-space selected, for readers who can file.
- One paginated request list has **To decide**, **Mine** and **All requests** scopes
  with counts scoped to the linked rack or request, status and project filters, and pending-first, newest or oldest sorting.
  Scope, status, project and page are carried in the URL. Select pending rows on a
  page to approve or reject them. Bulk approvals follow the individual conflict
  confirmations. Cancelling stops the batch and preserves undecided selections.
  A conflicting selection disables bulk approval. Bulk rejection remains available
  with one optional reason for the selected rows.
  Links from a rack can filter the queue to that rack or to an individual request.
  Each entry names its target and, for a rack-position or rack-space request, where
  the item goes ("U30, 2U, front rail") or the rack it makes ("42U, 4-posts"). The entry
  explains who can decide it when the reader cannot and shows overrides next to the
  current decision. A release-only window shows its end date. A request without dates
  reads "No window."
- **Overlapping requests** may both stay pending: two rack-position requests sharing a
  half-U of a rail in one rack, two requests for one rack-space, or two reservations of one
  object, whose windows meet (no start: from now; no end: for good). Filing one asks first,
  naming the pending ones it overlaps; both rows then read "Conflicts with #n" until one is
  decided. **To decide** pairs each pending request with its first available
  competitor in queue order before pagination. Approving either rejects its paired
  peer in the same transaction. The confirmation names both outcomes and offers
  explicit checkboxes for any additional eligible conflicts. Selected rejections and the approval succeed
  together, and each conflict rejection records “Conflicts with approved #n”. Any
  remaining pending request that the approval blocks offers Reject and links to the
  blocker. Reject asks for confirmation of finality and an optional reason, shown as
  “Rejected: <reason>”. The project manager override rules still apply. VM hosting
  never conflicts: a server hosts many projects' VMs.
- **Delay and alternatives.** A pending request other than VM hosting offers **Plan**,
  carried in the URL as `plan` (and `plan_w` for the power). It is advisory and read-only:
  nothing is reserved or changed, and approval still checks live occupancy.
  - *Delay by 7 days* moves both ends of the window 7 days later (an open end stays open)
    and lists only the **new** conflicts: pending or approved requests that conflict with
    the delayed window under the rules above and did not with the filed one. A request
    with no window has nothing to delay.
  - *Alternative placements*, for a rack-position request with a U position, lists where
    else it would fit, for the window as filed or delayed: racks its project may file on
    (its own and internal ones), each free run at least its height on its rails (both for
    full depth or an unknown rail, the rear for a power-supply; a 2-posts rack takes the
    front rail only), named by rack and the lowest U range of the run. The period and
    unknown rules are those of the capacity search (§10). Its own filed slot always counts
    as held, so every answer is another place. **Power needed (W)** additionally asks that
    much headroom of the rack, estimated as in the capacity search (§10), with no promise
    that the item can be cabled there. Racks with an unknown are listed apart, never as a fit.
- Every date shown as text, in the UI, alert and notification messages and PDF reports,
  reads **day, short English month, year** ("6 Dec 2026", never mistaken for another day;
  a time, where one is shown, follows as HH:MM, UTC); date inputs keep the browser's own
  format. One helper per side renders it:
  `frontend/src/lib/dates.ts` `formatDate`, and `models.DateLayout` in Go.

## 10. Views

A project's name, wherever it is shown as text (device-list, an object's ownership and
summary, the requests, reports, Projects, Tags and account-role lists), follows a swatch of
its color, grey for none; a select's options and tooltips stay plain text.

Filtering shared across all 3 views: **project, tag, name, free-U, power-usage, reservation
status**, plus the capacity search below.

**Filter semantics.** Each dimension is judged per object (the five kinds of §3); the set
dimensions combine with AND. The filter is carried in the URL, so it follows the user from
one view to the next.

- **project**: the object is owned by it, or carries its relation tag
  (`<tag>::srv`/`::vm`, §4).
- **tag**: an exact tag on the object, the own or shared tag of its owning project, or
  the project tag named by a VM-host or shared-rack relation. A full relation tag such as
  `acme::vm` matches devices carrying that exact tag.
- **name**: case-insensitive substring.
- **free-U** (at least `n`): keeps racks with at least one contiguous free run of that
  size. A free half-U for this filter has no mounted item on either available rail.
- **power-usage** (at least `n` W): the declared `power_usage` in watts (§8 conversion), and
  for a `power-supply` its computed load. A rack has none, so it never passes on its own;
  nor does a value in `V`.
- **reservation status**: `none` (no window), `upcoming` (before `from`), `active`, or
  `expired` (after `to`), with both ends counted as whole days.

**Capacity search.** Under *More filters*, three more fields turn the views into a search
for racks with room: **Free from**, **Free until** and **Power headroom at least (W)**,
carried in the URL as `period_from`, `period_to` and `budget`. With any of them set, only
racks that pass the other filters themselves stay in scope. It is computed in the browser
from data the reader already loads, so the SVG and PDF exports ignore these three fields.

- **Period**: whole UTC days, both ends included. An empty start means from now, an empty
  end means for good. Entered in the form, an end before its start swaps with it, so
  neither bound is lost; in a URL such an end is dropped. A run is free in the period when
  no mounted item occupies it and no pending or approved rack-position request whose window
  shares a day with the period holds it. A window ending on the day before the period, or
  starting on the day after, holds nothing. A rejected request holds nothing. A mounted
  item always occupies its U, whatever its own reservation window: an expired reservation
  is still in the rack. A request with an unknown rail holds both rails. The rack needs a
  free run of the free-U size, or of half a U when none is set.
- **Power headroom**: an estimate in watts (§8 conversion, summed in milliwatts), at least
  the value asked: the sum of the `maximum_draw` of the rack's power-supplies minus the
  larger of two loads, the declared total (the `power_usage` of the other items mounted in
  the rack) and the cabled total (the `load_watts` of the rack's power-supplies, which
  counts everything cabled to them, items in other racks included). An item declaring no
  `power_usage` adds nothing, as in §8. It is no promise that the item can be cabled: free
  sockets, phases and breakers are not checked.
- **Unknown is never free.** A rack is left out and named in the status line, with the
  reason, when its height is missing, a mounted item has no U position (a 0U power-supply
  aside), no height or, at half depth, no rail, or a holding request has no position or
  height. With a headroom asked, so is a rack where no power-supply declares a
  `maximum_draw`, or where any declared value is in `V` or another unit that does not
  convert, or where a power-supply lists `incomparable_loads` (a cabled consumer in `V`
  left out of its `load_watts`, even one in another rack). The requests are fetched only once a search is on; while they load, or if they
  fail, no rack is shown as fitting and the status line says so, the filters staying
  available to change or remove.

**In scope**: an object that passes, or a rack holding one. A name search on the device
list's All view requires each returned object's own name to match, racks included.
global-visual fills in-scope racks in neutral grey and hatches out-of-scope racks at full
opacity. Empty rack-spaces have a fixed fill and a **Free** nameplate in every scope.
Rack nameplates show the rack name and the chosen figure (free U and largest contiguous
block, declared watts, or active and upcoming reservation count). Tight plates keep only
the figure at 12 screen pixels. Undrawn floors say “not drawn yet”. Otherwise floor tabs and the
selected floor's summary give the physical rack count, total free U and empty rack-space
count regardless of scope. Floor contents lists each rack-space once, with a Scope column
and an **Only in scope** toggle. The separate list holds the other floor contents.
rack-view draws the racks in
scope, hatches their contents that are out of scope, and lists the in-scope objects outside
any rack. device-list has one row per object in scope. Its *size* is a rack's own height
or a mounted item's U count, its *position* a mounted item's U (`frame` for a 0U mount), its
*free U* the largest contiguous run on a rack, and its *reservation* the dates of the
window (sorting by release date). Its *power* is a power supply's load when positive or
another object's declared watts. A row opens the
object's own page (below). Its URL may also carry `kind`, a
comma-separated list of object kinds: only rows of those kinds are listed (no rack is added
for holding one), in its export too.

**Object pages.** Every object has a page of its own: the rack page for a `rack`, and one
shared page (`/object/?kind=<kind>&id=<id>`) for a `server`, `equipment`, `power-supply`
or `non-rack-equipment`. It shows the object's attributes, its project and tags, its
power cables, its reservation window, and where it physically is, as a link to that rack
or to the building plan on its room; a mounted one also shows its rack's faces, every other
item dimmed and the subject ringed in a fixed dark outline; the sentence above them names
the rack, U, room, floor and building and is followed by a *Rack view* link. A strip
below the title and actions lists approved reservations, pending requests, active or
upcoming milestones and VM hosting windows with their dates and links to the relevant
request or calendar day. A milestone under way reads "Now, until <date>"; one ahead gives
its window and the days left ("22–24 Dec 2026 (in 8 days)") and, like a reservation not
begun, is shown quieter. An overloaded power-supply leads the strip of its own page and
of every object plugged into it, in the danger colour, so the strip never says "Nothing
holds this object" over an overload. With no holds and no overload it says so. The title
area also shows its kind, the project swatch and name, a *Copy name* icon and labelled
previous and next links. A link naming an unknown kind, no id or an id that no longer
exists says which, with *Back* and a link to the device list, and loads nothing else.
*Move* opens the destination form: its targets are grouped by building and room, the
current one marked, with a filter on place or name. When mounted in a rack, its faces show clickable
free U runs for the selected mount. Move, project changes and Delete show the same reservations,
pending requests, milestones, VM windows and power connections. Acknowledgment names
the project leads other than the reader. A change of target resets the checkbox. The
Delete dialog focuses Cancel and disables Delete until the reader acknowledges the
listed stakes. A failed requests or events lookup leaves holds unknown. The reader
can retry or acknowledge the uncertainty and proceed. When cables cannot load,
capacity stays unknown and Plug is unavailable until a successful retry.
The rack page confirms its own Move and Delete actions (§7).
Reservation actions sit beside the other page actions. An object reservation starts
with its project preselected and returns to the object after filing. The *VM hosting*
card lists each hosted project's name, swatch, window and request, and the authorized
*Stop hosting* action (§4). On the rack page's contents, the host still carries the
*VM host* badge with those project swatches.
Each editable card has an *Edit* action in its header. Its form replaces the card's
read view and has *Save* and *Cancel*. Power is edited in the Power card. Rail, U
position and destination change through *Move*. Depth and height change in place when
nothing else occupies the rails and U they would take (a full-depth item going half picks
the rail it keeps); otherwise the form names what is in the way and points to *Move*. A drilled-into page (an object's, a rack's, a building's editor) has a *Back*
link above its title, to the page it hangs off: the list of its kind for an object (Racks,
Rackable or Not-Rackable), Buildings for a building. Anything that names an object (a device-list row, an item drawn in a rack
face, the rack page's own contents, the views' lists) links to the object's page, never
straight to the container it sits in.

**Measured power.** The rack page shows the planned load of its cabled items (declared
`power_usage`, converted as in §8) beside the latest measurement (§8), with its watts,
source and time. With no measurement it says so. A measurement older than 15 minutes is
marked stale. A *Refresh* button reloads it; the page never polls.

**Field check.** The rack page ends with a *Field check* card. It reads and writes nothing
on the server.

- *Rack label* shows a QR code and the rack's name and link (`<origin>/rack/?id=<id>`, never
  a token, session or other query). The QR code is drawn in the browser when the section
  first opens. *Print label* prints only the label, on paper colours in every theme.
  Scanning opens the rack page, which asks for sign-in like any other page; the label
  grants no access. If the QR code cannot be drawn, the page says so and the link still
  prints.
- *Report a difference* takes a note ("What differs", 2,000 characters at most) and the
  asset IDs seen on site, one per line (20,000 characters, 500 lines read; further
  non-empty lines are counted as ignored). Asset IDs come from tags of the form
  `asset-<id>` on the items mounted in this rack, prefix in any case: an item tagged
  `asset-SN1234` expects `SN1234` on the list. IDs compare without case. Items placed
  elsewhere never enter the comparison. The list is disabled until the rack contents load.
- The comparison lists *matched*, *missing* (planned here, not seen), *unexpected* (seen,
  not planned here), *duplicates* (in the list or in the plan), *invalid lines* (a space
  or comma, `::`, or longer than the tag limit allows after `asset-`) and items *without
  an asset tag*.
- *Download report* (enabled by a note or a comparison) saves a plain-text file
  `rerack-field-<rack-name>-<UTC day>.txt` holding the rack name and id, its location, the
  link, the UTC time, the note and the comparison. Nothing is sent: the technician hands
  the file to support. The file names the rack, its place and the item names and asset IDs
  it lists, so treat it as internal and share it only through the organization's own
  support channel.

**Creating objects.** The **Racks**, **Rackable** and **Not-Rackable** lists (§13) each
have a *New* button opening a modal form: pick the kind (`server`, `equipment` or
`power-supply` on Rackable; Racks only creates a `rack`, Not-Rackable only
`non-rack-equipment`), then fill just the fields that kind has (a rack: its height and
shape). Where the object goes is part of the same form, since an object always
sits in a container (§3): a rack (then its depth, rail and U position, §7), a stock-area,
a table, or a power-socket for a power-supply; for a rack, an empty rack-space or a
stock-area; the mount fields only show once a rack is
picked. A refusal (§5, §7) shows in the modal; once created, the object's own page opens.
These lists are the only place an object is created: the rack page only shows and moves
what its rack holds, and the building editor draws the containers (an empty rack-space
points to Racks) without creating or listing what sits on its tables.

**Creation modals.** Everywhere else a page creates something, the same pattern holds: a
button above the list or table it creates into opens a modal holding the form, the refusal
shows inside it, success closes it (Buildings, Projects, Templates, File request,
the calendar's milestone-events, the Reports page's project report and schedule).

**After a delete.** Deleting the object a page is about (a rack, a building) returns to the
page it was opened from (the Racks list, a building's editor, Templates...), not to a fixed
page; opened directly, it returns to that page's Back link target.

**Hover details.** Hovering a rack-space on global-visual previews its rack in a
non-interactive panel confined to the plan frame. On rack-view, hovering or focusing an
object shows its details beside the pointer or focus target.

**Project color.** Every project has a `color`, required at creation and editable
afterwards like `project_name`. It is one of 10 exact lowercase names (anything else, other
casing included, is invalid), drawn in these values:

| name | hex | name | hex |
|---|---|---|---|
| `red` | `#e53935` | `light-green` | `#7cb342` |
| `yellow` | `#fbc02d` | `dark-green` | `#2e7d32` |
| `orange` | `#fb8c00` | `purple` | `#8e24aa` |
| `light-blue` | `#29b6f6` | `pink` | `#ec407a` |
| `dark-blue` | `#1565c0` | `brown` | `#8d5524` |

Black, white and grey are not project colors: they stay for neutral UI states. An object
with no project (`internal` or unowned) is drawn grey (`#9e9e9e`). The views draw an object
in its owning project's color — on the global-visual plan (and its export), a rack is the
thick front edge of its rack-space, in its project's color; an empty rack-space's edge is
neutral.

- **global-visual**: building and floor tabs lead to a plan showing rooms, rack-spaces and
  power sockets on a faint grid (40% opacity). Entry, floor changes, **Fit** and 0 frame
  drawn rooms and rack-spaces, falling back to floor stock areas, walls and finally the
  default view. Zoom buttons and keys anchor on the visible selection or content centre.
  The toolbar groups **Show**, zoom and **Export**. The key reflects marks on this floor.
  Click or tap a rack-space to preview it. In the desktop table, click a rack button or
  press Enter to open the preview beside the table. Tab follows the table controls and
  Down moves into preview actions. The faces scroll to the first occupied U from the top
  or the largest free run. **Show on plan** keeps the toolbar visible. On phones, filters
  fold behind a count and compact contents rows open the same sheet as a plan tap.
  A placed rack-space zooms to at least 60 px wide above the sheet. **Open rack**
  goes to the rack. **Reserve** starts a rack-position request for eligible readers,
  prefilled at the start of the largest free block when one exists. Empty rack-spaces
  offer **Request a rack here** to readers who may file. Close, Escape and an outside tap
  dismiss the preview. Changing a filter or floor clears the plan selection. Device-specific
  hints explain the controls. A floor with no rooms or stock
  areas has an empty state that links authorized readers to the building editor.
- **rack-view**: all racks by default, filterable. Front and rear faces (front only on two-post racks), all
  racks side by side with horizontal scrolling, by the scrollbar, the wheel, or a left-button
  drag on a rack (a press that barely moves stays a click). Every rack-mounted item, 0U ones included,
  is filled with its project's color, or the no-project grey (`#9e9e9e`) with none, its name
  centered in JetBrains Mono SemiBold at a size that follows its drawn height; the text is black on `red`,
  `yellow`, `orange`, `light-blue`, `light-green`, `pink` and the grey, white on
  `dark-blue`, `dark-green`, `purple` and `brown`. The U numbers run between the two faces,
  1 at the bottom. A half-depth item leaves the other face free: that face draws it as a
  dashed grey ghost reading "name · rail" (not on a 2-posts rack, which has no rear rails).
  The SVG and PDF exports also draw these ghosts, pending outlines and their key.
  The caption separates physical free U, the union of pending claims on that free space
  and the largest unclaimed run. The Free U filter still uses the largest physically
  free run. The collapsible legend above the racks
  explains project colors, pending outlines, the filter hatch, milestone rings and the
  reservation markers. A diamond marks an active or upcoming reservation; an exclamation
  mark beside it indicates an active reservation ending within seven days. The rack's
  pending claims include every project on each displayed rack.
  On phones one Front/Rear control switches all the racks together. Item details open on
  hover, keyboard focus or the first touch. They include an **Open** link and a **Reserve**
  link for eligible objects and readers. A free U opens a prefilled rack-position request
  for readers allowed to file for that rack. **Request space** offers the same action by
  keyboard. Filing and cancelling return to the filtered rack view. On phones details
  open in a closable sheet below the item. Changing filters dismisses details.
- **device-list**: table, one row per item. Columns: name, kind, rack, position, size,
  free U, rack-space, room, building, reservation, power, project; the project name follows
  a swatch of its color (grey and "Internal" for none, sorted after every project); counts
  and positions are right-aligned. The sort lives in the URL (`sort=<column>`, `desc=1`), as
  the filter does. The header stays in view down a long list, and one result count sits
  beside CSV and PDF. All and Racks put Free U in the first filter row. On phones the
  filter form folds under **Filters** and rows stack below 45rem. On desktop Name stays
  visible during horizontal scrolling. Sorts place blanks last and break ties by name.
  A third click restores ascending name order. Press `/` to focus the Name filter.
  The sidebar's three lists (§13) drop redundant columns: Racks has no Rack, Kind, Position
  or Power; Rackable has no Rack-space or Free U; Not-Rackable shows Location in place of
  the rack columns and omits Kind. Columns empty across the list are omitted, with Room
  and Building always included alongside Name. Empty lists retain their headers. Rack rows leave the Rack cell blank.
  Checkboxes select individual rows or all visible rows. Filtering preserves hidden
  ticks, reports how many are hidden and offers **Show them** and **Clear selection**.
  Shift-click selects a range in displayed order. **Add tag** and **Reserve** preview
  eligible visible ticks and name skipped rows. Each write uses the existing permissions.
  Successful rows are unchecked and failures remain selected with a reason. CSV and PDF export
  the checked visible rows, or all visible rows if none are checked, in the same column
  order and sort. Both show the export count and always include Name, Room and Building. Their filenames include the
  list name and UTC date. The device-list PDF query may repeat `selected=<kind>:<id>`
  to restrict the export to specific rows within the current filter. An empty list
  offers to clear its filters and shows the largest available run when a Free U filter
  is set. The export buttons are disabled with no visible rows.
- **Milestone**: in the calendar view, the event is highlighted. The calendar's month is
  headed by its name ("December 2026"). Each day shows its reservations first (an object's
  window, or an approved VM-hosting request's), outlined in their project's color over the
  page's own background and text, each naming its rack and U ("orion-db-1 · R01 U10") and
  linking to its object; then its milestones, filled in their project's color with that
  color's text color (as on rack-view). Reservation start and end are shown on the bar
  and in the day detail. Reservations stay visible. Reservations and milestones each keep
  a fixed-height lane for their whole span within a week. Milestones take priority
  over pending windows. Overflow counts distinguish milestones from pending requests. Click a day or press Enter to open its details,
  including the project and dates of each event and links to the affected items. On a
  phone below 45rem, an agenda shows only days with events, with dates, counts
  and full labels. Day details let planners add a milestone for that day. A sole
  eligible project is preselected. Save and Cancel honor a local return to `/projects/`. Escape, a click outside or focus
  leaving the disclosure closes it. A window with no reservation date runs from today
  to its release (its release day alone once past). The *Pending requests* toggle
  (`?pending=1`) adds dashed, muted windows grouped by dates and rack, with “+n pending”
  counting the requests that did not fit. Beside the month, **Frozen now / soon** lists
  reservations under way or starting within seven days, soonest first, alongside one
  milestone summary per project with owned items in that period. The project line counts its owned
  items, shows the latest relevant release date and links to that milestone's items
  in device-list. Below the grid, the milestone table shows **Alert lead** in days.
  Under-way milestones use the strongest warning treatment, approaching ones use the
  warning hue, and past ones use a neutral badge. Rack faces use static rings and a caption naming the milestone,
  its end and the affected count. Device lists show the milestone once above the rows
  and tint the affected rows. Only calendar events belonging to a project in a
  milestone window today share the row tint’s breathing animation (2.4 s, ease-in-out), held at its peak under
  reduced motion; the legend names that highlight when it shows. Today has a separate date marker. Global-visual marks a rack with a **Milestone**
  label on the plan and in the table when its project or contents have a milestone today.

## 11. Alerts & Notifications

- **push** means an **in-app notification** (a bell/list in the UI) — no browser Web
  Push/VAPID, no external push service. The bell sits at the top right of Inventory, the
  views, Calendar, Reports, Requests and Templates: the bell icon alone with a bare count
  of the unread ones among the latest 200 notifications. The list shows those 200 at
  most, newest first. **Mark all read** and **Delete all read** still act on the
  account's full inbox. Its list is a popover that Escape or a click outside closes, headed by
  **Mark all read** and **Delete all read**; each notification has a × that deletes it.
  The count appears once the list has loaded. A deletion leaves the list at once and
  offers *Undo* for 15 seconds; the server is told when that time is up or the page is left.
  Hardware alerts link to the rack or object. Request alerts link to Requests,
  and `GET /api/v1/notifications` includes a `milestone_url` for alerts whose
  milestone still exists, opening Calendar for its project and start month.
  Every notification has a single recipient, so marking or deleting only ever touches the
  account's own list; a deleted alert is not re-sent (the alert log, not the notification,
  remembers it was sent).
- **account**: creation, OTP, report, alert — by mail.
- **reservation-alert**: near-expiration, expired — by push, mail; on an item's
  window, and on an approved VM-hosting request's while the server still carries
  the hosting tag (§9). "Near-
  expiration" is a fixed lead time before `reservation_to` (a named constant in code,
  not a per-reservation setting) — a tunable per-user/global setting would belong on the
  M11 Settings page, not built here.
- **power-alert**: computed power overload (see §8) — same channels, optional.
- **milestone-event**: a project-level entity — `project_id`, `from`, `to`, a name, and
  an `advance_days` (how many days before `from` the advance alert fires, a field on the
  event itself, not a global constant — each milestone may want its own lead time).
  Advance alert fires once, `advance_days` before `from`, by push/mail like the
  other alert types.
- An alert fires once per account per trigger, not on every poll — a scheduler tick that
  finds the same still-true condition it already alerted on does not re-send. A trigger
  that stops and later becomes true again (e.g. a reservation extended past expiry, then
  left to expire again) does alert again.
- **Recipients**: every account holding a project role (any of `engineer`/`system
  engineer`/`project manager`) on the affected project, plus every `admin`, deactivated
  accounts left out. A reservation/
  power/milestone alert has no other audience — this is simpler than the M10 scheduled-
  report recipient rule (§12), which is a separate, explicitly configured list.
- **Channels, minimally**: mail uses the account's existing email. Each alert mail is
  sent individually. An SMTP attempt has up to 30 seconds to connect and send.
  Alert mails are queued in the database with the alert, so a relay outage or restart
  does not lose them: retried from 5 minutes, doubling up to 6 hours, at most 6 attempts,
  then abandoned with an error log. A queued mail is dropped once its alert ends or its
  recipient no longer qualifies. Delivery is not guaranteed past the last attempt, and a
  crash right after the relay accepts can send a mail twice.
  Push (in-app) has no
  configuration, every account has it. The per-channel opt-outs (mail, in-app) are
  self-service: they only silence a channel. A real alert-preferences UI (opt in/out per channel) is M11's Settings page —
  don't build one here, just the plumbing each channel needs to fire at all.
- **SNMP (optional, off by default)**: when configured, each alert (trigger and object)
  is also an episode announced to one operator receiver by an SNMPv3 Inform when it
  opens and when it clears, with ids and codes only. Not per recipient, unaffected by
  mutes, queued and retried like alert mail, at most 6 attempts, then abandoned: neither
  delay nor delivery is guaranteed, and a repeat is possible. Re::Rack is not an SNMP agent
  and cannot be polled. Contract and limits: README, Supervision.
- **Webhook (optional, off by default)**: the same episodes, with their own ids, posted
  as signed JSON (HMAC-SHA256, timestamped, idempotency key) to one HTTPS endpoint, with
  ids and codes only and its own queue and retries like SNMP. Contract and limits:
  README, Integrations.

## 12. Reports

Reports are generated as **PDF**, viewable and exportable from within the app. The reports
history lists the creator's account email, scope, coverage and PDF size, with a type
filter and pagination. The PDF opens with its UTC generation time and the creator's
account email (a scheduled one identifies who scheduled it). A report may be deleted by its creator, an
`admin`, or (a project-report) a `system engineer` or `project manager` of its project:
viewing one is not enough.

- **global-report**: only an `admin` can generate one, and only admins can view it.
  - Number of projects currently in use (items placed) vs. in inventory only.
  - Any ongoing alerts, with their description and the project concerned.
  - A summary over its scope (everything, or the project's as its chapter has it): its
    racks' free U and its reservations in two lines ("3 racks in scope: 113U free of
    126U." "1 reservation under way, 1 ahead; 7 dates in the next 14 days."), then the
    *Next 14 days* (each reservation start and release, each milestone start and end, by
    date, a one-day milestone once), the *Reservations* on or ahead (name, kind, rack,
    from, to, project) and the *Free capacity* of each rack in scope (its place, height and
    free U). A scheduled report's alert history follows them.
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

**Rules settled for the reports.**

- **Scope.** A project's chapter shows exactly what the views show with the project filter
  set (§10): its own objects, the objects carrying its `::srv`/`::vm` relation, and the racks
  holding any of those. The building view is the plan of every floor holding something in
  that scope (lit, with the rest dimmed in the export), plus the front/rear elevation of
  every rack in scope (out-of-scope contents dimmed, as in rack-view), in project colors.
  The items list is name, kind, rack and owning project.
- **In use vs. inventory only.** A project is in use when one of its own objects, or the
  rack that object is mounted in, sits anywhere but a `stock-area`; otherwise (nothing, or
  only stock) it is inventory only. A relation tag alone does not put a project in use.
- **Ongoing alerts** are the §11 triggers true at generation time (all of them, or the
  project's), with each one's message and project.
- **Alert history.** Every time a §11 trigger becomes true, it is recorded once (trigger,
  object, project, message, time), whoever it reached. A scheduled report bundles the last
  `n` of these, or those fired from the `from` day to the `to` day (whole UTC days), of its
  scope: all for the global scope, the project's otherwise.
- **History API.** `GET /api/v1/reports` and successful `POST /api/v1/reports` return
  `pdf_bytes` without returning the PDF body. For scheduled reports, `last_alerts`
  or `alerts_from` and `alerts_to` record the alert window used to generate that
  PDF; `since_previous` marks a window that ran from the schedule's previous run, with
  `alerts_from` its moment instead of a day. Older PDFs can have no recorded window. `GET /api/v1/reports/{id}/pdf`
  opens the PDF inline or downloads it with `?download=1`. Its filename includes
  the scope, UTC generation date and report ID.
- **Reports page.** Generate a report by choosing a scope. The scope starts on the one last
  generated for in this browser if it is still allowed, else on Global for an `admin`, else
  on the only scope allowed; Generate stays enabled and names a missing scope inline. A new
  schedule starts on the scope last scheduled, else on that one. The page highlights a new
  report or a report opened from a link and offers the prior PDF before repeating generation
  within one minute. History filters by type and scope appear past five reports; a
  schedule's runs filter shows as a removable chip and is cleared when that schedule is
  removed, whose reports then read "From a removed schedule". A since-previous run reads
  "Alerts since the previous run" with that run's UTC time. Schedules are rows of one list:
  a name telling them apart ("Every Sunday · Orion", with the alert window or the number
  when two would read alike), a badge for the last result and one for Paused, then the
  window, next run and last run. Run now, Edit, the last PDF and its runs come first;
  Pause and Remove schedule sit under More. Failed runs are named, each with its own link,
  in a danger banner above the list, and a failed run says what to do next.
- **Run now** answers with the run's own result: its sentence in the notice when it ran,
  in the error callout when it failed. The report it stored is marked in the history either
  way, a failed mail included.
- **Presentation.** Every PDF (reports and view exports alike) follows the visual identity in
  Catppuccin Latte: the first page opens on the symbol and the `Re::Rack` wordmark over a
  Mauve rule, then the title, its project code in a monospace face, and the generation lines;
  each section heading has a Mauve rule; tables have a Mauve-tinted header row, banded body
  rows with hairlines, and right-aligned numeric columns; every page ends on a footer naming
  the document and its page number. The faces are the PDF built-ins (Helvetica, and Courier
  for the wordmark and project codes), so nothing is embedded. Floor plans include
  a legend for their marks and rack elevations number the U positions.
- **A schedule** has one scope (global, or one project) and bundles that scope's report
  (`global-report` or `project-report`) with one alert window: the alerts fired **since its
  previous run** (since its creation, for the first; the default, which never goes stale),
  that is after the last run that stored its report and up to the run's own moment, both
  exact times written in the PDF's alert table title (a run that failed to generate does
  not count; one whose report was stored but not mailed does),
  the last `n` (1 to 1000), or a fixed `from`-`to` range, which every run then repeats.
  Cadences run at midnight UTC: `daily` every day, `weekly` on Sunday, `monthly` on the 1st;
  the Reports page spells that out and shows each schedule's next run. Each run stores a
  `scheduled` report, created by whoever scheduled it, and mails each recipient a link to
  it on the Reports page (`<PUBLIC_URL>/reports/?report=<id>`, which puts the focus on that
  report). Whoever may create a schedule may also **edit** it (cadence and alert window,
  never its scope), **pause** and resume it (a paused one skips its cadence), **run it
  now** (paused or not), and remove it.
- **Run state.** A schedule keeps its last run, scheduled or asked for: when, a result,
  and a sentence on it. The result is `sent` (stored and mailed to every recipient),
  `not-mailed` (stored, nobody mailed: a `MAIL_DEV_LOG` test stack without SMTP, or no recipient yet) or
  `failed` (not generated, or a mail failed). A failed run's sentence names the error kind
  only, never database or mail relay text; sentences stored before 0.10.0 are redacted when
  the server starts. The Reports page shows it as a worded badge,
  and says so beforehand when the server has no mail set up. Each schedule counts its
  recipients rather than listing them ("Mailed to 13 people (everyone on Orion who has
  logged in)", their addresses one disclosure away), worded by what happened: mailed on
  the last run, to be mailed on the next, would be mailed when mail is off, or nobody yet. The times of the Reports page
  are UTC and labelled so, as in the PDFs.
- **Recipients** are computed, never picked: the accounts allowed to view that scope's
  report (every `admin`; for a project, every holder of a role on it) that are not
  deactivated and have **logged in at least once**: a completed MagicLink/OTP login, not a
  link sent.
- **Visibility.** Any report, scheduled ones included, and any schedule is visible to whoever
  may generate that scope's report: `admin`s for global, `admin`s and the project's role
  holders for a project.

## 13. Navigation

Collapsible left sidebar; collapsed, each link stays as its icon alone. It slides open and
closed (a short width transition): closing, each label slides away behind its icon as the
icons glide to the rail and the group headings fold; opening, the labels slide back out from
behind them. It snaps instead under reduced motion. Four groups: **Spaces** (Home,
the first five buildings, *All buildings…* linking to Home’s Buildings section when there
are more, Building templates), **Objects** (Racks, Rackable, Not-Rackable,
Tags), **Views** and **Planning** (Projects, Requests, Calendar, Reports). **Account**
(Settings, Theme, About, then who is signed in and Log out) is one block pinned to the
sidebar's foot, flush with it, below the groups above it however short those are:
- **Home**: The *Today* section has at most four action tiles: requests to decide, the
  reader's own pending requests (for a lead, those waiting on someone else), reservations
  ending within seven days and power alerts. Notifications stay with the bell. Milestone
  freezes are one compact *Do not move* list: project swatch and name, affected objects
  and "Frozen until <end>", or "Freeze from <start> to <end>" for a window not begun.
  Zero counts share a quiet line. The next milestone appears beneath, unless a freeze line
  already covers it. A count is shown only once every list it depends on has loaded:
  otherwise the cell shows an en dash or *Unavailable*, never a zero. On a phone each
  building is a compact card and a *Sort by* select replaces the column headers. The *Buildings* section has the building table with free U, the number of
  racks with available U and the largest continuous run, linked to the building's rack
  inventory. It also shows floors, rooms, stock areas and racks placed out of rack
  spaces. An admin can open *New building* and start from a template or an empty plan.
  `/?new=<template id>` opens the form with that template selected, titled *New building
  from <template>*; an unknown id says the template was not found. The name comes first,
  the rack prefix shows the first rack's resulting name live, and a cancelled draft is
  kept until a building is created. Cancel returns to Templates only when the form was
  opened from there (`&from=templates`).
- **Objects**: **Racks**, **Rackable** (`server`, `equipment`, `power-supply`, the 0U one
  included) and **Not-Rackable** (`non-rack-equipment`): device-list (§10) narrowed to
  those kinds.
- **Projects** (`/projects/`): Search and sort projects, or open a card directly with
  `?id=<project id>`. Search covers name, code, own tag and shared tags; search, sort and
  *Show closed* are carried in the URL (`q`, `sort`, `closed`). Cards are ranked: frozen
  now, then the soonest next milestone, then by name; name and code sorts stay selectable.
  The card leads with "Do not move: …" or its next milestone, lists its next three
  milestones with "+N more" to Calendar, and links to add one there with the project
  prefilled, returning to Projects on save or cancel (`return=`). The quieter footprint
  links to matching inventory and shows when an active reservation ends; while inventory
  is loading or failed it says so instead of counting. Edit, Close and Delete sit together
  in the card head; Delete names what blocks it. Managers can open the team fold to stage
  role changes and apply them with *Save*; a staged change is marked unsaved on its row
  and on the closed fold. *Show closed (N)* reveals closed cards and authorized users can
  reopen them. Closing confirms what it means (read-only, hidden behind *Show closed*,
  left out of project pickers), says where the card went and offers *Undo*. The project
  form names the owner of a code or tag already in use before saving. Deleting a card
  opened alone returns to the full list.
- **Tags** (`/tags/`): a standalone, searchable directory sorted by tag name or matching
  device count. Includes unused project tags, shared tags and tags on all object and
  container kinds (§4). Each row links to device-list (`?tag=`) and shows counts by kind
  for directly tagged items, matching devices and matches via relation (VM hosts and shared
  racks). Empty counts have an en dash. Search and sort are carried in the URL. Matching devices
  are counted once across direct, project and relation matches. The device list can also
  show racks containing a match. Relation counts link to the exact relation filter. Project
  names identify where the tag is an own or shared tag and link to that project's devices.
  An `admin` can rename a free tag to a new name or merge it into an existing free tag
  from its row: the editor opens as a row directly beneath it, and the row a change landed
  on takes the focus and a badge. A new name follows the free-tag rules of §4, shown once
  something was typed or sent. The merge target is searched by typing, close spellings
  first. The preview says, by kind, what each item gets, and links the affected items.
  Rename offers Undo in the notice and *Undo last rename* on the Tags page until another
  change or departure. A merge is permanent: its button is a danger button and asks again.
  **Remove from N items** takes a free tag off every item carrying it: a danger confirmation
  counts the items by kind and links them, the items stay, and it cannot be undone (§4).
  `internal`, project own tags and relation tags are reserved, and their rows say why they
  have no action. While a source failed to load (tags, project names or permissions) the
  page names it, offers Retry and shows no action: which tag is a project's is not known.
- **Building templates**: the building templates page (§15). One kind of template so
  far.
- **Views**: the 3 views (§10).
- **Planning**: projects (above), requests (§5/§6), the calendar (§11) and **Reports**,
  the list of available reports (§12).
- **Settings**: Your account holds personal settings. Every role can change its display
  name. Admins also see People, a name- and project-filterable list of accounts, global roles,
  project roles and account actions, each person named above their email, sorted by name
  with numbers in order. Open invitations come first, counted, with their UTC expiry and
  actions to enter the code or revoke the invite. A status filter keeps everyone, the active,
  the deactivated or the pending invitations, and a count says how many people are shown of
  how many. A global role applies as soon as it is picked: between `viewer` and `tech` at
  once, with Undo in the notice; to or from `admin` after a confirmation naming the person
  and what an admin may do. Cancelled or refused, the row shows the stored role again.
  `viewer` cannot be picked for a holder of project roles. Deactivation also asks for
  confirmation. An account that never logged in can be deleted without deactivating it first.
- **Theme** (below Settings, no heading): a button showing the current color theme's emoji
  and name (the emoji alone when collapsed); it opens a menu of the four
  [Catppuccin](https://catppuccin.com/palette/) flavors, 🌻 Latte (light), 🪴 Frappé,
  🌺 Macchiato and 🌿 Mocha. Before first paint, a browser with no saved choice uses Latte
  for a light OS preference and Macchiato otherwise. Escape or a click outside closes it. The choice belongs to the browser (kept in its local storage,
  like the sidebar's collapsed state), applies at once and before the first paint of every
  later page. Rack faces stay drawn on white in every flavor: they are the drawings the
  view exports reproduce. The floor plan's neutral colors follow the flavor (background,
  grid dots, walls and editor nameplates, live on a switch). Power lines follow §8. The
  rack-space fills and outlines, read-only rack labels, projects, rooms, tables, stock-areas, selection and sockets keep fixed colors.
- **About** (a single link below the theme, no heading): the symbol (not on a phone, whose top
  bar carries it), tool name and signature,
  then a left-aligned sheet: the running version, the day it was built, the GitHub repo and
  its MIT license, the credits (fonts and palette, each with its license) and support. A
  link that opens a new tab says so. Version string
  is `MAJOR.MINOR.PATCH` + stage suffix (`b` for beta, said under it; none for a stable
  release such as `0.10.0`), e.g. `0.1.1b`: the git tag without
  its `v`, then `commit <hash>`, the short hash of the commit built, e.g.
  `0.1.1b, commit 0aa8898`. Both are injected at build time, with the build's date (the Docker build's
  `RERACK_VERSION` and `RERACK_COMMIT` arguments, set by the publish workflow from
  `git describe --tags --abbrev=0` and `git rev-parse --short HEAD`; a local build asks git
  itself). A build with no git at all shows `0.0.0-dev` and no commit. The commit links to it
  on GitHub, and *Copy version* copies "Re::Rack <version> (commit <hash>)". **Support**
  routes access, role and data questions to the active instance admins, each a `mailto:`
  link named by display name or email (a failed load offers Retry), and keeps *Bugs in
  Re::Rack itself (public)*, which opens a new GitHub issue with the version and prompts
  for what happened and what was expected. Below, **Changelog** opens with a line: *First
  visit: this server runs <version>*, *N releases since your last visit (<seen>)* with
  *Show all releases* while filtered, or *Nothing new since your last visit*. It lists
  releases from 0.9.0b onward, newest first, one fold per release: closed, a fold is one
  line (version, date, marks, summary); the running release, releases new to the reader and a
  permalinked one open. *Since* filters inclusively: *All releases*, *Since your last visit*
  (the default when there are new releases) or a release by version and date; it is kept in
  the URL (`?since=<version>`). A permalink to a release outside Since shows all releases.
  *Earlier history on GitHub* links to the releases page. An open entry lists the changes by
  kind, then its `#v<version>` permalink, a copy-link icon button and the release-notes link.
  A permalink opens its fold and highlights (inside the rule between entries) and scrolls to
  the entry after fonts load; one to a release the changelog does not hold says so and links
  to it on GitHub. If copying the version or release link fails, a read-only field selects
  the text for manual copying. The account stores the running version as seen on opening
  About, only ever forward: an older build never lowers it. The sidebar About link has a dot
  on a first visit or when the running version is newer than the saved version. The tab keeps
  the seen version from before its first About visit (sessionStorage, per account and build),
  so releases since then keep their *New to you* badge (accent) across reloads and
  navigation in that tab; the durable value stays on the account. The running release is
  marked *Running* (neutral), future entries say *Not on this server yet*, and a build without
  an entry explains that in the version row. Append release entries at the top of
  `frontend/src/lib/changelog.ts` when tagging. The release notes themselves are built by
  the publish workflow from the `feat`/`fix`/`sec`/`perf` commits since the previous tag,
  scoped (`feat(rack): …`) or not.
- **Account** (last): the signed-in account's name (its display name, else its email) and
  global role, as plain text (hidden when collapsed), then **Log out**, an icon alone in
  red, its name kept as its accessible name and tooltip.

**Icon buttons.** A button whose whole label is one standard action word shows an icon
instead of the word: a trash can for **Delete** / **Remove**, a floppy disk for **Save**,
a `+` for **Add**. The word stays as the button's accessible name and tooltip. The icon is
drawn in the action's color (red for a deletion) with no button frame. A button with a
longer label (`Add project`, `Save preferences`...) keeps its text. Icons are the
sidebar's: inline SVG paths, no icon font, nothing fetched.


Every page but the login one shares the same voices: a *Skip to content* link first in the
tab order; a page's error as a plain sentence at the top of the content pane, kept until
dismissed; a confirmation after each save (above the queue on Requests, normally at the
bottom elsewhere). It lasts 5 seconds, or 15 with Undo, restarting after hover or focus.
Before anything is deleted, unplugged or overridden, one modal names it and what follows (Cancel
focused, Escape cancels). Sections announce loading once below their headings and controls.
A single inline error names failed resources and offers Retry. The object page loads
the item first and uses placeholders while its cards fill in. Controls a role cannot use (Move, Delete, New milestone-event) are left out
rather than refused after the click; the server still decides every write.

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
  the SVG+text pipeline above, `device-list` as a native PDF table (and, in the browser, as CSV, §10); `global-visual` and
  `rack-view` also as standalone SVG. An export renders the view as it stands (filter,
  floor, sort) and shows nothing the view does not, so any account that sees the view may
  export it, a `viewer` included.
- **Scheduling**: drives scheduled reports (§12) and reservation/milestone alerts (§11).
- **JSON lists**: generic resource lists can filter by their direct parent and by
  project where the resource has one. Rack and object details load their local
  inventory and milestones, then load destination inventory when a rack is chosen
  and power-supply choices when the power picker opens. JSON supports gzip
  negotiation through `Accept-Encoding`.
- **Mail**: SMTP for MagicLink/OTP delivery and mail-channel alerts. Required at startup:
  without `SMTP_HOST` the server only starts with `MAIL_DEV_LOG=true` (isolated test stack).
- **Supervision** (optional, each off until configured): Prometheus `/metrics` behind a
  dedicated Bearer token, app logs forwarded to syslog over TLS (RFC 5425), SNMPv3 Informs
  for alerts (§11). An invalid setting stops the server at startup, naming the variable.
- **Integrations** (optional, off until configured): service accounts from
  `SERVICE_ACCOUNTS`, each one bearer token, one project and scopes, read that project's
  requests and alerts, link a request to one ITSM ticket (set once, deleted with the
  request) and push a rack's latest measured power (§8), under `/integrations/v1/`; plus
  the alert webhook (§11). Contract:
  `docs/integrations.openapi.yaml`.
- **Deployment**: `docker-compose`, two services (application + PostgreSQL). A multi-stage
  build (frontend build stage, then Go build stage) produces a single application image.

## 15. Building Templates

A **building-template** is a named, reusable building layout. Two entry points:

- **Use template** (an `admin`'s: home's *New building* form, §13, which a row's Use on the
  Templates page opens with that template picked): pick a template, seen there as its plan
  thumbnail and what it creates ("2 floors, 1 room, 4 rack-spaces (4 racks), 2 tables, 1
  stock-area"), name the new building and, optionally, give a rack name prefix put before
  each rack's name ("PAR-" makes "PAR-Rack 1", `rack_prefix` on apply); it is created with
  its whole layout in one transaction — all of it or nothing. Its editor then opens with a
  banner saying what was created from which template and that its racks are `internal`,
  until dismissed.
- **Save as template** (building editor): name the building's current layout (its walls
  as saved) and store it as a new template. The confirmation links its name to the
  gallery entry. Writers can open the form at `/building/?id=ID&saveTemplate=1`. Template names are unique and trimmed, with a limit of 80 characters.

**What a template captures**, in the coordinate frames of §6 (walls and room corners on the
plan, everything in a room relative to the room's origin): the walls, the floors with their
stock-areas outside any room, the rooms with their corners, their stock-areas and tables
with their corners, their rack-spaces (position and orientation), the rack in each rack-space (name, height, shape) and the
power-supplies mounted in that rack (mount mode, U position, outlet count, socket type,
power mode; §7). Nothing else: no owner or tag, no `power-socket` (a room fixture, not the
rack-mounted power-supply), no server or equipment, nothing in a stock-area, no cable.

**Ownership on apply** (§3-4):

- Every rack and every power-supply a template creates is tagged `internal`: it belongs to
  no project, so applying asks for no project at all. That tag is an admin's (§4), so only
  an `admin` can apply a template that has racks. Handing one to a project afterwards is
  an ordinary edit of its owner.
- Every created entity goes through the same checks as if created one by one (§5), so
  applying is never a way around them; the first refusal is named and undoes the apply.

Template validation preserves all layout coordinates, including the original wall and room positions.

Templates can be listed and exported by any signed-in role. Creating, editing and deleting
them takes a `tech` or `admin`. Deleting a template leaves the buildings made from it in place.
The Templates gallery says what a template keeps and leaves out, and shows each template as
a short card: a strip of small plans, one per floor with what that floor holds, the counts
of its contents, the full plans and the rack details each behind a disclosure. Use, Rename,
Duplicate, Export and Delete sit together as named actions at the foot of the card. Rename
is inline, closes on Escape and suggests a free name when the one typed is taken; a name
field says when it has reached 80 characters. Delete offers Undo, which saves the same
layout again under the same name as a new template. A new template, imported directly
included, is shown and focused whatever the search was. Import waits for the list to load.
Writers pick a building there to open its Save as template. Only admins can
Use a template to create a building. Cancelling Use returns to the gallery. Templates move
between installs as files:

- **Export**: a template downloads as `<name>.rrtmp`, a JSON object with `name`, `layout`,
  `format_version` (currently `1`) and `origin` containing `app_version` and an ISO 8601 UTC
  `exported_at`. The library exports the loaded layout without its server record.
- **Import**: a `.rrtmp` file must supply `name` and `layout`. Export metadata is optional
  and informational. The server validates the entire layout using the same checks as Apply
  before saving it through `POST /building-templates`. The first refusal names the offending
  entity and appears in the page's alert.

**Default template**: seeded at startup, named `Default test building`, and flagged
`seeded`: that one can be renamed but **never deleted** (refused), so there is always a
template to fall back to; templates saved afterwards stay deletable. The flag is the
server's, never set nor cleared by a client. It is seeded whenever no template carries the
flag (a fresh install); an install from before the flag has its default, found by name
that one time, flagged instead, or a new one seeded if it deleted it. The layout: a
rectangular building (11 × 6 m), 2 floors, on the first one room holding 1 stock-area, 2
tables and 4 rack-spaces in a line, each with a 42U `4-posts` rack carrying one 0U
power-supply. It is listed with the saved ones.
