---
version: alpha
name: Re::Rack
description: Plan. Reserve. Deploy.
colors:
  light:
    primary: "#8839ef"
    primary-hover: "#7f3cdb"
    primary-text: "#7042b9"
    page-mantle: "#e6e9ef"
    surface-base: "#eff1f5"
    surface-raised: "#dce0e8"
    border-quiet: "#bcc0cc"
    border-strong: "#7c7f93"
    event-line: "#75788d"
    text: "#4c4f69"
    text-muted: "#5c5f77"
    danger-red: "#9c294c"
    danger-text: "#9c294c"
    success-green: "#476f50"
    success-text: "#49635a"
    warning-peach: "#795452"
    warning-text: "#67525b"
    info-sapphire: "#41637c"
    power-yellow: "#a17c00"
    primary-soft: "#e3dbf4"
    primary-line: "#cbb1f3"
    danger-soft: "#e5d9e1"
    danger-line: "#d2abba"
    success-soft: "#dbe1e1"
    success-line: "#b4c4bb"
    warning-soft: "#f1e0d9"
    warning-line: "#f4c0a3"
    info-soft: "#dae0e6"
    info-line: "#b2bfcb"
  dark:
    primary: "#c6a0f6"
    primary-hover: "#c7a8f6"
    primary-text: "#c6a0f6"
    page-mantle: "#1e2030"
    surface-base: "#24273a"
    surface-raised: "#363a4f"
    border-quiet: "#494d64"
    border-strong: "#6e738d"
    event-line: "#939ab7"
    text: "#cad3f5"
    text-muted: "#a5adcb"
    danger-red: "#ed8796"
    danger-text: "#ed8796"
    success-green: "#a6da95"
    success-text: "#a6da95"
    warning-peach: "#f5a97f"
    warning-text: "#f5a97f"
    info-sapphire: "#7dc4e4"
    power-yellow: "#eed49f"
    primary-soft: "#373651"
    primary-line: "#5d517c"
    danger-soft: "#3c3345"
    danger-line: "#6a495a"
    success-soft: "#343c45"
    success-line: "#52665a"
    warning-soft: "#3d3742"
    warning-line: "#6d5552"
    info-soft: "#2f3a4e"
    info-line: "#435e76"
  rack-paper: "#ffffff"
  rack-u-line: "#dddddd"
  rack-frame: "#4a5063"
  unowned-grey: "#9e9e9e"
  project-red: "#e53935"
  project-yellow: "#fbc02d"
  project-orange: "#fb8c00"
  project-light-blue: "#29b6f6"
  project-dark-blue: "#1565c0"
  project-light-green: "#7cb342"
  project-dark-green: "#2e7d32"
  project-purple: "#8e24aa"
  project-pink: "#ec407a"
  project-brown: "#8d5524"
typography:
  headline:
    fontFamily: "Inter, system-ui, -apple-system, 'Segoe UI', Roboto, sans-serif"
    fontSize: "1.6rem"
    fontWeight: 700
    lineHeight: 1.25
    letterSpacing: "-0.02em"
  title:
    fontFamily: "Inter, system-ui, -apple-system, 'Segoe UI', Roboto, sans-serif"
    fontSize: "1.05rem"
    fontWeight: 650
    lineHeight: 1.25
  subtitle:
    fontFamily: "Inter, system-ui, -apple-system, 'Segoe UI', Roboto, sans-serif"
    fontSize: "0.95rem"
    fontWeight: 600
    lineHeight: 1.25
  body:
    fontFamily: "Inter, system-ui, -apple-system, 'Segoe UI', Roboto, sans-serif"
    fontSize: "14px"
    fontWeight: 400
    lineHeight: 1.5
  label:
    fontFamily: "Inter, system-ui, -apple-system, 'Segoe UI', Roboto, sans-serif"
    fontSize: "0.85em"
    fontWeight: 550
  overline:
    fontFamily: "Inter, system-ui, -apple-system, 'Segoe UI', Roboto, sans-serif"
    fontSize: "0.78em"
    fontWeight: 650
    letterSpacing: "0.04em"
  identifier:
    fontFamily: "'JetBrains Mono', ui-monospace, SFMono-Regular, Menlo, Consolas, monospace"
    fontWeight: 600
