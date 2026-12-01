import type { Point } from './grid';

/**
 * True when polygons `a` and `b` share some area. Shapes that only touch (a shared side
 * or corner, as two rooms built wall to wall) do not overlap.
 *
 * Separating axis test: two convex polygons are apart exactly when, along the normal of
 * one of their sides, their projections do not overlap (touching ends count as apart).
 * Zero-length sides have no normal and are skipped.
 * ponytail: exact for convex shapes, i.e. every rectangle and parallelogram the editor
 * draws. A free-deformed non-convex quad is treated as its convex hull, so a shape tucked
 * into its notch reads as overlapping; clip polygons properly if that ever matters.
 */
export function overlaps(a: readonly Point[], b: readonly Point[]): boolean {
	for (const poly of [a, b]) {
		for (const [i, p] of poly.entries()) {
			const q = poly[(i + 1) % poly.length];
			const nx = p.y - q.y;
			const ny = q.x - p.x;
			if (nx === 0 && ny === 0) continue;
			const [minA, maxA] = span(a, nx, ny);
			const [minB, maxB] = span(b, nx, ny);
			if (maxA <= minB || maxB <= minA) return false;
		}
	}
	return a.length > 0 && b.length > 0;
}

function span(poly: readonly Point[], nx: number, ny: number): [number, number] {
	const d = poly.map((p) => p.x * nx + p.y * ny);
	return [Math.min(...d), Math.max(...d)];
}
