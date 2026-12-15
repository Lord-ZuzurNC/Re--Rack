import { describe, expect, it } from 'vitest';
import { floorPoints, MAX_SCALE, MIN_SCALE, SCALE, clampScale, clipped, gridPoints, isPan, pinch, scrollBy, viewOf, zoomAt, fitView } from './viewport';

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

describe('clampScale', () => {
	it('keeps a zoom from 50% to 400%', () => {
		expect([MIN_SCALE, SCALE, MAX_SCALE]).toEqual([0.05, 0.1, 0.4]);
		expect(clampScale(0.2)).toBe(0.2);
		expect(clampScale(MIN_SCALE)).toBe(MIN_SCALE);
		expect(clampScale(MAX_SCALE)).toBe(MAX_SCALE);
	});
	it('stops at either end', () => {
		expect(clampScale(0.01)).toBe(MIN_SCALE);
		expect(clampScale(1)).toBe(MAX_SCALE);
	});
});

describe('zoomAt', () => {
	it('keeps the plan point under the pointer where it was', () => {
		const pan = { x: 16, y: 120 };
		const at = { x: 500, y: 300 };
		const next = zoomAt(pan, 0.1, 0.25, at);
		const before = viewOf(pan, at.x, at.y, 0.1);
		const after = viewOf(next, at.x, at.y, 0.25);
		expect(after.x1).toBeCloseTo(before.x1);
		expect(after.y1).toBeCloseTo(before.y1);
		expect(next.x).toBeCloseTo(-710);
		expect(next.y).toBeCloseTo(-150);
	});
	it('zooming out around the origin leaves the pan alone', () => {
		expect(zoomAt({ x: 40, y: 60 }, 0.2, 0.05, { x: 40, y: 60 })).toEqual({ x: 40, y: 60 });
	});
	it('the same zoom leaves the pan alone, wherever the pointer', () => {
		expect(zoomAt({ x: -30, y: 70 }, 0.1, 0.1, { x: 900, y: 10 })).toEqual({ x: -30, y: 70 });
	});
	it('zooming out pulls the origin toward the pointer, on each axis', () => {
		expect(zoomAt({ x: 0, y: 100 }, 0.2, 0.1, { x: 200, y: 0 })).toEqual({ x: 100, y: 50 });
	});
});

describe('pinch', () => {
	const pan = { x: 16, y: 120 };
	const p = (x: number, y: number) => ({ x, y });
	it('spreading the fingers twice as far zooms twice, around their midpoint', () => {
		const r = pinch(pan, 0.1, [p(100, 300), p(200, 300)], [p(50, 300), p(250, 300)]);
		expect(r.scale).toBeCloseTo(0.2);
		expect(r.pan).toEqual(zoomAt(pan, 0.1, r.scale, p(150, 300)));
	});
	it('measures the spread on both axes', () => {
		expect(pinch(pan, 0.1, [p(0, 0), p(30, 40)], [p(0, 0), p(60, 80)]).scale).toBeCloseTo(0.2);
		expect(pinch(pan, 0.1, [p(0, 0), p(30, 40)], [p(0, 0), p(30, 40)]).scale).toBe(0.1);
		expect(pinch(pan, 0.1, [p(10, 20), p(40, 60)], [p(0, 0), p(60, 80)]).scale).toBeCloseTo(0.2);
	});
	it('both fingers moving together pans by their travel, zoom unchanged', () => {
		expect(pinch(pan, 0.1, [p(100, 300), p(200, 340)], [p(130, 280), p(230, 320)])).toEqual({ pan: { x: 46, y: 100 }, scale: 0.1 });
	});
	it('the midpoint is the mean of both fingers, on each axis', () => {
		const r = pinch(pan, 0.1, [p(100, 200), p(300, 600)], [p(0, 0), p(600, 1200)]);
		expect(r.scale).toBeCloseTo(0.3);
		expect(r.pan.x).toBeCloseTo(zoomAt(pan, 0.1, 0.3, p(200, 400)).x + 100);
		expect(r.pan.y).toBeCloseTo(zoomAt(pan, 0.1, 0.3, p(200, 400)).y + 200);
	});
	it('the zoom stays within its bounds', () => {
		expect(pinch(pan, 0.1, [p(0, 0), p(10, 0)], [p(0, 0), p(1000, 0)]).scale).toBe(MAX_SCALE);
		expect(pinch(pan, 0.1, [p(0, 0), p(1000, 0)], [p(0, 0), p(10, 0)]).scale).toBe(MIN_SCALE);
	});
	it('respects the lower zoom bound made available by Fit', () => {
		const from = [{ x: 0, y: 0 }, { x: 100, y: 0 }] as const;
		const to = [{ x: 0, y: 0 }, { x: 50, y: 0 }] as const;
		expect(pinch({ x: 0, y: 0 }, 0.02, from, to, 0.01).scale).toBe(0.01);
		expect(pinch({ x: 0, y: 0 }, 0.02, from, to, 0.015).scale).toBe(0.015);
	});
	it('fingers starting on one spot leave the zoom alone', () => {
		expect(pinch(pan, 0.1, [p(50, 50), p(50, 50)], [p(0, 0), p(100, 100)])).toEqual({ pan, scale: 0.1 });
	});
});

