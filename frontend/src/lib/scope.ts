// The shared filter of SPEC §10 and what it puts in scope. global-visual, rack-view
// and device-list all read their in-scope set from scope() here, so one filter selection
// means the same racks and items on every view. Placement and power stay the server's:
// this only reads what the API returns (u_position, load_watts...).
import type { ReadonlyURLSearchParams } from '$app/state';
import { heightU, PATHS, railsOf, type Item, type Kind, type Placed, type Rail } from './rack';
import type { Owned, Project, ProjectColor } from './ownership';
import { watts, type Cable } from './power';
import { OBJECT_KINDS } from './nav';
import { formatDate } from './dates';
import { plural } from './text';

/** The five object kinds (SPEC §3), the rows of device-list. */
export type ObjKind = 'rack' | Kind | 'non-rack-equipment';
export const OBJ_PATHS: Record<ObjKind, string> = { rack: 'racks', ...PATHS, 'non-rack-equipment': 'non-rack-equipment' };

/** The container kinds each kind but a rack may sit in (SPEC §3), as the server's `parents`. */
export const HOLDERS: Record<Exclude<ObjKind, 'rack'>, string[]> = {
	server: ['rack', 'stock-area'],
	equipment: ['rack', 'stock-area'],
	'power-supply': ['rack', 'stock-area', 'power-socket'],
	'non-rack-equipment': ['table', 'stock-area']
};
/** A rack's container kinds (SPEC §3): a rack-space holding no other rack, or a stock-area. */
export const RACK_HOLDERS = ['rack-space', 'stock-area'];
/** The rack shapes, as models.Shapes on the server (SPEC §2). */
export const SHAPES = ['2-posts', '4-posts'];

/** Any object as the API returns it; a rack adds height and shape, no U position. */
export interface Obj extends Omit<Item, 'u_position'>, Owned {
	u_position?: number | null;
	height?: number;
	shape?: string;
	reservation_from?: string | null;
	reservation_to?: string | null;
}
export interface Entry {
	kind: ObjKind;
	item: Obj;
}
export const keyOf = ({ kind, item }: Entry): string => `${kind}:${item.id}`;

/** A container (rack-space, table, stock-area, power-socket, room, floor, building). */
export interface Place {
	id: number;
	name: string;
	room_id?: number;
	parent_type?: string; // a stock-area's: a room or a floor
	parent_id?: number;
	floor_id?: number;
	building_id?: number;
}
/** Containers by kind, as the parent_type values name them. */
export type Places = Record<string, Place[]>;
/** The API resource of each container kind. */
export const PLACE_PATHS = { building: 'buildings', floor: 'floors', room: 'rooms', 'rack-space': 'rack-spaces', table: 'tables', 'stock-area': 'stock-areas', 'power-socket': 'power-sockets' };

export const RESERVATIONS = ['none', 'upcoming', 'active', 'expired'] as const;
export type ReservationStatus = (typeof RESERVATIONS)[number];

/** Every field empty / null is no filter. Dimensions combine with AND. */
export interface Filter {
	project: string; // a project id
	tag: string;
	name: string;
	freeU: number | null; // at least this many free U
	power: number | null; // at least this many W
	reservation: ReservationStatus | '';
}

// Filter fields and their URL parameter, so the filter survives moving between views.
const KEYS: [keyof Filter, string][] = [
	['project', 'project'],
	['tag', 'tag'],
	['name', 'name'],
	['freeU', 'free_u'],
	['power', 'power'],
	['reservation', 'reservation']
];

const freeThreshold = (value: number | null): number | null =>
	Number.isFinite(value) && (value as number) >= 0 ? value : null;

export function readFilter(q: ReadonlyURLSearchParams): Filter {
	const num = (k: string) => {
		const v = Number(q.get(k) || NaN);
		return Number.isNaN(v) ? null : v;
	};
	const r = q.get('reservation') as ReservationStatus;
	return {
		project: q.get('project') ?? '',
		tag: (q.get('tag') ?? '').trim(),
		name: (q.get('name') ?? '').trim(),
		freeU: freeThreshold(num('free_u')),
		power: freeThreshold(num('power')),
		reservation: RESERVATIONS.includes(r) ? r : ''
	};
}

