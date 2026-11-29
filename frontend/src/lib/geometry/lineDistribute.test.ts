import { describe, expect, it } from 'vitest';
import type { Point } from './grid';
import { distributePoints } from './lineDistribute';

const p = (x: number, y: number): Point => ({ x, y });
const START = p(100, 200);
const END = p(500, -200);

describe('distributePoints', () => {
	it.each<[number, Point[]]>([
		[1, [p(300, 0)]],
		[2, [START, END]],
		[3, [START, p(300, 0), END]],
		[5, [START, p(200, 100), p(300, 0), p(400, -100), END]]
	])('n=%i', (n, expected) => {
		expect(distributePoints(START, END, n)).toEqual(expected);
	});

	it('hits both endpoints exactly even when the coordinates are not float-friendly', () => {
		const a = p(0.1, 0.7);
		const b = p(0.3, 0.1);
		const points = distributePoints(a, b, 7);
		expect(points[0]).toEqual(a);
		expect(points[6]).toEqual(b);
	});

	it('spaces a large n evenly, endpoints included', () => {
		const n = 1001;
		const points = distributePoints(p(-500, 0), p(500, 2000), n);
		expect(points).toHaveLength(n);
		expect(points[0]).toEqual(p(-500, 0));
		expect(points[n - 1]).toEqual(p(500, 2000));
		points.forEach((point, i) => {
			expect(point.x).toBeCloseTo(-500 + i, 9);
			expect(point.y).toBeCloseTo(2 * i, 9);
		});
	});

	it('works on a zero-length line', () => {
		expect(distributePoints(START, START, 3)).toEqual([START, START, START]);
		expect(distributePoints(START, START, 1)).toEqual([START]);
	});

	it('returns fresh points and leaves the inputs alone', () => {
		const a = Object.freeze(p(0, 0));
		const b = Object.freeze(p(100, 0));
		const points = distributePoints(a, b, 2);
		expect(points[0]).not.toBe(a);
		expect(points[1]).not.toBe(b);
	});

	it.each([0, -1, -100, 2.5, 0.5, NaN, Infinity, -Infinity])('throws a RangeError for n=%s', (n) => {
		expect(() => distributePoints(START, END, n)).toThrow(RangeError);
		expect(() => distributePoints(START, END, n)).toThrow(`n must be a positive integer, got ${n}`);
	});
});
