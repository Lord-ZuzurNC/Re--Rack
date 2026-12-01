import { describe, expect, it } from 'vitest';
import { flat, modifierOf, offset, rackQuad, rectQuad, roomAt, roomBox, roomOrigin, toRoom, type Room } from './plan';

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

describe('roomAt', () => {
	const room = (id: number, x: number, y: number): Room => ({ id, name: `R${id}`, floor_id: 1, corners: rectQuad({ x, y }, 3000, 2000) });
	const rooms = [{ id: 9, name: 'unplaced', floor_id: 1, corners: null }, room(1, 0, 0), room(2, 5000, 0)];
	it.each([
		['inside the first room', { x: 1500, y: 1000 }, 1],
		['inside the second room', { x: 6000, y: 500 }, 2],
		['on the second room\'s edge', { x: 8000, y: 2000 }, 2],
		['between the rooms', { x: 4000, y: 1000 }, undefined],
		['below every room', { x: 1000, y: 2100 }, undefined],
		["on the first room's low edge (its own corner)", { x: 0, y: 0 }, 1],
		['just left of the first room', { x: -1, y: 1000 }, undefined],
		['just above the first room', { x: 1000, y: -1 }, undefined]
	])('%s', (_, p, want) => {
		expect(roomAt(rooms, p)?.id).toBe(want);
	});
	it('picks the first room on a tie, where two overlap', () => {
		const overlapping = [room(1, 0, 0), room(2, 1000, 0)]; // both 3000x2000: share x in [1000, 3000]
		expect(roomAt(overlapping, { x: 1500, y: 500 })?.id).toBe(1);
	});
	it('holds nothing for a room with a zero-area (degenerate) footprint', () => {
		const flat: Room = { id: 3, name: 'R3', floor_id: 1, corners: [{ x: 0, y: 0 }, { x: 100, y: 0 }, { x: 0, y: 0 }, { x: 100, y: 0 }] };
		expect(roomAt([flat], { x: 50, y: 0 })).toBeUndefined();
	});
});

describe('rackQuad', () => {
	it('centres the 600 x 1000 footprint on the rack-space', () => {
		expect(rackQuad({ x: 1000, y: 2000, orientation: 0 })).toEqual(rectQuad({ x: 700, y: 1500 }, 600, 1000));
	});
	it('turns it clockwise (y down) by the orientation', () => {
		const q = rackQuad({ x: 0, y: 0, orientation: 90 }).map((c) => ({ x: Math.round(c.x), y: Math.round(c.y) }));
		expect(q).toEqual([{ x: 500, y: -300 }, { x: 500, y: 300 }, { x: -500, y: 300 }, { x: -500, y: -300 }]);
	});
});