/** `q` with `f` written in, empty fields dropped; any other parameter (building, floor) kept. */
export function withFilter(q: ReadonlyURLSearchParams, f: Filter): URLSearchParams {
	const out = new URLSearchParams(q.toString());
	for (const [field, key] of KEYS) {
		const v = f[field];
		if (v === '' || v === null) out.delete(key);
		else out.set(key, String(v));
	}
	return out;
}

/** The filters set, in the bar's order, each a chip to remove: its URL parameter and what it says. */
export function chips(f: Filter, projects: Project[]): { key: string; label: string }[] {
	const labels: Record<keyof Filter, string> = {
		project: `Project: ${projects.find((p) => String(p.id) === f.project)?.project_name ?? f.project}`,
		tag: `Tag: ${f.tag}`,
		name: `Name: ${f.name}`,
		freeU: `Free U ≥ ${f.freeU}`,
		power: `Power ≥ ${f.power} W`,
		reservation: `Reservation: ${f.reservation}`
	};
	return KEYS.filter(([field]) => f[field] !== '' && f[field] !== null).map(([field, key]) => ({ key, label: labels[field] }));
}

/**
 * An item's reservation window against `today` (YYYY-MM-DD), both ends inclusive days:
 * `none` without one, `upcoming` before its reservation date, `expired` after its
 * release date, `active` in between. A window always has a release date (SPEC §9).
 */
export function reservationStatus(o: Obj, today: string): ReservationStatus {
	if (!o.reservation_to) return 'none';
	// A timestamp compares as its day against a bare date for `<`, not for `>`.
	if (o.reservation_from && o.reservation_from.slice(0, 10) > today) return 'upcoming';
	return o.reservation_to < today ? 'expired' : 'active';
}

/**
 * An object's power in W: a power-supply's computed load, anyone else's declared
 * power_usage. Null when there is none, or in V (no current, no watts); a rack has none.
 */
export function wattsOf({ kind, item }: Entry): number | null {
	if (kind === 'power-supply') return item.load_watts ?? null;
	return item.power_usage ? watts(item.power_usage) : null;
}

/** The rack an object is about: itself for a rack, the one it is mounted in, else none. */
export const rackOf = ({ kind, item }: Entry): number | null =>
	kind === 'rack' ? item.id : item.parent_type === 'rack' ? item.parent_id : null;

interface InventoryIndex {
	byKey: Map<string, Entry>;
	byParent: Map<string, Entry[]>;
	placesByKey: Map<string, Place>;
}

export function indexInventory(entries: Entry[], places: Places): InventoryIndex {
	const byKey = new Map<string, Entry>();
	const byParent = new Map<string, Entry[]>();
	const placesByKey = new Map<string, Place>();
	for (const entry of entries) {
		const key = keyOf(entry);
		if (!byKey.has(key)) byKey.set(key, entry);
		const parent = `${entry.item.parent_type}:${entry.item.parent_id}`;
		const siblings = byParent.get(parent);
		if (siblings) siblings.push(entry);
		else byParent.set(parent, [entry]);
	}
	for (const [kind, list] of Object.entries(places)) {
		for (const place of list) {
			const key = `${kind}:${place.id}`;
			if (!placesByKey.has(key)) placesByKey.set(key, place);
		}
	}
	return { byKey, byParent, placesByKey };
}

/** What is mounted in rack `rackId`. */
export const contentsOf = (entries: Entry[] | InventoryIndex, rackId: number): (Entry & Placed)[] =>
	(Array.isArray(entries)
		? entries.filter((e) => e.item.parent_type === 'rack' && e.item.parent_id === rackId)
		: entries.byParent.get(`rack:${rackId}`) ?? []) as (Entry & Placed)[];

/** A placement interval on the rack grid. An omitted rail list applies to both rails. */
export type Slot = { u: number; size: number; rails?: readonly string[] };
export type Run = { from: number; to: number; size: number; pendingU: number };

function occupy(taken: Set<number>, u: number, size: number): void {
	for (let half = 2 * u; half < 2 * (u + size); half++) taken.add(half);
}

