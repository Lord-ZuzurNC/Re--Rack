import { describe, expect, it } from 'vitest';
import type { Point } from './grid';
import { bbox, clampCorners, clampMove, clampPoint, extent, faceToward, holdAround, type Box } from './containment';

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

describe('extent', () => {
	it('spans a lone point, which bbox would not', () => {
		expect(extent([p(300, 200)])).toEqual({ minX: 300, minY: 200, maxX: 300, maxY: 200 });
	});
});

describe('holdAround', () => {
	// What sits in the shape rect(0, 0, 1000, 500), in the shape's frame.
	const IN: Box = { minX: 200, minY: 100, maxX: 600, maxY: 400 };
	const shape = rect(0, 0, 1000, 500);
	const drag = (i: number, to: Point) => shape.map((c, j) => (j === i ? to : c));
	it.each([
		['stops a corner flush on both axes', p(300, 200), p(600, 400)],
		['shrinks freely where nothing is in the way', p(800, 450), p(800, 450)],
		['holds only the axis that hits', p(300, 450), p(600, 450)],
		['never holds a corner moving out', p(1400, 900), p(1400, 900)]
	])('%s', (_, to, want) => {
		expect(holdAround(shape, drag(2, to), IN)).toEqual(drag(2, want));
	});
	it.each([
		['top-left', 0, p(300, 200)],
		['bottom-right', 2, p(500, 300)]
	])('holds a shape already flush on its contents, its %s corner dragged in and its still ones', (_, i, to) => {
		const flush = rect(200, 100, 400, 300);
		expect(holdAround(flush, flush.map((c, j) => (j === i ? to : c)), IN)).toEqual(flush);
	});
	it('scales a moved face as one, so it stays straight', () => {
		const face = [p(0, 0), p(200, 0), p(200, 500), p(0, 500)];
		expect(holdAround(shape, face, IN)).toEqual(rect(0, 0, 600, 500));
	});
	it('scales each axis of a resize on its own', () => {
		expect(holdAround(shape, rect(0, 0, 500, 250), IN)).toEqual(rect(0, 0, 600, 400));
	});
	it('lets a corner level with the contents (one added mid-side) move freely along them', () => {
		const added = [p(0, 0), p(400, 0), p(1000, 0), p(1000, 500), p(0, 500)];
		const to = added.map((c, i) => (i === 1 ? p(500, 300) : c));
		expect(holdAround(added, to, IN)).toEqual(added.map((c, i) => (i === 1 ? p(500, 100) : c)));
	});
	it('never gets stuck on contents already out of the shape', () => {
		const out = { ...IN, maxX: 1200 };
		expect(holdAround(shape, drag(2, p(300, 450)), out)).toEqual(drag(2, p(300, 450)));
	});
	it('rounds the float noise of the scaling to the millimetre', () => {
		const long = rect(0, 0, 5000, 500);
		expect(holdAround(long, long.map((c, i) => (i === 0 ? p(4900, 0) : c)), { ...IN, minX: 100 })[0]).toEqual(p(100, 0));
	});
	describe('with contents carried by corner 0, as in a room', () => {
		const room = rect(1000, 1000, 1000, 500);
		const to = room.map((c, i) => (i === 0 ? p(1500, 1200) : c));
		it('stops corner 0 where what it carries meets the far sides', () => {
			expect(holdAround(room, to, IN, true)).toEqual([p(1400, 1100), p(2000, 1000), p(2000, 1500), p(1000, 1500)]);
		});
		it('takes the contents as on the plan when not carried', () => {
			expect(holdAround(room, to, IN)).toEqual(to);
		});
	});
	it('holds nothing with no contents, and never returns its input', () => {
		const to = drag(2, p(100, 50));
		const out = holdAround(shape, to, null);
		expect(out).toEqual(to);
		expect(out).not.toBe(to);
	});
	it('holds nothing with no contents (an empty extent)', () => {
		expect(holdAround(shape, drag(2, p(100, 50)), extent([]))).toEqual(drag(2, p(100, 50)));
	});
});

describe('faceToward', () => {
	// 600 x 1000 off the origin, centre (400, 700).
	const R: Box = { minX: 100, minY: 200, maxX: 700, maxY: 1200 };
	it.each([
		['above: top', p(450, -300), p(400, 200)],
		['below: bottom', p(350, 1900), p(400, 1200)],
		['left: left', p(-500, 750), p(100, 700)],
		['right: right', p(1200, 650), p(700, 700)],
		// Off a corner, each axis in half-sizes: 1.5 across beats 1.2 down.
		['off the bottom-right corner, further across: right', p(850, 1300), p(700, 700)],
		['off the top-left corner, further up: top', p(0, -200), p(400, 200)],
		['on the diagonal (a tie): vertical', p(1000, 1700), p(400, 1200)],
		['inside, nearer a side: that side', p(150, 700), p(100, 700)],
		['at the dead centre: bottom', p(400, 700), p(400, 1200)]
	])('%s', (_, at, face) => {
		expect(faceToward(R, at)).toEqual(face);
	});
});
