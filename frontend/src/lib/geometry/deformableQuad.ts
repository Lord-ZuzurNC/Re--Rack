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
 * 'shift' - single-face resize. INTERPRETATION of "resizes by moving a single face
 * only": the dragged corner moves along ONE axis only, the axis on which
 * `newPos - corner` is larger in absolute value (x on a tie). Its other coordinate and
 * the three other corners stay put, so one face changes length and the opposite face
 * does not move.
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

	let target = newPos;
	if (modifier === 'shift') {
		const alongX = Math.abs(newPos.x - corner.x) >= Math.abs(newPos.y - corner.y);
		target = alongX ? { x: newPos.x, y: corner.y } : { x: corner.x, y: newPos.y };
	}
	return quad.map((c, i) => (i === cornerIndex ? { ...target } : { ...c })) as Quad;
}
