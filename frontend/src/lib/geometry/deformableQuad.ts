import type { Point } from './grid';

/**
 * The corners of a room / table / stock-area shape, 4 or more (SPEC §6): drawn as a
 * rectangle, grown by adding a point on a face (insertCorner). Order matters: corner[i] to
 * corner[(i + 1) % n] is one side, n being the shape's own corner count.
 */
export type Polygon = Point[];
/** Exactly 4 corners: a freshly drawn rectangle (rectQuad) or a rack-space's footprint. */
export type Quad = [Point, Point, Point, Point];
export type DragModifier = 'none' | 'ctrl' | 'shift';

/**
 * Returns the polygon that results from dragging one corner to `newPos`.
 * Pure: the input polygon and its points are never mutated or reused in the result.
 *
 * 'none' - free deform. Only the dragged corner moves, straight to `newPos`. The shape
 * need not stay a rectangle.
 *
 * 'ctrl' - ratio-locked resize. The whole shape is scaled by one factor `s` (same on
 * both axes) around an anchor corner, which stays fixed. On 4 corners the anchor is the
 * diagonally opposite one, (i + 2) % 4. On 5 or more there is no opposite corner, so it is
 * the corner farthest from the dragged one (the first in order on a tie): the same gesture,
 * the far side of the shape stays put and the shape grows toward the pointer, which on a
 * rectangle-like quad picks that same opposite corner. Scaling around the centroid instead
 * was turned down: it would move every side at once, unlike the 4-corner resize. With
 *     d = draggedCorner - anchor, v = newPos - anchor
 *     s = (v . d) / (d . d)
 * i.e. `newPos` is projected orthogonally onto the anchor->corner diagonal. Under a
 * uniform scale the dragged corner can only travel along that diagonal, so this is the
 * `s` that lands it as close to `newPos` as possible. This formula is a design choice,
 * not something the design document dictates.
 *   - s < 0 (pointer dragged past the anchor) mirrors the quad through the anchor.
 *   - s = 0 would collapse the shape onto the anchor for good, so it is returned
 *     unchanged instead. Same when the dragged corner already sits on the anchor
 *     (no diagonal to project onto) or `newPos` is not finite.
 *
 * 'shift' - single-face move. A Shift+drag started from a corner grabs one of the two
 * faces (sides) through that corner and moves that whole face: both of its corners move
 * by the same vector, perpendicular to the face, and every other corner stays put. The
 * vector is the drag `newPos - corner` projected onto the face's normal. The face grabbed
 * is the one that projection moves furthest, i.e. the one the drag pushes or pulls most
 * squarely (the face to the previous corner on a tie); it is picked again on every move.
 * A face of zero length has no normal and is never grabbed; with neither face usable, or
 * `newPos` not finite, the shape is returned unchanged.
 */
export function dragCorner(quad: Readonly<Polygon>, cornerIndex: number, newPos: Point, modifier: DragModifier): Polygon {
	const corner = quad[cornerIndex];
	const n = quad.length;
	const far2 = (c: Point) => (c.x - corner.x) ** 2 + (c.y - corner.y) ** 2;

	if (modifier === 'ctrl') {
		const anchor = n === 4 ? quad[(cornerIndex + 2) % 4] : quad.reduce((far, c) => (far2(c) > far2(far) ? c : far));
		const dx = corner.x - anchor.x;
		const dy = corner.y - anchor.y;
		const s = ((newPos.x - anchor.x) * dx + (newPos.y - anchor.y) * dy) / (dx * dx + dy * dy);
		// 0 / 0 is NaN, which covers the "corner sits on the anchor" case.
		if (!Number.isFinite(s) || s === 0) return quad.map((c) => ({ ...c }));
		return quad.map((c) => ({
			x: anchor.x + s * (c.x - anchor.x),
			y: anchor.y + s * (c.y - anchor.y)
		}));
	}

	if (modifier === 'shift') {
		const dx = newPos.x - corner.x;
		const dy = newPos.y - corner.y;
		let best: { other: number; t: number; nx: number; ny: number } | null = null;
		for (const other of [(cornerIndex + n - 1) % n, (cornerIndex + 1) % n]) {
			// Unit normal of the face corner -> quad[other].
			const len = Math.hypot(quad[other].x - corner.x, quad[other].y - corner.y);
			const nx = -(quad[other].y - corner.y) / len;
			const ny = (quad[other].x - corner.x) / len;
			const t = dx * nx + dy * ny;
			if (Number.isFinite(t) && (!best || Math.abs(t) > Math.abs(best.t))) best = { other, t, nx, ny };
		}
		if (!best) return quad.map((c) => ({ ...c }));
		const { other, t, nx, ny } = best;
		return quad.map((c, i) => (i === cornerIndex || i === other ? { x: c.x + t * nx, y: c.y + t * ny } : { ...c }));
	}
	return quad.map((c, i) => (i === cornerIndex ? { ...newPos } : { ...c }));
}

/** The midpoint of each side, side i running from corner i to corner i + 1: where Plan puts the handle that adds a corner. */
export const midpoints = (corners: readonly Point[]): Point[] =>
	corners.map((c, i) => {
		const d = corners[(i + 1) % corners.length];
		return { x: (c.x + d.x) / 2, y: (c.y + d.y) / 2 };
	});

/**
 * `corners` with a new corner at `at` on side `side` (between corner `side` and the next
 * one), so it is corner `side + 1` of the result. Pure, as dragCorner.
 */
export const insertCorner = (corners: readonly Point[], side: number, at: Point): Polygon =>
	[...corners.slice(0, side + 1), at, ...corners.slice(side + 1)].map((c) => ({ ...c }));

/** `corners` without corner `i`, copied; a shape keeps 4 corners at least, so at 4 it is left whole. */
export const removeCorner = (corners: readonly Point[], i: number): Polygon =>
	corners.filter((_, j) => corners.length <= 4 || j !== i).map((c) => ({ ...c }));
