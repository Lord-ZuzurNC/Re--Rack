import { describe, expect, it } from 'vitest';
import { buildingCounts } from './inventory';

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
		{ parent_type: 'rack-space', parent_id: 30, free: 10 },
		{ parent_type: 'rack-space', parent_id: 32, free: 2.5 },
		{ parent_type: 'stock-area', parent_id: 20, free: 42 }, // stored, not placed (20 is also a room's id)
		{ parent_type: 'rack-space', parent_id: 33 } // free U unknown: none counted
	]
};

describe('buildingCounts', () => {
	const count = buildingCounts(lists);
	it('counts what a building holds through each container chain', () => {
		expect(count(1)).toEqual({ floors: 2, rooms: 2, stock: 2, racks: 2, spaces: 3, free: 12.5 });
		expect(count(2)).toEqual({ floors: 1, rooms: 1, stock: 1, racks: 1, spaces: 1, free: 0 });
	});
	it('is all zeros for an empty building or an unknown id', () => {
		const zero = { floors: 0, rooms: 0, stock: 0, racks: 0, spaces: 0, free: 0 };
		expect(count(3)).toEqual(zero);
		expect(buildingCounts({ floors: [], rooms: [], rackSpaces: [], stockAreas: [], racks: [] })(1)).toEqual(zero);
	});
});