describe('clipped', () => {
	it.each<[string, number, number, number, { before: boolean; after: boolean }]>([
		['everything fits', 0, 100, 100, { before: false, after: false }],
		['a pixel over is slack', 0, 100, 101, { before: false, after: false }],
		['more to the right', 0, 100, 102, { before: false, after: true }],
		['a pixel scrolled is slack', 1, 100, 300, { before: false, after: true }],
		['in the middle: both sides', 2, 100, 300, { before: true, after: true }],
		['at the end: only before', 150, 100, 250, { before: true, after: false }]
	])('%s', (_, left, view, content, want) => {
		expect(clipped(left, view, content)).toEqual(want);
	});
});

describe('fitView', () => {
	const inset = { x: 10, y: 100 };
	it('fits the tighter axis and centres the box in the free area', () => {
		// Free area 1000 x 400 px from (10, 100); the box is 10 x 2 m: width decides, 0.1 px/mm.
		expect(fitView({ minX: 1000, minY: 500, maxX: 11000, maxY: 2500 }, 1020, 510, inset)).toEqual({ scale: 0.1, pan: { x: -90, y: 150 } });
	});
	it('fits the height when it is the tighter one', () => {
		// 2 x 4 m in the same area: 400 px / 4000 mm.
		expect(fitView({ minX: 0, minY: 0, maxX: 2000, maxY: 4000 }, 1020, 510, inset)).toEqual({ scale: 0.1, pan: { x: 410, y: 100 } });
	});
	it('fits large floors below the manual zoom minimum and caps zoom in', () => {
		expect(fitView({ minX: 0, minY: 0, maxX: 100, maxY: 100 }, 1020, 510, inset).scale).toBe(MAX_SCALE);
		const far = fitView({ minX: 0, minY: 0, maxX: 100000, maxY: 100000 }, 1020, 510, inset);
		expect(far).toEqual({ scale: 0.004, pan: { x: 310, y: 100 } });
	});
});

it('fits rooms and racks before distant walls, falling back through stock to an empty floor', () => {
	const rooms = [{ x: 200, y: 400 }];
	const stock = [{ x: 3000, y: 2000 }];
	const walls = [{ x: 90000, y: 80000 }];
	expect(floorPoints(rooms, stock, walls)).toEqual(rooms);
	expect(floorPoints([], stock, walls)).toEqual(stock);
	expect(floorPoints([], [], walls)).toEqual(walls);
	expect(floorPoints([], [], [])).toEqual([]);
});
