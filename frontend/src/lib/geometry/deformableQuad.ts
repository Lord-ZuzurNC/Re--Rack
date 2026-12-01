import type { Point } from './grid';

/**
 * The 4 corners of a room / table / stock-area shape. Order matters: corner[i] to
 * corner[(i + 1) % 4] is one side, so corner[(i + 2) % 4] is the diagonally opposite one.
 */
export type Quad = [Point, Point, Point, Point];
export type CornerIndex = 0 | 1 | 2 | 3;
export type DragModifier = 'none' | 'ctrl' | 'shift';

/**
 * Returns the quad that results from dragging one corner to `newPos`.
 * Pure: the input quad and its points are never mutated or reused in the result.
 *
 * 'none' - free deform. Only the dragged corner moves, straight to `newPos`. The shape
 * need not stay a rectangle.
 *
 * 'ctrl' - ratio-locked resize. The whole quad is scaled by one factor `s` (same on
 * both axes) around the diagonally opposite corner, which stays fixed. With
 *     anchor = opposite corner, d = draggedCorner - anchor, v = newPos - anchor
 *     s = (v . d) / (d . d)
 * i.e. `newPos` is projected orthogonally onto the anchor->corner diagonal. Under a
 * uniform scale the dragged corner can only travel along that diagonal, so this is the
 * `s` that lands it as close to `newPos` as possible. This formula is a design choice,
 * not something the design document dictates.
 *   - s < 0 (pointer dragged past the anchor) mirrors the quad through the anchor.
 *   - s = 0 would collapse the quad onto the anchor for good, so the quad is returned
 *     unchanged instead. Same when the dragged corner already sits on the anchor
 *     (no diagonal to project onto) or `newPos` is not finite.
 *
 * 'shift' - single-face move. A Shift+drag started from a corner grabs one of the two
 * faces (sides) through that corner and moves that whole face: both of its corners move
 * by the same vector, perpendicular to the face, and the other two corners stay put. The
 * vector is the drag `newPos - corner` projected onto the face's normal. The face grabbed
 * is the one that projection moves furthest, i.e. the one the drag pushes or pulls most
 * squarely (the face to the previous corner on a tie); it is picked again on every move.
 * A face of zero length has no normal and is never grabbed; with neither face usable, or
 * `newPos` not finite, the quad is returned unchanged.
 */
export function dragCorner(
	quad: Readonly<Quad>,
	cornerIndex: CornerIndex,
	newPos: Point,
	modifier: DragModifier
): Quad {
	const corner = quad[cornerIndex];

	if (modifier === 'ctrl') {
		const anchor = quad[(cornerIndex + 2) % 4];
		const dx = corner.x - anchor.x;
		const dy = corner.y - anchor.y;
		const s = ((newPos.x - anchor.x) * dx + (newPos.y - anchor.y) * dy) / (dx * dx + dy * dy);
		// 0 / 0 is NaN, which covers the "corner sits on the anchor" case.
		if (!Number.isFinite(s) || s === 0) return quad.map((c) => ({ ...c })) as Quad;
		return quad.map((c) => ({
			x: anchor.x + s * (c.x - anchor.x),
			y: anchor.y + s * (c.y - anchor.y)
		})) as Quad;
	}

	if (modifier === 'shift') {
		const dx = newPos.x - corner.x;
		const dy = newPos.y - corner.y;
		let best: { other: number; t: number; nx: number; ny: number } | null = null;
		for (const other of [(cornerIndex + 3) % 4, (cornerIndex + 1) % 4]) {
			// Unit normal of the face corner -> quad[other].
			const len = Math.hypot(quad[other].x - corner.x, quad[other].y - corner.y);
			const nx = -(quad[other].y - corner.y) / len;
			const ny = (quad[other].x - corner.x) / len;
			const t = dx * nx + dy * ny;
			if (Number.isFinite(t) && (!best || Math.abs(t) > Math.abs(best.t))) best = { other, t, nx, ny };
		}
		if (!best) return quad.map((c) => ({ ...c })) as Quad;
		const { other, t, nx, ny } = best;
		return quad.map((c, i) => (i === cornerIndex || i === other ? { x: c.x + t * nx, y: c.y + t * ny } : { ...c })) as Quad;
	}
	return quad.map((c, i) => (i === cornerIndex ? { ...newPos } : { ...c })) as Quad;
}
