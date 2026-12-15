---
name: Re::Rack
description: Plan. Reserve. Deploy.
colors:
  accent-mauve: "#c6a0f6"
  page-mantle: "#1e2030"
  surface-base: "#24273a"
  surface-raised: "#363a4f"
  border-quiet: "#494d64"
  border-strong: "#6e738d"
  text: "#cad3f5"
  text-muted: "#a5adcb"
  danger-red: "#ed8796"
  success-green: "#a6da95"
  warning-peach: "#f5a97f"
  info-sapphire: "#7dc4e4"
  power-yellow: "#eed49f"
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
    fontSize: "max(11px, 0.78em)"
    fontWeight: 650
    letterSpacing: "0.04em"
  identifier:
    fontFamily: "'JetBrains Mono', ui-monospace, SFMono-Regular, Menlo, Consolas, monospace"
    fontWeight: 600
rounded:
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
components:
  button:
    backgroundColor: "{colors.surface-base}"
    textColor: "{colors.text}"
    rounded: "{rounded.sm}"
    padding: "0.5rem 0.9rem"
  button-hover:
    backgroundColor: "{colors.surface-raised}"
  button-primary:
    backgroundColor: "{colors.accent-mauve}"
    textColor: "{colors.surface-base}"
    rounded: "{rounded.sm}"
    padding: "0.5rem 0.9rem"
  button-danger:
    backgroundColor: "{colors.surface-base}"
    textColor: "{colors.danger-red}"
    rounded: "{rounded.sm}"
    padding: "0.5rem 0.9rem"
  button-icon:
    textColor: "{colors.accent-mauve}"
    rounded: "{rounded.sm}"
    padding: "0.3rem"
  input:
    backgroundColor: "{colors.surface-base}"
    textColor: "{colors.text}"
    rounded: "{rounded.sm}"
    padding: "0.4rem 0.65rem"
    height: "2.25rem"
  card:
    backgroundColor: "{colors.surface-base}"
    rounded: "{rounded.lg}"
    padding: "1.5rem"
  dialog:
    backgroundColor: "{colors.surface-base}"
    textColor: "{colors.text}"
    rounded: "{rounded.lg}"
    padding: "1.5rem"
    width: "min(34rem, calc(100vw - 2rem))"
  badge:
    backgroundColor: "{colors.surface-raised}"
    textColor: "{colors.text-muted}"
    rounded: "{rounded.pill}"
    padding: "0.1em 0.6em"
  table-header:
    backgroundColor: "{colors.surface-raised}"
    textColor: "{colors.text-muted}"
    typography: "{typography.overline}"
    padding: "0.6rem 0.85rem"
  tabs:
    backgroundColor: "{colors.surface-raised}"
    rounded: "{rounded.md}"
    padding: "0.25rem"
  tab-current:
    backgroundColor: "{colors.surface-base}"
    textColor: "{colors.text}"
    rounded: "{rounded.sm}"
    padding: "0.4rem 0.85rem"
  nav-link:
    textColor: "{colors.text}"
    rounded: "{rounded.sm}"
    padding: "0.45rem 0.75rem"
  nav-link-current:
    textColor: "{colors.accent-mauve}"
    rounded: "{rounded.sm}"
  rack-face:
    backgroundColor: "{colors.rack-paper}"
    rounded: "4px"
    width: "9em"
---

# Design System: Re::Rack

Visual system only. Behavior lives in [SPEC.md](SPEC.md), product context in
[PRODUCT.md](PRODUCT.md), logo, wordmark and brand rules in [IDENTITY.md](IDENTITY.md). The
normative source is `frontend/src/app.css`. Each token here is its value in Macchiato, the
default flavor; the four flavors keep the same roles with different values.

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
tonal: cards are `base` on a `mantle` page, with soft shadows only to separate layers.

The identity rules out decorative server illustrations, gradients and 3D effects. Motion is
limited to three named uses (the login-to-home glide of the logo, the sidebar slide, and the
milestone "breathing" pulse), and all of them snap under reduced motion.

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
- **Mauve Reservation** (`accent-mauve`): the identity accent. Primary buttons (a form's
  submit), the current sidebar link and tab text, links, the focus ring, pending-request
  badges, status callouts, and the logo and `::` in the wordmark. Latte pulls its *text* use
  60% toward the text color to reach 4.5:1; fills keep pure Mauve.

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

Each semantic color also has a `-soft` fill (12% into the surface) and a `-line` border (35%),
mixed with `color-mix(in srgb, …)`, so badges and callouts read as tinted panels, not solid
blocks.

### Data colors (theme-independent)
- **Project palette** (`project-*`): ten fixed colors a project picks from. Each has a fixed
  ink: black on the light ones, white on dark blue, dark green, purple and brown
  (`INK_ON` in `frontend/src/lib/scope.ts`). A project name shown as text always follows a
  swatch of its color.
- **Unowned Grey** (`unowned-grey`): items with no project.
- **Rack Paper** (`rack-paper`), **U Line** (`rack-u-line`), **Rack Frame** (`rack-frame`): the
  rack face, identical in every theme. In CSS: `--paper`, `--paper-frame`, and `--plan-paper-ink`
  for text drawn on paper.

