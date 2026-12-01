import type { Point } from './geometry/grid';
import type { DragModifier, Quad } from './geometry/deformableQuad';
import { bbox, type Box } from './geometry/containment';

/** Maps the keys held during a corner drag to a drag mode. Ctrl wins over Shift. */
export const modifierOf = (e: { ctrlKey: boolean; shiftKey: boolean }): DragModifier =>
	e.ctrlKey ? 'ctrl' : e.shiftKey ? 'shift' : 'none';

/** An axis-aligned quad with its first corner at `origin`, corners in drawing order. */
export const rectQuad = ({ x, y }: Point, w: number, h: number): Quad => [
	{ x, y },
	{ x: x + w, y },
	{ x: x + w, y: y + h },
	{ x, y: y + h }
];

/** Konva's flat [x0, y0, x1, y1, ...] form of a point list. */
export const flat = (points: readonly Point[]): number[] => points.flatMap((p) => [p.x, p.y]);

/** `p` moved by `d`. */
export const offset = (p: Point, d: Point): Point => ({ x: p.x + d.x, y: p.y + d.y });

/**
 * A room's local origin. Room corners are on the floor plan; everything inside a room
 * (table and stock-area corners, rack-space and power-socket x/y) is stored relative to
 * this point, so moving the room moves its contents without rewriting them.
 * Judgment call: the origin is the room's first corner, the one rectQuad places at the
 * click. A consequence: dragging that corner alone also carries the contents with it.
 */
export const roomOrigin = (corners: Quad): Point => corners[0];

/** A floor-plan point in the frame of the room whose origin is `origin`. */
export const toRoom = (p: Point, origin: Point): Point => ({ x: p.x - origin.x, y: p.y - origin.y });

/** A room's footprint in its own frame, the box its contents are kept in (DESIGN §6). */
export const roomBox = (corners: Quad): Box | null => bbox(corners.map((c) => toRoom(c, roomOrigin(corners))));

// Plan entities as the API returns them (coordinates in mm, see roomOrigin).
interface Named {
	id: number;
	name: string;
}
export interface Room extends Named {
	floor_id: number;
	corners: Quad | null;
}
export interface InRoom extends Named {
	room_id: number;
}
export interface Shaped extends InRoom {
	corners: Quad | null;
}
/** A stock-area: in a room (corners in the room's frame), or on a floor outside any room (corners on the plan). */
export interface StockArea extends Named {
	parent_type: 'room' | 'floor';
	parent_id: number;
	corners: Quad | null;
}
/** The stock-areas sitting directly in (`kind`, `id`). */
export const stockIn = <T extends { parent_type: string; parent_id: number }>(list: T[], kind: 'room' | 'floor', id: number | null | undefined): T[] =>
	list.filter((s) => s.parent_type === kind && s.parent_id === id);
export interface RackSpace extends InRoom {
	x: number | null;
	y: number | null;
	orientation: number;
}
export interface Socket extends InRoom {
	x: number | null;
	y: number | null;
	type: string;
	shared_socket: boolean; // 2+ cables on it, any kind (DESIGN §8)
}
