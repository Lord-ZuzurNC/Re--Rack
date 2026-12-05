import { describe, expect, it } from 'vitest';
import type { Point } from './grid';
import { closerThan, convexPieces, overlaps } from './overlap';

const p = (x: number, y: number): Point => ({ x, y });
const rect = (x: number, y: number, w: number, h: number) => [p(x, y), p(x + w, y), p(x + w, y + h), p(x, y + h)];
// A 2 m square stock-area with its bottom-right quarter notched out (corners added on two
// sides, then the corner between them dragged in): the reported shape.
const ell = [p(0, 0), p(2000, 0), p(2000, 1000), p(1000, 1000), p(1000, 2000), p(0, 2000)];
const area = (poly: readonly Point[]) => Math.abs(poly.reduce((s, a, i) => {
	const b = poly[(i + 1) % poly.length];
	return s + a.x * b.y - a.y * b.x;
}, 0)) / 2;

describe('overlaps', () => {
	it.each([
		['crossing corners', rect(0, 0, 100, 100), rect(50, 50, 100, 100)],
		['one inside the other', rect(0, 0, 100, 100), rect(20, 20, 10, 10)],
		['the same shape', rect(0, 0, 100, 100), rect(0, 0, 100, 100)],
		['flush on one side, half covered', rect(0, 0, 100, 100), rect(0, 0, 100, 50)],
		['a cross, no corner inside the other', rect(40, 0, 20, 100), rect(0, 40, 100, 20)],
		['a slanted quad poking in', rect(0, 0, 100, 100), [p(90, 50), p(200, 0), p(250, 100), p(150, 150)]]
	])('true for %s', (_, a, b) => {
		expect(overlaps(a, b)).toBe(true);
		expect(overlaps(b, a)).toBe(true);
	});

	it.each([
		['apart', rect(0, 0, 100, 100), rect(200, 0, 100, 100)],
		['sharing a side (wall to wall)', rect(0, 0, 100, 100), rect(100, 0, 100, 100)],
		['touching at one corner', rect(0, 0, 100, 100), rect(100, 100, 100, 100)],
		['diagonal neighbours apart along a slanted axis', [p(0, 0), p(100, 0), p(0, 100), p(0, 50)], rect(60, 60, 100, 100)],
		['side by side, away from the origin', rect(1000, 1000, 100, 100), rect(1200, 1000, 100, 100)],
		['one above the other, away from the origin', rect(1000, 1000, 100, 100), rect(1000, 1200, 100, 100)],
		// Wound opposite ways, the shared side is the only separating axis and it appears
		// with a single normal direction, so the touching ends must count as apart.
		['triangles sharing their slanted side, wound opposite ways', [p(0, 0), p(100, 0), p(0, 100)], [p(100, 0), p(0, 100), p(100, 100)]]
	])('false for %s', (_, a, b) => {
		expect(overlaps(a, b)).toBe(false);
		expect(overlaps(b, a)).toBe(false);
	});

	it('skips a zero-length side instead of reading it as a separating axis', () => {
		expect(overlaps([p(0, 0), p(0, 0), p(100, 0), p(0, 100)], rect(10, 10, 20, 20))).toBe(true);
	});

	it('an empty polygon overlaps nothing', () => {
		expect(overlaps([], rect(0, 0, 100, 100))).toBe(false);
		expect(overlaps([], [])).toBe(false);
		// A lone point has no side, so no axis is ever tested.
		expect(overlaps([], [p(0, 0)])).toBe(false);
		expect(overlaps([p(0, 0)], [])).toBe(false);
	});

	it('two lone points never overlap, even at the same place: a point has no area', () => {
		expect(overlaps([p(0, 0)], [p(500, 500)])).toBe(false);
		expect(overlaps([p(0, 0)], [p(0, 0)])).toBe(false);
	});
});

