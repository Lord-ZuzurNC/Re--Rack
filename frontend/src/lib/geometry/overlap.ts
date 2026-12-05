import type { Point } from './grid';

/**
 * The room kept around a rack-space and a power-socket (DESIGN §6, No overlap), in mm:
 * 2 px at the editor's 100% zoom (0.1 px/mm), so two of them end up twice this far apart.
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
 * Exact for convex shapes. A concave one (a notched or L-shaped polygon, after corners are
 * added and dragged in) is cut into convex pieces first (convexPieces) and tested piece
 * against piece: two shapes come closer than `gap` exactly when some pair of their pieces
 * does, so a shape tucked into a notch is measured against the notch's real sides.
 */
export function closerThan(a: readonly Point[], b: readonly Point[], gap: number): boolean {
	const piecesB = convexPieces(b);
	return convexPieces(a).some((pa) => piecesB.some((pb) => convexCloserThan(pa, pb, gap)));
}

function convexCloserThan(a: readonly Point[], b: readonly Point[], gap: number): boolean {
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

/** Twice the signed area of triangle o, a, b: its sign is the way a turns to b around o. */
const cross = (o: Point, a: Point, b: Point) => (a.x - o.x) * (b.y - o.y) - (a.y - o.y) * (b.x - o.x);

/**
 * `poly` cut into convex pieces whose union is it: itself when already convex (no corner
 * turns the other way, the common rectangle included, as is a line or a lone point), else
 * triangles by ear clipping. A repeated corner is dropped first (it would hide a turn).
 * A self-crossing or self-touching outline (a corner free-dragged across a side) has no
 * proper inside to cut, so it stays one piece, tested as its convex hull as before.
 * ponytail: two sides lying along each other on one line are not caught as touching; a
 * shape folded flat onto itself has no area there anyway.
 */
export function convexPieces(poly: readonly Point[]): (readonly Point[])[] {
	const pts = poly.filter((p, i) => p.x !== poly.at(i - 1)!.x || p.y !== poly.at(i - 1)!.y);
	const n = pts.length;
	const turns = pts.map((p, i) => Math.sign(cross(pts.at(i - 1)!, p, pts[(i + 1) % n])));
	if (!turns.includes(1) || !turns.includes(-1)) return [poly];
	const sides = pts.map((p, i) => [p, pts[(i + 1) % n]] as const);
	// Each side against every later one but its neighbours (side 0's last neighbour is n - 1).
	if (sides.some(([a, b], i) => sides.slice(i + 2, i ? n : n - 1).some(([c, d]) => meet(a, b, c, d)))) return [poly];
	const sense = Math.sign(pts.reduce((s, p, i) => s + cross(pts[0], p, pts[(i + 1) % n]), 0));
	const pieces: Point[][] = [];
	const rest = [...pts];
	// An ear: a corner turning the outline's way whose triangle holds no other corner, not
	// even on its edge (the notch's own corner sits on the diagonal across an L).
	while (rest.length > 3) {
		const ear = (i: number) => [rest.at(i - 1)!, rest[i], rest[(i + 1) % rest.length]];
		const i = rest.findIndex((_, i) => {
			const [a, b, c] = ear(i);
			const blocks = (p: Point) => ![a, b, c].includes(p) && [cross(a, b, p), cross(b, c, p), cross(c, a, p)].every((s) => Math.sign(s) !== -sense);
			return Math.sign(cross(a, b, c)) === sense && !rest.some(blocks);
		});
		pieces.push(ear(i));
		rest.splice(i, 1);
	}
	return [...pieces, rest];
}

/**
 * True when sides a-b and c-d share a point, unless they lie on one line (c and d both on
 * a-b's line, so a and b on c-d's too).
 */
function meet(a: Point, b: Point, c: Point, d: Point): boolean {
	const [s1, s2, s3, s4] = [cross(a, b, c), cross(a, b, d), cross(c, d, a), cross(c, d, b)];
	return Boolean(s1 || s2) && s1 * s2 <= 0 && s3 * s4 <= 0;
}

function span(poly: readonly Point[], n: Point): [number, number] {
	const d = poly.map((p) => p.x * n.x + p.y * n.y);
	return [Math.min(...d), Math.max(...d)];
}
