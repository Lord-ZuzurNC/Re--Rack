# Re::Rack — Development Roadmap

> **v0.10.0 — Enterprise Integration** (M12 below, `[x]`): the stable `v0.10.0`, built in
> six steps and audited.

The milestone history: M0 to M11 were planned up front and are done; M12 was added after
them and is done. M0 to M11 were the
plan derived from `docs/SPEC.md`, kept as written when planned except where noted, and
`docs/SPEC.md` describes the app as it is now. Each milestone was sequential unless noted
otherwise, and each ended in a state that could be exercised end-to-end (API calls or UI),
not just "code written".

Status legend: `[ ]` not started · `[~]` in progress · `[x]` done.

## M0 — Scaffolding & Infra `[x]`
**Goal:** a running skeleton, nothing functional yet.
- Go module, project layout (handlers / models / db / scheduler packages).
- PostgreSQL connection via GORM, migration mechanism.
- `docker-compose.yml` with 2 services (app, postgres), multi-stage Dockerfile
  (SvelteKit build stage → Go build stage → distroless runtime).
- Empty SvelteKit shell built and served statically by the Go binary on `:2463`.
- Health-check endpoint.

**Depends on:** nothing.
**Done when:** `docker-compose up` serves the empty SvelteKit shell through the Go binary,
backed by a live Postgres connection.

## M1 — Core Data Model & Entity CRUD `[x]`
**Goal:** every entity from SPEC §2 exists and is reachable via API, genealogy enforced.
- GORM models: building, floor, room, rack-space, rack, table, stock-area, equipment,
  server, non-rack-equipment, power-socket, power-supply, project.
- REST CRUD for all of them.
- Parent-chain validation per SPEC §3 (an item can't be created under an invalid
  container — e.g. a server directly under a building).
- No auth, no spatial coordinates, no UI polish yet — testable via API client.

**Depends on:** M0.
**Done when:** the full containment chain (building → floor → room → rack-space → rack →
position) can be built and queried through the API, and invalid chains are rejected.

## M2 — Accounts, Auth & Permissions `[x]`
**Goal:** MagicLink/OTP login and the full role model from SPEC §5.
- Account model, MagicLink/OTP flow (admin sends the first link, users self-serve after).
- Global roles: `viewer`, `tech`, `admin`.
- Project roles: `engineer`, `system engineer`, `project manager`, scoped to that
  project's tagged items.
- Permission middleware: only a holder of a project role (never a `viewer`) can file
  requests against that project, and approving takes a lead role on it; `viewer` never
  gets a project role and never mutates anything.
- Minimal admin UI for account management (no design polish required yet).

**Depends on:** M1.
**Done when:** the authorization engine is exercised directly and passes its own test
matrix — an action scoped to project A is granted only to an account with a role on project
A (never to a member of project B, never to a non-member), and a `viewer` account is
provably blocked from every mutation. Tested against the engine itself (no `Request` object
exists yet — that's M6; no project-tagged item exists yet — that's M5). M6 wires a real
`Request` onto this same engine unchanged once it lands.

## M3 — Spatial Canvas (Building → Room level) `[x]`
**Goal:** the visual editor for everything down to room contents, per SPEC §6.
- SvelteKit app shell + routing, Konva.js (`svelte-konva`) canvas.
- Building plan: walls on the 100×100mm grid, angled walls allowed.
- Floor plan as a sub-tab of building.
- Deformable rectangles for room/table/stock-area (free corner drag, `Ctrl`-drag for
  ratio-locked resize, `Shift`-drag for single-face resize).
- rack-space placement (x/y + orientation), power-socket line placement with even
  distribution of `n` sockets.

**Depends on:** M1 (entities to draw), M2 (so edit rights can be gated as they land).
**Done when:** a building can be fully drawn down to empty rack-spaces and power-sockets,
and reloading the page restores the exact layout.

## M4 — Rack Mounting & Placement Logic `[x]`
**Goal:** SPEC §7 — getting equipment physically into racks.
- U-position placement, half-U granularity, bottom-up numbering.
- `2-posts` vs `4-posts` constraint: reject `full`-depth items on `2-posts` racks.
- power-supply dual mount mode: rear U position, or `0U` on the frame.
- Moves: rack → rack-space, item → another rack, item → stock-area.
- Cascading deletion of a non-empty rack: move its contents to a stock-area
  (`to_stock_area`) or delete them (`cascade=true`); with neither the server refuses
  (`409`), there is no default. Other containers delete only once empty.

