// Append new releases to the TOP of this array when tagging — see docs/DESIGN.md
// One entry per git tag, newest first: the tag without its "v", its date, and its message.
export type Release = { version: string; date: string; summary: string };

export const CHANGELOG: Release[] = [
	{ version: '0.8.2b', date: '2026-12-06', summary: 'Error/status callouts move to the top centre of the content pane and clear themselves after 5s; a stock-area picks room or floor automatically from where you start drawing; the building ribbon shows big icons over labels; switching buildings now actually refreshes the plan; rack and object pages get Move/Delete top-right plus a real reservation button for internal racks/servers; Settings gets a New-user modal with a mailed 6-digit confirmation code and the Permissions form moved above its table; the sidebar\'s labels now slide behind their icons on collapse/expand. Webhook alerts removed entirely (added complexity and an SSRF surface for little use).' },
	{ version: '0.8.1b', date: '2026-12-06', summary: 'Rack glow on canvas views (a real blurred halo, not a blinking outline), object page decluttered (no kind prefix, Kind row instead of Color, project/tags on separate lines), VM hosting as its own card with per-project removal, Settings as four tabs (You/Accounts/Permissions/Webhook), a reservation shortcut from an internal rack or server\'s own page, default-template badge moved to Created By.' },
	{ version: '0.8.0b', date: '2026-12-06', summary: 'Drag-draw rooms/tables/stock-areas, creation consolidated into Objects only (+ rack creation), visible power-cable line + plug-icon picker, calendar overhaul (reservations, overflow, milestone table, month header), unified breathing-pulse highlight, templates import/export icons, dense project-role chips. Hotfixed same day: every building page 500\'d on a dropped power-cables fetch.' },
	{ version: '0.7.1b', date: '2026-12-06', summary: 'Sidebar slide + notifications UX, modal/above-list sweep, project swatches + EU dates + trimmed columns, modern building ribbon, VM-hosting visibility, cascading project edit, Requests page overhaul (naming, exact field layout, date guard, new VM icon).' },
	{ version: '0.7.0b', date: '2026-12-06', summary: 'Reservations as a modal wizard (3-way type picker, item-reservation on existing objects), rack Contents redesign, buildings creation modal, About centered + changelog, report display names, non-rackable Location column.' },
	{ version: '0.6.1b', date: '2026-12-05', summary: 'Zoom, tags fix, rack-view scroll, login transition, prettier reports, equipment edit + back, quick fixes.' },
	{ version: '0.6.0b', date: '2026-12-05', summary: 'Re::Rack visual identity: symbol, wordmark, typography (Inter/JetBrains Mono), favicon, login branding.' },
	{ version: '0.5.0b', date: '2026-12-05', summary: 'Sidebar polish (menus, theme, account), power-socket overhaul, templates table, buildings/projects/tags pages, concave-overlap fix.' },
	{ version: '0.4.6b', date: '2026-12-05', summary: 'Sidebar bottom block (Report, Settings, theme, About, Account) flush with no gap.' },
	{ version: '0.4.5b', date: '2026-12-05', summary: "Theme picker in the sidebar; About's dev-build suffix de-emphasized." },
	{ version: '0.4.4b', date: '2026-12-04', summary: 'Room/table/stock-area polygons beyond 4 corners (drag a mid-side handle).' },
	{ version: '0.4.3b', date: '2026-12-04', summary: 'Collision margin between rack-space/socket/table, dotted grid, canvas follows the active theme.' },
	{ version: '0.4.2b', date: '2026-12-03', summary: 'Movable power-sockets, stock-areas can leave their room, building template export/import (.rrtmp), free canvas panning.' },
	{ version: '0.4.1b', date: '2026-12-03', summary: 'Project color swatch in device-list, Projects shown as cards.' },
	{ version: '0.4.0b', date: '2026-12-02', summary: 'Building editor as a full-viewport canvas, floating ribbon/hints/details panel.' },
	{ version: '0.3.0b', date: '2026-12-02', summary: 'Building editor drawing UX (wall preview + closing loop, room targeting, overlap checks) + frontend mutation testing in CI.' },
	{ version: '0.2.3b', date: '2026-12-01', summary: 'Catppuccin themes (Latte, Frappé, Macchiato, Mocha), Macchiato default.' },
	{ version: '0.2.2b', date: '2026-12-01', summary: 'Shared visual design system across every page (cards, tables, badges, tabs, app.css tokens).' },
	{ version: '0.2.1b', date: '2026-12-01', summary: 'Tagging corrections (internal on any kind, stock-area on a floor, auto relation tags, template protection, global-visual color fix) + nav/tag UX (sidebar tree, chip tag input, color picker, versioned About).' },
	{ version: '0.1.1b', date: '2026-12-01', summary: 'Editor hardening (grid snap, face-drag, admin delete, clamp, templates).' },
	{ version: '0.1.0b', date: '2026-12-01', summary: 'First beta: entity model, auth/permissions, spatial canvas, rack placement, projects/tags, reservations, power model + alerts, views/filtering, milestones/notifications, PDF reports, navigation & hardening.' }
];
