import { describe, expect, it } from 'vitest';
import type { Point } from './grid';
import { closerThan, overlaps } from './overlap';

const p = (x: number, y: number): Point => ({ x, y });
const rect = (x: number, y: number, w: number, h: number) => [p(x, y), p(x + w, y), p(x + w, y + h), p(x, y + h)];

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
