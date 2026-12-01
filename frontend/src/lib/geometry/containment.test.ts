import { describe, expect, it } from 'vitest';
import type { Point } from './grid';
import { bbox, clampCorners, clampMove, clampPoint, type Box } from './containment';

const p = (x: number, y: number): Point => ({ x, y });
const BOX: Box = { minX: 0, minY: 0, maxX: 1000, maxY: 500 };
const rect = (x: number, y: number, w: number, h: number) => [p(x, y), p(x + w, y), p(x + w, y + h), p(x, y + h)];

describe('bbox', () => {
	it('spans every point', () => {
		expect(bbox([p(300, -100), p(-200, 400), p(100, 900)])).toEqual({ minX: -200, minY: -100, maxX: 300, maxY: 900 });
	});
	it.each([
		['no points', []],
		['one point', [p(5, 5)]],
		['a horizontal line', [p(0, 100), p(500, 100)]],
		['a vertical line', [p(100, 0), p(100, 500), p(100, 200)]]
	])('is null for %s (no area)', (_, points) => {
		expect(bbox(points)).toBeNull();
	});
});

describe('clampPoint', () => {
	it.each([
		['inside', p(300, 200), p(300, 200)],
		['on the edge', p(1000, 0), p(1000, 0)],
		['left and above', p(-50, -70), p(0, 0)],
		['right only', p(1300, 200), p(1000, 200)],
		['below only', p(400, 900), p(400, 500)]
	])('%s', (_, point, want) => {
		expect(clampPoint(point, BOX)).toEqual(want);
	});
	it('leaves the point alone with no box, as a copy', () => {
		const point = p(-5, 99999);
		const out = clampPoint(point, null);
		expect(out).toEqual(point);
		expect(out).not.toBe(point);
	});
});

describe('clampCorners', () => {
	it('clamps each corner on its own, reshaping what sticks out', () => {
		expect(clampCorners(rect(800, 300, 400, 400), BOX)).toEqual([p(800, 300), p(1000, 300), p(1000, 500), p(800, 500)]);
	});
});

describe('clampMove', () => {
	it('keeps a shape already inside as it is', () => {
		expect(clampMove(rect(100, 100, 200, 100), BOX)).toEqual(rect(100, 100, 200, 100));
	});
	it.each([
		['past the right and bottom edges', rect(900, 450, 300, 200), rect(700, 300, 300, 200)],
		['past the left and top edges', rect(-150, -20, 300, 200), rect(0, 0, 300, 200)],
		['past the right edge only', rect(800, 100, 300, 200), rect(700, 100, 300, 200)]
	])('slides a shape %s back in without changing its shape', (_, quad, want) => {
		expect(clampMove(quad, BOX)).toEqual(want);
	});
	it('slides a slanted quad as one', () => {
		const quad = [p(-100, 0), p(200, 50), p(150, 300), p(-200, 250)];
		expect(clampMove(quad, BOX)).toEqual([p(100, 0), p(400, 50), p(350, 300), p(0, 250)]);
	});
	it('aligns a shape larger than the box on its top-left edges, then trims it', () => {
		expect(clampMove(rect(300, 300, 1500, 800), BOX)).toEqual(rect(0, 0, 1000, 500));
	});
	it('moves nothing with no box, and never returns its input', () => {
		const quad = rect(-5000, 0, 10, 10);
		const out = clampMove(quad, null);
		expect(out).toEqual(quad);
		expect(out).not.toBe(quad);
	});
});