rounded:
  xs: "4px"
  sm: "6px"
  md: "10px"
  lg: "14px"
  pill: "999px"
spacing:
  "1": "0.25rem"
  "2": "0.5rem"
  "3": "0.75rem"
  "4": "1rem"
  "5": "1.5rem"
  "6": "2rem"
motion:
  state-change: { duration: "120ms", delay: "0ms", timingFunction: ease }
  sidebar: { duration: "250ms", delay: "0ms", timingFunction: ease }
  milestone-pulse: { duration: "2400ms", delay: "0ms", timingFunction: ease-in-out }
  logo-glide: { duration: "500ms", delay: "0ms", timingFunction: "cubic-bezier(0.65, 0, 0.35, 1)" }
  page-out: { duration: "120ms", delay: "0ms" }
  page-in: { duration: "350ms", delay: "80ms" }
  reduced-crossfade: { duration: "150ms", delay: "0ms" }
components:
  button:
    backgroundColor: "{colors.dark.surface-base}"
    textColor: "{colors.dark.text}"
    rounded: "{rounded.sm}"
    padding: "0.5rem 0.9rem"
  button-hover:
    backgroundColor: "{colors.dark.surface-raised}"
    textColor: "{colors.dark.text}"
  button-primary:
    backgroundColor: "{colors.dark.primary}"
    textColor: "{colors.dark.surface-base}"
    rounded: "{rounded.sm}"
    padding: "0.5rem 0.9rem"
  button-primary-hover:
    backgroundColor: "{colors.dark.primary-hover}"
    textColor: "{colors.dark.surface-base}"
    rounded: "{rounded.sm}"
    padding: "0.5rem 0.9rem"
  button-danger:
    backgroundColor: "{colors.dark.surface-base}"
    textColor: "{colors.dark.danger-text}"
    rounded: "{rounded.sm}"
    padding: "0.5rem 0.9rem"
  button-danger-hover:
    backgroundColor: "{colors.dark.danger-soft}"
    textColor: "{colors.dark.danger-text}"
    rounded: "{rounded.sm}"
    padding: "0.5rem 0.9rem"
  button-icon:
    textColor: "{colors.dark.primary-text}"
    rounded: "{rounded.sm}"
    padding: "0.3rem"
  input:
    backgroundColor: "{colors.dark.surface-base}"
    textColor: "{colors.dark.text}"
    rounded: "{rounded.sm}"
    padding: "0.4rem 0.65rem"
    height: "2.25rem"
  card:
    backgroundColor: "{colors.dark.surface-base}"
    rounded: "{rounded.lg}"
    padding: "1.5rem"
  dialog:
    backgroundColor: "{colors.dark.surface-base}"
    textColor: "{colors.dark.text}"
    rounded: "{rounded.lg}"
    padding: "1.5rem"
    width: "34rem"
  badge:
    backgroundColor: "{colors.dark.surface-raised}"
    textColor: "{colors.dark.text-muted}"
    rounded: "{rounded.pill}"
    padding: "0.1em 0.6em"
  badge-pending:
    backgroundColor: "{colors.dark.primary-soft}"
    textColor: "{colors.dark.primary-text}"
    rounded: "{rounded.pill}"
    padding: "0.1em 0.6em"
  badge-approved:
    backgroundColor: "{colors.dark.success-soft}"
    textColor: "{colors.dark.success-text}"
    rounded: "{rounded.pill}"
    padding: "0.1em 0.6em"
  badge-rejected:
    backgroundColor: "{colors.dark.danger-soft}"
    textColor: "{colors.dark.danger-text}"
    rounded: "{rounded.pill}"
    padding: "0.1em 0.6em"
  callout-error:
    backgroundColor: "{colors.dark.danger-soft}"
    textColor: "{colors.dark.danger-text}"
    rounded: "{rounded.md}"
    padding: "0.75rem 1rem"
  callout-status:
    backgroundColor: "{colors.dark.primary-soft}"
    textColor: "{colors.dark.primary-text}"
    rounded: "{rounded.md}"
    padding: "0.75rem 1rem"
  table-header:
    backgroundColor: "{colors.dark.surface-raised}"
    textColor: "{colors.dark.text-muted}"
    typography: "{typography.overline}"
    padding: "0.6rem 0.85rem"
  tabs:
    backgroundColor: "{colors.dark.surface-raised}"
    rounded: "{rounded.md}"
    padding: "0.25rem"
  tab-current:
    backgroundColor: "{colors.dark.surface-base}"
    textColor: "{colors.dark.text}"
    rounded: "{rounded.sm}"
    padding: "0.4rem 0.85rem"
  nav-link:
    textColor: "{colors.dark.text}"
    rounded: "{rounded.sm}"
    padding: "0.45rem 0.75rem"
  nav-link-current:
    backgroundColor: "{colors.dark.primary-soft}"
    textColor: "{colors.dark.primary-text}"
    rounded: "{rounded.sm}"
  rack-face:
    backgroundColor: "{colors.rack-paper}"
    rounded: "{rounded.xs}"
    width: "11em"
  swatch:
    rounded: "{rounded.xs}"
    width: "0.9em"
    height: "0.9em"