function occupied(contents: Placed[], rail?: Rail): Set<number> {
	const taken = new Set<number>();
	for (const p of contents) {
		const rails = railsOf(p);
		if (rail ? rails.includes(rail) : rails.length) occupy(taken, p.item.u_position as number, heightU(p));
	}
	return taken;
}

/** Total free capacity for full-depth items, including disconnected half-U slots. */
export function freeU(height: number, contents: Placed[]): number {
	return height - occupied(contents).size / 2;
}

/** Contiguous free intervals, lowest U first. With a rail, measure only that rail. */
// Stryker disable next-line ArrayDeclaration: equivalent, a junk default slot claims no U
export function freeRuns(height: number, contents: Placed[], pending: Slot[] = [], rail?: Rail, excludePending = false): Run[] {
	const taken = occupied(contents, rail);
	const claimed = new Set<number>();
	for (const slot of pending) {
		if (!rail || !slot.rails || slot.rails.includes(rail)) occupy(claimed, slot.u, slot.size);
	}
	const runs: Run[] = [];
	let current: Run | undefined;
	for (let half = 2; half < 2 * (height + 1); half++) {
		if (taken.has(half) || (excludePending && claimed.has(half))) {
			current = undefined;
			continue;
		}
		const u = half / 2;
		if (!current) {
			current = { from: u, to: u, size: 0, pendingU: 0 };
			runs.push(current);
		}
		current.to = Math.max(current.from, Math.floor(u));
		current.size += 0.5;
		if (claimed.has(half)) current.pendingU += 0.5;
	}
	return runs;
}

/** The largest interval excluding supplied claims. Equal sizes keep the one with the lowest starting U. */
export function largestRun(height: number, contents: Placed[], pending?: Slot[], rail?: Rail): Run | undefined {
	let largest: Run | undefined;
	for (const run of freeRuns(height, contents, pending, rail, true)) {
		if (!largest || run.size > largest.size) largest = run;
	}
	return largest;
}

export interface Ctx {
	projects: Project[];
	free: Map<number, number>; // rack id -> largest contiguous run in U
	today: string;
}

/**
 * Whether one object passes `f`. Project: owned by it, or carrying its relation tag
 * (`<tag>::srv`/`::vm`, shared infrastructure it uses). Tag: on the object, or the tag or
 * a shared tag of its owning project, or a project tag named by a relation. Name: a case-insensitive substring. Free U: only racks with a contiguous run of at least that size pass. Power: wattsOf
 * at least that. Reservation: reservationStatus equal.
 */
export function matches(e: Entry, f: Filter, ctx: Ctx): boolean {
	const { item } = e;
	const own = ctx.projects.find((p) => p.id === item.project_id);
	const wanted = ctx.projects.find((p) => String(p.id) === f.project);
	const w = wattsOf(e);
	const minimumFree = freeThreshold(f.freeU);
	const related = (
		(e.kind === 'server' && item.tags.includes(`${f.tag}::vm`)) ||
		(e.kind === 'rack' && item.tags.includes(`${f.tag}::srv`))
	) && ctx.projects.some((p) => p.tag === f.tag);
	return (
		(!f.project || (!!wanted && (own === wanted || item.tags.some((t) => t.startsWith(`${wanted.tag}::`))))) &&
		(!f.tag || item.tags.includes(f.tag) || own?.tag === f.tag || !!own?.tags?.includes(f.tag) || related) &&
		item.name.toLowerCase().includes(f.name.toLowerCase()) &&
		(minimumFree === null || (e.kind === 'rack' && (ctx.free.get(item.id) ?? -Infinity) >= minimumFree)) &&
		(f.power === null || (w !== null && w >= f.power)) &&
		(!f.reservation || reservationStatus(item, ctx.today) === f.reservation)
	);
}

export interface Scope {
	items: Set<string>; // keyOf of every object passing the filter
	racks: Set<number>; // racks passing it themselves or holding an object that does
	free: Map<number, number>;
}

/** The one in-scope set every view shows. */
export function scope(entries: Entry[], projects: Project[], f: Filter, today: string, index = indexInventory(entries, {})): Scope {
	const free = new Map(entries.filter((e) => e.kind === 'rack').map((r) => [r.item.id, largestRun(r.item.height as number, contentsOf(index, r.item.id))?.size ?? 0]));
	const hits = entries.filter((e) => matches(e, f, { projects, free, today }));
	return { items: new Set(hits.map(keyOf)), racks: new Set(hits.map(rackOf).filter((r) => r !== null)), free };
}

