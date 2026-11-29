import { describe, expect, it } from 'vitest';
import { flat, modifierOf, rectQuad } from './plan';

describe('modifierOf', () => {
	it.each([
		[false, false, 'none'],
		[true, false, 'ctrl'],
		[false, true, 'shift'],
		[true, true, 'ctrl']
	])('ctrl=%s shift=%s -> %s', (ctrlKey, shiftKey, want) => {
		expect(modifierOf({ ctrlKey, shiftKey })).toBe(want);
	});
});

describe('rectQuad', () => {
	it('lists the corners clockwise from the origin', () => {
		expect(rectQuad({ x: 100, y: -200 }, 300, 400)).toEqual([
			{ x: 100, y: -200 },
			{ x: 400, y: -200 },
			{ x: 400, y: 200 },
			{ x: 100, y: 200 }
		]);
	});
});

describe('flat', () => {
	it('flattens points to x, y pairs', () => {
		expect(flat([{ x: 1, y: 2 }, { x: 3, y: 4 }])).toEqual([1, 2, 3, 4]);
	});
	it('maps no points to no numbers', () => {
		expect(flat([])).toEqual([]);
	});
});
