import { describe, expect, it } from 'vitest';
import { columns, defaultStockArea, heightU, mountFields, PATHS, railsOf, SOCKET_TYPES, type Item, type Kind, type MountForm, type Placed } from './rack';

const item = (id: number, fields: Partial<Item>): Item => ({
	id,
	name: `i${id}`,
	parent_type: 'rack',
	parent_id: 1,
	u_position: null,
	...fields
});
const p = (kind: Kind, i: Item): Placed => ({ kind, item: i });

describe('PATHS', () => {
	it('maps kinds to API resources', () => {
		expect(PATHS).toEqual({ server: 'servers', equipment: 'equipment', 'power-supply': 'power-supplies' });
	});
});

describe('heightU', () => {
	it('reads size on a server, size_u on anything else', () => {
		expect(heightU(p('server', item(1, { size: 3, size_u: 9 })))).toBe(3);
		expect(heightU(p('equipment', item(1, { size: 9, size_u: 2 })))).toBe(2);
		expect(heightU(p('power-supply', item(1, { size_u: 1 })))).toBe(1);
	});
});

describe('railsOf', () => {
	it.each<[string, Placed, string[]]>([
		['front server', p('server', item(1, { u_position: 1, depth: 'front', rail: 'front' })), ['front']],
		['rear equipment', p('equipment', item(1, { u_position: 1, depth: 'front', rail: 'rear' })), ['rear']],
		['front-to-rear', p('server', item(1, { u_position: 1, depth: 'front-to-rear', rail: null })), ['front', 'rear']],
		['rack-u power-supply', p('power-supply', item(1, { u_position: 1, mount_mode: 'rack-u' })), ['rear']],
		['0u power-supply', p('power-supply', item(1, { mount_mode: '0u' })), []],
		['never placed', p('server', item(1, { depth: 'front-to-rear' })), []]
	])('%s', (_, placed, want) => {
		expect(railsOf(placed)).toEqual(want);
	});
});

describe('columns', () => {
	it('lists each rail top first and the rest apart, without changing the input', () => {
		const low = p('server', item(1, { u_position: 1, depth: 'front', rail: 'front' }));
		const full = p('equipment', item(2, { u_position: 3.5, depth: 'front-to-rear', rail: null }));
		const pdu = p('power-supply', item(3, { u_position: 2, mount_mode: 'rack-u' }));
		const zero = p('power-supply', item(4, { mount_mode: '0u' }));
		const high = p('server', item(5, { u_position: 10, depth: 'front', rail: 'front' }));
		const input = [low, full, pdu, zero, high];
		expect(columns(input)).toEqual({ front: [high, full, low], rear: [full, pdu], off: [zero] });
		expect(input).toEqual([low, full, pdu, zero, high]);
	});
});

describe('defaultStockArea', () => {
	const areas = [
		{ id: 1, parent_type: 'room', parent_id: 10 },
		{ id: 2, parent_type: 'room', parent_id: 20 },
		{ id: 3, parent_type: 'room', parent_id: 20 },
		{ id: 4, parent_type: 'floor', parent_id: 10 } // a floor's, same id as room 10: not that room's
	];
	it.each<[number | undefined, number | null]>([
		[10, 1],
		[20, null],
		[30, null],
		[undefined, null]
	])('room %s -> %s', (room, want) => {
		expect(defaultStockArea(areas, room)).toBe(want);
	});
});

describe('mountFields', () => {
	const f: MountForm = { size: 2, depth: 'front', rail: 'rear', outlets: 8, socketType: 'IEC 60320 C19', mountMode: 'rack-u', uPosition: 4.5 };
	it.each<[string, Kind, Partial<MountForm>, Record<string, unknown>]>([
		['front server', 'server', {}, { size: 2, depth: 'front', u_position: 4.5, rail: 'rear' }],
		['front-to-rear server, no rail', 'server', { depth: 'front-to-rear' }, { size: 2, depth: 'front-to-rear', u_position: 4.5, rail: null }],
		['equipment uses size_u', 'equipment', {}, { size_u: 2, depth: 'front', u_position: 4.5, rail: 'rear' }],
		['rack-u power-supply', 'power-supply', {}, { size_u: 2, outlet_count: 8, socket_type: 'IEC 60320 C19', mount_mode: 'rack-u', u_position: 4.5 }],
		['0U power-supply, no position', 'power-supply', { mountMode: '0u' }, { size_u: 2, outlet_count: 8, socket_type: 'IEC 60320 C19', mount_mode: '0u', u_position: null }]
	])('%s', (_, kind, over, want) => {
		expect(mountFields(kind, { ...f, ...over })).toEqual(want);
	});
	it('lists the DESIGN socket types', () => {
		expect(SOCKET_TYPES).toEqual(['IEC 60320 C13', 'IEC 60320 C19', 'CEE 7/5 Type E+F', 'IEC 60309 32/30 3+E', 'IEC 60309 32/30 4+E']);
	});
});
