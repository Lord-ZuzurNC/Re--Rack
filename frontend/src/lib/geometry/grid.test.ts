import { describe, expect, it } from 'vitest';
import { GRID_SIZE_MM, snapAll, snapToGrid } from './grid';

describe('snapToGrid', () => {
	it('uses a 100 mm grid', () => {
		expect(GRID_SIZE_MM).toBe(100);
	});

	it.each([
		[{ x: 0, y: 0 }, { x: 0, y: 0 }],
		[{ x: 300, y: -700 }, { x: 300, y: -700 }],
		[{ x: 49, y: 51 }, { x: 0, y: 100 }],
		[{ x: 149.9, y: 150.1 }, { x: 100, y: 200 }],
		[{ x: 50, y: 150 }, { x: 100, y: 200 }],
		[{ x: -50, y: -150 }, { x: 0, y: -100 }],
		[{ x: -51, y: -249 }, { x: -100, y: -200 }],
		[{ x: 1234567, y: -7654321 }, { x: 1234600, y: -7654300 }]
	])('snaps %o to %o', (input, expected) => {
		expect(snapToGrid(input)).toEqual(expected);
	});

	it('never returns negative zero', () => {
		const snapped = snapToGrid({ x: -1, y: -50 });
		expect(Object.is(snapped.x, 0)).toBe(true);
		expect(Object.is(snapped.y, 0)).toBe(true);
	});

	it('does not mutate its input', () => {
		const input = Object.freeze({ x: 149, y: 151 });
		expect(snapToGrid(input)).toEqual({ x: 100, y: 200 });
		expect(input).toEqual({ x: 149, y: 151 });
	});
});

describe('snapAll', () => {
	it('snaps every point, keeping order and length', () => {
		const quad = [{ x: 49, y: 51 }, { x: 160, y: -40 }, { x: 0, y: 0 }, { x: -151, y: 250 }] as const;
		expect(snapAll(quad)).toEqual([{ x: 0, y: 100 }, { x: 200, y: 0 }, { x: 0, y: 0 }, { x: -200, y: 300 }]);
	});

	it('returns a new array and leaves its input alone', () => {
		const input = [Object.freeze({ x: 149, y: 151 })];
		const out = snapAll(input);
		expect(out).not.toBe(input);
		expect(input).toEqual([{ x: 149, y: 151 }]);
	});
});
