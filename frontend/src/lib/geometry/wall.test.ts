import { describe, expect, it } from 'vitest';
import type { Point } from './grid';
import { addPoint, closesLoop, CLOSE_RADIUS_MM, isClosed, validatePlan } from './wall';

const p = (x: number, y: number): Point => ({ x, y });

describe('addPoint', () => {
	it('adds the first point to an empty plan, snapped', () => {
		expect(addPoint([], p(149, 251))).toEqual([p(100, 300)]);
	});

	it('appends a snapped point and leaves the input plan untouched', () => {
		const plan = Object.freeze([p(0, 0)]);
		const next = addPoint(plan, p(380, 20));
		expect(next).toEqual([p(0, 0), p(400, 0)]);
		expect(next).not.toBe(plan);
		expect(plan).toEqual([p(0, 0)]);
	});

	it('accepts a diagonal segment', () => {
		expect(addPoint([p(0, 0)], p(300, 200))).toEqual([p(0, 0), p(300, 200)]);
	});

	it.each([
		['same x only', p(100, 200)],
		['same y only', p(200, 100)]
	])('accepts a point sharing one coordinate with the last one (%s)', (_, point) => {
		expect(addPoint([p(100, 100)], point)).toEqual([p(100, 100), point]);
	});

	it.each([
		['exactly the last point', p(400, 0)],
		['snapping onto the last point', p(430, -49)]
	])('rejects a zero-length segment (%s) by returning the same plan', (_, point) => {
		const plan = [p(0, 0), p(400, 0)];
		expect(addPoint(plan, point)).toBe(plan);
	});

	it('allows returning to an earlier, non-consecutive point (closing a loop)', () => {
		const plan = [p(0, 0), p(400, 0), p(400, 300)];
		expect(addPoint(plan, p(10, -10))).toEqual([...plan, p(0, 0)]);
	});

	it.each([
		['NaN x', p(NaN, 0)],
		['NaN y', p(0, NaN)],
		['infinite x', p(Infinity, 0)],
		['infinite y', p(0, -Infinity)]
	])('rejects a point that is not a real position (%s)', (_, point) => {
		const empty: Point[] = [];
		expect(addPoint(empty, point)).toBe(empty);
		const plan = [p(0, 0)];
		expect(addPoint(plan, point)).toBe(plan);
	});
});

describe('validatePlan', () => {
	it('supports exact typed segment coordinates without allowing duplicates or nonfinite points', () => {
		const exact = p(100.5, 200.25);
		expect(validatePlan([p(0, 0), exact], true)).toEqual([]);
		expect(validatePlan([p(0, 0), exact, exact], true)).toEqual(['duplicate consecutive point at index 2']);
		expect(validatePlan([p(NaN, 0), p(0, Infinity)], true)).toEqual(['point 0 must be finite', 'point 1 must be finite']);
	});

	it.each<[string, Point[], string[]]>([
		['empty plan', [], ['fewer than 2 points']],
		['single-point plan', [p(100, 100)], ['fewer than 2 points']],
		['two-point plan', [p(0, 0), p(100, 0)], []],
		['diagonal segments', [p(0, 0), p(300, 200), p(-100, 500)], []],
		['closed loop', [p(0, 0), p(400, 0), p(400, 300), p(0, 0)], []],
		['same x, different y', [p(0, 0), p(0, 100)], []],
		[
			'duplicate consecutive point',
			[p(0, 0), p(100, 0), p(100, 0), p(200, 0)],
			['duplicate consecutive point at index 2']
		],
		[
			'two separate duplicates',
			[p(0, 0), p(0, 0), p(100, 0), p(100, 0)],
			['duplicate consecutive point at index 1', 'duplicate consecutive point at index 3']
		],
		['x off the grid', [p(0, 0), p(150, 0)], ['point 1 is not on the grid']],
		['y off the grid', [p(0, 30), p(100, 0)], ['point 0 is not on the grid']],
		['NaN coordinate', [p(0, 0), p(NaN, 0)], ['point 1 is not on the grid']],
		['infinite coordinate', [p(0, 0), p(0, Infinity)], ['point 1 is not on the grid']],
		[
			'several problems at once, in point order',
			[p(50, 0), p(50, 0)],
			[
				'point 0 is not on the grid',
				'point 1 is not on the grid',
				'duplicate consecutive point at index 1'
			]
		],
		[
			'single off-grid point',
			[p(1, 1)],
			['fewer than 2 points', 'point 0 is not on the grid']
		]
	])('%s', (_, plan, expected) => {
		expect(validatePlan(plan)).toEqual(expected);
	});

	it('accepts every plan built through addPoint', () => {
		const raws = [p(12, 7), p(12, 7), p(390, 110), p(NaN, 0), p(410, 90), p(-260, 540)];
		const plan = raws.reduce(addPoint, [] as readonly Point[]);
		expect(plan).toEqual([p(0, 0), p(400, 100), p(-300, 500)]);
		expect(validatePlan(plan)).toEqual([]);
	});
});

describe('isClosed', () => {
	it.each([
		['empty', [], false],
		['open', [p(0, 0), p(100, 0), p(100, 100)], false],
		['back on the first point', [p(0, 0), p(100, 0), p(100, 100), p(0, 0)], true],
		['a back-and-forth line is not a loop', [p(0, 0), p(100, 0), p(0, 0)], false]
	])('%s', (_, plan, want) => {
		expect(isClosed(plan)).toBe(want);
	});
});

describe('closesLoop', () => {
	const tri = [p(0, 0), p(1000, 0), p(1000, 1000)];
	it('closes a 3-point plan clicked on or near its first point', () => {
		expect(closesLoop(tri, p(0, 0))).toBe(true);
		expect(closesLoop(tri, p(140, 140))).toBe(true);
	});
	it('does not close when the click is further than CLOSE_RADIUS_MM', () => {
		expect(closesLoop(tri, p(CLOSE_RADIUS_MM + 1, 0))).toBe(false);
	});
	it('measures from the first point wherever it is, CLOSE_RADIUS_MM included', () => {
		const away = [p(1000, 1000), p(2000, 1000), p(2000, 2000)];
		// 3-4-5 triangle: exactly CLOSE_RADIUS_MM from the first point, off both axes.
		expect(closesLoop(away, p(1000 + 0.6 * CLOSE_RADIUS_MM, 1000 + 0.8 * CLOSE_RADIUS_MM))).toBe(true);
	});
	it('needs 3 points, and an open plan', () => {
		expect(closesLoop([p(0, 0), p(1000, 0)], p(0, 0))).toBe(false);
		expect(closesLoop([...tri, p(0, 0)], p(0, 0))).toBe(false);
	});
});
