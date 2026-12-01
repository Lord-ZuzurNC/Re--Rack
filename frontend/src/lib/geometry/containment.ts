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

// Min/max of each axis, area or not (Infinity/-Infinity for no points).
function extent(points: readonly Point[]): Box {
	const xs = points.map((p) => p.x);
	const ys = points.map((p) => p.y);
	return { minX: Math.min(...xs), minY: Math.min(...ys), maxX: Math.max(...xs), maxY: Math.max(...ys) };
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
