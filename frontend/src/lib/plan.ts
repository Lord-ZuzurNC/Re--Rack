import { snapToGrid, type Point } from './geometry/grid';
import type { DragModifier, Polygon, Quad } from './geometry/deformableQuad';
import { bbox, clampPoint, extent, faceToward, type Box } from './geometry/containment';
import { MARGIN_MM, overlaps } from './geometry/overlap';

/** `corners` moved, unchanged in shape and order, so their box's top-left lands on `at` (typed X/Y, SPEC §6). */
export function moveTo<T extends readonly Point[]>(corners: T, at: Point): T {
	const b = extent(corners);
	return corners.map((p) => offset(p, { x: at.x - b.minX, y: at.y - b.minY })) as unknown as T;
}

/** Whether `corners` are an axis-aligned rectangle: four, each on two of its box's sides. */
export function isRect(corners: readonly Point[]): boolean {
	const b = extent(corners);
	return corners.length === 4 && corners.every((p) => (p.x === b.minX || p.x === b.maxX) && (p.y === b.minY || p.y === b.maxY));
}

/** An axis-aligned rectangle's corners, in the same order, its box `w` × `d` from the same top-left (typed size, SPEC §6). */
export function resized<T extends readonly Point[]>(corners: T, w: number, d: number): T {
	const b = extent(corners);
	return corners.map((p) => ({ x: p.x === b.maxX ? b.minX + w : p.x, y: p.y === b.maxY ? b.minY + d : p.y })) as unknown as T;
}

/** Maps the keys held during a corner drag to a drag mode. Ctrl wins over Shift. */
export const modifierOf = (e: { ctrlKey: boolean; shiftKey: boolean }): DragModifier =>
	e.ctrlKey ? 'ctrl' : e.shiftKey ? 'shift' : 'none';

/** Pan delta in px, zoom factor, or zoom reset for a focused plan. */
export function planKey(key: string): Point | number | 'reset' | undefined {
	switch (key) {
		case 'ArrowLeft': return { x: -40, y: 0 };
		case 'ArrowRight': return { x: 40, y: 0 };
		case 'ArrowUp': return { x: 0, y: -40 };
		case 'ArrowDown': return { x: 0, y: 40 };
		case '+':
		case '=': return 1.25;
		case '-': return 0.8;
		case '0': return 'reset';
	}
}

/** The building editor's tool for each letter key (SPEC §6, Keys). */
export const TOOL_KEYS = { v: 'edit', w: 'walls', r: 'room', t: 'table', s: 'stock-area', k: 'rack-space', p: 'sockets' } as const;
export type EditorKey = { tool: (typeof TOOL_KEYS)[keyof typeof TOOL_KEYS] } | 'undo' | 'redo' | 'delete' | 'cancel' | 'fit';

/** What a key pressed outside any field asks of the building editor, if anything. */
export function editorKey(e: { key: string; ctrlKey: boolean; metaKey: boolean; shiftKey: boolean; altKey: boolean }): EditorKey | undefined {
	const key = e.key.toLowerCase();
	if (e.altKey) return;
	if (e.ctrlKey || e.metaKey) return key === 'z' ? (e.shiftKey ? 'redo' : 'undo') : key === 'y' ? 'redo' : undefined;
	if (key === 'escape') return 'cancel';
	if (key === 'delete') return 'delete';
	if (key === 'f') return 'fit';
	return Object.hasOwn(TOOL_KEYS, key) ? { tool: TOOL_KEYS[key as keyof typeof TOOL_KEYS] } : undefined;
}

/** The size shown beside what is being drawn or dragged: a segment's length, else its box, width × depth. */
export function sizeText(points: readonly Point[]): string {
	const b = extent(points);
	const [w, d] = [b.maxX - b.minX, b.maxY - b.minY];
	return points.length === 2 ? `${Math.round(Math.hypot(w, d))} mm` : `${w} × ${d} mm`;
}

/** Whether two corner lists sit on the same points, in order. */
export const samePoints = (a: readonly Point[], b: readonly Point[]): boolean => a.length === b.length && a.every((p, i) => p.x === b[i].x && p.y === b[i].y);