describe('closerThan', () => {
	it.each([
		['overlapping', rect(0, 0, 100, 100), rect(50, 50, 100, 100)],
		['touching', rect(0, 0, 100, 100), rect(100, 0, 100, 100)],
		['side by side, 1 mm short of the gap', rect(0, 0, 100, 100), rect(139, 0, 100, 100)],
		['one above the other, 1 mm short', rect(0, 0, 100, 100), rect(0, 139, 100, 100)],
		['30 mm apart on each axis, corner to corner (the margin is square at corners)', rect(0, 0, 100, 100), rect(130, 130, 100, 100)],
		['a point 20 mm from a side', rect(0, 0, 100, 100), [p(120, 50)]],
		['a point inside', rect(0, 0, 100, 100), [p(50, 50)]],
		['two points at the same place', [p(0, 0)], [p(0, 0)]],
		['two points 30 mm apart', [p(0, 0)], [p(30, 0)]],
		['a slanted side 1 mm short', [p(0, 100), p(100, 0), p(200, 100), p(100, 200)], rect(150 + 39 / Math.SQRT2, 150 + 39 / Math.SQRT2, 100, 100)]
	])('true for %s, at a 40 mm gap', (_, a, b) => {
		expect(closerThan(a, b, 40)).toBe(true);
		expect(closerThan(b, a, 40)).toBe(true);
	});

	it.each([
		['side by side, exactly the gap apart', rect(0, 0, 100, 100), rect(140, 0, 100, 100)],
		['one above the other, exactly the gap apart', rect(0, 0, 100, 100), rect(0, 140, 100, 100)],
		['far apart', rect(0, 0, 100, 100), rect(1000, 1000, 100, 100)],
		['a point 40 mm from a side', rect(0, 0, 100, 100), [p(140, 50)]],
		['two points 40 mm apart across', [p(0, 0)], [p(40, 0)]],
		['two points 40 mm apart down', [p(0, 0)], [p(0, 40)]],
		['a slanted side 1 mm past the gap', [p(0, 100), p(100, 0), p(200, 100), p(100, 200)], rect(150 + 41 / Math.SQRT2, 150 + 41 / Math.SQRT2, 100, 100)]
	])('false for %s, at a 40 mm gap', (_, a, b) => {
		expect(closerThan(a, b, 40)).toBe(false);
		expect(closerThan(b, a, 40)).toBe(false);
	});

	it('at a gap of 0 is overlaps: touching is apart, sharing area is not', () => {
		expect(closerThan(rect(0, 0, 100, 100), rect(100, 0, 100, 100), 0)).toBe(false);
		expect(closerThan(rect(0, 0, 100, 100), rect(99, 0, 100, 100), 0)).toBe(true);
	});

	it('an empty polygon is never close', () => {
		expect(closerThan([], rect(0, 0, 100, 100), 40)).toBe(false);
		expect(closerThan([], [], 40)).toBe(false);
	});
});

describe('a concave shape (the notch is empty)', () => {
	it('a room in the notch of an L-shaped stock-area does not overlap it (it read as the hull)', () => {
		const room = rect(1200, 1200, 500, 500);
		expect(overlaps(ell, room)).toBe(false);
		expect(overlaps(room, ell)).toBe(false);
		expect(overlaps([...ell].reverse(), room)).toBe(false);
	});

	it('a room poking into either arm still overlaps', () => {
		expect(overlaps(ell, rect(1500, 900, 300, 300))).toBe(true);
		expect(overlaps(ell, rect(900, 1500, 300, 300))).toBe(true);
	});

	it('the margin is measured from the notch sides', () => {
		expect(closerThan(ell, rect(1030, 1030, 500, 500), 40)).toBe(true);
		expect(closerThan(ell, rect(1040, 1040, 500, 500), 40)).toBe(false);
		expect(closerThan(rect(1040, 1040, 500, 500), [...ell].reverse(), 40)).toBe(false);
	});

	it('two L-shapes notch to notch, their hulls crossing, do not overlap', () => {
		const flipped = ell.map((q) => p(3000 - q.x, 3000 - q.y));
		expect(overlaps(ell, flipped)).toBe(false);
		expect(overlaps(ell, flipped.map((q) => p(q.x - 1, q.y - 1)))).toBe(true);
	});
});

