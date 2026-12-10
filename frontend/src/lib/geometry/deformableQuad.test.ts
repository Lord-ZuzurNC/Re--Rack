import { describe, expect, it } from 'vitest';
import type { Point } from './grid';
import { dragCorner, insertCorner, midpoints, removeCorner, type DragModifier, type Polygon } from './deformableQuad';

const p = (x: number, y: number): Point => ({ x, y });
const q = (...c: [number, number][]): Polygon => c.map(([x, y]) => p(x, y));

const SQUARE = (): Polygon => q([0, 0], [100, 0], [100, 100], [0, 100]);
/** 400 x 200 rectangle away from the origin. */
const RECT = (): Polygon => q([100, 100], [500, 100], [500, 300], [100, 300]);
/** A 3000 x 2000 room with a 1000 mm peak pulled out of its top face, corner 1. */
const HOUSE = (): Polygon => q([0, 0], [1500, -1000], [3000, 0], [3000, 2000], [0, 2000]);
/** No right angle, no two sides equal. */
const IRREGULAR = (): Polygon => q([0, 0], [400, 100], [300, 400], [-100, 200]);

type Case = [string, Polygon, number, Point, Polygon];

describe("dragCorner 'none' (free deform)", () => {
	it.each<Case>([
		['square, corner 0', SQUARE(), 0, p(-50, 30), q([-50, 30], [100, 0], [100, 100], [0, 100])],
		['square, corner 2', SQUARE(), 2, p(250, 130), q([0, 0], [100, 0], [250, 130], [0, 100])],
		['rectangle, corner 1', RECT(), 1, p(620, 40), q([100, 100], [620, 40], [500, 300], [100, 300])],
		['rectangle, corner 3', RECT(), 3, p(0, 0), q([100, 100], [500, 100], [500, 300], [0, 0])],
		['irregular, corner 3', IRREGULAR(), 3, p(-90, 500), q([0, 0], [400, 100], [300, 400], [-90, 500])],
		['irregular, corner 1', IRREGULAR(), 1, p(0, 0), q([0, 0], [0, 0], [300, 400], [-100, 200])]
	])('%s moves only that corner', (_, quad, index, newPos, expected) => {
		expect(dragCorner(quad, index, newPos, 'none')).toEqual(expected);
	});
});

