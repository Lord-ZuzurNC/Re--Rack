import type { Point } from './grid';

/**
 * The room kept around a rack-space and a power-socket (DESIGN §6, No overlap), in mm:
 * 2 px at the editor's 0.1 px/mm scale, so two of them end up twice this far apart.
 */
export const MARGIN_MM = 20;

/**
 * True when polygons `a` and `b` share some area. Shapes that only touch (a shared side
 * or corner, as two rooms built wall to wall) do not overlap.
 */
export const overlaps = (a: readonly Point[], b: readonly Point[]): boolean => closerThan(a, b, 0);

/**
 * True when polygons `a` and `b` come less than `gap` mm apart; exactly `gap` apart is far
 * enough. At a gap of 0 that is `overlaps`. A lone point (a power-socket) is a polygon too.
 *
 * Separating axis test: two convex polygons are at least `gap` apart exactly when, along
 * the normal of one of their sides, their projections are. The x and y axes are tested
 * too: they change nothing between two polygons, but keep two lone points apart.
 * Zero-length sides have no normal and are skipped.
 * ponytail: the gap is measured along those axes only, so around a corner the margin is
 * square, not round: two shapes diagonal from each other may need up to gap x sqrt(2).
 * Exact for convex shapes, i.e. every rectangle and parallelogram the editor draws. A
 * free-deformed non-convex quad is treated as its convex hull, so a shape tucked into its
 * notch reads as overlapping; clip polygons properly if that ever matters.
 */
export function closerThan(a: readonly Point[], b: readonly Point[], gap: number): boolean {
	const axes: Point[] = [{ x: 1, y: 0 }, { x: 0, y: 1 }];
	for (const poly of [a, b]) {
		for (const [i, p] of poly.entries()) {
			const q = poly[(i + 1) % poly.length];
			axes.push({ x: p.y - q.y, y: q.x - p.x });
		}
	}
	return axes.every((n) => {
		const len = Math.hypot(n.x, n.y);
		if (!len) return true;
		const [minA, maxA] = span(a, n);
		const [minB, maxB] = span(b, n);
		// Projections are scaled by the normal's length, and so is the gap.
		return minB - maxA < gap * len && minA - maxB < gap * len;
	});
}

function span(poly: readonly Point[], n: Point): [number, number] {
	const d = poly.map((p) => p.x * n.x + p.y * n.y);
	return [Math.min(...d), Math.max(...d)];
}
