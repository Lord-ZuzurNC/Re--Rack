import type { Point } from './grid';

/**
 * An axis-aligned box, the footprint a shape is kept inside (DESIGN §6, Containment).
 * ponytail: the parent is approximated by its bounding box, exact for the rectangular
 * buildings and rooms drawn so far; clip against the real polygon if a non-rectangular
 * one ever lets a child poke out through a corner.
 */
export interface Box {
	minX: number;
	minY: number;
	maxX: number;
	maxY: number;
}

/**
 * The bounding box of `points`, or null when it has no area (no points, one point, or
 * all on one horizontal or vertical line): such a parent is not drawn yet, so nothing is
 * kept inside it.
 */
export function bbox(points: readonly Point[]): Box | null {
	const box = extent(points);
	return box.maxX > box.minX && box.maxY > box.minY ? box : null;
}

/**
 * Min/max of each axis, area or not: the box of a room's contents, a lone power-socket
 * included. No points give Infinity/-Infinity, a box holdAround never meets.
 */
export function extent(points: readonly Point[]): Box {
	const xs = points.map((p) => p.x);
	const ys = points.map((p) => p.y);
	return { minX: Math.min(...xs), minY: Math.min(...ys), maxX: Math.max(...xs), maxY: Math.max(...ys) };
}

/**
 * The midpoint of `box`'s side facing `p`: top or bottom when `p` lies further off the
 * centre vertically than horizontally, each axis measured in the box's half-sizes (the
 * box's diagonals split the plan into four), else left or right. A tie goes vertical, the
 * dead centre down. `box` has an area (bbox's).
 */
export function faceToward(box: Box, p: Point): Point {
	const hw = (box.maxX - box.minX) / 2;
	const hh = (box.maxY - box.minY) / 2;
	const [cx, cy] = [box.minX + hw, box.minY + hh];
	const [u, v] = [(p.x - cx) / hw, (p.y - cy) / hh];
	if (Math.abs(v) >= Math.abs(u)) return { x: cx, y: cy + (Math.sign(v) || 1) * hh };
	return { x: cx + Math.sign(u) * hw, y: cy };
}

const within = (v: number, lo: number, hi: number) => Math.min(Math.max(v, lo), hi);

/** `p` moved to the nearest point of `box`; unchanged when inside it or with no box. */
export const clampPoint = (p: Point, box: Box | null): Point =>
	box ? { x: within(p.x, box.minX, box.maxX), y: within(p.y, box.minY, box.maxY) } : { ...p };

/**
 * Every corner of `points` clamped on its own (clampPoint): for a corner or face drag,
 * where the shape is being reshaped anyway.
 */
export const clampCorners = <T extends readonly Point[]>(points: T, box: Box | null): T =>
	points.map((p) => clampPoint(p, box)) as unknown as T;

/**
 * `points` translated as one by the smallest move that brings them inside `box`, so a
 * body drag or a new shape slides back in without changing shape. A shape larger than
 * the box is aligned on its top-left edges, then trimmed with clampCorners.
 */
export function clampMove<T extends readonly Point[]>(points: T, box: Box | null): T {
	if (!box || !points.length) return points.map((p) => ({ ...p })) as unknown as T;
	const own = extent(points);
	// In from the low side first: a shape wider than the box ends aligned on boxLo.
	const shift = (lo: number, hi: number, boxLo: number, boxHi: number) => Math.max(boxLo - lo, Math.min(0, boxHi - hi));
	const dx = shift(own.minX, own.maxX, box.minX, box.maxX);
	const dy = shift(own.minY, own.maxY, box.minY, box.maxY);
	return clampCorners(points.map((p) => ({ x: p.x + dx, y: p.y + dy })), box) as unknown as T;
}

/**
 * `to`, a corner, face or side drag of the shape `from` (the same corners, moved), held
 * back so the shape cannot shrink past `inner`, the box of what sits in it: each axis of the
 * drag is scaled down to where the first corner meets `inner`'s edge, so the shape still
 * shrinks freely on the sides with nothing in the way and stops flush on the others.
 * With `carried`, `inner` rides with corner 0 (a room's contents are stored relative to
 * it, see roomOrigin): dragging that corner carries them toward the far sides, where they
 * stop it. Only a corner that starts on the far side of `inner` along an axis is held on
 * it: one level with it (a corner added mid-side, or contents already out of the shape)
 * moves freely, so the shape never gets stuck. Rounded to the millimetre, as the scaling
 * leaves float noise (99.99999999999999).
 * ponytail: holds each corner off `inner`'s box per axis, so the shape's bounding box
 * (exact on rectangles and corners added on a side) and the bounding box of the contents,
 * as the parent clamp approximates; clip polygon against polygon if a notch ever matters.
 */
export function holdAround<T extends readonly Point[]>(from: T, to: T, inner: Box | null, carried = false): T {
	const local = (ps: readonly Point[], i: number, a: 'x' | 'y') => ps[i][a] - (carried ? ps[0][a] : 0);
	const scale = (a: 'x' | 'y', lo: number, hi: number) =>
		from.reduce((s, _, i) => {
			const p = local(from, i, a);
			const d = local(to, i, a) - p;
			return Math.min(s, p <= lo && d > 0 ? (lo - p) / d : p >= hi && d < 0 ? (hi - p) / d : 1);
		}, 1);
	const sx = inner ? scale('x', inner.minX, inner.maxX) : 1;
	const sy = inner ? scale('y', inner.minY, inner.maxY) : 1;
	const at = (f: number, t: number, s: number) => Math.round(f + s * (t - f));
	return from.map((p, i) => ({ x: at(p.x, to[i].x, sx), y: at(p.y, to[i].y, sy) })) as unknown as T;
}
