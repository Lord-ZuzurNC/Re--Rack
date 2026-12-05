// What a plan canvas shows (DESIGN §6): the stage is `w` x `h` px, the plan's origin sits at
// `pan` px from its top-left corner, and one px is 1 / `scale` mm.
import { GRID_SIZE_MM, type Point } from '#lib/geometry/grid';

/** A rectangle of the plan, in millimetres. */
export interface View {
	x0: number;
	y0: number;
	x1: number;
	y1: number;
}

/** The part of the plan a stage shows. */
export const viewOf = (pan: Point, w: number, h: number, scale: number): View => ({
	x0: (0 - pan.x) / scale,
	y0: (0 - pan.y) / scale,
	x1: (w - pan.x) / scale,
	y1: (h - pan.y) / scale
});

/** The grid intersections in `view`, edges included, row by row. */
export function gridPoints(view: View, step = GRID_SIZE_MM): Point[] {
	const first = (from: number) => Math.ceil(from / step) * step;
	const points: Point[] = [];
	for (let y = first(view.y0); y <= view.y1; y += step) {
		for (let x = first(view.x0); x <= view.x1; x += step) points.push({ x, y });
	}
	return points;
}

/**
 * `scroll` (px, how far the plan is scrolled from its start) moved by a wheel delta, either
 * way on each axis, past the start too: the plan pans freely (DESIGN §6).
 * ponytail: unbounded, a lost view is one wheel back; bound it to the content if that bites.
 */
export const scrollBy = (scroll: Point, dx: number, dy: number): Point => ({ x: scroll.x + dx, y: scroll.y + dy });

/**
 * Whether a press that has travelled (`dx`, `dy`) px is a drag that pans the plan rather than a
 * click: past Konva's own drag threshold (3 px), so a shaky click still places a point.
 */
export const isPan = (dx: number, dy: number): boolean => Math.hypot(dx, dy) > 3;