**Depends on:** M3.
**Done when:** a rack can be fully populated front and rear, illegal placements are
rejected client- and server-side, and every supported move works through the UI.

## M5 — Projects, Tags & Relations `[x]`
**Goal:** SPEC §4 — ownership and the non-owning relation tags.
- Project CRUD with `project_code` + `project_name`, auto-generated tag.
- `internal` tag: admin-only, valid on all five object kinds (`rack`, `server`,
  `equipment`, `non-rack-equipment`, `power-supply`), mutually exclusive with
  `project_id`.
- `<tag>::vm` (server hosts a project's VMs) and `<tag>::srv` (rack hosts a project's
  physical servers) relation tags, only on `internal`-tagged material, written only by
  approving a request; the one manual change is dropping a `::vm` tag from a server
  (an `admin` or a system-engineer/project-manager of that project).
- Multi-tag support on a single item.

**Depends on:** M1 (projects already exist as an entity) — can run in parallel with M3/M4
once M1 is done, since it touches data model + a settings-style UI, not the canvas.
**Done when:** an item can carry its owning project tag plus any number of shared/relation
tags, and relation tags are distinguishable from ownership in the UI.

## M6 — Reservations & Approval Workflow `[x]`
**Goal:** SPEC §5 (request workflow) + §9.
- `reservation date` (optional, future) / `release date` (mandatory once `from` is set) on
  rack, server, equipment, non-rack-equipment, power-supply.
- Request flow: pick specific U positions on an existing rack, or a rack-space of choice.
- Approval flow per role: `engineer` files only, `system engineer` files + approves,
  `project manager` approves + bypasses `system engineer` + can move items on a request.

