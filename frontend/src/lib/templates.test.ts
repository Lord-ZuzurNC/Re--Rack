import { describe, expect, it } from 'vitest';
import { VERSION } from './about';
import { captureLayout, contentsOf, contentsText, firstRackName, nameFull, nextTemplateName, readTemplateFile, thumbnail, TEMPLATE_EXT, TEMPLATE_KEEPS, TEMPLATE_NAME_MAX, templateFile, templatesIntro, type Layout, type Rack, type Supply } from './templates';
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
	const capture = () => captureLayout([{ x: 0, y: 0 }, { x: 100, y: 0 }], floors, rooms, tables, stockAreas, rackSpaces, racks, supplies);

	it('keeps the walls and every floor, empty ones included', () => {
		const layout = capture();
		expect(layout.walls).toEqual([{ x: 0, y: 0 }, { x: 100, y: 0 }]);
		expect(layout.floors!.map((f) => f.name)).toEqual(['F1', 'F2']);
		expect(layout.floors![1].rooms).toEqual([]);
	});

	it("keeps a floor's stock-areas outside any room on that floor", () => {
		expect(capture().floors!.map((f) => f.stock_areas)).toEqual([[], [{ name: 'Hall', corners: quad }]]);
	});

	it("keeps only the building's own rooms and what sits in them, with no ids", () => {
		expect(capture().floors![0].rooms).toEqual([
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
	it('hold the name, layout, format version and origin', () => {
		const exported = new Date('2026-12-08T09:10:11Z');
		const text = templateFile({ id: 4, name: 'Lab', layout, seeded: true } as Parameters<typeof templateFile>[0], exported);
		expect(JSON.parse(text)).toEqual({ name: 'Lab', layout, format_version: 1, origin: { app_version: VERSION, exported_at: exported.toISOString() } });
	});
	it('read back to what was saved', () => {
		expect(readTemplateFile(templateFile({ name: 'Lab', layout }))).toEqual({ name: 'Lab', layout });
	});
	it('drop any other key when read', () => {
		expect(readTemplateFile('{"id": 3, "seeded": true, "name": " Lab ", "layout": null}')).toEqual({ name: 'Lab', layout: null });
	});
	it.each(['"Lab"', '12', 'null', '[]', '{"name": "Lab"}', '{"layout": {}}'])('refuse %s, short of a name and a layout', (text) => {
		expect(() => readTemplateFile(text)).toThrow('This template file needs a name and a layout.');
	});
	it.each(['12', '""', '"  "'])('refuse %s as a name', (name) => {
		expect(() => readTemplateFile(`{"name":${name},"layout":null}`)).toThrow('This template file needs a name. Add one or export the template again.');
	});
	it('explains unreadable JSON without showing the parser error', () => {
		expect(() => readTemplateFile('walls: []')).toThrow('This file could not be read as JSON. Choose a .rrtmp or .json template export.');
	});
});

it('suggests the first unoccupied copy name, starting at two', () => {
	expect(nextTemplateName('Lab', ['Lab', 'lab (2)'])).toBe('Lab (2)');
	expect(nextTemplateName('Lab', ['Lab', 'Lab (2)', 'Lab (3)', 'Lab (5)'])).toBe('Lab (4)');
});

describe('template contents', () => {
	const rack = { name: 'R1', height: 42, shape: '4-posts', power_supplies: null };
	const l: Layout = {
		walls: [{ x: 0, y: 0 }, { x: 5000, y: 0 }, { x: 5000, y: 3000 }, { x: 0, y: 3000 }, { x: 0, y: 0 }],
		floors: [
			{
				name: 'F1',
				stock_areas: [{ name: 'dock', corners: null }],
				rooms: [
					{
						name: 'A',
						corners: rectQuad({ x: 1000, y: 500 }, 3000, 2000),
						stock_areas: [{ name: 's', corners: null }],
						tables: [{ name: 't', corners: null }, { name: 'u', corners: null }],
						rack_spaces: [{ name: 'rs1', x: 500, y: 600, orientation: 0, rack }, { name: 'rs2', x: null, y: null, orientation: 0, rack: null }]
					},
					{ name: 'B', corners: null, stock_areas: null, tables: null, rack_spaces: null }
				]
			},
			{ name: 'F2', rooms: null }
		]
	};
	it('counts what it creates', () => {
		expect(contentsOf(l)).toEqual({ floors: 2, rooms: 2, rackSpaces: 2, racks: 1, tables: 2, stockAreas: 2 });
		expect(contentsText(l)).toBe('2 floors, 2 rooms, 2 rack-spaces (1 rack), 2 tables, 2 stock-areas');
	});
	it('names the first rack it creates, for the prefix example', () => {
		const room = (rack_spaces: NonNullable<Layout['floors']>[number]['rooms'] extends (infer R)[] | null ? R extends { rack_spaces: infer S } ? S : never : never) => ({ name: 'A', corners: null, stock_areas: null, tables: null, rack_spaces });
		const space = (r: typeof rack | null) => ({ name: 'x', x: 0, y: 0, orientation: 0, rack: r });
		expect(firstRackName(l)).toBe('R1');
		expect(firstRackName({ walls: null, floors: [{ name: 'F', rooms: null }, { name: 'G', rooms: [room(null), room([space(null), space({ ...rack, name: 'R9' }), space(rack)])] }] })).toBe('R9');
		expect(firstRackName({ walls: null, floors: [{ name: 'F', rooms: [room([space(null)])] }] })).toBe('');
		expect(firstRackName({ walls: null, floors: null })).toBe('');
	});
	it('leaves zeros out, and says walls only for none', () => {
		expect(contentsText({ walls: null, floors: [{ name: 'F', rooms: [{ name: 'A', corners: null, stock_areas: null, tables: null, rack_spaces: [{ name: 'x', x: 0, y: 0, orientation: 0, rack: null }] }] }] })).toBe('1 floor, 1 room, 1 rack-space');
		expect(contentsText({ walls: null, floors: null })).toBe('Walls only');
	});
	it('counts one floor without naming the floor, and says empty for none', () => {
		expect(contentsText({ walls: null, floors: [{ name: 'F', rooms: [{ name: 'A', corners: null, stock_areas: null, tables: null, rack_spaces: [{ name: 'x', x: 0, y: 0, orientation: 0, rack: null }] }] }] }, false)).toBe('1 room, 1 rack-space');
		expect(contentsText({ walls: null, floors: [{ name: 'F', rooms: null }] }, false)).toBe('Empty');
		expect(contentsText({ walls: null, floors: [{ name: 'F', rooms: null }] })).toBe('1 floor');
	});
	it('says what a template keeps, and introduces the gallery by role', () => {
		expect(TEMPLATE_KEEPS).toContain('leaves out projects, tags, power-sockets');
		expect(templatesIntro('admin')).toBe('Reuse saved building layouts: Use one to create a building from it.');
		expect(templatesIntro('tech')).toBe('Save, import and edit building layouts. Only an admin can create a building from one.');
		expect(templatesIntro('viewer')).toBe('Saved building layouts. Only an admin can create a building from one.');
		expect(templatesIntro(undefined)).toBe('Saved building layouts. Only an admin can create a building from one.');
	});
	it('tells when a name fills the limit, counting characters not code units', () => {
		expect(nameFull('x'.repeat(TEMPLATE_NAME_MAX - 1))).toBe(false);
		expect(nameFull('x'.repeat(TEMPLATE_NAME_MAX))).toBe(true);
		expect(nameFull('😀'.repeat(TEMPLATE_NAME_MAX - 1))).toBe(false);
	});
	it('draws the first floor on the plan: walls, rooms with corners, placed rack-spaces in their room', () => {
		const th = thumbnail(l)!;
		expect(th.box).toEqual({ x: 0, y: 0, w: 5000, h: 3000 });
		expect(th.walls).toBe('0,0 5000,0 5000,3000 0,3000 0,0');
		expect(th.rooms).toEqual(['1000,500 4000,500 4000,2500 1000,2500']);
		// rs1 at 500,600 in room A, whose origin is 1000,500: centred on 1500,1100.
		expect(th.racks).toEqual([{ points: '1200,600 1800,600 1800,1600 1200,1600', full: true }]);
		expect(thumbnail({ ...l, walls: [{ x: 0, y: 0 }, { x: 10, y: 0 }] })).toBeNull();
		expect(thumbnail({ ...l, walls: null })).toBeNull();
		const tri = [{ x: 1000, y: 500 }, { x: 3000, y: 500 }, { x: 1000, y: 2000 }];
		expect(thumbnail({ walls: tri, floors: null })).toEqual({ box: { x: 1000, y: 500, w: 2000, h: 1500 }, walls: '1000,500 3000,500 1000,2000', rooms: [], racks: [] });
		expect(thumbnail({ walls: tri, floors: [] })!.rooms).toEqual([]);
		expect(thumbnail({ walls: tri, floors: [{ name: 'F', rooms: null }] })!.rooms).toEqual([]);
		// An empty rack-space is drawn hollow; one missing a coordinate, or a room listing none, is left out.
		const rs = (x: number | null, y: number | null) => ({ name: 'r', x, y, orientation: 90, rack: null });
		const one = thumbnail({ walls: tri, floors: [{ name: 'F', rooms: [
			{ name: 'A', corners: rectQuad({ x: 0, y: 0 }, 3000, 3000), stock_areas: null, tables: null, rack_spaces: [rs(1000, 1000), rs(1000, null), rs(null, 1000)] },
			{ name: 'B', corners: rectQuad({ x: 0, y: 0 }, 10, 10), stock_areas: null, tables: null, rack_spaces: null }
		] }] })!;
		expect(one.racks).toEqual([{ points: '1500,700 1500,1300 500,1300 500,700', full: false }]);
	});
});

it('accepts 80 characters after trimming and refuses longer imported names', () => {
	const limit = 'é'.repeat(80);
	expect(readTemplateFile(JSON.stringify({ name: ` ${limit} `, layout: null })).name).toBe(limit);
	expect(() => readTemplateFile(JSON.stringify({ name: limit + 'x', layout: null }))).toThrow('Shorten the template name to 80 characters and try again.');
});

it('reserves room for the numbered copy suffix', () => {
	const base = 'a'.repeat(75) + ' ' + 'b'.repeat(4);
	expect(nextTemplateName(base, [])).toBe('a'.repeat(75) + ' (2)');
	expect(nextTemplateName('a'.repeat(80), ['a'.repeat(76) + ' (2)'])).toBe('a'.repeat(76) + ' (3)');
});