/**
 * Which of a room's `shapes` (in its frame, which rides corner 0) stopped a reshape asked as
 * `asked` at `got` (holdAround): the first one against a side that stopped short, allowing for millimetre rounding.
 */
export function heldBy<S extends { quad: readonly Point[] }>(shapes: readonly S[], asked: readonly Point[], got: readonly Point[]): S | undefined {
	for (const a of ['x', 'y'] as const) {
		for (const [i, p] of got.entries()) {
			const at = p[a] - got[0][a];
			const hit = asked[i][a] - asked[0][a] !== at && shapes.find((s) => s.quad.some((q) => Math.abs(q[a] - at) <= 1));
			if (hit) return hit;
		}
	}
}

/** An axis-aligned quad with its first corner at `origin`, corners in drawing order. */
export const rectQuad = ({ x, y }: Point, w: number, h: number): Quad => [
	{ x, y },
	{ x: x + w, y },
	{ x: x + w, y: y + h },
	{ x, y: y + h }
];

/**
 * The rectangle drawn by a drag from `a` to `b`, its opposite corners, as rectQuad lays it
 * out (first corner top-left), whichever way the drag went. null when it has no area: a
 * plain click, or a drag along one axis.
 */
export const spanQuad = (a: Point, b: Point): Quad | null =>
	a.x === b.x || a.y === b.y ? null : rectQuad({ x: Math.min(a.x, b.x), y: Math.min(a.y, b.y) }, Math.abs(b.x - a.x), Math.abs(b.y - a.y));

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
export const roomOrigin = (corners: Polygon): Point => corners[0];

/** A floor-plan point in the frame of the room whose origin is `origin`. */
export const toRoom = (p: Point, origin: Point): Point => ({ x: p.x - origin.x, y: p.y - origin.y });

/** A room's footprint in its own frame, the box its contents are kept in (SPEC §6). */
export const roomBox = (corners: Polygon): Box | null => bbox(corners.map((c) => toRoom(c, roomOrigin(corners))));

// Plan entities as the API returns them (coordinates in mm, see roomOrigin).
interface Named {
	id: number;
	name: string;
}
export interface Room extends Named {
	floor_id: number;
	corners: Polygon | null;
}
export interface InRoom extends Named {
	room_id: number;
}
export interface Shaped extends InRoom {
	corners: Polygon | null;
}
/** A stock-area: in a room (corners in the room's frame), or on a floor outside any room (corners on the plan). */
export interface StockArea extends Named {
	parent_type: 'room' | 'floor';
	parent_id: number;
	corners: Polygon | null;
}
/**
 * Where a stock-area dropped with `corners` (in its current parent's frame) belongs, the one
 * kind that may leave its room (SPEC §3, §6): the room of `rooms` holding its centre and
 * overlapping it, else the floor `floorId`, outside any room; with its corners re-expressed
 * in that parent's frame. The overlap matters for a concave shape: an L wrapped around a room
 * has its centre (the corners' average) inside that room without covering any of it.
 * A room missing from `rooms` or not drawn has no origin: its corners are taken as on the plan.
 */
export function stockDrop(
	s: Pick<StockArea, 'parent_type' | 'parent_id'>,
	corners: Polygon,
	rooms: readonly Room[],
	floorId: number
): Pick<StockArea, 'parent_type' | 'parent_id'> & { corners: Polygon } {
	const from = s.parent_type === 'room' ? rooms.find((r) => r.id === s.parent_id)?.corners : null;
	const onPlan = from ? corners.map((p) => offset(p, roomOrigin(from))) : corners;
	const n = onPlan.length;
	const centre = { x: onPlan.reduce((sum, p) => sum + p.x, 0) / n, y: onPlan.reduce((sum, p) => sum + p.y, 0) / n };
	const room = roomAt(rooms.filter((r) => r.corners && overlaps(r.corners, onPlan)), centre);
	if (!room) return { parent_type: 'floor', parent_id: floorId, corners: onPlan };
	return { parent_type: 'room', parent_id: room.id, corners: onPlan.map((p) => toRoom(p, roomOrigin(room.corners))) };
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
	shared_socket: boolean; // 2+ cables on it, any kind (SPEC §8)
}

