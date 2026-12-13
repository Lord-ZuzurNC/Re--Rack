import { bbox, type Box } from './containment';
import type { Point } from './grid';

const EPSILON = 1e-7;
const delta = (a: Point, b: Point) => ({ x: a.x - b.x, y: a.y - b.y });
const cross = (a: Point, b: Point) => a.x * b.y - a.y * b.x;
const edges = (points: readonly Point[]) => points.map((a, i) => [a, points[(i + 1) % points.length]] as const);
const between = (n: number, a: number, b: number) => n >= Math.min(a, b) - EPSILON && n <= Math.max(a, b) + EPSILON;

export function containsPoint(outline: readonly Point[], p: Point): boolean {
	let inside = false;
	for (const [a, b] of edges(outline)) {
		if (Math.abs(cross(delta(p, a), delta(b, a))) <= EPSILON && between(p.x, a.x, b.x) && between(p.y, a.y, b.y)) return true;
		if ((a.y > p.y) !== (b.y > p.y) && p.x < a.x + (b.x - a.x) * (p.y - a.y) / (b.y - a.y)) inside = !inside;
	}
	return inside;
}

/** Split each edge at the outline and test every interval, including concave notches. */
export function containsPolygon(outline: readonly Point[], shape: readonly Point[]): boolean {
	if (shape.some((p) => !containsPoint(outline, p))) return false;
	const boundary = edges(outline);
	return edges(shape).every(([a, b]) => {
		const d = delta(b, a);
		const stops = [0, 1];
		for (const [c, e] of boundary) {
			const side = delta(e, c);
			const v = delta(c, a);
			const det = cross(d, side);
			// A zero determinant produces NaN or an infinity, outside the accepted t interval.
			const t = cross(v, side) / det;
			const u = cross(v, d) / det;
			if (Math.sign(t) === 1 && t < 1 && between(u, 0, 1)) stops.push(t);
		}
		stops.sort((x, y) => x - y);
		return stops.slice(1).every((t, i) => {
			const mid = (t + stops[i]) / 2;
			return containsPoint(outline, { x: a.x + mid * d.x, y: a.y + mid * d.y });
		});
	});
}

const boxOutline = (b: Box): Point[] => [
	{ x: b.minX, y: b.minY }, { x: b.maxX, y: b.minY },
	{ x: b.maxX, y: b.maxY }, { x: b.minX, y: b.maxY }
];

/** A two-point wall retains the legacy rectangular footprint. */
export function wallOutline(walls: readonly Point[]): readonly Point[] | null {
	const box = bbox(walls);
	if (!box) return null;
	if (walls.length === 2) return boxOutline(box);
	const direction = delta(walls[1], walls[0]);
	return walls.some((p) => Math.abs(cross(delta(p, walls[0]), direction)) > EPSILON) ? walls : null;
}

/** The nearest point in the polygon, including its boundary. */
export function clampPolygonPoint(outline: readonly Point[] | null, point: Point): Point {
	if (!outline?.length || containsPoint(outline, point)) return point;
	let nearest = outline[0];
	let best = Infinity;
	for (const [a, b] of edges(outline)) {
		const d = delta(b, a);
		const lengthSquared = d.x * d.x + d.y * d.y;
		if (!lengthSquared) continue;
		const v = delta(point, a);
		const t = Math.max(0, Math.min(1, (v.x * d.x + v.y * d.y) / lengthSquared));
		const candidate = { x: a.x + t * d.x, y: a.y + t * d.y };
		const distance = Math.hypot(candidate.x - point.x, candidate.y - point.y);
		if (distance < best) {
			best = distance;
			nearest = candidate;
		}
	}
	return nearest;
}

/** Stop an edit at the last accepted shape along its path. */
export function clampShape<T extends readonly Point[]>(from: T, to: T, accepts: (shape: T) => boolean): T {
	if (accepts(to)) return to;
	if (from.length !== to.length || !accepts(from)) return from;
	let [lo, hi] = [0, 1];
	let kept = from;
	for (let i = 0; i < 24; i++) {
		const t = (lo + hi) / 2;
		const candidate = from.map((p, j) => ({ x: p.x + t * (to[j].x - p.x), y: p.y + t * (to[j].y - p.y) })) as unknown as T;
		if (accepts(candidate)) {
			kept = candidate;
			lo = t;
		} else hi = t;
	}
	return kept;
}

export function clampPolygon<T extends readonly Point[]>(outline: readonly Point[] | null, from: T, to: T): T {
	return outline ? clampShape(from, to, (shape) => containsPolygon(outline, shape)) : to;
}
