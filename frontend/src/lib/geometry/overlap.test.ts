import { describe, expect, it } from 'vitest';
import type { Point } from './grid';
import { overlaps } from './overlap';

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

	it('two lone points never overlap: with no side, no axis is ever tested', () => {
		expect(overlaps([p(0, 0)], [p(500, 500)])).toBe(false);
		expect(overlaps([p(0, 0)], [p(0, 0)])).toBe(false);
	});
});