describe("dragCorner 'ctrl' (ratio-locked resize around the opposite corner)", () => {
	it.each<Case>([
		['square corner 2, along the diagonal, s=2', SQUARE(), 2, p(200, 200), q([0, 0], [200, 0], [200, 200], [0, 200])],
		['square corner 2, off the diagonal, s=1.5', SQUARE(), 2, p(200, 100), q([0, 0], [150, 0], [150, 150], [0, 150])],
		['square corner 2, past the anchor, s=-1 (mirror)', SQUARE(), 2, p(-100, -100), q([0, 0], [-100, 0], [-100, -100], [0, -100])],
		['rectangle corner 0, s=0.5', RECT(), 0, p(300, 200), q([300, 200], [500, 200], [500, 300], [300, 300])],
		['rectangle corner 1, s=2', RECT(), 1, p(900, -100), q([100, -100], [900, -100], [900, 300], [100, 300])],
		['rectangle corner 2, off the diagonal, s=1.5', RECT(), 2, p(600, 600), q([100, 100], [700, 100], [700, 400], [100, 400])],
		['rectangle corner 3, off the diagonal, s=0.5', RECT(), 3, p(400, 400), q([300, 100], [500, 100], [500, 200], [300, 200])],
		['irregular corner 2, off the diagonal, s=2', IRREGULAR(), 2, p(1000, 500), q([0, 0], [800, 200], [600, 800], [-200, 400])],
		['irregular corner 1, s=0.5', IRREGULAR(), 1, p(150, 150), q([-50, 100], [150, 150], [100, 300], [-100, 200])],
		['irregular corner 0, off the diagonal, s=2', IRREGULAR(), 0, p(-700, -100), q([-300, -400], [500, -200], [300, 400], [-500, 0])],
		['irregular corner 3, s=1.5', IRREGULAR(), 3, p(-350, 250), q([-200, -50], [400, 100], [250, 550], [-350, 250])]
	])('%s', (_, quad, index, newPos, expected) => {
		expect(dragCorner(quad, index, newPos, 'ctrl')).toEqual(expected);
	});

	it.each<[string, Polygon, number]>([
		['square', SQUARE(), 2],
		['rectangle', RECT(), 1],
		['irregular', IRREGULAR(), 3]
	])('keeps the opposite corner fixed and every side ratio intact (%s)', (_, quad, index) => {
		const result = dragCorner(quad, index, p(733, -219), 'ctrl');
		const opposite = (index + 2) % 4;
		expect(result[opposite]).toEqual(quad[opposite]);

		const sides = (c: Readonly<Polygon>) =>
			c.map((a, i) => Math.hypot(c[(i + 1) % 4].x - a.x, c[(i + 1) % 4].y - a.y));
		const before = sides(quad);
		const after = sides(result);
		const factor = after[0] / before[0];
		expect(factor).not.toBeCloseTo(1, 3);
		after.forEach((length, i) => expect(length / before[i]).toBeCloseTo(factor, 9));
	});

	it('lands the dragged corner on the point of the diagonal closest to newPos', () => {
		const quad = IRREGULAR();
		const newPos = p(733, -219);
		const result = dragCorner(quad, 2, newPos, 'ctrl');
		// diagonal runs from (0,0) through (300,400); residual must be perpendicular to it
		const residual = p(newPos.x - result[2].x, newPos.y - result[2].y);
		expect(residual.x * 300 + residual.y * 400).toBeCloseTo(0, 6);
		expect(result[2].x * 400 - result[2].y * 300).toBeCloseTo(0, 6);
	});

	it.each<[string, Polygon, number, Point]>([
		['newPos projects exactly onto the anchor (s = 0)', SQUARE(), 2, p(100, -100)],
		['newPos is the anchor itself', RECT(), 2, p(100, 100)],
		['dragged corner already sits on its opposite corner', q([50, 50], [100, 0], [50, 50], [0, 100]), 0, p(300, 300)],
		['newPos is NaN', IRREGULAR(), 1, p(NaN, 0)],
		['newPos is infinite', IRREGULAR(), 1, p(0, Infinity)]
	])('returns an unchanged copy when %s', (_, quad, index, newPos) => {
		const result = dragCorner(quad, index, newPos, 'ctrl');
		expect(result).toEqual(quad);
		expect(result).not.toBe(quad);
	});
});

describe("dragCorner 'shift' (moves the face through the corner the drag pushes most)", () => {
	it.each<Case>([
		['square corner 2, mostly +x: right face', SQUARE(), 2, p(250, 130), q([0, 0], [250, 0], [250, 100], [0, 100])],
		['square corner 2, mostly -x: right face past the left one', SQUARE(), 2, p(-200, 110), q([0, 0], [-200, 0], [-200, 100], [0, 100])],
		['square corner 2, mostly -y: bottom face', SQUARE(), 2, p(120, -300), q([0, 0], [100, 0], [100, -300], [0, -300])],
		['square corner 2, mostly +y: bottom face', SQUARE(), 2, p(90, 400), q([0, 0], [100, 0], [100, 400], [0, 400])],
		['square corner 2, tie goes to the face to the previous corner', SQUARE(), 2, p(150, 150), q([0, 0], [150, 0], [150, 100], [0, 100])],
		['square corner 0, tie goes to the face to the previous corner', SQUARE(), 0, p(-50, -50), q([-50, 0], [100, 0], [100, 100], [-50, 100])],
		['rectangle corner 0, left face', RECT(), 0, p(-40, 130), q([-40, 100], [500, 100], [500, 300], [-40, 300])],
		['rectangle corner 1, top face', RECT(), 1, p(510, 20), q([100, 20], [500, 20], [500, 300], [100, 300])],
		['rectangle corner 3, bottom face', RECT(), 3, p(90, 700), q([100, 100], [500, 100], [500, 700], [100, 700])],
		['irregular corner 1, no movement', IRREGULAR(), 1, p(400, 100), IRREGULAR()]
	])('%s', (_, quad, index, newPos, expected) => {
		expect(dragCorner(quad, index, newPos, 'shift')).toEqual(expected);
	});

	it('on a slanted face, moves both its corners by one vector along its normal', () => {
		const quad = IRREGULAR();
		// Corner 1's faces run to corner 0 and to corner 2; this drag pushes the second most.
		const result = dragCorner(quad, 1, p(500, 150), 'shift');
		expect(result[0]).toEqual(quad[0]);
		expect(result[3]).toEqual(quad[3]);
		const m1 = p(result[1].x - quad[1].x, result[1].y - quad[1].y);
		const m2 = p(result[2].x - quad[2].x, result[2].y - quad[2].y);
		expect(m1.x).toBeCloseTo(105, 9);
		expect(m1.y).toBeCloseTo(35, 9);
		expect(m2.x).toBeCloseTo(m1.x, 9);
		expect(m2.y).toBeCloseTo(m1.y, 9);
		// Perpendicular to the face corner 1 -> corner 2, (-100, 300).
		expect(m1.x * -100 + m1.y * 300).toBeCloseTo(0, 9);
	});

	it('never grabs a face of zero length', () => {
		// Corners 1 and 2 coincide: from corner 1 only the face to corner 0 has a normal.
		const quad = q([0, 0], [100, 0], [100, 0], [0, 100]);
		expect(dragCorner(quad, 1, p(130, 500), 'shift')).toEqual(q([0, 500], [100, 500], [100, 0], [0, 100]));
	});

	it.each<[string, Polygon, Point]>([
		['both faces have zero length', q([7, 7], [7, 7], [100, 100], [7, 7]), p(50, 50)],
		['newPos is NaN', SQUARE(), p(NaN, 0)],
		['newPos is infinite', SQUARE(), p(0, -Infinity)]
	])('returns an unchanged copy when %s', (_, quad, newPos) => {
		const result = dragCorner(quad, 1, newPos, 'shift');
		expect(result).toEqual(quad);
		expect(result).not.toBe(quad);
	});
});

