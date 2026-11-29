import type { Point } from './grid';

/**
 * Places `n` points evenly along the segment from `start` to `end`.
 *
 * - n = 1: the midpoint.
 * - n >= 2: BOTH ENDPOINTS INCLUDED, so n = 2 gives exactly `start` and `end`, and
 *   n = 3 gives `start`, the midpoint, `end`. (Design choice: the alternative would be
 *   interior-only points with a half-gap margin at each end.)
 *
 * @throws {RangeError} when `n` is not a positive integer (0, negative, fractional, NaN).
 */
export function distributePoints(start: Point, end: Point, n: number): Point[] {
	if (!Number.isInteger(n) || n <= 0) {
		throw new RangeError(`n must be a positive integer, got ${n}`);
	}
	return Array.from({ length: n }, (_, i) => {
		const t = n === 1 ? 0.5 : i / (n - 1);
		// This form (rather than start + t * (end - start)) hits both endpoints exactly.
		return { x: (1 - t) * start.x + t * end.x, y: (1 - t) * start.y + t * end.y };
	});
}
