/** A position on the plan, in millimetres. */
export interface Point {
	x: number;
	y: number;
}

/** Side of one background grid cell, in millimetres. */
export const GRID_SIZE_MM = 100;

// `+ 0` turns the -0 that Math.round yields for inputs in [-50, 0) into a plain 0.
const snap = (value: number): number => Math.round(value / GRID_SIZE_MM) * GRID_SIZE_MM + 0;

/**
 * Rounds both coordinates to the nearest multiple of GRID_SIZE_MM.
 * A coordinate exactly halfway between two grid lines goes to the higher one
 * (50 -> 100, -50 -> 0), which is what Math.round does.
 */
export function snapToGrid(point: Point): Point {
	return { x: snap(point.x), y: snap(point.y) };
}

/** Every point of `points` snapped with snapToGrid, in a new array of the same length. */
export const snapAll = <T extends readonly Point[]>(points: T): T => points.map(snapToGrid) as unknown as T;
