import { describe, expect, it } from 'vitest';
import { flat, modifierOf, offset, rectQuad, roomBox, roomOrigin, toRoom } from './plan';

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

describe('offset', () => {
	it('adds the delta to each axis', () => {
		expect(offset({ x: 100, y: -200 }, { x: 30, y: 50 })).toEqual({ x: 130, y: -150 });
	});
});

describe('roomOrigin', () => {
	it('is the first corner', () => {
		expect(roomOrigin(rectQuad({ x: 1500, y: 700 }, 300, 400))).toEqual({ x: 1500, y: 700 });
	});
});

describe('toRoom', () => {
	it('subtracts the origin on each axis', () => {
		expect(toRoom({ x: 2000, y: 1000 }, { x: 1500, y: 1200 })).toEqual({ x: 500, y: -200 });
	});
	it('undoes offset by the origin', () => {
		const o = { x: 1234, y: -56 };
		expect(toRoom(offset({ x: 7, y: 8 }, o), o)).toEqual({ x: 7, y: 8 });
	});
});

describe('roomBox', () => {
	it('is the room footprint relative to its first corner', () => {
		expect(roomBox(rectQuad({ x: 1500, y: 700 }, 3000, 2000))).toEqual({ minX: 0, minY: 0, maxX: 3000, maxY: 2000 });
	});
	it('reaches behind the origin when the first corner is not the top-left one', () => {
		const corners = rectQuad({ x: 1000, y: 1000 }, 400, 300).reverse() as ReturnType<typeof rectQuad>;
		// First corner is now (1000, 1300): the room spans up and to the right of it.
		expect(roomBox(corners)).toEqual({ minX: 0, minY: -300, maxX: 400, maxY: 0 });
	});
});
