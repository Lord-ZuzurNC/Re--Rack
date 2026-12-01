// Building templates (DESIGN §15): what a template captures, as the API stores it.
import type { Point } from './geometry/grid';
import type { RackSpace, Room, Shaped } from './plan';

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
// The server sends an empty list as null.
export interface Layout {
	walls: Point[] | null;
	floors: { name: string; rooms: TemplateRoom[] | null }[] | null;
}
export interface BuildingTemplate {
	id: number;
	name: string;
	layout: Layout;
}

/** A rack or power-supply as the API lists it, with the fields a template keeps. */
export interface Placed {
	id: number;
	name: string;
	parent_type: string;
	parent_id: number;
}
export type Rack = Placed & { height: number; shape: string };
export type Supply = Placed & Omit<TemplatePowerSupply, 'name'>;

/**
 * Whether applying `layout` creates power-supplies, which then need a project (DESIGN §3:
 * a power-supply always belongs to one, it is never `internal`).
 */
export const hasPowerSupplies = (layout: Layout): boolean =>
	(layout.floors ?? []).some((f) => (f.rooms ?? []).some((r) => (r.rack_spaces ?? []).some((s) => !!s.rack?.power_supplies?.length)));

/**
 * The layout of one building, from the lists the editor loaded (every row of each kind;
 * only those under `floors` are kept). Captured: walls, floors, rooms, their stock-areas,
 * tables and rack-spaces, the rack in each rack-space and the power-supplies mounted in
 * it. Left out: owners and tags, power-sockets, and anything else in a rack or a stock-area.
 */
export function captureLayout(
	walls: readonly Point[],
	floors: { id: number; name: string }[],
	rooms: Room[],
	tables: Shaped[],
	stockAreas: Shaped[],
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
			rooms: rooms
				.filter((r) => r.floor_id === f.id)
				.map((r) => ({
					...shape(r),
					stock_areas: inRoom(stockAreas, r.id).map(shape),
					tables: inRoom(tables, r.id).map(shape),
					rack_spaces: inRoom(rackSpaces, r.id).map((s) => ({ name: s.name, x: s.x, y: s.y, orientation: s.orientation, rack: rackIn(s.id) }))
				}))
		}))
	};
}