---

# Design System: Re::Rack

Visual system only. Behavior lives in [SPEC.md](SPEC.md), product context in
[PRODUCT.md](PRODUCT.md), logo, wordmark and brand rules in [IDENTITY.md](IDENTITY.md). The
normative sources are `frontend/src/tokens.css` for values and `frontend/src/app.css` for
components. The two documented modes are Macchiato (`dark`, the default) and Latte (`light`).
Component references use `dark` because the format has no per-mode component variants.
Light mode swaps in the same roles from `light`. Frappé and Mocha keep those roles in
`tokens.css`. Paper and project colors stay fixed across all four flavors.

## Overview

**Creative North Star: "The Reserved Module"**

The logo has three solid squares and one outlined square, a space set aside for hardware
that has not arrived yet. The interface follows the same idea: quiet structure, with color
only on what is claimed, pending or at risk. Chrome stays neutral Catppuccin surfaces so that
the project colors on a rack face, the Mauve of a pending request, and the red of an overload
are the first things the eye finds.

The feel is calm, precise and operational. Screens are dense but unhurried: an engineer
checks free U before a delivery, an approver scans a queue, and both should find the answer
without the interface asking for attention. Identifiers (rack names, U positions, project
codes, the wordmark) are set in JetBrains Mono; everything else in Inter. Depth is mostly
tonal: cards are `base` on a `mantle` page, with soft shadows to separate layers.

The identity rules out decorative server illustrations, gradients and 3D effects.

**Key Characteristics:**
- Catppuccin roles in four flavors (Latte, Frappé, Macchiato, Mocha), one per browser. The initial flavor follows the OS
  preference (Latte for light, Macchiato otherwise).
- Mauve is the single identity accent: active navigation, the primary action, pending states, the `::`.
- Inter for the interface, JetBrains Mono SemiBold for identifiers.
- Rack faces are white paper in every theme, because exports print them.
- Project colors are fixed data colors and never follow the theme.

## Colors

A muted Catppuccin interface with one accent, plus a fixed set of data colors that mean the
same thing on screen and on paper.

### Primary
- **Mauve Reservation** (`primary`): the identity accent. Primary buttons (a form's
  submit), the current sidebar link, links, the focus ring, pending-request
  badges, status callouts, and the logo and `::` in the wordmark. Latte pulls its *text* use
  to 60% Mauve and 40% Text for contrast. Fills keep pure Mauve.