/**
 * In scope, the same on all three views: an object passing the filter, or a rack holding
 * one (a rack with no passing content and failing itself is out).
 */
export const inScope = (e: Entry, s: Scope): boolean => (e.kind === 'rack' ? s.racks.has(e.item.id) : s.items.has(keyOf(e)));

/** `entries` of device-list's URL `kinds` (the sidebar's Racks, Rackable, Not-Rackable); all of them with none. */
export const ofKinds = (entries: Entry[], kinds: string[]): Entry[] => (kinds.length ? entries.filter((e) => kinds.includes(e.kind)) : entries);

/** The scope count over the rows a view shows: racks alone, objects alone, or the racks among them all. */
export function countText(entries: Entry[]): string {
	const racks = entries.filter((e) => e.kind === 'rack').length;
	if (!racks) return plural(entries.length, 'object');
	return racks === entries.length ? plural(racks, 'rack') : `${plural(racks, 'rack')}, ${plural(entries.length, 'object')} in all`;
}

/** A project's footprint on its card (SPEC §4), each a device-list link: its racks, what goes in a rack, what does not, and how many are reserved today. */
export function footprint(entries: Entry[], today: string): { racks: number; rackable: number; other: number; reserved: number } {
	const n = (f: (e: Entry) => boolean) => entries.filter(f).length;
	return {
		racks: n((e) => e.kind === 'rack'),
		rackable: n((e) => e.kind !== 'rack' && e.kind !== 'non-rack-equipment'),
		other: n((e) => e.kind === 'non-rack-equipment'),
		reserved: n((e) => reservationStatus(e.item, today) === 'active')
	};
}

/** "<parent_type>:<parent_id>" of everything in scope: the rack-spaces, tables and stock-areas to light on a plan. */
export const litPlaces = (entries: Entry[], s: Scope): Set<string> =>
	new Set(entries.filter((e) => inScope(e, s)).map((e) => `${e.item.parent_type}:${e.item.parent_id}`));

/** A rack's line on the floor plan, by what the plan is asked to show. */
export const RACK_NOTES = { free: 'Free U', power: 'Power', reservations: 'Reservations' } as const;
export type RackNote = keyof typeof RACK_NOTES;
/**
 * That line for `rack`: its free U; the W its contents declare (not its power-supplies' load,
 * which is that same draw again); or how many of it and its contents hold a reservation under
 * way or to come.
 */
export function rackNote(rack: Entry, entries: Entry[] | InventoryIndex, show: RackNote, today: string): string {
	const inside = contentsOf(entries, rack.item.id);
	if (show === 'power') return `${Math.round(inside.reduce((w, e) => w + (e.kind === 'power-supply' ? 0 : (wattsOf(e) ?? 0)), 0))}W`;
	if (show === 'reservations') {
		const count = [rack, ...inside].filter((e) => ['upcoming', 'active'].includes(reservationStatus(e.item, today))).length;
		return count ? plural(count, 'reservation') : 'No reservations';
	}
	const height = rack.item.height as number;
	return `${freeU(height, inside)}U · largest ${largestRun(height, inside)?.size ?? 0}U`;
}

/** Everything loaded for a view. */
export interface Inventory {
	index: InventoryIndex;
	entries: Entry[];
	projects: Project[];
	places: Places;
	cables: Cable[]; // global-visual's power lines
}

export interface Location {
	rack?: Obj;
	rackSpace?: Place;
	holder?: Place; // what the object, or its rack, sits in or on
	room?: Place;
	floor?: Place;
	building?: Place;
}

/** Where an object is, up its container chain (through its rack when mounted). */
export function locate(e: Entry, entries: Entry[], places: Places, index = indexInventory(entries, places)): Location {
	const find = (kind: string, id: number | undefined) => index.placesByKey.get(`${kind}:${id}`);
	const id = rackOf(e);
	const rack = index.byKey.get(`rack:${id}`)?.item;
	const at = rack ?? e.item;
	const holder = find(at.parent_type, at.parent_id);
	const up = (kind: string) => (holder?.parent_type === kind ? holder.parent_id : undefined);
	const room = find('room', holder?.room_id ?? up('room'));
	const floor = find('floor', room ? room.floor_id : up('floor'));
	const building = find('building', floor?.building_id);
	return { rack, rackSpace: at.parent_type === 'rack-space' ? holder : undefined, holder, room, floor, building };
}

