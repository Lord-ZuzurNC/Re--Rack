import { GRID_SIZE_MM, snapToGrid, type Point } from './grid';

const samePoint = (a: Point, b: Point): boolean => a.x === b.x && a.y === b.y;

// NaN and +/-Infinity fail this too: their remainder is NaN.
const isOnGrid = (point: Point): boolean =>
	point.x % GRID_SIZE_MM === 0 && point.y % GRID_SIZE_MM === 0;

/**
 * Snaps `rawPoint` to the grid and appends it to the wall plan.
 *
 * A wall plan is an ordered polyline of grid points. It may close into a loop or stay
 * open, and segments may run at any angle between two grid points.
 *
 * The point is rejected when it would create a zero-length segment (it snaps onto the
 * current last point) or when it is not a real position (NaN or infinite coordinate).
 * On rejection the SAME array is returned, so `result === plan` tells the caller that
 * nothing was added. Otherwise a new array is returned; `plan` is never mutated.
 */
export function addPoint(plan: readonly Point[], rawPoint: Point): readonly Point[] {
	const point = snapToGrid(rawPoint);
	const last = plan.at(-1);
	if (!isOnGrid(point) || (last && samePoint(last, point))) return plan;
	return [...plan, point];
}

/**
 * Lists what is wrong with a wall plan, in plain words. An empty list means the plan
 * is valid. Checks: at least 2 points, every point on the grid, no two consecutive
 * points identical. Revisiting an earlier point (closing a loop) is allowed.
 */
export function validatePlan(plan: readonly Point[]): string[] {
	const issues: string[] = [];
	if (plan.length < 2) issues.push('fewer than 2 points');
	plan.forEach((point, i) => {
		if (!isOnGrid(point)) issues.push(`point ${i} is not on the grid`);
		if (i > 0 && samePoint(point, plan[i - 1])) {
			issues.push(`duplicate consecutive point at index ${i}`);
		}
	});
	return issues;
}
