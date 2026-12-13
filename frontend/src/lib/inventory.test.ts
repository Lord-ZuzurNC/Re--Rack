import { describe, expect, it } from 'vitest';
import { buildingCounts, sortBy } from './inventory';

// Building 1: floors 10, 11; rooms 20 (floor 10), 21 (floor 11); rack-spaces 30, 31 (room 20), 32 (room 21).
// Building 2: floor 12, room 22, rack-space 33. Building 3: nothing.
const lists = {
	floors: [
		{ id: 10, building_id: 1 },
		{ id: 11, building_id: 1 },
		{ id: 12, building_id: 2 }
	],
	rooms: [
		{ id: 20, floor_id: 10 },
		{ id: 21, floor_id: 11 },
		{ id: 22, floor_id: 12 }
	],
	rackSpaces: [
		{ id: 30, room_id: 20 },
		{ id: 31, room_id: 20 },
		{ id: 32, room_id: 21 },
		{ id: 33, room_id: 22 }
	],
	stockAreas: [
		{ parent_type: 'room', parent_id: 20 },
		{ parent_type: 'floor', parent_id: 11 }, // on the floor, outside any room
		{ parent_type: 'floor', parent_id: 12 }
	],
	racks: [
		{ parent_type: 'rack-space', parent_id: 30, free: 10, largest: 6 },
		{ parent_type: 'rack-space', parent_id: 32, free: 2.5, largest: 2.5 },
		{ parent_type: 'stock-area', parent_id: 20, free: 42, largest: 42 }, // stored, not placed (20 is also a room's id)
		{ parent_type: 'rack-space', parent_id: 33 }, // free U unknown: none counted
		{ parent_type: 'rack-space', parent_id: 31, free: 0 }
	]
};

describe('buildingCounts', () => {
	const count = buildingCounts(lists);
	it('counts what a building holds through each container chain', () => {
		expect(count(1)).toEqual({ floors: 2, rooms: 2, stock: 2, racks: 3, spaces: 3, free: 12.5, freeRacks: 2, largest: 6 });
		expect(count(2)).toEqual({ floors: 1, rooms: 1, stock: 1, racks: 1, spaces: 1, free: 0, freeRacks: 0, largest: 0 });
	});
	it('counts available U even if the contiguous run is unknown', () => {
		const racks = [{ parent_type: 'rack-space', parent_id: 30, free: 1 }];
		expect(buildingCounts({ ...lists, racks })(1)).toMatchObject({ free: 1, freeRacks: 1, largest: 0 });
	});
	it('is all zeros for an empty building or an unknown id', () => {
		const zero = { floors: 0, rooms: 0, stock: 0, racks: 0, spaces: 0, free: 0, freeRacks: 0, largest: 0 };
		expect(count(3)).toEqual(zero);
		expect(buildingCounts({ floors: [], rooms: [], rackSpaces: [], stockAreas: [], racks: [] })(1)).toEqual(zero);
	});
});

describe('sortBy', () => {
	const rows = [
		{ name: 'B10', free: 1.5 },
		{ name: 'B2', free: 10 },
		{ name: 'a', free: 1.25 }
	];
	it('sorts names with their numbers in order, either way', () => {
		expect(sortBy(rows, 'name', false).map((r) => r.name)).toEqual(['a', 'B2', 'B10']);
		expect(sortBy(rows, 'name', true).map((r) => r.name)).toEqual(['B10', 'B2', 'a']);
	});
	it('sorts counts by value, not as text, either way', () => {
		expect(sortBy(rows, 'free', false).map((r) => r.free)).toEqual([1.25, 1.5, 10]);
		expect(sortBy(rows, 'free', true).map((r) => r.free)).toEqual([10, 1.5, 1.25]);
	});
	it('leaves the list it was given as it was', () => {
		sortBy(rows, 'name', false);
		expect(rows.map((r) => r.name)).toEqual(['B10', 'B2', 'a']);
	});
});