describe('dragCorner purity', () => {
	const freeze = (quad: Polygon): Readonly<Polygon> => {
		quad.forEach((c) => Object.freeze(c));
		return Object.freeze(quad);
	};

	it.each<[DragModifier, Point]>([
		['none', p(7, 9)],
		['ctrl', p(900, 900)],
		['ctrl', p(100, 100)],
		['shift', p(7, 9)]
	])("'%s' neither mutates the input nor shares points with it", (modifier, newPos) => {
		const quad = freeze(RECT());
		const result = dragCorner(quad, 2, newPos, modifier);
		expect(quad).toEqual(RECT());
		expect(result).not.toBe(quad);
		result.forEach((corner, i) => expect(corner).not.toBe(quad[i]));
	});

	it("'none' does not hand back the caller's newPos object", () => {
		const newPos = p(7, 9);
		expect(dragCorner(SQUARE(), 1, newPos, 'none')[1]).not.toBe(newPos);
	});
});

describe('dragCorner on 5 corners or more', () => {
	it.each<Case>([
		['house, peak', HOUSE(), 1, p(1800, -1300), q([0, 0], [1800, -1300], [3000, 0], [3000, 2000], [0, 2000])],
		['house, last corner', HOUSE(), 4, p(-100, 2100), q([0, 0], [1500, -1000], [3000, 0], [3000, 2000], [-100, 2100])]
	])("'none' moves only that corner (%s)", (_, poly, index, newPos, expected) => {
		expect(dragCorner(poly, index, newPos, 'none')).toEqual(expected);
	});

	it.each<Case>([
		// The faces through corner 0 run to corner 4 (left) and corner 1 (slanted roof): the drag pushes the left one.
		['corner 0, left face: corners 0 and 4', HOUSE(), 0, p(-300, 10), q([-300, 0], [1500, -1000], [3000, 0], [3000, 2000], [-300, 2000])],
		// From the last corner the next one wraps round to corner 0.
		['corner 4, left face: corners 4 and 0', HOUSE(), 4, p(200, 1990), q([200, 0], [1500, -1000], [3000, 0], [3000, 2000], [200, 2000])],
		['corner 4, bottom face: corners 4 and 3', HOUSE(), 4, p(10, 2500), q([0, 0], [1500, -1000], [3000, 0], [3000, 2500], [0, 2500])],
		['corner 3, right face: corners 3 and 2', HOUSE(), 3, p(3400, 1990), q([0, 0], [1500, -1000], [3400, 0], [3400, 2000], [0, 2000])]
	])("'shift' moves one face, using the shape's own corner count (%s)", (_, poly, index, newPos, expected) => {
		expect(dragCorner(poly, index, newPos, 'shift')).toEqual(expected);
	});

	it.each<Case>([
		// From corner 4 the farthest corner is 2, not (4 + 2) % 5 = 1, the peak.
		['house corner 4, anchored on corner 2, s=0.5', HOUSE(), 4, p(1500, 1000), q([1500, 0], [2250, -500], [3000, 0], [3000, 1000], [1500, 1000])],
		// From corner 3 the farthest is corner 0, not corner 1 (the peak), which (3 + 2) % 4 would pick.
		['house corner 3, anchored on corner 0, s=0.5', HOUSE(), 3, p(1500, 1000), q([0, 0], [750, -500], [1500, 0], [1500, 1000], [0, 1000])],
		// From the peak, corners 3 and 4 are equally far: the first one, 3, is the anchor.
		['house peak, tie anchors on corner 3, s=0.5', HOUSE(), 1, p(2250, 500), q([1500, 1000], [2250, 500], [3000, 1000], [3000, 2000], [1500, 2000])]
	])("'ctrl' scales around the corner farthest from the dragged one (%s)", (_, poly, index, newPos, expected) => {
		expect(dragCorner(poly, index, newPos, 'ctrl')).toEqual(expected);
	});

	it("'ctrl' on 4 corners keeps the opposite one fixed even where another is farther", () => {
		// Corner 1's opposite corner, 3, is 20 mm away; corner 2 is 900 mm away.
		const kite = q([0, 0], [100, -10], [1000, 0], [100, 10]);
		expect(dragCorner(kite, 1, p(100, -20), 'ctrl')).toEqual(q([-50, -5], [100, -20], [1450, -5], [100, 10]));
	});

	it("'ctrl' returns an unchanged copy when every corner sits on the dragged one", () => {
		const point = q([5, 5], [5, 5], [5, 5], [5, 5], [5, 5]);
		const result = dragCorner(point, 2, p(50, 50), 'ctrl');
		expect(result).toEqual(point);
		expect(result).not.toBe(point);
	});
});

