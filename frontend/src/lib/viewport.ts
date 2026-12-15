// What a plan canvas shows (SPEC §6): the stage is `w` x `h` px, the plan's origin sits at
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
 * way on each axis, past the start too: the plan pans freely (SPEC §6).
 * ponytail: unbounded, a lost view is one wheel back; bound it to the content if that bites.
 */
export const scrollBy = (scroll: Point, dx: number, dy: number): Point => ({ x: scroll.x + dx, y: scroll.y + dy });

/**
 * Whether a press that has travelled (`dx`, `dy`) px is a drag that pans the plan rather than a
 * click: past Konva's own drag threshold (3 px), so a shaky click still places a point.
 */
export const isPan = (dx: number, dy: number): boolean => Math.hypot(dx, dy) > 3;

/**
 * Which sides of a sideways scroller hide content: scrolled `left` px, `view` px wide, over
 * `content` px. A pixel of slack either side, for fractional widths.
 */
export const clipped = (left: number, view: number, content: number): { before: boolean; after: boolean } => ({
	before: left > 1,
	after: left + view < content - 1
});

/**
 * The plan's zoom, in px per mm. 100% is 10 px per 100 mm grid cell. Down to 50%: a cell is
 * still 5 px, its dots apart, and a 1920 px window then holds a 38 m plan, a whole floor;
 * further out the grid is a grey wash and a 600 mm rack-space is a speck. Up to 400%: a cell
 * is 40 px, a rack-space 240 x 400 px, room enough to place sockets around it, while a
 * 4 x 3 m room still fits a laptop screen.
 */
export const SCALE = 0.1;
export const MIN_SCALE = SCALE / 2;
export const MAX_SCALE = SCALE * 4;
export const clampScale = (scale: number, minimum = MIN_SCALE): number => Math.min(MAX_SCALE, Math.max(minimum, scale));

/**
 * The pan (px) that keeps the plan point under `at` (px on the stage) under it when the zoom
 * goes from `scale` to `next`, so the plan zooms around the pointer, not its origin.
 */
export const zoomAt = (pan: Point, scale: number, next: number, at: Point): Point => ({
	x: at.x - ((at.x - pan.x) / scale) * next,
	y: at.y - ((at.y - pan.y) / scale) * next
});

/**
 * A two-finger gesture on the plan, from the touches `from` (px on the stage, at its start, with
 * the plan at `pan` and `scale`) to `to`: the zoom follows how far the fingers spread (clamped),
 * and the plan point under their first midpoint stays under their midpoint now, so the plan
 * zooms and pans with the fingers. Fingers starting on one spot leave the zoom alone.
 */
export function pinch(pan: Point, scale: number, from: readonly [Point, Point], to: readonly [Point, Point], minimum?: number): { pan: Point; scale: number } {
	const spread = (t: readonly [Point, Point]) => Math.hypot(t[1].x - t[0].x, t[1].y - t[0].y);
	const mid = (t: readonly [Point, Point]) => ({ x: (t[0].x + t[1].x) / 2, y: (t[0].y + t[1].y) / 2 });
	const next = spread(from) ? clampScale((scale * spread(to)) / spread(from), minimum) : scale;
	const [m0, m1] = [mid(from), mid(to)];
	const p = zoomAt(pan, scale, next, m0);
	return { pan: { x: p.x + m1.x - m0.x, y: p.y + m1.y - m0.y }, scale: next };
}

/**
 * The zoom (clamped) and pan (px) that show `box` (mm) whole and centred in a `w` x `h` px
 * stage, clear of `inset`: what floats over its top (inset.y), and a margin (inset.x) on the
 * three other sides.
 */
export function fitView(box: { minX: number; minY: number; maxX: number; maxY: number }, w: number, h: number, inset: Point): { pan: Point; scale: number } {
	const [fw, fh] = [w - 2 * inset.x, h - inset.y - inset.x];
	const [bw, bh] = [box.maxX - box.minX, box.maxY - box.minY];
	const scale = Math.min(MAX_SCALE, fw / bw, fh / bh);
	return { scale, pan: { x: inset.x + (fw - bw * scale) / 2 - box.minX * scale, y: inset.y + (fh - bh * scale) / 2 - box.minY * scale } };
}

/** Distant building walls should not shrink a populated floor. */
export function floorPoints(occupied: Point[], stock: Point[], walls: Point[]): Point[] {
	return occupied.length ? occupied : stock.length ? stock : walls;
}