/** "HQ › Room 1": an object's building, then its room (its floor, outside any room); '' when it is on no plan. */
export const placeLabel = (l: Location): string => [l.building?.name, (l.room ?? l.floor)?.name].filter(Boolean).join(' › ');

/** `racks` by where they stand (placeLabel), the places in reading order; those on no plan under 'Not on a plan'. */
export function groupRacks(racks: Entry[], entries: Entry[], places: Places, index = indexInventory(entries, places)): { label: string; racks: Entry[] }[] {
	const groups = new Map<string, Entry[]>();
	for (const r of racks) {
		const label = placeLabel(locate(r, entries, places, index)) || 'Not on a plan';
		groups.set(label, [...(groups.get(label) ?? []), r]);
	}
	return [...groups].map(([label, racks]) => ({ label, racks })).sort((a, b) => a.label.localeCompare(b.label, undefined, { numeric: true }));
}

/** Each kind as a sentence names it. */
export const KIND_LABELS: Record<ObjKind, string> = {
	rack: 'Rack',
	server: 'Server',
	equipment: 'Equipment',
	'power-supply': 'Power supply',
	'non-rack-equipment': 'Non-rack equipment'
};

/** device-list's URL `kind` as a person reads it; a kind unknown here stays as written (it comes from the URL: ?kind=constructor). */
export const kindLabel = (kind: string): string => (Object.hasOwn(KIND_LABELS, kind) ? KIND_LABELS[kind as ObjKind] : kind);

/** An object's own page: the rack page for a rack, /object/ for any other kind. */
export const objectHref = ({ kind, item }: { kind: ObjKind; item: { id: number } }): string =>
	kind === 'rack' ? `/rack/?id=${item.id}` : `/object/?kind=${kind}&id=${item.id}`;

/**
 * The page showing where an object physically is: its rack's page when mounted in one,
 * else the building plan on its room (on its floor, outside any room); '' when it sits
 * nowhere on a plan.
 */
export function placeHref(l: Location): string {
	if (l.rack) return `/rack/?id=${l.rack.id}`;
	if (!l.building) return '';
	return `/building/?id=${l.building.id}&floor=${l.floor!.id}` + (l.room ? `&room=${l.room.id}` : '');
}

export const COLUMNS = ['name', 'kind', 'rack', 'position', 'size', 'free', 'rackSpace', 'room', 'building', 'reservation', 'power', 'project'] as const;
/** The Racks list's: every row is a rack, its own Rack is its Name, so no Rack, Kind, Position nor Power (a rack has none). */
export const RACK_COLUMNS = ['name', 'size', 'free', 'rackSpace', 'room', 'building', 'reservation', 'project'] as const;
/** The Rackable list's: Rack already names where each sits, so no Rack-space; no rack, so no Free U. */
export const RACKABLE_COLUMNS = ['name', 'kind', 'rack', 'position', 'size', 'room', 'building', 'reservation', 'power', 'project'] as const;
/** The Not-Rackable list's: its objects sit on a stock-area or a table, never in a rack, so
 *  Location (that holder) replaces the always-empty rack columns; every row is one kind, so no Kind. */
export const NOT_RACKABLE_COLUMNS = ['name', 'location', 'room', 'building', 'reservation', 'power', 'project'] as const;
export type Column = (typeof COLUMNS)[number] | (typeof NOT_RACKABLE_COLUMNS)[number];
// A Map, not an object literal: `kind` comes from the URL (?kind=constructor).
const KIND_COLUMNS = new Map<string, readonly Column[]>([
	[OBJECT_KINDS.rack, RACK_COLUMNS],
	[OBJECT_KINDS.rackable, RACKABLE_COLUMNS],
	[OBJECT_KINDS.notRackable, NOT_RACKABLE_COLUMNS]
]);
/** device-list's columns for its URL `kind`: the sidebar's three lists drop what is redundant
 *  there, any other kind (or none) shows them all (internal/report's columnsFor mirrors it). */
