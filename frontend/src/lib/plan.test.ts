import { describe, expect, it } from 'vitest';
import { clearance, editorKey, heldBy, samePoints, sizeText, TOOL_KEYS, isRect, moveTo, resized, drawFrame, flat, inFrame, modifierOf, offset, planKey, powerLines, rackQuad, rectQuad, roomAt, roomBox, roomOrigin, spanQuad, stockDrop, toRoom, type RackSpace, type Room, type Socket } from './plan';

describe('planKey', () => {
	it.each([
		['ArrowLeft', { x: -40, y: 0 }],
		['ArrowRight', { x: 40, y: 0 }],
		['ArrowUp', { x: 0, y: -40 }],
		['ArrowDown', { x: 0, y: 40 }],
		['+', 1.25],
		['=', 1.25],
		['-', 0.8],
		['0', 'reset'],
		['Tab', undefined],
		['constructor', undefined]
	])('maps %s to %j', (key, action) => {
		expect(planKey(key)).toEqual(action);
	});
});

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

describe('spanQuad', () => {
	const want = rectQuad({ x: 100, y: -200 }, 300, 400);
	it.each([
		['down-right', { x: 100, y: -200 }, { x: 400, y: 200 }],
		['up-left', { x: 400, y: 200 }, { x: 100, y: -200 }],
		['down-left', { x: 400, y: -200 }, { x: 100, y: 200 }],
		['up-right', { x: 100, y: 200 }, { x: 400, y: -200 }]
	])('a %s drag starts at the top-left corner', (_, a, b) => {
		expect(spanQuad(a, b)).toEqual(want);
	});
	it.each([
		['a click', { x: 100, y: 100 }, { x: 100, y: 100 }],
		['a horizontal drag', { x: 100, y: 100 }, { x: 500, y: 100 }],
		['a vertical drag', { x: 100, y: 100 }, { x: 100, y: 500 }]
	])('%s has no area', (_, a, b) => {
		expect(spanQuad(a, b)).toBeNull();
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

describe('drawFrame', () => {
	const room: Room = { id: 1, name: 'R1', floor_id: 1, corners: rectQuad({ x: 1000, y: 1000 }, 3000, 2000) };
	const rooms: Room[] = [{ id: 9, name: 'unplaced', floor_id: 1, corners: null }, room];
	const walls = { minX: 0, minY: 0, maxX: 10000, maxY: 6000 };
	const inRoom = { x: 1500, y: 1500 };
	const outside = { x: 500, y: 500 };
	const floor = { room: null, origin: { x: 0, y: 0 }, box: walls };
	const roomFrame = { room, origin: { x: 1000, y: 1000 }, box: { minX: 0, minY: 0, maxX: 3000, maxY: 2000 } };
	// One drag, press to release, as the building page draws it: both ends in the press's frame.
	const drag = (kind: string, a: { x: number; y: number }, b: { x: number; y: number }) => {
		const f = drawFrame(kind, rooms, a, walls)!;
		return { room: f.room?.id ?? 'floor', quad: spanQuad(inFrame(f, a), inFrame(f, b))!.map((p) => offset(p, f.origin)) };
	};
	it.each([
		['a stock-area pressed in a room goes in it', 'stock-area', inRoom, roomFrame],
		['a stock-area pressed outside every room goes on the floor', 'stock-area', outside, floor],
		['a table pressed in a room goes in it', 'table', inRoom, roomFrame],
		['a table pressed outside every room goes nowhere', 'table', outside, null],
		['a room pressed in a room still goes on the floor', 'room', inRoom, floor]
	])('%s', (_, kind, p, want) => {
		expect(drawFrame(kind, rooms, p, walls)).toEqual(want);
	});
	it('keeps a stock-area started in a room fully in it, released outside it', () => {
		expect(drag('stock-area', inRoom, { x: 6000, y: 5000 })).toEqual({ room: 1, quad: rectQuad({ x: 1500, y: 1500 }, 2500, 1500) });
	});
	it('keeps a stock-area started outside every room on the floor, dragged over a room and past the walls', () => {
		// Clamped to the walls, not moved into the room: overlapping it is clash's to refuse.
		expect(drag('stock-area', outside, { x: 12000, y: 2049 })).toEqual({ room: 'floor', quad: rectQuad(outside, 9500, 1500) });
	});
	it('snaps to the grid of the frame, measured from its origin', () => {
		const offGrid: Room = { ...room, corners: rectQuad({ x: 1050, y: 1050 }, 3000, 2000) };
		expect(inFrame(drawFrame('table', [offGrid], { x: 1500, y: 1500 }, walls)!, { x: 1500, y: 1500 })).toEqual({ x: 500, y: 500 });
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

describe('stockDrop', () => {
	// Two rooms on floor 7: A at (1000, 1000) 3000 x 2000, B at (5000, 1000) 2000 x 2000; id 7 is a room too.
	const A: Room = { id: 7, name: 'A', floor_id: 7, corners: rectQuad({ x: 1000, y: 1000 }, 3000, 2000) };
	const B: Room = { id: 2, name: 'B', floor_id: 7, corners: rectQuad({ x: 5000, y: 1000 }, 2000, 2000) };
	const rooms = [A, B];
	it('stays in its room when its centre is still in it, corners unchanged', () => {
		const corners = rectQuad({ x: 100, y: 200 }, 1000, 500);
		expect(stockDrop({ parent_type: 'room', parent_id: 7 }, corners, rooms, 7)).toEqual({ parent_type: 'room', parent_id: 7, corners });
	});
	it('goes out on the floor, corners on the plan, when its centre leaves every room', () => {
		// In A's frame at (-900, 2500): on the plan (100, 3500), below both rooms.
		expect(stockDrop({ parent_type: 'room', parent_id: 7 }, rectQuad({ x: -900, y: 2500 }, 1000, 400), rooms, 7)).toEqual({
			parent_type: 'floor',
			parent_id: 7,
			corners: rectQuad({ x: 100, y: 3500 }, 1000, 400)
		});
	});
	it('moves from a room into another, corners in the new room frame', () => {
		// In A's frame at (4200, 300): on the plan (5200, 1300), in B at (200, 300).
		expect(stockDrop({ parent_type: 'room', parent_id: 7 }, rectQuad({ x: 4200, y: 300 }, 1000, 600), rooms, 7)).toEqual({
			parent_type: 'room',
			parent_id: 2,
			corners: rectQuad({ x: 200, y: 300 }, 1000, 600)
		});
	});
	it('goes from the floor into the room holding its centre', () => {
		// Floor 7's id is room A's too: a floor stock-area's corners are on the plan all the same.
		expect(stockDrop({ parent_type: 'floor', parent_id: 7 }, rectQuad({ x: 5500, y: 1500 }, 1000, 600), rooms, 7)).toEqual({
			parent_type: 'room',
			parent_id: 2,
			corners: rectQuad({ x: 500, y: 500 }, 1000, 600)
		});
	});
	it('stays on the floor outside every room', () => {
		const corners = rectQuad({ x: 0, y: 4000 }, 1000, 600);
		expect(stockDrop({ parent_type: 'floor', parent_id: 7 }, corners, rooms, 7)).toEqual({ parent_type: 'floor', parent_id: 7, corners });
	});
	it('takes its centre, not its first corner, to pick where it lands', () => {
		// First corner in A, centre (4200, 1300) in neither room.
		expect(stockDrop({ parent_type: 'floor', parent_id: 7 }, rectQuad({ x: 3800, y: 1000 }, 800, 600), rooms, 7).parent_type).toBe('floor');
		// First corner outside, centre (5100, 1100) in B.
		expect(stockDrop({ parent_type: 'floor', parent_id: 7 }, rectQuad({ x: 4900, y: 900 }, 400, 400), rooms, 7).parent_id).toBe(2);
	});
	it('averages every corner of a shape grown past 4 for its centre', () => {
		// 6 corners, centre (4650, 1533) between A and B; summed over 4 it would land in B.
		const corners = [[4500, 1500], [4600, 1500], [4700, 1500], [4800, 1500], [4800, 1600], [4500, 1600]].map(([x, y]) => ({ x, y }));
		expect(stockDrop({ parent_type: 'floor', parent_id: 7 }, corners, rooms, 7)).toEqual({ parent_type: 'floor', parent_id: 7, corners });
	});
	it('stays on the floor when an L wrapped around a room has its centre in it, covering none of it', () => {
		// Around A's top and left sides: corners' average (1967, 1467) is in A, the L clear of it.
		const corners = [[0, 0], [5000, 0], [5000, 900], [900, 900], [900, 3500], [0, 3500]].map(([x, y]) => ({ x, y }));
		expect(stockDrop({ parent_type: 'floor', parent_id: 7 }, corners, rooms, 7)).toEqual({ parent_type: 'floor', parent_id: 7, corners });
	});
	it('takes the corners as on the plan when its room is not among those given', () => {
		const corners = rectQuad({ x: 5500, y: 1500 }, 200, 200);
		expect(stockDrop({ parent_type: 'room', parent_id: 9 }, corners, rooms, 7)).toEqual({ parent_type: 'room', parent_id: 2, corners: rectQuad({ x: 500, y: 500 }, 200, 200) });
	});
});

describe('clearance', () => {
	it.each([
		['rack-space', 'rack-space'],
		['rack-space', 'table']
	])('keeps 40 mm between a %s and a %s, either way round', (a, b) => {
		expect(clearance(a, b)).toBe(40);
		expect(clearance(b, a)).toBe(40);
	});
	it.each([
		['table', 'table'],
		['table', 'stock-area'],
		['stock-area', 'stock-area'],
		['rack-space', 'stock-area'],
		['room', 'room'],
		['room', 'stock-area']
	])('lets a %s touch a %s, either way round', (a, b) => {
		expect(clearance(a, b)).toBe(0);
		expect(clearance(b, a)).toBe(0);
	});
});

describe('powerLines', () => {
	// Room 1 at (1000, 1000), room 2 at (5000, 1000); room 3 not drawn yet.
	const rooms: Room[] = [
		{ id: 1, name: 'A', floor_id: 1, corners: rectQuad({ x: 1000, y: 1000 }, 3000, 3000) },
		{ id: 2, name: 'B', floor_id: 1, corners: rectQuad({ x: 5000, y: 1000 }, 3000, 3000) },
		{ id: 3, name: 'C', floor_id: 1, corners: null }
	];
	const rs = (id: number, room_id: number, x: number | null, y: number | null, orientation = 0): RackSpace => ({ id, name: `rs${id}`, room_id, x, y, orientation });
	const so = (id: number, room_id: number, x: number | null, y: number | null): Socket => ({ id, name: `s${id}`, room_id, x, y, type: 'C13', shared_socket: false });
	const link = { rackSpace: 10, socket: 20 };
	it('runs from the rack-space side facing the socket to the socket, both on the plan', () => {
		// Rack-space centred at (2000, 2500) on the plan: 600 x 1000, top at y 2000. Socket at (2100, 1200).
		expect(powerLines([link], [rs(10, 1, 1000, 1500)], [so(20, 1, 1100, 200)], rooms)).toEqual([
			{ rackSpace: 10, points: [{ x: 2000, y: 2000 }, { x: 2100, y: 1200 }] }
		]);
	});
	it('crosses rooms, each point in its own room frame', () => {
		// Socket at (5200, 2500) on the plan, right of the rack-space (its right side at x 2300).
		expect(powerLines([link], [rs(10, 1, 1000, 1500)], [so(20, 2, 200, 1500)], rooms)).toEqual([
			{ rackSpace: 10, points: [{ x: 2300, y: 2500 }, { x: 5200, y: 2500 }] }
		]);
	});
	it('takes the turned footprint\'s bounding box', () => {
		// Turned 90°: 1000 wide, 600 high, so its right side is at x 2500.
		const [line] = powerLines([link], [rs(10, 1, 1000, 1500, 90)], [so(20, 2, 200, 1500)], rooms);
		expect(line.points[0].x).toBeCloseTo(2500);
		expect(line.points[0].y).toBeCloseTo(2500);
	});
	it('draws one line per link', () => {
		expect(powerLines([link, { rackSpace: 11, socket: 20 }], [rs(10, 1, 1000, 1500), rs(11, 1, 2000, 1500)], [so(20, 1, 1100, 200)], rooms).map((l) => l.rackSpace)).toEqual([10, 11]);
	});
	it.each([
		['no such rack-space', [rs(11, 1, 1000, 1500)], [so(20, 1, 1100, 200)]],
		['no such socket', [rs(10, 1, 1000, 1500)], [so(21, 1, 1100, 200)]],
		['the rack-space unplaced (x)', [rs(10, 1, null, 1500)], [so(20, 1, 1100, 200)]],
		['the rack-space unplaced (y)', [rs(10, 1, 1000, null)], [so(20, 1, 1100, 200)]],
		['the socket unplaced (x)', [rs(10, 1, 1000, 1500)], [so(20, 1, null, 200)]],
		['the socket unplaced (y)', [rs(10, 1, 1000, 1500)], [so(20, 1, 1100, null)]],
		['the rack-space in a room not drawn', [rs(10, 3, 1000, 1500)], [so(20, 1, 1100, 200)]],
		['the socket in a room not drawn', [rs(10, 1, 1000, 1500)], [so(20, 3, 1100, 200)]],
		['the rack-space in a room off this floor', [rs(10, 9, 1000, 1500)], [so(20, 1, 1100, 200)]],
		['the socket in a room off this floor', [rs(10, 1, 1000, 1500)], [so(20, 9, 1100, 200)]]
	])('draws nothing with %s', (_, spaces, sockets) => {
		expect(powerLines([link], spaces, sockets, rooms)).toEqual([]);
	});
});

describe('moveTo', () => {
	it("moves the box's top-left to the point, keeping shape and corner order", () => {
		const q = [{ x: 300, y: 100 }, { x: 500, y: 100 }, { x: 500, y: 400 }, { x: 200, y: 400 }];
		expect(moveTo(q, { x: 0, y: 1000 })).toEqual([{ x: 100, y: 1000 }, { x: 300, y: 1000 }, { x: 300, y: 1300 }, { x: 0, y: 1300 }]);
	});
});

describe('isRect', () => {
	it('is true for an axis-aligned rectangle in any corner order', () => {
		expect(isRect(rectQuad({ x: 100, y: 200 }, 300, 400))).toBe(true);
		expect(isRect([{ x: 400, y: 600 }, { x: 100, y: 600 }, { x: 100, y: 200 }, { x: 400, y: 200 }])).toBe(true);
	});
	it('is false for a quad off the box, or a fifth corner', () => {
		expect(isRect([{ x: 0, y: 0 }, { x: 300, y: 0 }, { x: 300, y: 300 }, { x: 100, y: 300 }])).toBe(false); // x inside
		expect(isRect([{ x: 0, y: 0 }, { x: 300, y: 0 }, { x: 300, y: 300 }, { x: 0, y: 100 }])).toBe(false); // y inside
		expect(isRect([...rectQuad({ x: 0, y: 0 }, 300, 300), { x: 0, y: 0 }])).toBe(false); // a fifth, on a corner
	});
});

describe('resized', () => {
	it('moves the right and bottom sides, keeping the top-left and corner order', () => {
		const q = [{ x: 400, y: 600 }, { x: 100, y: 600 }, { x: 100, y: 200 }, { x: 400, y: 200 }];
		expect(resized(q, 1000, 50)).toEqual([{ x: 1100, y: 250 }, { x: 100, y: 250 }, { x: 100, y: 200 }, { x: 1100, y: 200 }]);
	});
});

describe('editorKey', () => {
	const press = (key: string, mods: Partial<Record<'ctrlKey' | 'metaKey' | 'shiftKey' | 'altKey', boolean>> = {}) =>
		editorKey({ key, ctrlKey: false, metaKey: false, shiftKey: false, altKey: false, ...mods });
	it.each(Object.entries({ v: 'edit', w: 'walls', r: 'room', t: 'table', s: 'stock-area', k: 'rack-space', p: 'sockets' }))('%s picks the %s tool, in either case', (key, tool) => {
		expect(TOOL_KEYS[key as keyof typeof TOOL_KEYS]).toBe(tool);
		expect(press(key)).toEqual({ tool });
		expect(press(key.toUpperCase(), { shiftKey: true })).toEqual({ tool });
	});
	it.each([
		['Escape', {}, 'cancel'],
		['Delete', {}, 'delete'],
		['f', {}, 'fit'],
		['z', { ctrlKey: true }, 'undo'],
		['z', { metaKey: true }, 'undo'],
		['Z', { ctrlKey: true, shiftKey: true }, 'redo'],
		['y', { ctrlKey: true }, 'redo'],
		['z', {}, undefined],
		['y', {}, undefined],
		['v', { ctrlKey: true }, undefined],
		['f', { metaKey: true }, undefined],
		['z', { ctrlKey: true, altKey: true }, undefined],
		['v', { altKey: true }, undefined],
		['constructor', {}, undefined],
		['Enter', {}, undefined]
	])('%s with %j -> %j', (key, mods, want) => {
		expect(press(key, mods)).toEqual(want);
	});
});

describe('sizeText', () => {
	it('gives a segment its length, rounded', () => {
		expect(sizeText([{ x: 0, y: 0 }, { x: 300, y: 400 }])).toBe('500 mm');
		expect(sizeText([{ x: 0, y: 0 }, { x: 100, y: 100 }])).toBe('141 mm');
	});
	it('gives a shape its box, width then depth', () => {
		expect(sizeText(rectQuad({ x: 100, y: 200 }, 3000, 2000))).toBe('3000 × 2000 mm');
		expect(sizeText([{ x: 0, y: 0 }, { x: 300, y: 0 }, { x: 0, y: 400 }])).toBe('300 × 400 mm');
	});
});

describe('samePoints', () => {
	const a = [{ x: 1, y: 2 }, { x: 3, y: 4 }];
	it('compares point by point', () => {
		expect(samePoints(a, [{ x: 1, y: 2 }, { x: 3, y: 4 }])).toBe(true);
		expect(samePoints(a, [{ x: 1, y: 2 }, { x: 9, y: 4 }])).toBe(false);
		expect(samePoints(a, [{ x: 1, y: 2 }, { x: 3, y: 9 }])).toBe(false);
	});
});

describe('samePoints with different lengths', () => {
	it('compares the whole list', () => {
		const p = { x: 1, y: 2 };
		expect(samePoints([], [p])).toBe(false);
		expect(samePoints([p], [])).toBe(false);
		expect(samePoints([], [])).toBe(true);
	});
});

describe('heldBy', () => {
	// A 3 x 2 m room at (1000, 1000); its contents are in its frame.
	const room = rectQuad({ x: 1000, y: 1000 }, 3000, 2000);
	const left = { name: 'left', quad: rectQuad({ x: 0, y: 0 }, 500, 500) };
	const right = { name: 'right', quad: rectQuad({ x: 1500, y: 200 }, 500, 500) };
	const low = { name: 'low', quad: rectQuad({ x: 200, y: 1000 }, 300, 600) };
	const shapes = [left, right, low];
	const to = (w: number, d: number) => rectQuad({ x: 1000, y: 1000 }, w, d);
	it('names the shape flush against the side that stopped', () => {
		expect(heldBy(shapes, to(1000, 2000), to(2000, 2000))).toBe(right);
		expect(heldBy(shapes, to(3000, 1000), to(3000, 1600))).toBe(low);
	});
	it('looks at the sides that stopped only: one that went where asked names nothing', () => {
		// The width went where asked, flush with `right`; only the depth stopped.
		expect(heldBy(shapes, to(2000, 1000), to(2000, 1600))).toBe(low);
		expect(heldBy(shapes, to(2000, 2000), to(2000, 2000))).toBeUndefined();
	});
	it('measures in the frame riding corner 0', () => {
		// Corner 0 dragged right carries the contents: the far side, 2000 from it, meets `right`.
		const asked = [{ x: 3500, y: 1000 }, room[1], room[2], room[3]];
		const got = [{ x: 2000, y: 1000 }, room[1], room[2], room[3]];
		expect(heldBy([right], asked, got)).toBe(right);
		expect(heldBy([left], asked, got)).toBeUndefined();
	});
	it('names a rotated shape whose limiting edge is rounded to a millimetre', () => {
		const blocker = { name: 'Rack', quad: rectQuad({ x: 100, y: 100 }, 899.6, 600) };
		const pastEdge = { name: 'Other', quad: rectQuad({ x: 100, y: 100 }, 898.9, 600) };
		expect(heldBy([pastEdge, blocker], to(700, 2000), to(1000, 2000))).toBe(blocker);
		const opposite = { name: 'Other side', quad: rectQuad({ x: 100, y: 100 }, 901, 600) };
		expect(heldBy([opposite], to(700, 2000), to(1000, 2000))).toBe(opposite);
	});
	it('names nothing when no shape is flush', () => {
		expect(heldBy(shapes, to(1000, 2000), to(2500, 2000))).toBeUndefined();
		expect(heldBy([], to(1000, 2000), to(2000, 2000))).toBeUndefined();
	});
});
