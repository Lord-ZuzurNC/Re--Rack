# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

Staff of a systems integrator (an organization, many accounts) who need to know which
room, rack and server space is free while equipment sits in-house before delivery to a
client site. Roles shape what each person does (docs/SPEC.md §5):

- **Global roles:** `viewer` (looks only, never acts), `tech`, `admin` (creates accounts,
  sees every alert).
- **Project roles:** `engineer` files reservation requests for their project; `system
  engineer` also approves (not their own) and moves items; `project manager` approves,
  moves, may approve their own request and override a system engineer's decision.

Typical jobs: find free U in a rack, reserve rack space, a server position or VM hosting
ahead of a delivery, approve or reject those requests, see what must not be touched before
a milestone, and export plans and reports.

## Product Purpose

Re::Rack reserves and visualizes room, rack, rack-slot and server/VM-resource occupancy
**before delivery**, and plans reservations in advance alongside project milestone events,
so people know when a reserved item must not be touched. Success: nobody double-books a
rack slot or moves equipment reserved for an upcoming delivery or milestone.

## Positioning

Not an asset tracker (asset records stay in separate internal documents). It is a
planning and reservation surface for physical space and server capacity in the window
between purchase and delivery: a spatial view of buildings and racks, a request/approval
flow per project, and time-boxed reservations with alerts.

## Operating Context

- Self-hosted single Go binary + PostgreSQL via docker compose, on a trusted internal
  network behind a TLS proxy; default port 2463.
- Passwordless login: single-use emailed token (15 min), a session that lasts 7 days from its last use.
- Hierarchy: building → floor → room → rack-space / table / stock-area → rack → mounted
  servers, equipment, power supplies; power sockets and PDU/UPS fill.
- Requests (rack space, server position, VM hosting, item reservation) filed from one
  *Make a reservation* modal; approval per project.
- Calendar of reservations and milestone events; alerts (near-expiration, expired, power
  overload, milestone advance) by in-app bell and mail; scheduled daily/weekly/monthly
  PDF reports.
- Three views sharing one URL-carried filter: global visual (floor plan), rack view,
  device list; PDF and SVG exports of what the view shows.

## Capabilities and Constraints

- Stack: Go (GORM, PostgreSQL) backend; SvelteKit static SPA (Svelte 5, TypeScript) in
  `frontend/`, served by the binary; Konva via svelte-konva for the floor-plan and rack
  canvases; server-side SVG reused in PDF exports.
- Dates shown as text read "6 Dec 2026" (time HH:MM UTC); date inputs keep the browser's
  format.
- An item exists only while physically present: no archive, no delivery history, no
  audit trail.
- Rack faces are drawn on white in every theme because exports reproduce them; floor-plan
  colors with meaning (projects, rooms, tables, stock-areas, selection, sockets) do not
  follow the theme.
- Each project has a color; a project's name shown as text follows a swatch of it.
- Icons are inline SVG paths, nothing fetched.
- docs/SPEC.md is the source of truth for behavior; docs/API.md and docs/ROADMAP.md for
  routes and milestones.

## Brand Commitments

- Name: **Re::Rack**. Tagline: **Plan. Reserve. Deploy.**
- Wordmark: `docs/assets/wordmark-dark.png`; favicons and touch icon in `frontend/static/`;
  bundled fonts in `frontend/static/fonts/`.
- Theming: the four Catppuccin flavors (🌻 Latte, 🪴 Frappé, 🌺 Macchiato, 🌿 Mocha). The
  first flavor follows the OS (Latte for a light preference, Macchiato otherwise); after
  that the browser remembers the flavor chosen.

## Evidence on Hand

- Product spec: `docs/SPEC.md`; API: `docs/API.md`; milestones: `docs/ROADMAP.md`.
- Changelog: `frontend/src/lib/changelog.ts`.
- No customer testimonials, metrics or case studies exist; do not invent them.

## Product Principles

1. Space truth before delivery: the app answers "is this free, and until when?" and
   nothing about the business lifecycle.
2. Reservations are time-boxed and approved per project; roles decide who can act.
3. One filter, three views: a question asked in one view carries to the others.
4. What you see is what you export: PDFs and SVGs reproduce the view, nothing more.
5. Self-hosted and quiet: one binary, nothing fetched from outside.

## Accessibility & Inclusion

Icon-only actions keep their verb in the accessible name and tooltip. Reduced motion
stops sliding and pulsing while retaining brief fades and control transitions.
Escape and click-outside close popovers and menus. No formal
standard has been set beyond this.
