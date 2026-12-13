import { describe, expect, it } from 'vitest';
import { clampPolygon, clampPolygonPoint, clampShape, containsPoint, containsPolygon, wallOutline } from './polygon';

const p = (x: number, y: number) => ({ x, y });
const triangle = [p(0, 0), p(10, 0), p(0, 10), p(0, 0)];
const narrowNotch = [p(0, 0), p(10, 0), p(10, 10), p(3, 10), p(3, 3), p(2, 3), p(2, 10), p(0, 10)];
const notch = [p(0, 0), p(10, 0), p(10, 10), p(7, 10), p(7, 3), p(3, 3), p(3, 10), p(0, 10)];
const rect = (x: number, y: number, w: number, h: number) => [p(x, y), p(x + w, y), p(x + w, y + h), p(x, y + h)];

describe('polygon containment', () => {
	it('includes boundaries and excludes points beyond an angled wall', () => {
		expect(containsPoint(triangle, p(0, 0))).toBe(true);
		expect(containsPoint(triangle, p(10, 0))).toBe(true);
		expect(containsPoint(triangle, p(5, 5))).toBe(true);
		expect(containsPoint(triangle, p(5, 5.01))).toBe(false);
		expect(containsPoint(triangle, p(0, 11))).toBe(false);
		expect(containsPolygon(triangle, rect(1, 1, 4, 4))).toBe(true);
		expect(containsPolygon(triangle, rect(1, 1, 5, 5))).toBe(false);
	});

	it('detects an edge crossing a concavity even when every vertex is inside', () => {
		const crosses = rect(1, 1, 8, 4);
		expect(crosses.every((point) => containsPoint(notch, point))).toBe(true);
		expect(containsPolygon(notch, crosses)).toBe(false);
		expect(containsPolygon(notch, rect(1, 1, 8, 2))).toBe(true);
		expect(containsPolygon(notch, rect(7, 3, 3, 7))).toBe(true);
		expect(containsPolygon(notch, [p(1, 8), p(9, 8)])).toBe(false);
		expect(containsPolygon(notch, [p(8, 8)])).toBe(true);
	});

	it('clamps a drag to the angled edge without deforming a translation', () => {
		const from = rect(0, 0, 2, 2);
		const to = rect(6, 6, 2, 2);
		const clamped = clampPolygon(triangle, from, to);
		expect(clamped[0].x).toBeCloseTo(3);
		expect(clamped[0].y).toBeCloseTo(3);
		expect(clamped[2].x - clamped[0].x).toBeCloseTo(2);
		expect(containsPolygon(triangle, clamped)).toBe(true);
		expect(clampPolygon(triangle, from, rect(1, 1, 2, 2))[0]).toEqual(p(1, 1));
		expect(clampPolygon(null, from, to)).toBe(to);
		expect(clampPolygon(triangle, to, rect(7, 7, 2, 2))).toBe(to);
		expect(clampPolygon(triangle, from, [p(20, 20)])).toBe(from);
	});

	it('uses the legacy diagonal box for two points and no footprint for a flat line', () => {
		expect(wallOutline([p(0, 0), p(10, 10)])).toEqual(rect(0, 0, 10, 10));
		expect(wallOutline(triangle)).toBe(triangle);
		expect(wallOutline([p(0, 0), p(10, 0)])).toBeNull();
		expect(wallOutline([p(0, 0), p(5, 5), p(10, 10)])).toBeNull();
	});
});

it('projects snapped points to the nearest polygon edge or corner', () => {
	expect(clampPolygonPoint(triangle, p(6, 6))).toEqual(p(5, 5));
	expect(clampPolygonPoint(triangle, p(-2, -3))).toEqual(p(0, 0));
	expect(clampPolygonPoint(notch, p(4, 9))).toEqual(p(3, 9));
	const inside = p(1, 1);
	expect(clampPolygonPoint(triangle, inside)).toBe(inside);
	expect(clampPolygonPoint(null, inside)).toBe(inside);
	expect(clampPolygonPoint([], inside)).toBe(inside);
});

