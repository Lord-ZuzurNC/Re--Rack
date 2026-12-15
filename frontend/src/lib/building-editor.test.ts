import { describe, expect, it } from 'vitest';
import { numberIssue, fieldFeedback, occupants, cornerName, nextName, resizeWallSide, segmentLength, translateOrigin } from './building-editor';

const p = (x: number, y: number) => ({ x, y });

describe('wall geometry', () => {
	it('moves only the next point the exact distance along a diagonal', () => {
		const points = [p(0, 0), p(300, 400), p(1, 200)];
		const next = resizeWallSide(points, 0, 625, false);
		expect(next).toEqual([p(0, 0), p(375, 500), p(1, 200)]);
		expect(segmentLength(next[0], next[1])).toBe(625);
		expect(points[1]).toEqual(p(300, 400));
	});

	it('moves the first corner for the closing side', () => {
		const next = resizeWallSide([p(0, 0), p(1000, 0), p(0, 900)], 2, 300, true);
		expect(next).toEqual([p(0, 600), p(1000, 0), p(0, 900)]);
	});

	it.each([99, Infinity, NaN])('ignores invalid length %s', (length) => {
		const points = [p(0, 0), p(300, 400)];
		expect(resizeWallSide(points, 0, length, false)).toBe(points);
	});

	it('allows the minimum, and ignores a missing endpoint', () => {
		const points = [p(0, 0), p(300, 400)];
		expect(resizeWallSide(points, 0, 100, false)).toEqual([p(0, 0), p(60, 80)]);
		expect(resizeWallSide(points, 1, 100, false)).toBe(points);
		expect(resizeWallSide(points, 3, 100, true)).toBe(points);
	});

	it('translates one shared frame and reverses the translation', () => {
		const from = p(300, -400);
		const delta = translateOrigin(p(123, 456), from);
		expect(delta).toEqual(p(-177, 856));
		expect(translateOrigin(from, from)).toEqual(p(0, 0));
		expect(translateOrigin(delta, p(0, 0), from)).toEqual(p(123, 456));
	});
});

it('takes the first free number in the supplied building, ignoring case and whitespace', () => {
	expect(nextName('Room', [{ name: ' ROOM 1 ' }, { name: 'Room 3' }, { name: 'RS 2' }])).toBe('Room 2');
	expect(nextName('Room', [])).toBe('Room 1');
});

it('describes corner positions independently of the shape’s translation', () => {
	const points = [p(-100, 0), p(100, 0), p(100, 100), p(-100, 100)];
	expect(points.map((point, i) => cornerName(point, points, i))).toEqual([
		'Upper left · Corner 1', 'Upper right · Corner 2', 'Lower right · Corner 3', 'Lower left · Corner 4'
	]);
});

it('measures and resizes a diagonal with both endpoints away from the origin', () => {
	const points = [p(100, 200), p(400, 600), p(0, 500)];
	expect(segmentLength(points[0], points[1])).toBe(500);
	expect(resizeWallSide(points, 0, 250, false)).toEqual([p(100, 200), p(250, 400), p(0, 500)]);
});

it('uses the translated centroid and assigns ties to upper and left', () => {
	const points = [p(100, 200), p(300, 200), p(300, 400), p(200, 300), p(100, 400)];
	expect(cornerName(points[3], points, 3)).toBe('Upper left · Corner 4');
	expect(cornerName(points[1], points, 1)).toBe('Upper right · Corner 2');
});

it('indexes only placed racks by rack-space, even when other parents share IDs', () => {
	const rack = { id: 8, name: 'North', parent_type: 'rack-space', parent_id: 4 };
	expect(occupants([rack, { ...rack, parent_type: 'stock-area' }, { ...rack, parent_id: null }]))
		.toEqual(new Map([[4, rack]]));
	expect(occupants([]).size).toBe(0);
});

it('allows negative coordinates and angles, but rejects empty numbers and short sides', () => {
	expect(numberIssue(NaN, '')).toBe('Enter a number.');
	expect(numberIssue(Infinity, '100')).toBe('Enter a number.');
	expect(numberIssue(-45, '')).toBe('');
	expect(numberIssue(99, '100')).toBe('Enter at least 100 mm.');
	expect(numberIssue(100, '100')).toBe('');
});

it('keeps refused text across rollback and only acknowledges accepted values', () => {
	const attempt = { key: 'x', values: { x: '3100' } };
	expect(fieldFeedback(attempt, 'Overlaps RS 2.')).toEqual({ pending: attempt, saved: '', dirty: true });
	expect(fieldFeedback(attempt, '')).toEqual({ pending: undefined, saved: 'x', dirty: false });
});
