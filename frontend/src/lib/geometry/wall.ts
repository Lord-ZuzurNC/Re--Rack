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
 * is valid. A plan needs two distinct consecutive points or more. Grid validation is
 * the default for snapped points. Exact wall edits can use any finite coordinates.
 */
export function validatePlan(plan: readonly Point[], exact = false): string[] {
	const issues: string[] = [];
	if (plan.length < 2) issues.push('fewer than 2 points');
	plan.forEach((point, i) => {
		if (exact) {
			if (!Number.isFinite(point.x) || !Number.isFinite(point.y)) issues.push(`point ${i} must be finite`);
		} else if (!isOnGrid(point)) {
			issues.push(`point ${i} is not on the grid`);
		}
		if (i > 0 && samePoint(point, plan[i - 1])) {
			issues.push(`duplicate consecutive point at index ${i}`);
		}
	});
	return issues;
}

/** True once the plan is a closed loop: 4+ points, the last one back on the first. */
export const isClosed = (plan: readonly Point[]): boolean => plan.length >= 4 && samePoint(plan[0], plan.at(-1)!);

/** How close (mm, 2 grid cells) a click must land to the first point to close the loop. */
export const CLOSE_RADIUS_MM = 2 * GRID_SIZE_MM;

/**
 * True when clicking `rawPoint` should close the plan into a loop: it has 3+ points, is
 * not closed yet, and `rawPoint` lands within CLOSE_RADIUS_MM of the first point. The
 * caller then appends the first point itself (addPoint(plan, plan[0])).
 */
export function closesLoop(plan: readonly Point[], rawPoint: Point): boolean {
	return plan.length >= 3 && !isClosed(plan) && Math.hypot(rawPoint.x - plan[0].x, rawPoint.y - plan[0].y) <= CLOSE_RADIUS_MM;
}