describe('convexPieces', () => {
	it.each([
		['a rectangle', rect(0, 0, 100, 100)],
		['a corner added mid-side', [p(0, 0), p(50, 0), p(100, 0), p(100, 100), p(0, 100)]],
		['a triangle', [p(0, 0), p(100, 0), p(0, 100)]],
		['a line', [p(0, 0), p(100, 0)]],
		['a lone point', [p(0, 0)]],
		['nothing', []],
		['a crossed quad (a corner dragged over the far side)', [p(0, 0), p(100, 0), p(0, 100), p(100, 100)]],
		['a notch cut down onto the far side', [p(0, 0), p(200, 0), p(200, 200), p(120, 200), p(100, 0), p(80, 200), p(0, 200)]],
		['a crossed quad, the other way round', [p(0, 0), p(0, 100), p(100, 0), p(100, 100)]],
		['a side folded back onto the next but one', [p(0, 0), p(200, 0), p(100, 0), p(100, 100), p(0, 100)]],
		['a side folded back onto the next but one, the other way round', [p(0, 100), p(100, 100), p(100, 0), p(200, 0), p(0, 0)]],
		['a side folded back over the corner it started from', [p(100, -100), p(100, 0), p(200, 0), p(0, 0), p(0, -100)]],
		['the last side folded back onto the first', [p(0, 0), p(200, 0), p(200, 100), p(100, 100), p(100, 0)]],
		['the last side folded back onto the first, the other way round', [p(100, 0), p(100, 100), p(200, 100), p(200, 0), p(0, 0)]],
		['an outline that touches itself at a corner', [p(0, 0), p(100, 0), p(50, 50), p(100, 100), p(0, 100), p(50, 50)]]
	])('leaves %s as one piece', (_, poly) => {
		expect(convexPieces(poly)).toEqual([poly]);
	});

	it('cuts an L into triangles covering it, either way round and from any corner', () => {
		const notchFirst = [...ell.slice(3), ...ell.slice(0, 3)];
		for (const poly of [ell, [...ell].reverse(), notchFirst, [...notchFirst].reverse()]) {
			const pieces = convexPieces(poly);
			expect(pieces).toHaveLength(4);
			for (const t of pieces) {
				expect(t).toHaveLength(3);
				for (const q of t) expect(poly).toContainEqual(q);
			}
			expect(pieces.reduce((s, t) => s + area(t), 0)).toBe(area(poly));
		}
	});

	it('keeps a corner left mid-side out of the ears', () => {
		const mid = [...ell.slice(0, 5), p(500, 2000), ell[5]];
		for (const poly of [mid, [...mid.slice(5), ...mid.slice(0, 5)]]) {
			const pieces = convexPieces(poly);
			expect(pieces).toHaveLength(5);
			expect(pieces.slice(0, -1).every((t) => area(t) > 0)).toBe(true);
			expect(pieces.reduce((s, t) => s + area(t), 0)).toBe(area(poly));
		}
	});

	it('cuts a U whose arms end on one line', () => {
		const u = [p(0, 0), p(300, 0), p(300, 200), p(200, 200), p(200, 100), p(100, 100), p(100, 200), p(0, 200)];
		const pieces = convexPieces(u);
		expect(pieces).toHaveLength(6);
		expect(pieces.reduce((s, t) => s + area(t), 0)).toBe(area(u));
		expect(overlaps(u, rect(120, 120, 60, 80))).toBe(false);
	});

	it('drops a repeated corner before cutting', () => {
		const poly = [ell[0], ...ell.slice(1, 3), ell[3], ell[3], ...ell.slice(4)];
		expect(convexPieces(poly)).toEqual(convexPieces(ell));
	});
});