### Neutral
- **Mantle Page** (`page-mantle`): the page background behind everything.
- **Base Surface** (`surface-base`): cards, dialogs, tables, inputs, the sidebar, default
  buttons. Sits lighter than the page in Latte and the dark flavors alike.
- **Raised Surface** (`surface-raised`): hover fills, table headers, the tab track, inline
  `code`, disabled inputs, neutral badges.
- **Quiet Border** (`border-quiet`): card, table, list-row and fieldset edges.
- **Strong Border** (`border-strong`): the edges of things you act on: buttons, inputs, selects.
- **Text** (`text`) and **Muted Text** (`text-muted`): body copy, and labels, hints, table
  headers and roles. Latte uses `subtext1` for muted to keep 4.5:1.

### Semantic
- **Danger Red** (`danger-red`): rejected requests, destructive buttons, error callouts, Log out.
- **Success Green** (`success-green`): approved requests.
- **Warning Peach** (`warning-peach`): inline status warnings.
- **Info Sapphire** (`info-sapphire`): the `<project>::vm` badge of a server hosting VMs, kept
  apart from project and status colors.
- **Power Yellow** (`power-yellow`): power cables and lines. Latte swaps in `#a17c00`
  (3.4:1), because its own yellow is too faint for a 3 px line; exports use the same value.

The hex values above resolve CSS mixes in sRGB, rounding once to the nearest byte.
Primary hover uses 85% Mauve and 15% Text. In Latte, mix Red (60%), Green (40%),
Peach (25%) and Sapphire (25%) with the balance in Text for the four semantic roles.
Danger text uses the same red mix. Success and warning text use 25% Green and 15% Peach
respectively. The Latte event line uses 85% Overlay 2 and 15% Text. Latte also uses Crust for
raised surfaces and Overlay 2 for strong borders.

For Mauve and the four semantic roles, mix 12% of the color into Base for a soft fill
and 35% for a line. Latte warning fills and lines use pure Peach as the starting color.

### Data colors (theme-independent)
- **Project palette** (`project-*`): ten fixed colors a project picks from. Each has a fixed
  ink: black on the light ones, white on dark blue, dark green, purple and brown
  (`INK_ON` in `frontend/src/lib/scope.ts`). A project name shown as text always follows a
  swatch of its color.