/**
 * The room whose footprint holds the floor-plan point `p` (edges included), the first one
 * on a tie; undefined when `p` is in none. Rooms without corners hold nothing.
 */
export const roomAt = <R extends Room>(rooms: readonly R[], p: Point): (R & { corners: Polygon }) | undefined =>
	rooms.find((r): r is R & { corners: Polygon } => {
		if (!r.corners) return false;
		const { x, y } = toRoom(p, roomOrigin(r.corners));
		const box = roomBox(r.corners);
		return box !== null && x >= box.minX && x <= box.maxX && y >= box.minY && y <= box.maxY;
	});

/**
 * Where a room, table or stock-area drawn from a press at `p` (on the plan) goes, the frame
 * the drag is kept in: the room the press landed in (a table always, a stock-area pressed in
 * one), else the floor, `floor` being the walls' box (a room always, a stock-area pressed
 * outside every room). null for a table pressed outside every room.
 */
export type Frame = { room: (Room & { corners: Polygon }) | null; origin: Point; box: Box | null };
export function drawFrame(kind: string, rooms: readonly Room[], p: Point, floor: Box | null): Frame | null {
	const room = kind === 'room' ? undefined : roomAt(rooms, p);
	if (room) return { room, origin: roomOrigin(room.corners), box: roomBox(room.corners) };
	return kind === 'table' ? null : { room: null, origin: { x: 0, y: 0 }, box: floor };
}

/** A plan point `raw` in `f`: snapped to its grid and kept in its box. */
export const inFrame = (f: Frame, raw: Point): Point => clampPoint(snapToGrid(toRoom(raw, f.origin)), f.box);

/** A rack-space's footprint, 600 x 1000 mm centred on its point, as Plan draws it. */
export const RACK_FOOTPRINT = rectQuad({ x: -300, y: -500 }, 600, 1000);

/** The corners of a placed rack-space's footprint in its room's frame, turned by its orientation (clockwise, y down, as Konva). */
export function rackQuad(r: { x: number; y: number; orientation: number }): Quad {
	const a = (r.orientation * Math.PI) / 180;
	const [cos, sin] = [Math.cos(a), Math.sin(a)];
	return RACK_FOOTPRINT.map((c) => ({ x: r.x + c.x * cos - c.y * sin, y: r.y + c.x * sin + c.y * cos })) as Quad;
}

/**
 * The yellow power line of each link (power.ts powerLinks), on the floor plan: from the
 * midpoint of the rack-space footprint's bounding-box side facing the socket (faceToward)
 * to the socket. A link whose rack-space or socket is unplaced, or whose room is not among
 * `rooms` (not drawn, or on another floor), draws nothing.
 */
export function powerLines(
	links: readonly { rackSpace: number; socket: number }[],
	rackSpaces: readonly RackSpace[],
	sockets: readonly Socket[],
	rooms: readonly Room[]
): { rackSpace: number; points: [Point, Point] }[] {
	// A placed point of a drawn room, on the plan.
	const at = (roomId: number, x: number | null, y: number | null) => {
		const c = rooms.find((r) => r.id === roomId)?.corners;
		return c && x !== null && y !== null ? offset({ x, y }, roomOrigin(c)) : null;
	};
	return links.flatMap(({ rackSpace, socket }) => {
		const r = rackSpaces.find((x) => x.id === rackSpace);
		const s = sockets.find((x) => x.id === socket);
		const from = r && at(r.room_id, r.x, r.y);
		const to = s && at(s.room_id, s.x, s.y);
		if (!from || !to) return [];
		return [{ rackSpace, points: [faceToward(bbox(rackQuad({ ...from, orientation: r!.orientation }))!, to), to] }];
	});
}

/**
 * How far apart two shapes sharing a container are kept, in mm, by kind ('room', 'table',
 * 'stock-area', 'rack-space'; SPEC §6, No overlap): a rack-space keeps its margin from
 * another one and from a table, twice MARGIN_MM between them. Anything else only must not
 * overlap, touching is fine (rooms wall to wall). A power-socket is never checked at all.
 */
export const clearance = (a: string, b: string): number => (spaced(a, b) || spaced(b, a) ? 2 * MARGIN_MM : 0);
const spaced = (a: string, b: string) => a === 'rack-space' && b !== 'stock-area';
