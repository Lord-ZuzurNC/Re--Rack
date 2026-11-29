import { describe, expect, it } from 'vitest';
import type { Point } from './grid';
import { dragCorner, type CornerIndex, type DragModifier, type Quad } from './deformableQuad';

const p = (x: number, y: number): Point => ({ x, y });
const q = (...c: [number, number][]): Quad => c.map(([x, y]) => p(x, y)) as Quad;

const SQUARE = (): Quad => q([0, 0], [100, 0], [100, 100], [0, 100]);
/** 400 x 200 rectangle away from the origin. */
const RECT = (): Quad => q([100, 100], [500, 100], [500, 300], [100, 300]);
/** No right angle, no two sides equal. */
const IRREGULAR = (): Quad => q([0, 0], [400, 100], [300, 400], [-100, 200]);

type Case = [string, Quad, CornerIndex, Point, Quad];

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

	it.each<[string, Quad, CornerIndex]>([
		['square', SQUARE(), 2],
		['rectangle', RECT(), 1],
		['irregular', IRREGULAR(), 3]
	])('keeps the opposite corner fixed and every side ratio intact (%s)', (_, quad, index) => {
		const result = dragCorner(quad, index, p(733, -219), 'ctrl');
		const opposite = (index + 2) % 4;
		expect(result[opposite]).toEqual(quad[opposite]);

		const sides = (c: Readonly<Quad>) =>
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

	it.each<[string, Quad, CornerIndex, Point]>([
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

describe("dragCorner 'shift' (single-face resize, one axis only)", () => {
	it.each<Case>([
		['square corner 2, drag mostly +x', SQUARE(), 2, p(250, 130), q([0, 0], [100, 0], [250, 100], [0, 100])],
		['square corner 2, drag mostly -x', SQUARE(), 2, p(-200, 110), q([0, 0], [100, 0], [-200, 100], [0, 100])],
		['square corner 2, drag mostly -y', SQUARE(), 2, p(120, -300), q([0, 0], [100, 0], [100, -300], [0, 100])],
		['square corner 2, drag mostly +y', SQUARE(), 2, p(90, 400), q([0, 0], [100, 0], [100, 400], [0, 100])],
		['square corner 2, tie goes to x', SQUARE(), 2, p(150, 150), q([0, 0], [100, 0], [150, 100], [0, 100])],
		['square corner 2, tie with opposite signs goes to x', SQUARE(), 2, p(50, 150), q([0, 0], [100, 0], [50, 100], [0, 100])],
		['rectangle corner 0, x axis', RECT(), 0, p(-40, 130), q([-40, 100], [500, 100], [500, 300], [100, 300])],
		['rectangle corner 1, y axis', RECT(), 1, p(510, 20), q([100, 100], [500, 20], [500, 300], [100, 300])],
		['irregular corner 3, y axis', IRREGULAR(), 3, p(-90, 500), q([0, 0], [400, 100], [300, 400], [-100, 500])],
		['irregular corner 0, x axis', IRREGULAR(), 0, p(-300, 50), q([-300, 0], [400, 100], [300, 400], [-100, 200])],
		['irregular corner 1, no movement', IRREGULAR(), 1, p(400, 100), IRREGULAR()]
	])('%s', (_, quad, index, newPos, expected) => {
		expect(dragCorner(quad, index, newPos, 'shift')).toEqual(expected);
	});
});

describe('dragCorner purity', () => {
	const freeze = (quad: Quad): Readonly<Quad> => {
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
