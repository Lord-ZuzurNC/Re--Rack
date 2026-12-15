// Building templates (SPEC §15): what a template captures, as the API stores it.
import { VERSION } from './about';
import type { Point } from './geometry/grid';
import { offset, rackQuad, roomOrigin, stockIn, type RackSpace, type Room, type Shaped, type StockArea } from './plan';
import { plural } from './text';

export interface TemplateShape {
	name: string;
	corners: Point[] | null;
}
export interface TemplatePowerSupply {
	name: string;
	outlet_count: number;
	socket_type: string;
	size_u: number;
	mount_mode: string | null;
	u_position: number | null;
	power_mode: string;
}
export interface TemplateRack {
	name: string;
	height: number;
	shape: string;
	power_supplies: TemplatePowerSupply[] | null;
}
export interface TemplateRackSpace {
	name: string;
	x: number | null;
	y: number | null;
	orientation: number;
	rack: TemplateRack | null;
}
export interface TemplateRoom extends TemplateShape {
	stock_areas: TemplateShape[] | null;
	tables: TemplateShape[] | null;
	rack_spaces: TemplateRackSpace[] | null;
}
// The server sends an empty list as null. A floor's stock_areas are those outside any room.
export interface Layout {
	walls: Point[] | null;
	floors: { name: string; stock_areas?: TemplateShape[] | null; rooms: TemplateRoom[] | null }[] | null;
}
export interface BuildingTemplate {
	id: number;
	name: string;
	layout: Layout;
	seeded: boolean; // the default seeded at startup: never deleted
	created_by: string; // the creator's email, '' on the seeded one
	created_at: string;
	created_by_name: string; // the creator's display name, else that email
}

/** A rack or power-supply as the API lists it, with the fields a template keeps. */
export interface Placed {
	id: number;
	name: string;
	parent_type: string;
	parent_id: number;
}
export type Rack = Placed & { height: number; shape: string; project_id?: number | null };
export type Supply = Placed & Omit<TemplatePowerSupply, 'name'>;

/**
 * The layout of one building, from the lists the editor loaded (every row of each kind;
 * only those under `floors` are kept). Captured: walls, floors and their stock-areas outside
 * any room, rooms, their stock-areas,
 * tables and rack-spaces, the rack in each rack-space and the power-supplies mounted in
 * it. Left out: owners and tags, power-sockets, and anything else in a rack or a stock-area.
 */
export function captureLayout(
	walls: readonly Point[],
	floors: { id: number; name: string }[],
	rooms: Room[],
	tables: Shaped[],
	stockAreas: StockArea[],
	rackSpaces: RackSpace[],
	racks: Rack[],
	supplies: Supply[]
): Layout {
	const shape = ({ name, corners }: { name: string; corners: Point[] | null }): TemplateShape => ({ name, corners });
	const inRoom = <T extends { room_id: number }>(list: T[], id: number) => list.filter((x) => x.room_id === id);
	const supply = ({ name, outlet_count, socket_type, size_u, mount_mode, u_position, power_mode }: Supply): TemplatePowerSupply => ({
		name, outlet_count, socket_type, size_u, mount_mode, u_position, power_mode
	});
	const rackIn = (space: number): TemplateRack | null => {
		const r = racks.find((r) => r.parent_type === 'rack-space' && r.parent_id === space);
		if (!r) return null;
		const mounted = supplies.filter((s) => s.parent_type === 'rack' && s.parent_id === r.id);
		return { name: r.name, height: r.height, shape: r.shape, power_supplies: mounted.map(supply) };
	};
	return {
		walls: walls.length ? [...walls] : null,
		floors: floors.map((f) => ({
			name: f.name,
			stock_areas: stockIn(stockAreas, 'floor', f.id).map(shape),
			rooms: rooms
				.filter((r) => r.floor_id === f.id)
				.map((r) => ({
					...shape(r),
					stock_areas: stockIn(stockAreas, 'room', r.id).map(shape),
					tables: inRoom(tables, r.id).map(shape),
					rack_spaces: inRoom(rackSpaces, r.id).map((s) => ({ name: s.name, x: s.x, y: s.y, orientation: s.orientation, rack: rackIn(s.id) }))
				}))
		}))
	};
}

/** The extension of a building template saved as a file (plain JSON inside). */
export const TEMPLATE_NAME_MAX = 80;
export const TEMPLATE_EXT = '.rrtmp';

/** A portable template: layout and export metadata, without its server record. */
export const templateFile = ({ name, layout }: Pick<BuildingTemplate, 'name' | 'layout'>, exportedAt = new Date()): string =>
	JSON.stringify({ name, layout, format_version: 1, origin: { app_version: VERSION, exported_at: exportedAt.toISOString() } });

/** Reads the portable fields. The server validates the layout before saving it. */
export function readTemplateFile(text: string): { name: string; layout: unknown } {
	let t: unknown;
	try {
		t = JSON.parse(text);
	} catch {
		throw new Error('This file could not be read as JSON. Choose a .rrtmp or .json template export.');
	}
	if (typeof t !== 'object' || t === null || !('name' in t) || !('layout' in t)) throw new Error('This template file needs a name and a layout.');
	if (typeof t.name !== 'string' || !t.name.trim()) throw new Error('This template file needs a name. Add one or export the template again.');
	const name = t.name.trim();
	if (Array.from(name).length > TEMPLATE_NAME_MAX) throw new Error('Shorten the template name to 80 characters and try again.');
	return { name, layout: t.layout };
}

