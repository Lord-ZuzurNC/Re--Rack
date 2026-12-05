// Building templates (DESIGN §15): what a template captures, as the API stores it.
import type { Point } from './geometry/grid';
import { stockIn, type RackSpace, type Room, type Shaped, type StockArea } from './plan';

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
export const TEMPLATE_EXT = '.rrtmp';

/** A template as saved to a file: its name and layout, as JSON, nothing server-side (id, seeded). */
export const templateFile = ({ name, layout }: Pick<BuildingTemplate, 'name' | 'layout'>): string => JSON.stringify({ name, layout });

/**
 * The `{name, layout}` of a template file's text, to POST as a new template. Throws when the
 * text is not JSON or not an object with both keys; anything past that (a bad name, a
 * malformed layout) is the server's to refuse.
 */
export function readTemplateFile(text: string): { name: unknown; layout: unknown } {
	const t: unknown = JSON.parse(text);
	if (typeof t !== 'object' || t === null || !('name' in t) || !('layout' in t)) throw new Error('Not a building template file: it needs a name and a layout.');
	return { name: t.name, layout: t.layout };
}
