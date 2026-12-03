import { describe, expect, it } from 'vitest';
import { gridLines, scrollBy, viewOf } from './viewport';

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

describe('gridLines', () => {
	it('spans the view, verticals first, both edges included', () => {
		expect(gridLines({ x0: 100, y0: 200, x1: 300, y1: 300 })).toEqual([
			[100, 200, 100, 300],
			[200, 200, 200, 300],
			[300, 200, 300, 300],
			[100, 200, 300, 200],
			[100, 300, 300, 300]
		]);
	});
	it('starts at the first grid line inside a view that begins between two', () => {
		expect(gridLines({ x0: -250, y0: 130, x1: -90, y1: 250 })).toEqual([
			[-200, 130, -200, 250],
			[-100, 130, -100, 250],
			[-250, 200, -90, 200]
		]);
	});
	it('takes another step', () => {
		expect(gridLines({ x0: 10, y0: 10, x1: 110, y1: 60 }, 50)).toEqual([
			[50, 10, 50, 60],
			[100, 10, 100, 60],
			[10, 50, 110, 50]
		]);
	});
	it('has no line in a view between two grid lines', () => {
		expect(gridLines({ x0: 10, y0: 10, x1: 90, y1: 90 })).toEqual([]);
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
