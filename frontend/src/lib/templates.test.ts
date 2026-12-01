import { describe, expect, it } from 'vitest';
import { captureLayout, hasPowerSupplies, type Layout, type Rack, type Supply } from './templates';
import { rectQuad, type RackSpace, type Room, type Shaped } from './plan';

const quad = rectQuad({ x: 0, y: 0 }, 1000, 500);
const floors = [
	{ id: 1, name: 'F1' },
	{ id: 2, name: 'F2' }
];
const rooms: Room[] = [
	{ id: 10, name: 'R', floor_id: 1, corners: quad },
	{ id: 11, name: 'Elsewhere', floor_id: 99, corners: null }
];
const tables: Shaped[] = [{ id: 20, name: 'T', room_id: 10, corners: quad }];
const stockAreas: Shaped[] = [
	{ id: 30, name: 'S', room_id: 10, corners: quad },
	{ id: 31, name: 'Other', room_id: 11, corners: null }
];
const rackSpaces: RackSpace[] = [
	{ id: 40, name: 'RS1', room_id: 10, x: 100, y: 200, orientation: 90 },
	{ id: 41, name: 'RS2', room_id: 10, x: null, y: null, orientation: 0 }
];
const racks: Rack[] = [
	{ id: 50, name: 'K', parent_type: 'rack-space', parent_id: 40, height: 42, shape: '4-posts' },
	{ id: 51, name: 'Parked', parent_type: 'stock-area', parent_id: 41, height: 12, shape: '2-posts' }
];
const pdu = { outlet_count: 8, socket_type: 'IEC 60320 C13', size_u: 1, power_mode: 'single' };
const supplies: Supply[] = [
	{ id: 60, name: 'P0', parent_type: 'rack', parent_id: 50, mount_mode: '0u', u_position: null, ...pdu },
	{ id: 61, name: 'PU', parent_type: 'rack', parent_id: 50, mount_mode: 'rack-u', u_position: 3, ...pdu },
	{ id: 62, name: 'Wall', parent_type: 'power-socket', parent_id: 1, mount_mode: null, u_position: null, ...pdu }
];

describe('captureLayout', () => {
	const layout = captureLayout([{ x: 0, y: 0 }, { x: 100, y: 0 }], floors, rooms, tables, stockAreas, rackSpaces, racks, supplies);

	it('keeps the walls and every floor, empty ones included', () => {
		expect(layout.walls).toEqual([{ x: 0, y: 0 }, { x: 100, y: 0 }]);
		expect(layout.floors!.map((f) => f.name)).toEqual(['F1', 'F2']);
		expect(layout.floors![1].rooms).toEqual([]);
	});

	it("keeps only the building's own rooms and what sits in them, with no ids", () => {
		expect(layout.floors![0].rooms).toEqual([
			{
				name: 'R',
				corners: quad,
				stock_areas: [{ name: 'S', corners: quad }],
				tables: [{ name: 'T', corners: quad }],
				rack_spaces: [
					{
						name: 'RS1',
						x: 100,
						y: 200,
						orientation: 90,
						rack: {
							name: 'K',
							height: 42,
							shape: '4-posts',
							power_supplies: [
								{ name: 'P0', mount_mode: '0u', u_position: null, ...pdu },
								{ name: 'PU', mount_mode: 'rack-u', u_position: 3, ...pdu }
							]
						}
					},
					{ name: 'RS2', x: null, y: null, orientation: 0, rack: null }
				]
			}
		]);
	});

	it('stores no walls as null', () => {
		expect(captureLayout([], [], [], [], [], [], [], []).walls).toBeNull();
	});
});

describe('hasPowerSupplies', () => {
	it.each<[string, Layout, boolean]>([
		['nulls everywhere (as the server sends empty lists)', { walls: null, floors: null }, false],
		['a floor with no rooms', { walls: null, floors: [{ name: 'F', rooms: null }] }, false],
		[
			'racks without supplies',
			{ walls: null, floors: [{ name: 'F', rooms: [{ name: 'R', corners: null, stock_areas: null, tables: null, rack_spaces: [{ name: 'S', x: 0, y: 0, orientation: 0, rack: { name: 'K', height: 42, shape: '4-posts', power_supplies: null } }] }] }] },
			false
		],
		['the captured layout above', captureLayout([], floors, rooms, tables, stockAreas, rackSpaces, racks, supplies), true]
	])('%s: %s', (_, layout, want) => {
		expect(hasPowerSupplies(layout)).toBe(want);
	});
});