### Named Rules
**The One Accent Rule.** Mauve is the only identity color. Never introduce a second brand
hue; anything that needs to stand out uses a semantic or project color for what it means.

**The Paper Rule.** Anything that is exported (rack faces, floor-plan fills, project colors,
sockets, selection) keeps its color in every theme. Only the chrome around it themes.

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
- **Label** (550, 0.85em, muted): form labels above their field, `dt`, `legend`.
- **Overline** (650, at least 11px, +0.04em, uppercase, muted): table headers. The sidebar's group
  headings use the same treatment at 0.7rem and +0.08em.
- **Identifier** (JetBrains Mono 600, inherits size): the `.mono` class.

Inter ships four real cuts (400, 500, 600, 700). The in-between weights 550 and 650 used by
buttons, labels and headings resolve to the next cut up (600 and 700).

### Named Rules
**The Identifier Rule.** Rack names, U positions, equipment references, project codes and the
wordmark are always JetBrains Mono SemiBold. Nothing else is.

**The Tabular Rule.** Counts, U numbers, watts and dates use `tabular-nums` (`.tabular`), so
columns of figures line up.

## Layout

A fixed left sidebar (15rem, collapsible to an icon rail) and a content pane. `main` is
capped at 1320px with 2rem padding on the sides and 4rem at the bottom. The spacing scale is
six steps (0.25, 0.5, 0.75, 1, 1.5, 2 rem); gaps between related controls use steps 2 to 4,
and between cards step 5.

Forms lay their fields out as a wrapping row, each label above its field, aligned to the
bottom. Card grids use `repeat(auto-fit, minmax(22rem, 1fr))`. Wide tables scroll inside
`.table-wrap` instead of breaking the layout; a table inside a card drops its own border and
shadow, the card is its box. A page's error callout (`Callout.svelte`) is pinned to the top
center of the content pane, so a refusal is seen wherever the page is scrolled to, and stays
until dismissed. A save's confirmation (`say`, `notice.svelte.ts`) is an inverted line at the
bottom center that clears after 5 seconds. The building editor keeps field refusals
inline, pins general errors above the lower edge of the usable plan and shows confirmations
in the plan status strip so the ribbon remains accessible. Anything destructive asks first in one modal
(`ask`, `Confirm.svelte`) naming the item and what follows, Cancel focused.

## Elevation & Depth

Depth is tonal first: a `base` card on a `mantle` page, `surface0` for anything raised inside
it. Shadows are soft and structural, never decorative, and get larger only as a layer floats
higher.

### Shadow Vocabulary
- **Rest** (`--shadow-sm`: `0 1px 2px rgb(16 24 40 / 0.06)`): buttons, inputs, tables, the current tab.
- **Card** (`--shadow`: `0 1px 3px rgb(16 24 40 / 0.08), 0 4px 12px rgb(16 24 40 / 0.05)`):
  cards and pinned callouts.
- **Floating** (`--shadow-lg`: `0 12px 32px rgb(16 24 40 / 0.14)`): dialogs, over a 50% black backdrop.
- **Focus ring** (`--ring`: `0 0 0 3px` Mauve at 35%): inputs and selects on focus. Other controls get a 2px Mauve outline offset by 2px. Rack paper uses a dark, fixed ring.

### Named Rules
**The Three Shadows Rule.** Only these three shadows plus the focus ring exist. A new surface
picks one of them by how high it floats, never a new value.

**The Breathing Exception.** The one glow in the system is the milestone pulse: an element
that belongs to a project in a milestone window today pulses in that project's color (2.4s,
ease-in-out). Rows pulse a background tint instead of a glow: 25% at most (15% over a hovered row), their links underlined in the text color, so text keeps 4.5:1 through the pulse. Under reduced motion it holds
at its peak. Calendar events use this same project rule. Today has an independent
date marker. Weekly bars use fixed-height lanes, with reservations first and
milestones before pending requests. Below 45rem the agenda replaces the grid.

## Shapes

Gently rounded and rectangular. Three radii: 6px for controls (buttons, inputs, nav links,
tabs, `code`), 10px for groups (tables, tab tracks, fieldsets, callouts), 14px for containers
(cards, dialogs). Badges are full pills. Swatches are 0.9em squares at 4px. The rack face is
a near-square 4px frame. Edges are 1px borders everywhere except the 2px rack frame.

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
- **Transitions:** background, border and shadow over 0.12s.

### Badges
- **Style:** pill, 0.8em text at 600, raised surface with muted text by default.
- **State:** pending is Mauve-soft, approved success-soft, rejected danger-soft; each with its
  `-line` border and its color as text. The VM badge uses the info tint.

### Cards / Containers
- **Corner Style:** 14px.
- **Background:** base surface on the mantle page, 1px quiet border.
- **Shadow Strategy:** the card shadow.
- **Internal Padding:** 1.5rem; a first heading has no top margin.
- **Login:** the one card on its page, set 15vh from the top; under 30rem it drops its frame
  (border, fill, shadow, padding) and the page is the card.