describe('midpoints', () => {
	it('gives the middle of each side, the last one closing back to corner 0', () => {
		expect(midpoints(HOUSE())).toEqual([p(750, -500), p(2250, -500), p(3000, 1000), p(1500, 2000), p(0, 1000)]);
	});
});

describe('insertCorner', () => {
	it('adds the corner after corner `side`, growing a quad to a pentagon then a hexagon', () => {
		const pent = insertCorner(RECT(), 0, p(300, 0));
		expect(pent).toEqual(q([100, 100], [300, 0], [500, 100], [500, 300], [100, 300]));
		expect(insertCorner(pent, 4, p(0, 200))).toEqual(q([100, 100], [300, 0], [500, 100], [500, 300], [100, 300], [0, 200]));
	});

	it('neither mutates its input nor shares points with it or with `at`', () => {
		const rect = RECT();
		rect.forEach((c) => Object.freeze(c));
		Object.freeze(rect);
		const at = p(500, 200);
		const result = insertCorner(rect, 1, at);
		expect(rect).toEqual(RECT());
		expect(result[2]).not.toBe(at);
		[0, 1].forEach((i) => expect(result[i]).not.toBe(rect[i]));
		[3, 4].forEach((i) => expect(result[i]).not.toBe(rect[i - 1]));
	});
});

describe('removeCorner', () => {
	const five = [{ x: 0, y: 0 }, { x: 10, y: 0 }, { x: 15, y: 5 }, { x: 10, y: 10 }, { x: 0, y: 10 }];
	it('drops that corner, the others copied in order', () => {
		const out = removeCorner(five, 2);
		expect(out).toEqual([five[0], five[1], five[3], five[4]]);
		expect(out[0]).not.toBe(five[0]);
	});
	it('leaves a 4-corner shape whole, copied', () => {
		const four = five.slice(0, 4);
		const out = removeCorner(four, 1);
		expect(out).toEqual(four);
		expect(out[1]).not.toBe(four[1]);
	});
});