export const columnsFor = (kind: string): readonly Column[] => KIND_COLUMNS.get(kind) ?? COLUMNS;
/** The columns shown of `cols`: Room and Building go when every row (2 or more) shares one; `same` names them. */
export function varying(rows: Row[], cols: readonly Column[]): { cols: Column[]; same: string[] } {
	const fixed = (c: Column) => (c === 'room' || c === 'building') && rows.length > 1 && rows.every((r) => r[c] === rows[0][c]) && rows[0][c] !== '';
	return { cols: cols.filter((c) => !fixed(c)), same: cols.filter(fixed).map((c) => rows[0][c]) };
}

/** device-list's sort, in its URL: `sort` when it is one of `columns` (else the name), `desc=1`. */
export function readSort(q: ReadonlyURLSearchParams, columns: readonly Column[]): { col: Column; desc: boolean } {
	const col = q.get('sort') as Column;
	return { col: columns.includes(col) ? col : 'name', desc: q.get('desc') === '1' };
}

/** `q` after a click on column `col`: descending resets to the default, another sorts ascending; name ascending, the default, writes nothing. */
export function withSort(q: ReadonlyURLSearchParams, col: Column, now: { col: Column; desc: boolean }): URLSearchParams {
	const out = new URLSearchParams(q.toString());
	out.delete('sort');
	out.delete('desc');
	if (col === now.col && now.desc) return out;
	if (col !== 'name') out.set('sort', col);
	if (col === now.col) out.set('desc', '1');
	return out;
}

/** `color` is the project's swatch, outside the columns so sortRows never sorts on a hex; `order`
 *  the value a column sorts on when not its text (a reservation's ISO end, no project after every named one). */
export type Row = Record<Column, string> & { key: string; href: string; color: string; order: Partial<Record<Column, string>> };

/**
 * One device-list row. Size: a rack's height, a mounted object's U count. Position: its U
 * (`frame` for a 0U mount), empty outside a rack. Free U: the largest run.
 * Reservation: its window, sorted by release date. Power: wattsOf, in W.
 */
export function rowOf(e: Entry, l: Location, projects: Project[], entries: Entry[] | InventoryIndex): Row {
	const { kind, item } = e;
	const p = projects.find((p) => p.id === item.project_id);
	const w = wattsOf(e);
	return {
		key: keyOf(e),
		href: objectHref(e),
		name: item.name,
		kind: KIND_LABELS[kind],
		rack: kind === 'rack' ? '' : l.rack?.name ?? '',
		position: kind !== 'rack' && l.rack ? (item.u_position == null ? 'frame' : `U${item.u_position}`) : '',
		size: kind === 'rack' ? `${item.height}U` : l.rack ? `${item.mount_mode === '0u' ? 0 : heightU(e as Placed)}U` : '',
		free: kind === 'rack' ? `${largestRun(item.height as number, contentsOf(entries, item.id))?.size ?? 0}U` : '',
		reservation: item.reservation_to ? `${item.reservation_from ? `${formatDate(item.reservation_from)} – ` : 'until '}${formatDate(item.reservation_to)}` : '',
		power: w === null || (kind === 'power-supply' && w === 0) ? '' : `${w} W`,
		rackSpace: l.rackSpace?.name ?? '',
		location: l.holder?.name ?? '',
		room: l.room?.name ?? '',
		building: l.building?.name ?? '',
		project: p ? p.project_name : 'Internal',
		color: projectColor(item.project_id, projects),
		order: { reservation: item.reservation_to ?? '', ...(!p && { project: '\uffff' }) }
	};
}

/** Rows sorted on `col`, numbers inside text in numeric order (U9 before U10). */
export function sortRows(rows: Row[], col: Column, desc: boolean): Row[] {
	const at = (r: Row) => r.order[col] ?? r[col];
	const compare = new Intl.Collator(undefined, { numeric: true }).compare;
	return [...rows].sort((a, b) => {
		const x = at(a), y = at(b);
		if (!x !== !y) return x ? -1 : 1;
		return (desc ? compare(y, x) : compare(x, y)) || compare(a.name, b.name);
	});
}