### Inputs / Fields
- **Style:** 2.25rem tall, base surface, 1px strong border, 6px radius, rest shadow.
- **Focus:** the border turns Mauve and the 3px focus ring appears; no outline.
- **Disabled:** raised surface, muted text.
- **Checkboxes and radios:** 1rem, `accent-color` Mauve, label beside them in body text.

### Navigation
- **Sidebar:** base surface with a right border. Group headings are 0.7rem uppercase
  overlines. Links are 500 weight with an 18px icon at 85% opacity; hover fills the raised
  surface; the current page is Mauve-soft with Mauve text at 600.
- **Collapsed:** an icon rail. Labels slide behind their icons over 250ms; headings fold to
  nothing but are still read out. Under reduced motion it snaps.
- **Tabs:** a raised track holding links or buttons; the current one (`aria-current`) is a
  base-surface chip with a border and the rest shadow. Current page, current true and
  pressed true share that treatment. Expanded Move uses an accent border and soft fill.
- **Targets:** standalone links and controls are at least 24px square, 44px on coarse
  pointers. Prose links stay inline and wrap with their sentence.

### Callouts
- **Error** (`p[role=alert]`): danger-soft panel, danger-line border, danger text, 10px radius.
- **Status** (`p[role=status]`): the same panel in Mauve.
- **Inline status** (`span[role=status]`): muted at 0.9em. Reserve warning text for actual warnings and unsaved changes.
- **In-page danger banner** (a permanent merge, schedules whose last run failed): the error panel's tokens (danger-soft, danger-line, danger text) on a block that is not an alert, so it is not read out on load. One line says what is at stake; links sit apart, one per line.
- **Confirmation wording**: the modal's second button says what staying means when "Cancel" would be ambiguous ("Keep editing" on Discard changes?). A single link in a confirmation carries no bullet.
- **Holds strip and tinted tiles** (an object's holds, Home's action tiles): a 1px border in the tone's line colour over its soft tint. No thicker border and no side stripe; a project is identified by its swatch.

### Tables
Separate borders in a 10px rounded frame on the base surface with the rest shadow. Header
cells are raised overlines; rows are divided by quiet borders; the last row has none.
A sort header is a borderless button in the overline's own type with an arrow (▲ ▼, ↕ idle
and muted); the sorted column's turns Mauve. An inline editor opens as a full-width row
beneath its source row, both on the raised surface. A group heading row (invitations, then
people) is a full-width header cell on the raised surface. A card's schedules or other
repeated blocks are rows of one list divided by a quiet border, never a card in a card.

### Dialogs
Creation modals are a `<dialog>` opened with `showModal()`, one form inside, 34rem wide at
most, 14px radius, the floating shadow over a 50% black backdrop. Confirmations use a danger button for destructive
actions and the primary button for other decisions.

### Rack Face (signature)
A 9em-wide column on white paper with a light grey line every U (12px a U), in a 2px
`rack-frame` border. Each item fills its U range in its project's color (or unowned grey)
with the fixed ink color, a 1px 35% black edge, and its name centered in bold, scaled from 11px
at 1U to 22px at 4U and above. Ghosts also use 11px. Out-of-scope items use paper hatching
with legible names. Pending positions use a dashed fixed Mauve `--paper-pending` stroke
and `--paper-pending-fill` in every flavour. The SVG and PDF key uses the same stroke.
A solid 2px `--plan-selection` outline keeps the picked position distinct and leaves claim
numbers legible. On an object's page the subject wears a fixed 2px `--paper-frame` ring
outside its box, never its own ink, so it shows on dark project colours. Milestone rings are static. A phone shows one rail at a time. Keep U geometry to scale. Full names are available on
hover and focus. A separate list provides distinct targets for dense rows. 0U items
sit below the face as full-sized chips. The face looks the same in every theme and in the PDF and SVG
exports.

### Floor plan

Use 12px screen type for rack figures, dropping the name when space is tight. Keep
matches in full paper ink and mute names on hatched racks. Selection uses a dashed
`--plan-view-selection` stroke over `--paper`. The preview keeps a sticky heading and
actions, with a milestone badge in place of item rings.

## Do's and Don'ts

### Do:
- **Do** take every color from a token in `app.css`; components never hard-code a theme color.
- **Do** check every change in all four flavors, Latte especially, where accents need the
  text-mixed variants to reach 4.5:1.
- **Do** set identifiers in JetBrains Mono SemiBold (`.mono`) and figures with `tabular-nums`.
- **Do** keep rack faces, project colors and floor-plan fills theme-independent, as the exports need.
- **Do** pair every project name with its swatch, and every icon-only button with its word as
  `aria-label` and `title`.
- **Do** make every motion snap or hold still under `prefers-reduced-motion`.

### Don't:
- **Don't** add a second accent hue, gradients, decorative illustrations or 3D effects.
- **Don't** add shadows outside the three-step vocabulary, or glows other than the milestone pulse.
- **Don't** theme the rack face or any color that carries meaning on paper.
- **Don't** fill or recolor the outlined module of the logo (see [IDENTITY.md](IDENTITY.md)).
- **Don't** show a state by color alone.
