import { describe, expect, it } from 'vitest';
import { columns, defaultStockArea, heightU, PATHS, railsOf, type Item, type Kind, type Placed } from './rack';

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
		{ id: 1, room_id: 10 },
		{ id: 2, room_id: 20 },
		{ id: 3, room_id: 20 }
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
