import { beforeAll, describe, expect, it } from 'vitest';
import { captureLayout, readTemplateFile, TEMPLATE_EXT, templateFile, type Layout, type Rack, type Supply } from './templates';
import { rectQuad, type RackSpace, type Room, type Shaped, type StockArea } from './plan';

const quad = rectQuad({ x: 0, y: 0 }, 1000, 500);
const floors = [
	{ id: 1, name: 'F1' },
	{ id: 2, name: 'F2' }
];
const rooms: Room[] = [
	{ id: 10, name: 'R', floor_id: 1, corners: quad },
	{ id: 11, name: 'Elsewhere', floor_id: 99, corners: null }
];
const tables: Shaped[] = [
	{ id: 20, name: 'T', room_id: 10, corners: quad },
	{ id: 21, name: 'Next door', room_id: 11, corners: null }
];
const stockAreas: StockArea[] = [
	{ id: 30, name: 'S', parent_type: 'room', parent_id: 10, corners: quad },
	{ id: 31, name: 'Other', parent_type: 'room', parent_id: 11, corners: null },
	{ id: 32, name: 'Hall', parent_type: 'floor', parent_id: 2, corners: quad }, // on F2, outside any room
	{ id: 33, name: 'Same id', parent_type: 'floor', parent_id: 10, corners: quad } // floor 10 is not room 10
];
const rackSpaces: RackSpace[] = [
	{ id: 40, name: 'RS1', room_id: 10, x: 100, y: 200, orientation: 90 },
	{ id: 41, name: 'RS2', room_id: 10, x: null, y: null, orientation: 0 },
	{ id: 42, name: 'Next door', room_id: 11, x: 0, y: 0, orientation: 0 }
];
const racks: Rack[] = [
	{ id: 50, name: 'K', parent_type: 'rack-space', parent_id: 40, height: 42, shape: '4-posts' },
	{ id: 51, name: 'Parked', parent_type: 'stock-area', parent_id: 41, height: 12, shape: '2-posts' }
];
const pdu = { outlet_count: 8, socket_type: 'IEC 60320 C13', size_u: 1, power_mode: 'single' };
const supplies: Supply[] = [
	{ id: 60, name: 'P0', parent_type: 'rack', parent_id: 50, mount_mode: '0u', u_position: null, ...pdu },
	{ id: 61, name: 'PU', parent_type: 'rack', parent_id: 50, mount_mode: 'rack-u', u_position: 3, ...pdu },
	{ id: 62, name: 'Wall', parent_type: 'power-socket', parent_id: 1, mount_mode: null, u_position: null, ...pdu },
	{ id: 63, name: 'Other rack', parent_type: 'rack', parent_id: 51, mount_mode: '0u', u_position: null, ...pdu },
	{ id: 64, name: 'Stocked', parent_type: 'stock-area', parent_id: 50, mount_mode: null, u_position: null, ...pdu } // stock-area 50, not rack 50
];

describe('captureLayout', () => {
	// Built in a hook, not at collection, so a capture that throws fails the tests.
	let layout: Layout;
	beforeAll(() => {
		layout = captureLayout([{ x: 0, y: 0 }, { x: 100, y: 0 }], floors, rooms, tables, stockAreas, rackSpaces, racks, supplies);
	});

	it('keeps the walls and every floor, empty ones included', () => {
		expect(layout.walls).toEqual([{ x: 0, y: 0 }, { x: 100, y: 0 }]);
		expect(layout.floors!.map((f) => f.name)).toEqual(['F1', 'F2']);
		expect(layout.floors![1].rooms).toEqual([]);
	});

	it("keeps a floor's stock-areas outside any room on that floor", () => {
		expect(layout.floors!.map((f) => f.stock_areas)).toEqual([[], [{ name: 'Hall', corners: quad }]]);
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

it('captures a room grown past 4 corners with every corner, in order', () => {
	const hex = [[0, 0], [1500, -1000], [3000, 0], [3000, 2000], [1500, 2500], [0, 2000]].map(([x, y]) => ({ x, y }));
	const layout = captureLayout([], [floors[0]], [{ id: 10, name: 'R', floor_id: 1, corners: hex }], [], [], [], [], []);
	expect(layout.floors![0].rooms![0].corners).toEqual(hex);
});

describe('template files', () => {
	const layout: Layout = { walls: [{ x: 0, y: 0 }, { x: 100, y: 0 }], floors: [{ name: 'F1', rooms: null }] };
	it('are saved as .rrtmp', () => {
		expect(TEMPLATE_EXT).toBe('.rrtmp');
	});
	it('hold the name and layout as JSON, nothing else', () => {
		const text = templateFile({ id: 4, name: 'Lab', layout, seeded: true } as Parameters<typeof templateFile>[0]);
		expect(JSON.parse(text)).toEqual({ name: 'Lab', layout });
	});
	it('read back to what was saved', () => {
		expect(readTemplateFile(templateFile({ name: 'Lab', layout }))).toEqual({ name: 'Lab', layout });
	});
	it('drop any other key when read', () => {
		expect(readTemplateFile('{"id": 3, "seeded": true, "name": "", "layout": null}')).toEqual({ name: '', layout: null });
	});
	it.each(['"Lab"', '12', 'null', '[]', '{"name": "Lab"}', '{"layout": {}}'])('refuse %s, short of a name and a layout', (text) => {
		expect(() => readTemplateFile(text)).toThrow('Not a building template file: it needs a name and a layout.');
	});
	it('refuse what is not JSON', () => {
		expect(() => readTemplateFile('walls: []')).toThrow(SyntaxError);
	});
});