it('includes horizontal and vertical edges, vertices, and the exact boundary tolerance', () => {
	const unit = rect(0, 0, 1, 1);
	expect(containsPoint(unit, p(0.5, 0))).toBe(true);
	expect(containsPoint(unit, p(0, 0.5))).toBe(true);
	expect(containsPoint(unit, p(1, 1))).toBe(true);
	expect(containsPoint(unit, p(-1e-7, 0.5))).toBe(true);
	expect(containsPoint(rect(-1, 0, 1, 1), p(1e-7, 0.5))).toBe(true);
	expect(containsPoint(unit, p(-2e-7, 0.5))).toBe(false);
});

it('counts ray crossings at an angled wall in either winding', () => {
	const angled = [p(2, 2), p(12, 2), p(2, 12)];
	expect(containsPoint(angled, p(9, 4))).toBe(true);
	expect(containsPoint(angled, p(4, 11))).toBe(false);
	expect(containsPoint([angled[2], angled[1], angled[0]], p(4, 11))).toBe(false);
});

it('requires a strict ray crossing after the edge tolerance check', () => {
	const angled = [p(1e9, 3), p(3, 30), p(0, 0)];
	// The ray intersection rounds to this x, but the cross product exceeds the edge tolerance.
	expect(containsPoint(angled, p(990000000.03, 3.27))).toBe(false);
});

it('does not count a ray intersection that overflows to NaN', () => {
	const outline = [p(1, -1e308), p(2, 1e308), p(0, 0)];
	expect(containsPoint(outline, p(3, 9e307))).toBe(false);
});

it('rejects a shape with one outside vertex even when all sampled intervals pass', () => {
	const outline = rect(0, 0, 10, 10);
	const shape = [p(5, 1), p(5, -1.5e-8)];
	expect(shape.map((point) => containsPoint(outline, point))).toEqual([true, false]);
	expect(containsPolygon(outline, shape)).toBe(false);
});

it('checks the interval between crossings of an off-center notch', () => {
	const shape = rect(1, 1, 8, 7);
	expect(shape.every((point) => containsPoint(narrowNotch, point))).toBe(true);
	expect(containsPoint(narrowNotch, p(5, 8))).toBe(true);
	expect(containsPolygon(narrowNotch, shape)).toBe(false);
});

it('checks the interval from a boundary endpoint to the next crossing', () => {
	const shape = [p(2, 8), p(9, 8), p(9, 1), p(1, 1), p(1, 8)];
	expect(shape.every((point) => containsPoint(narrowNotch, point))).toBe(true);
	expect(containsPolygon(narrowNotch, shape)).toBe(false);
	expect(containsPolygon(notch, [p(3, 8), p(9, 8)])).toBe(false);
});

it('allows endpoint contacts and parallel edges along or inside the outline', () => {
	expect(containsPolygon(notch, [p(0, 0), p(1, 1)])).toBe(true);
	expect(containsPolygon(notch, rect(7, 4, 3, 2))).toBe(true);
});

it('uses the supplied endpoint when interpolation at t = 1 loses precision', () => {
	const outline = [p(1, 0), p(1e17, 0), p(1e17, 2), p(1, 2)];
	expect(containsPolygon(outline, [p(1e17, 1), p(1, 1)])).toBe(true);
});

it('requires a wall cross product strictly above the tolerance', () => {
	expect(wallOutline([p(0, 0), p(1, 0), p(0, 1e-7)])).toBeNull();
});

it('keeps the first wall when two edges are equally close', () => {
	expect(clampPolygonPoint(notch, p(5, 9))).toEqual(p(7, 9));
});

it('skips edges whose squared length underflows to zero', () => {
	const first = p(0, 0);
	expect(clampPolygonPoint([first, p(1e-170, 0)], p(1e155, 0))).toBe(first);
});

it('keeps the last accepted point after 24 bisections', () => {
	expect(clampShape([p(0, 0)], [p(1, 0)], ([point]) => point.x <= 2 / 3))
		.toEqual([p(Math.floor(2 ** 25 / 3) / 2 ** 24, 0)]);
});
