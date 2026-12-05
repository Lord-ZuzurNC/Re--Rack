import { describe, expect, it } from 'vitest';
import { gridPoints, isPan, scrollBy, viewOf } from './viewport';

describe('viewOf', () => {
	it('is the stage in mm when the origin is its corner', () => {
		expect(viewOf({ x: 0, y: 0 }, 1200, 700, 0.1)).toEqual({ x0: 0, y0: 0, x1: 12000, y1: 7000 });
	});
	it('starts before the origin by the pan, and ends that much sooner', () => {
		expect(viewOf({ x: 20, y: 100 }, 1000, 500, 0.1)).toEqual({ x0: -200, y0: -1000, x1: 9800, y1: 4000 });
	});
	it('a scrolled plan (negative pan) starts past the origin', () => {
		expect(viewOf({ x: -50, y: -30 }, 100, 60, 0.5)).toEqual({ x0: 100, y0: 60, x1: 300, y1: 180 });
	});
});

describe('gridPoints', () => {
	it('is every grid intersection in the view, row by row, edges included', () => {
		expect(gridPoints({ x0: 100, y0: 200, x1: 300, y1: 300 })).toEqual([
			{ x: 100, y: 200 },
			{ x: 200, y: 200 },
			{ x: 300, y: 200 },
			{ x: 100, y: 300 },
			{ x: 200, y: 300 },
			{ x: 300, y: 300 }
		]);
	});
	it('starts at the first grid line inside a view that begins between two', () => {
		expect(gridPoints({ x0: -250, y0: 130, x1: -90, y1: 250 })).toEqual([
			{ x: -200, y: 200 },
			{ x: -100, y: 200 }
		]);
	});
	it('takes another step', () => {
		expect(gridPoints({ x0: 10, y0: 10, x1: 110, y1: 60 }, 50)).toEqual([
			{ x: 50, y: 50 },
			{ x: 100, y: 50 }
		]);
	});
	it('has no point in a view between two grid lines', () => {
		expect(gridPoints({ x0: 10, y0: 10, x1: 90, y1: 90 })).toEqual([]);
		expect(gridPoints({ x0: 10, y0: 0, x1: 90, y1: 300 })).toEqual([]);
		expect(gridPoints({ x0: 0, y0: 10, x1: 300, y1: 90 })).toEqual([]);
	});
});

describe('scrollBy', () => {
	it('adds the delta', () => {
		expect(scrollBy({ x: 10, y: 20 }, 5, -8)).toEqual({ x: 15, y: 12 });
	});
	it('goes back past the start, up and left, on each axis', () => {
		expect(scrollBy({ x: 10, y: 20 }, -30, 4)).toEqual({ x: -20, y: 24 });
		expect(scrollBy({ x: 10, y: 20 }, 4, -30)).toEqual({ x: 14, y: -10 });
		expect(scrollBy({ x: -500, y: -40 }, -100, -60)).toEqual({ x: -600, y: -100 });
	});
});

describe('isPan', () => {
	it('is a click up to 3 px of travel, either way', () => {
		expect(isPan(0, 0)).toBe(false);
		expect(isPan(3, 0)).toBe(false);
		expect(isPan(0, -3)).toBe(false);
		expect(isPan(2, 2)).toBe(false);
	});
	it('pans past 3 px, on either axis or both', () => {
		expect(isPan(3.1, 0)).toBe(true);
		expect(isPan(0, -4)).toBe(true);
		expect(isPan(-3, 3)).toBe(true);
	});
});