/** The first available numbered copy of a template name. Names are case-sensitive in the library. */
export function nextTemplateName(name: string, taken: readonly string[]): string {
	let n = 2;
	const copy = (number: number) => {
		const suffix = ` (${number})`;
		return Array.from(name).slice(0, TEMPLATE_NAME_MAX - suffix.length).join('').trimEnd() + suffix;
	};
	while (taken.includes(copy(n))) n++;
	return copy(n);
}

/** What a template creates, counted (SPEC §15): its floors, rooms, rack-spaces, racks, tables and stock-areas. */
export function contentsOf(l: Layout): { floors: number; rooms: number; rackSpaces: number; racks: number; tables: number; stockAreas: number } {
	const floors = l.floors ?? [];
	const rooms = floors.flatMap((f) => f.rooms ?? []);
	const spaces = rooms.flatMap((r) => r.rack_spaces ?? []);
	return {
		floors: floors.length,
		rooms: rooms.length,
		rackSpaces: spaces.length,
		racks: spaces.filter((s) => s.rack).length,
		tables: rooms.reduce((n, r) => n + (r.tables ?? []).length, 0),
		stockAreas: floors.reduce((n, f) => n + (f.stock_areas ?? []).length, 0) + rooms.reduce((n, r) => n + (r.stock_areas ?? []).length, 0)
	};
}

/** The name of the first rack a template creates, for a live prefix example; '' when it creates none. */
export const firstRackName = (l: Layout): string =>
	l.floors?.flatMap((f) => f.rooms?.flatMap((r) => r.rack_spaces?.flatMap((s) => (s.rack ? [s.rack.name] : [])) ?? []) ?? [])[0] ?? '';

/**
 * contentsOf in words, the counts that are not zero: "2 floors, 1 room, 4 rack-spaces (4 racks), 2 tables, 1 stock-area"; "Walls only" for none.
 * With `floors` false, one floor's own contents: no floor count, "Empty" for none.
 */
export function contentsText(l: Layout, floors = true): string {
	const c = contentsOf(l);
	const parts = [
		floors && c.floors && plural(c.floors, 'floor'),
		c.rooms && plural(c.rooms, 'room'),
		c.rackSpaces && plural(c.rackSpaces, 'rack-space') + (c.racks ? ` (${plural(c.racks, 'rack')})` : ''),
		c.tables && plural(c.tables, 'table'),
		c.stockAreas && plural(c.stockAreas, 'stock-area')
	].filter(Boolean);
	return parts.length ? parts.join(', ') : floors ? 'Walls only' : 'Empty';
}

/** What a template keeps and leaves out (captureLayout), for the gallery's reader. */
export const TEMPLATE_KEEPS = 'A template keeps the walls, floors, rooms, tables, stock-areas and rack-spaces, with the rack in each rack-space and the power-supplies mounted in it. It leaves out projects, tags, power-sockets and everything else in a rack or stock-area.';

/** The gallery's first line, by what the reader's global role may do with a template. */
export const templatesIntro = (role: string | undefined): string =>
	role === 'admin'
		? 'Reuse saved building layouts: Use one to create a building from it.'
		: role === 'tech'
			? 'Save, import and edit building layouts. Only an admin can create a building from one.'
			: 'Saved building layouts. Only an admin can create a building from one.';

/** Whether a name fills the limit, so the field says why typing stopped. */
export const nameFull = (name: string): boolean => Array.from(name).length >= TEMPLATE_NAME_MAX;

/**
 * A template's first floor drawn small (its thumbnail): the walls, each room's outline and
 * each rack-space's footprint on the plan (a room's contents are in its frame), as SVG
 * points strings, and the box they fit in. Null under 3 wall points: nothing to frame them.
 */
export function thumbnail(l: Layout): { box: { x: number; y: number; w: number; h: number }; walls: string; rooms: string[]; racks: { points: string; full: boolean }[] } | null {
	const walls = l.walls;
	if (!walls || walls.length < 3) return null;
	const pts = (ps: { x: number; y: number }[]) => ps.map((p) => `${p.x},${p.y}`).join(' ');
	const xs = walls.map((p) => p.x);
	const ys = walls.map((p) => p.y);
	const rooms = l.floors?.[0]?.rooms?.filter((r) => r.corners) ?? [];
	return {
		box: { x: Math.min(...xs), y: Math.min(...ys), w: Math.max(...xs) - Math.min(...xs), h: Math.max(...ys) - Math.min(...ys) },
		walls: pts(walls),
		rooms: rooms.map((r) => pts(r.corners!)),
		racks: rooms.flatMap((r) =>
			(r.rack_spaces ?? [])
				.filter((s) => s.x !== null && s.y !== null)
				.map((s) => ({ points: pts(rackQuad({ x: s.x!, y: s.y!, orientation: s.orientation }).map((p) => offset(p, roomOrigin(r.corners!)))), full: s.rack !== null }))
		)
	};
}