/**
 * `rows` as CSV (RFC 4180) under `titles`, one column per `cols`. A field a spreadsheet would
 * run as a formula (=, +, -, @, tab or CR first) is led by an apostrophe: names are free text.
 */
export function toCsv(rows: Row[], cols: readonly Column[], titles: Record<Column, string>): string {
	const field = (v: string) => {
		const safe = /^[=+\-@\t\r]/.test(v) ? `'${v}` : v;
		return /[",\r\n]/.test(safe) ? `"${safe.replaceAll('"', '""')}"` : safe;
	};
	return [cols.map((c) => titles[c]), ...rows.map((r) => cols.map((c) => r[c]))].map((line) => line.map(field).join(',')).join('\r\n');
}

/** The hex each project color name (SPEC §10) is drawn in. */
export const COLORS: Record<ProjectColor, string> = {
	red: '#e53935',
	yellow: '#fbc02d',
	orange: '#fb8c00',
	'light-blue': '#29b6f6',
	'dark-blue': '#1565c0',
	'light-green': '#7cb342',
	'dark-green': '#2e7d32',
	purple: '#8e24aa',
	pink: '#ec407a',
	brown: '#8d5524'
};
/** An object with no project (internal or unowned) is drawn in this grey, its text black on it (SPEC §10). */
export const NEUTRAL = { fill: '#9e9e9e', ink: '#000' } as const;
/** An object's display color: its project's, grey for no project (internal). */
export const projectColor = (id: number | null | undefined, projects: Project[]): string =>
	COLORS[projects.find((p) => p.id === id)?.color as ProjectColor] ?? NEUTRAL.fill;

/** The text color on each project color's fill (SPEC §10): black on the light ones, white on the dark.
 *  Mirrored by internal/render's Ink, which a Go test checks against this table. */
export const INK_ON: Record<ProjectColor, '#000' | '#fff'> = {
	red: '#000',
	yellow: '#000',
	orange: '#000',
	'light-blue': '#000',
	'dark-blue': '#fff',
	'light-green': '#000',
	'dark-green': '#fff',
	purple: '#fff',
	pink: '#000',
	brown: '#fff'
};
/** A rack-mounted object's fill and text color: its project's, NEUTRAL with no project. */
export function projectFill(id: number | null | undefined, projects: Project[]): { fill: string; ink: string } {
	const color = projects.find((p) => p.id === id)?.color;
	return color ? { fill: COLORS[color], ink: INK_ON[color] } : NEUTRAL;
}

/** The project color of the rack in each rack-space, by rack-space id: its front edge on a plan (SPEC §10). */
export const rackSpaceColors = (entries: Entry[], projects: Project[]): Map<number, string> =>
	rackColors(entries.filter((e) => e.kind === 'rack').map((e) => e.item), projects);

/** The same, from a plain list of racks as the API returns them (the building editor's). */
export const rackColors = (racks: { parent_type: string; parent_id: number; project_id?: number | null }[], projects: Project[]): Map<number, string> =>
	new Map(racks.filter((r) => r.parent_type === 'rack-space').map((r) => [r.parent_id, projectColor(r.project_id, projects)]));

/** CSS grid-row of an item at U `u`, `h` U high, in a rack of `height` drawn top first, 2 rows per U. */
export const gridRow = (height: number, u: number, h: number): string => `${2 * (height + 1 - u - h) + 1} / ${2 * (height + 1 - u) + 1}`;

/**
 * The query of a view's export (GET views/<view>/export): `f` as the views write it, the
 * building and floor of `q` when they are ids (global-visual's; anything else is the
 * first, as on screen), then `extra` (device-list's sort) and the format.
 */
export function exportQuery(q: ReadonlyURLSearchParams, f: Filter, format: 'pdf' | 'svg', extra: Record<string, string> = {}): URLSearchParams {
	const out = withFilter(new URLSearchParams(), f);
	for (const k of ['building', 'floor']) {
		const v = q.get(k);
		if (v?.match(/^\d+$/)) out.set(k, v);
	}
	for (const [k, v] of Object.entries(extra)) out.set(k, v);
	out.set('format', format);
	return out;
}