- **Unowned Grey** (`unowned-grey`): items with no project.
- **Rack Paper** (`rack-paper`), **U Line** (`rack-u-line`), **Rack Frame** (`rack-frame`): the
  rack face, identical in every theme. In CSS these are `--paper`, `--paper-u-line` and
  `--paper-frame`. Diagram labels use `--plan-paper-ink` (#333), ghosts use
  `--paper-ghost-ink` (#555), and rack overlaps use the shared socket red
  (`--plan-socket-shared`, #f33) on white.

### Named Rules
**The One Accent Rule.** Mauve is the only identity color. Never introduce a second brand
hue; anything that needs to stand out uses a semantic or project color for what it means.
Template thumbnails draw in neutral ink, never Mauve: walls and rack outlines in `--text`,
room outlines and full racks in `--muted`.

**The Paper Rule.** Rack paper, project fills, plan shapes, sockets and selection marks
keep fixed colors. The canvas background, grid, walls and power lines follow the theme.
SVG and PDF use white paper, #e4e4e4 grid lines, #222 walls and Latte power lines.
PDF report tables use their own print palette (Subtext0 #6c6f85, header #f1e9fd,
stripe #f3f4f7 and Crust rules #dce0e8).

**The Not-Color-Alone Rule.** A state is never shown by color alone: badges carry a word,
swatches sit next to a name, and icon buttons keep their action word as label and tooltip.

## Typography

**Interface Font:** Inter (Regular 400, Medium 500, SemiBold 600, Bold 700), self-hosted, with `system-ui` fallback.
**Identifier Font:** JetBrains Mono SemiBold, self-hosted, with `ui-monospace` fallback.

**Character:** a neutral, legible sans for reading and forms, and one mono weight that marks
anything you would type, search for or read off a label on the rack.

### Hierarchy
- **Headline** (700, 1.6rem, 1.25, -0.02em): the page title, one per page.
  The building editor uses 1.15rem for the title in its compact control ribbon to
  preserve room for the plan and keep the tools reachable on phones.
- **Title** (650, 1.05rem, 1.25): card and section headings.
- **Subtitle** (600, 0.95rem, 1.25): sub-sections inside a card.
- **Body** (400, 14px, 1.5): everything else. Headings use `text-wrap: balance`, paragraphs
  `text-wrap: pretty`.
- **Label** (550, 0.85em with an 11px floor, muted): form labels above their field.
  `dt` and `legend` use the same size at 600.
- **Overline** (650, 0.78em with an 11px floor, +0.04em, uppercase, muted): table headers. The sidebar's group
  headings use the same treatment at 0.7rem and +0.08em.
- **Identifier** (JetBrains Mono 600, inherits size): the `.mono` class.

Inter ships four real cuts (400, 500, 600, 700). The in-between weights 550 and 650 used by
buttons, labels and headings resolve to the next cut up (600 and 700).

### Named Rules
**The Identifier Rule.** Rack names, U positions, equipment references, project codes and the
wordmark use JetBrains Mono SemiBold. Inline `code` also uses the mono face. Figures drawn on
the canvas, such as the wall measurements in `Plan.svelte`, use `--mono`, because Konva
text has no `tabular-nums`.

**The Tabular Rule.** Counts, U numbers, watts and dates use `tabular-nums` (`.tabular`), so
columns of figures line up.

## Layout

A fixed left sidebar (15rem, collapsible to an icon rail) and a content pane. `main` is
capped at 1320px with 2rem padding on the sides and 4rem at the bottom. The spacing scale is
six steps (0.25, 0.5, 0.75, 1, 1.5, 2 rem); gaps between related controls use steps 2 to 4,
and between cards step 5. At widths up to 45rem or heights up to 30rem, the sidebar
becomes a drawer, main padding is 1rem with 3rem below, and grids use one column
with a 1rem gap. Cards and dialogs then use 1rem padding.

Forms lay their fields out as a wrapping row, each label above its field, aligned to the
bottom. Card grids use `repeat(auto-fit, minmax(22rem, 1fr))` by default. Two exceptions:
project cards use `auto-fill` at 19rem, and the rack page's Contents columns use 18rem.
Wide tables scroll inside
`.table-wrap` instead of breaking the layout; a table inside a card drops its own border and
shadow, the card is its box.

## Elevation & Depth

Depth is tonal first: a `base` card on a `mantle` page, `surface-raised` for anything raised inside
it. Shadows are soft and structural, never decorative, and get larger only as a layer floats
higher.

### Shadow Vocabulary
- **Rest** (`--shadow-sm`: `0 1px 2px rgb(16 24 40 / 0.06)`): buttons, inputs, tables, the current tab.
- **Card** (`--shadow`: `0 1px 3px rgb(16 24 40 / 0.08), 0 4px 12px rgb(16 24 40 / 0.05)`):
  cards and pinned callouts.
- **Floating** (`--shadow-lg`: `0 12px 32px rgb(16 24 40 / 0.14)`): dialogs, over a 50% black backdrop.
- **Focus ring** (`--ring`: `0 0 0 3px` Mauve at 35%): inputs and selects on focus. Other controls get a 2px outline offset by 2px, in Mauve (`--accent`) or its text variant (`--accent-text`, as in `ColorPicker`, `TagInput` and the projects `.join` inputs). Target highlights use the same 2px `--accent-text` outline: About's permalinked `details.target` and rack-view's `.jumped`. Rack paper uses a dark, fixed ring.

### Named Rules
**The Three Shadows Rule.** Use these three shadows for elevation. Focus, swatch and milestone rings are outlines, even when drawn with box-shadow. A new surface
picks one of them by how high it floats, never a new value.

**The Breathing Exception.** The one glow in the system is the milestone pulse: an element
that belongs to a project in a milestone window today pulses in that project's color. Rows pulse a background tint instead of a glow: 25% at most (15% over a hovered row), their links underlined in the text color, so text keeps 4.5:1 through the pulse. The tint mixes over the row's `--tint-base`; device-list rows set it to the base surface, the raised surface on hover and `--accent-soft` when checked.

## Shapes

Gently rounded and rectangular. Three main radii: 6px for controls (buttons, inputs, nav links,
tabs, `code`), 10px for groups (tables, tab tracks, fieldsets, callouts), 14px for containers
(cards, dialogs). Badges are full pills. Small marks use `rounded.xs` (`--radius-xs`, 4px):
swatches are 0.9em squares at that radius, the rack face and its 0U strip are framed by a
2px border with those corners, and calendar event chips use it too. Ordinary control
borders are 1px.

## Motion & Micro-interaction

- **Controls.** Button backgrounds, border colors and shadows transition over 120ms with `ease`.
- **Sidebar.** Width and spacing change over 250ms with `ease`. Labels slide behind their
  icons and group headings fold away.
- **Milestones.** The Breathing Exception repeats every 2.4s with `ease-in-out`.
- **Login to Home.** The logo glides for 500ms with `cubic-bezier(0.65, 0, 0.35, 1)`.
  The old page fades out over 120ms. The new page starts fading in after 80ms and takes 350ms.
- **Reduced motion.** Under `prefers-reduced-motion: reduce`, the sidebar snaps, the pulse
  holds at its peak and the logo stays still. The pages crossfade for 150ms with no delay.
  The short button transitions still apply.

## Voice & Content Strategy

Write **Re::Rack** with both capital Rs and the double colon. The signature is
**Plan. Reserve. Deploy.** Use sentence case for actions such as “File request”.
One-word icon actions keep the verb (“Add”, “Save”, “Remove”, “Delete”) in both the
accessible label and the tooltip.

- **Confirmations.** Name the action and its consequence. When “Cancel” is ambiguous,
  say what staying means. “Discard changes?” offers “Discard” and “Keep editing”.
- **Refusals.** Explain the constraint directly. “You need a project role to file a request.”
- **Empty states.** Distinguish “No requests have been filed yet.” from “No requests
  match these filters.” Give a next step when available, as in “No reports yet. Choose
  a scope above and generate the first one.”
- **Dates and numbers.** `formatDate` shows “6 Dec 2026”, optionally followed by UTC
  time in 24-hour HH:MM. Missing dates are blank. “Today” is the UTC day on every page
  (`utcDay` in `frontend/src/lib/dates.ts`). Date inputs use the browser format.
  Use tabular figures and a decimal point for half-U steps. `formatURange` writes
  “U4” or “U4.5–U9”. Height puts the unit last, as in “2U”.
- **Space.** U measures rack height. Positions start at U1 at the bottom. A 0U item
  uses no numbered position. A rack-space is a slot for one rack on a plan.
- **Planning.** A request asks for space, hosting or a reservation. A reservation is
  the time window on an item or approved VM hosting. A milestone marks a project
  window. A freeze tells people to leave affected objects in place. Home distinguishes
  “Freeze from … to …” from “Frozen until …”.

## Components

### Buttons
- **Shape:** gently rounded (6px), 1px strong border, rest shadow.
- **Default:** neutral: base surface, text color. Hover moves to the raised surface.
- **Primary:** a form's submit button (or `.primary`) is Mauve with base-colored text; hover
  mixes 15% text into the Mauve.
- **Danger:** danger text and a danger-line border on the surface; hover tints danger-soft.
- **Icon:** a one-word action (Delete, Remove, Save, Add) shown as its icon alone, no border
  or shadow, in Mauve or danger. Its `aria-label` and `title` keep the word.
- **Small:** 0.25rem by 0.6rem padding, 0.85em text with an 11px floor.
- **Targets:** At least 24 × 24px, increasing to 44 × 44px for coarse pointers.
- **Disabled:** 50% opacity, not-allowed cursor.

### Badges
- **Style:** pill, 0.8em text at 600, raised surface with muted text by default.
- **State:** pending is Mauve-soft, approved success-soft, rejected danger-soft; each with its
  `-line` border and its color as text. The VM badge uses the info tint.

### Cards / Containers
- **Corner Style:** 14px.
- **Background:** base surface on the mantle page, 1px quiet border.
- **Shadow Strategy:** the card shadow.
- **Internal Padding:** 1.5rem; a first heading has no top margin.
- **Login:** a single card up to 26rem wide with 2rem padding and `max(1.5rem, 15vh)` above it.
  At widths up to 30rem the page uses 2rem top padding and the card drops its frame
  (border, fill, shadow, padding) and the page is the card.

### Inputs / Fields
- **Style:** 2.25rem tall, base surface, 1px strong border, 6px radius, rest shadow.
- **Focus:** the border turns Mauve and the 3px focus ring appears; no outline.
- **Disabled:** raised surface, muted text.
- **Checkboxes and radios:** 1rem with a 24px minimum, Mauve accent and body-size label.
  On coarse pointers the standalone control grows to 44px. Inside a label the box
  keeps its 24px minimum and the label is at least 44px tall.

### Navigation
- **Sidebar:** base surface with a right border. Group headings are 0.7rem uppercase
  overlines. Links are 500 weight with an 18px icon at 85% opacity; hover fills the raised
  surface; the current page is Mauve-soft with Mauve text at 600.
- **Collapsed:** an icon rail. Group headings remain available to screen readers.
- **Tabs:** a raised track holding links or buttons; the current one (`aria-current`) is a
  base-surface chip with a border and the rest shadow. Current page, current true and
  pressed true share that treatment. Expanded Move uses an accent border and soft fill.
- **Modes and segments:** a control that picks a mode rather than a page uses the accent.
  The building editor's tool radios fill the checked tool with `--accent` and `--on-accent`
  text. Global-visual's `.segments [aria-pressed='true']` and the calendar's
  `.month-nav [aria-current]` use `--accent-soft` with an accent border (`--accent-text`
  on global-visual, which also takes it as text; `--accent` on the calendar).
- **Targets:** standalone links and controls are at least 24px square, 44px on coarse
  pointers. Prose links stay inline and wrap with their sentence.

### Callouts
A page's error callout (`Callout.svelte`) is pinned to the top
center of the content pane, so a refusal is seen wherever the page is scrolled to, and stays
until dismissed or replaced. A save's confirmation (`say`, `notice.svelte.ts`) is an inverted line at the
bottom center that clears after 5 seconds, or 15 seconds with Undo. Hover or focus
pauses dismissal. The building editor keeps field refusals
inline, pins general errors above the lower edge of the usable plan and shows confirmations
in the plan status strip so the ribbon remains accessible.

- **Error** (`p[role=alert]`): danger-soft panel, danger-line border, danger text, 10px radius.
- **Status** (`p[role=status]`): the same panel in Mauve.
- **Inline status** (`span[role=status]`): muted at 0.9em. Reserve warning text for actual warnings and unsaved changes.
- **In-page danger banner** (a permanent merge, schedules whose last run failed): the error panel's tokens (danger-soft, danger-line, danger text) on a block that is not an alert, so it is not read out on load. One line says what is at stake; links sit apart, one per line.
- **Holds strip and tinted tiles** (an object's holds, Home's action tiles): a 1px border in the tone's line colour over its soft tint. No thicker border and no side stripe; a project is identified by its swatch.

### Calendar
Calendar events follow the project's milestone rule. Today has an independent date marker.
Weekly bars occupy fixed-height lanes, with reservations first, then milestones, then
pending requests. At widths up to 45rem the agenda replaces the grid.

### Tables
Separate borders in a 10px rounded frame on the base surface with the rest shadow. Header
cells are raised overlines; rows are divided by quiet borders; the last row has none.
A sort header is a borderless button in the overline's own type with an arrow (▲ ▼, ↕ idle
and muted); the sorted column's turns Mauve. An inline editor opens as a full-width row
beneath its source row, both on the raised surface. A group heading row (invitations, then
people) is a full-width header cell on the raised surface. A card's schedules, the rack
page's Contents or other repeated blocks are rows of one list divided by a quiet border,
never a card in a card.

### Dialogs
Creation modals are a `<dialog>` opened with `showModal()`, one form inside, 34rem wide at
most, 14px radius, the floating shadow over a 50% black backdrop. Confirmations use a danger button for destructive
actions and the primary button for other decisions.
Anything destructive asks first in one modal
(`ask`, `Confirm.svelte`) naming the item and what follows, Cancel focused. A single link in a confirmation carries no bullet.
The default width is capped at the viewport minus 2rem. At widths up to 45rem or
heights up to 30rem, the width is the viewport minus 1.5rem and the maximum height
is the dynamic viewport height minus 1.5rem.

### Rack Face (signature)
An 11em-wide column on white paper with a light grey line every U, in a 2px
`rack-frame` border. Request previews fill the available rail width. Each U is 12px,
or 24px for phone and rail-summary rows on coarse pointers. Each item fills its U range in its project's color (or unowned grey)
with the fixed ink color, a 1px 35% black edge, and its name centered in JetBrains Mono SemiBold, sized by
`clamp(11px, min(45cqh, 11cqw), 22px)`. Names can wrap to two lines from 2U. Ghosts also use 11px. Out-of-scope items use paper hatching
with legible names. Pending positions use a dashed fixed Mauve `--paper-pending` stroke
and `--paper-pending-fill` in every flavour. SVG and PDF use the same stroke and 14% Mauve fill on white (`#eee3fd`).
A solid 2px `--plan-selection` outline keeps the picked position distinct and leaves claim
numbers legible. On an object's page the subject wears a fixed 2px `--paper-frame` ring
outside its box, never its own ink, so it shows on dark project colours. Milestone rings are static. At up to 45rem, the rail selector shows one rail at a time. Keep U geometry to scale. Full names are available on
hover and focus. A separate list provides distinct targets for dense rows. 0U items
sit below the face as full-sized chips. PDF and SVG use the same palette with 160 drawing units per face and 20 per U.
They fade out-of-scope items to 30% opacity and fit labels to the available space.

### Floor plan

Use `--plan-free-fill` for empty spaces in the read-only plan and exports.
Use 12px screen type for rack figures, dropping the name when space is tight. Keep
matches in full paper ink and mute names on hatched racks. Selection uses a dashed
`--plan-view-selection` stroke over `--paper`. The preview keeps a sticky heading and
actions, with a milestone badge in place of item rings.

## Do's and Don'ts

### Do:
- **Do** take chrome and paper colors from `tokens.css`. The fixed project palette and
  unowned ink and fill live in `scope.ts`, mirrored in `internal/render/scope.go`.
  Preserve system colors in forced-colors mode.
- **Do** check every change in all four flavors, Latte especially, where accents need the
  text-mixed variants to reach 4.5:1.
- **Do** set identifiers in JetBrains Mono SemiBold (`.mono`) and figures with `tabular-nums`.
- **Do** keep rack faces, project colors and floor-plan shape fills theme-independent, as the exports need.
- **Do** pair every project name with its swatch, and every icon-only button with its word as
  `aria-label` and `title`.
- **Do** stop spatial motion and pulsing under `prefers-reduced-motion`. Keep the short fades and control transitions described above.

### Don't:
- **Don't** add a second accent hue, gradients, decorative illustrations or 3D effects.
- **Don't** add shadows outside the three-step vocabulary, or glows other than the milestone pulse.
- **Don't** theme the rack face or any color that carries meaning on paper.
- **Don't** fill or recolor the outlined module of the logo (see [IDENTITY.md](IDENTITY.md)).
- **Don't** show a state by color alone.