**Depends on:** M2 (roles), M4 (placement to request against), M5 (the item's project tag
is what resolves approval scope — without it M2's engine has nothing to check against).
**Done when:** a full request → approval → placement cycle works for both request types,
respecting the per-project approval scope from M2. The app now has four request types:
rack-space, rack-position, VM hosting and item reservation (SPEC §5).

## M7 — Power Model & Alerts `[x]`
**Goal:** SPEC §8.
- `single`/`redundant` power input mode on server/equipment/power-supply (redundant = 1-2
  cables).
- Multiple power-supplies on one power-socket: allowed, visual warning only.
- Optional overload calculation: `maximum draw` vs declared `power-usage` → `power-alert`.

**Depends on:** M4 (equipment placed and wired), M9 for the alert *delivery* channels (the
calculation itself can land here; wiring it to in-app/mail waits on M9).
**Done when:** an overloaded power-supply is flagged in the UI with the computed load
shown, and the Y-cable case produces a non-blocking warning.

## M8 — Views & Filtering `[x]`
**Goal:** SPEC §10 — the three consumption views.
- `global-visual`: building tabs, floor sub-tabs, hover-to-preview a rack.
- `rack-view`: all racks side by side (horizontal scroll), front + rear per rack, hover
  info.
- `device-list`: sortable table, click-through to item detail.
- Shared filter bar: project, tag, name, free-U, power-usage, reservation status.

**Depends on:** M4 (placement), M5 (tags to filter on), M6 (reservation status to filter
on).
**Done when:** the same filter state produces consistent results across all three views.

## M9 — Milestones, Alerts & Notifications `[x]`
**Goal:** SPEC §11 — the event layer wired to delivery channels.
- `milestone-event` entity (project-level `from`/`to`), advance alert before `from`.
- Calendar view with milestone highlighting; "breathing" project-color effect on visual
  views during the milestone window.
- `reservation-alert` (near-expiration, expired).
- Delivery channels: in-app notifications (no browser push), mail (reuses the mail setup
  from M2's MagicLink).
- Wires in the `power-alert` from M7 to the same channels.

**Depends on:** M6 (reservations), M7 (power alert calc), M8 (visual views to animate).
**Done when:** every alert type fires on its trigger condition and reaches at least one
real channel (mail at minimum); the breathing effect is visible on a live milestone.

## M10 — Reports, PDF Pipeline & Scheduling `[x]`
**Goal:** SPEC §12 end to end.
- Server-side SVG renderer for building/rack-view (single source for both standalone SVG
  export and PDF embedding).
- PDF pipeline: `gpdf` vector SVG embed (`c.Image()`) + separate native text pass
  (`c.Text()`) at matching coordinates for selectable/searchable labels — required because
  `gpdf`'s SVG embed drops `<text>`.
- `global-report` (admin-only) and `project-report` (scoped, role-gated, `viewer`
  excluded), reports list with **Created by** column.
- `scheduled` report type on `robfig/cron`: daily/weekly/monthly cadence, admin (any
  scope) or `system engineer`/`project manager` (own project only), recipients limited to
  accounts that have logged in at least once.

**Depends on:** M8 (views to screenshot), M9 (alerts to bundle into scheduled reports).
**Done when:** a `project-report` PDF renders with selectable text over a crisp vector
plan, and a scheduled report fires on its cadence and reaches its recipient list.

**View export:** the 3 views (SPEC §14) export standalone: `global-visual` and `rack-view` as SVG or
PDF through the same renderer, `device-list` as a native PDF table, each under the view's
current filter (and floor / sort), available to every role that sees the view.

## M11 — Navigation, Settings, Hardening & Release `[x]`
**Goal:** tie the app together and make it deployable as-is.
- Collapsible sidebar (Views / Report / Settings) per SPEC §13.
- Settings page: account management, alert preferences.
- End-to-end pass on the permission matrix (M2) and the no-audit-trail/no-archive scope
  decisions (SPEC §1) — confirm deletions are truly final, nothing silently retained.
- `docker-compose` production pass: env config, restart policy, image size check
  (distroless).
- README pass (usage, deployment) — keep SPEC.md as the source of truth, README stays a
  short pointer.

**Depends on:** all prior milestones.
**Done when:** a fresh `docker-compose up` on a clean environment reaches a usable,
fully-navigable app with no placeholder screens left.

## M12 — v0.10.0 Enterprise Integration `[x]`
**Goal:** run Re::Rack inside an enterprise toolchain without changing its planning model.
Built in six steps, numbered `v0.10.0-beta.1` to `beta.6` in their commit subjects only.
- **beta.1 — Operations:** JSON logs that leave out tokens, emails, bodies and SQL; an
  admin audit API (`GET /api/v1/audit`); an alert-mail outbox with retries.
- **beta.2 — Supervision:** Bearer-protected Prometheus metrics, syslog over TLS and
  SNMPv3 Informs, each off until configured.
- **beta.3 — Integrations:** project-scoped service accounts (`SERVICE_ACCOUNTS`), read
  routes for requests and alerts, an idempotent ITSM ticket link and a signed HTTPS alert
  webhook, each off until configured.
- **beta.4 — Capacity planning:** free-U search over a period with a power headroom,
  7-day delay simulation and alternative placements on a pending request. Computed in the
  browser, no API change.
- **beta.5 — Field work:** printable QR rack label (rack link only, sign-in still
  required), pasted asset IDs compared with `asset-<id>` tags, and a text report the user
  hands to support. Computed in the browser, no API change.
- **beta.6 — Telemetry:** a `power:write` service account pushes a rack's latest measured
  watts; the rack page compares it with the planned cabled load. Latest value only.
- **Audit fixes:** failed report runs keep only an error kind, and failed-run details
  stored by 0.9.x are redacted on boot; server settings (`PORT`,
  `PUBLIC_URL` without credentials, `REPORT_*_SPEC`) are checked before the database;
  ids above PostgreSQL `bigint` and out-of-range timestamps are refused; a rack shows only
  its current project's power reading; invitation confirmation keeps the invitation when
  account creation or its mail fails.

**Depends on:** M11.
**Done when:** every integration stays off with its variables unset, the upgrade from
0.9.28b runs its migrations on boot (new tables, plus redaction of failed report details
stored by 0.9.x), and `v0.10.0` ships as a stable tag that
`.github/workflows/docker-publish.yml` turns into an image and a GitHub release.

## Risk points watched during development

- **M10 PDF pipeline** is the most technically novel piece (dual SVG+native-text overlay
  with coordinate matching) — budget extra time, consider a throwaway spike before
  committing to the final renderer architecture.
- **M2 permission matrix** (global roles × project roles × relation tags) is the most
  bug-prone surface — worth a dedicated test matrix rather than ad hoc checks.
- **M5 and M3/M4 can run in parallel** once M1 lands, if working with concurrent delegated
  sessions; everything else is a strict chain.
