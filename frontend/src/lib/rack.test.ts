import { describe, expect, it } from 'vitest';
import { editMountFields, itemLabel, neighbours, fitsSlot, nearestSlot, slotBlocker, slotFromQuery, columns, defaultStockArea, heightU, mountFields, mountFormOf, newMountForm, placeFields, PATHS, railsOf, SOCKET_TYPES, type Item, type Kind, type MountForm, type Placed } from './rack';

const item = (id: number, fields: Partial<Item>): Item => ({
	id,
	name: `i${id}`,
	parent_type: 'rack',
	parent_id: 1,
	u_position: null,
	tags: [],
	...fields
});
const p = (kind: Kind, i: Item): Placed => ({ kind, item: i });

describe('move guidance', () => {
	const placed = p('server', item(1, { u_position: 3, size: 2, depth: 'half', rail: 'front' }));

	it('finds the named occupant on the proposed rail and ignores touching edges', () => {
		const slot = { u: 2.5, size: 1, rails: ['front'] as const };
		expect(slotBlocker(slot, [placed])).toBe(placed);
		expect(slotBlocker({ ...slot, u: 2 }, [placed])).toBeUndefined();
		expect(slotBlocker({ ...slot, u: 5 }, [placed])).toBeUndefined();
		expect(slotBlocker({ ...slot, rails: ['rear'] }, [placed])).toBeUndefined();
	});

	it('finds the closest free half-U on the selected rails, preferring the lower start in a tie', () => {
		const slot = { u: 3.5, size: 1, rails: ['front'] as const };
		expect(nearestSlot(slot, 9, [placed])).toBe(2);
		expect(nearestSlot({ ...slot, u: 4 }, 9, [placed])).toBe(5);
		expect(nearestSlot({ ...slot, u: 1.5 }, 9, [placed])).toBe(1.5);
		expect(nearestSlot({ ...slot, u: 9.5 }, 9, [placed])).toBe(9);
		expect(nearestSlot({ ...slot, u: 4.5, size: 2 }, 9, [p('server', item(2, { u_position: 4.5, size: 1, depth: 'half', rail: 'front' }))])).toBe(5.5);
		expect(nearestSlot({ ...slot, rails: ['front', 'rear'], size: 1 }, 4, [
			p('server', item(1, { u_position: 1, size: 2, depth: 'half', rail: 'front' })),
			p('server', item(2, { u_position: 3, size: 2, depth: 'half', rail: 'rear' }))
		])).toBeUndefined();
	});
});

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
		['front server', p('server', item(1, { u_position: 1, depth: 'half', rail: 'front' })), ['front']],
		['rear equipment', p('equipment', item(1, { u_position: 1, depth: 'half', rail: 'rear' })), ['rear']],
		['full', p('server', item(1, { u_position: 1, depth: 'full', rail: null })), ['front', 'rear']],
		['rack-u power-supply', p('power-supply', item(1, { u_position: 1, mount_mode: 'rack-u' })), ['rear']],
		['0u power-supply', p('power-supply', item(1, { mount_mode: '0u' })), []],
		['never placed', p('server', item(1, { depth: 'full' })), []]
	])('%s', (_, placed, want) => {
		expect(railsOf(placed)).toEqual(want);
	});
});

describe('columns', () => {
	it('lists each rail top first and the rest apart, without changing the input', () => {
		const low = p('server', item(1, { u_position: 1, depth: 'half', rail: 'front' }));
		const full = p('equipment', item(2, { u_position: 3.5, depth: 'full', rail: null }));
		const pdu = p('power-supply', item(3, { u_position: 2, mount_mode: 'rack-u' }));
		const zero = p('power-supply', item(4, { mount_mode: '0u' }));
		const high = p('server', item(5, { u_position: 10, depth: 'half', rail: 'front' }));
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
	const f: MountForm = { size: 2, depth: 'half', rail: 'rear', outlets: 8, socketType: 'IEC 60320 C19', mountMode: 'rack-u', uPosition: 4.5 };
	it.each<[string, Kind, Partial<MountForm>, Record<string, unknown>]>([
		['half server', 'server', {}, { size: 2, depth: 'half', u_position: 4.5, rail: 'rear' }],
		['full server, no rail', 'server', { depth: 'full' }, { size: 2, depth: 'full', u_position: 4.5, rail: null }],
		['equipment uses size_u', 'equipment', {}, { size_u: 2, depth: 'half', u_position: 4.5, rail: 'rear' }],
		['rack-u power-supply', 'power-supply', {}, { size_u: 2, outlet_count: 8, socket_type: 'IEC 60320 C19', mount_mode: 'rack-u', u_position: 4.5 }],
		['0U power-supply, no position', 'power-supply', { mountMode: '0u' }, { size_u: 2, outlet_count: 8, socket_type: 'IEC 60320 C19', mount_mode: '0u', u_position: null }]
	])('%s', (_, kind, over, want) => {
		expect(mountFields(kind, { ...f, ...over })).toEqual(want);
	});
	it('outside a rack keeps the attributes and unsets the mount', () => {
		expect(mountFields('server', f, false)).toEqual({ size: 2, depth: 'half', u_position: null, rail: null });
		expect(mountFields('power-supply', f, false)).toEqual({ size_u: 2, outlet_count: 8, socket_type: 'IEC 60320 C19', mount_mode: null, u_position: null });
	});
	it('placeFields is the mount alone, as a move sends it', () => {
		expect(placeFields('equipment', f)).toEqual({ u_position: 4.5, rail: 'rear' });
		expect(placeFields('equipment', { ...f, depth: 'full' })).toEqual({ u_position: 4.5, rail: null });
		expect(placeFields('power-supply', { ...f, mountMode: '0u' })).toEqual({ mount_mode: '0u', u_position: null });
		expect(placeFields('server', null)).toEqual({ u_position: null, rail: null });
	});
	it('starts a new mount blank: 1U, half depth on the front rail, at U1, a fresh form each time', () => {
		expect(newMountForm()).toEqual({ size: 1, depth: 'half', rail: 'front', outlets: 8, socketType: 'IEC 60320 C13', mountMode: 'rack-u', uPosition: 1 });
		expect(newMountForm()).not.toBe(newMountForm());
	});
	it('lists the SPEC socket types', () => {
		expect(SOCKET_TYPES).toEqual(['IEC 60320 C13', 'IEC 60320 C19', 'CEE 7/5 Type E+F', 'IEC 60309 32/30 3+E', 'IEC 60309 32/30 4+E']);
	});
});

describe('mountFormOf', () => {
	it("is an item's own values, so an edit starts from what it is", () => {
		const server = { id: 1, name: 's', parent_type: 'rack', parent_id: 2, u_position: 7.5, size: 2, depth: 'full', rail: 'rear' } as Item;
		expect(mountFormOf({ kind: 'server', item: server })).toEqual({ ...newMountForm(), size: 2, depth: 'full', rail: 'rear', uPosition: 7.5 });
		const ps = { id: 3, name: 'p', parent_type: 'rack', parent_id: 2, u_position: null, size_u: 3, outlet_count: 12, socket_type: SOCKET_TYPES[1], mount_mode: '0u' } as Item;
		expect(mountFormOf({ kind: 'power-supply', item: ps })).toEqual({ ...newMountForm(), size: 3, outlets: 12, socketType: SOCKET_TYPES[1], mountMode: '0u' });
	});
	it("is a blank form's where the item has nothing (unplaced, in stock)", () => {
		const eq = { id: 4, name: 'e', parent_type: 'stock-area', parent_id: 1, u_position: null, size_u: 1, rail: null, mount_mode: null } as Item;
		expect(mountFormOf({ kind: 'equipment', item: eq })).toEqual(newMountForm());
	});
});

it('edits hardware attributes without the position: a mounted depth takes its rail with it', () => {
	const form = { ...newMountForm(), size: 3, depth: 'full', rail: 'rear', uPosition: 12, mountMode: '0u' };
	expect(editMountFields('server', form, true)).toEqual({ size: 3, depth: 'full', rail: null });
	expect(editMountFields('equipment', { ...form, depth: 'half' }, true)).toEqual({ size_u: 3, depth: 'half', rail: 'rear' });
	expect(editMountFields('server', form, false)).toEqual({ size: 3, depth: 'full' });
	expect(editMountFields('power-supply', form, true)).toEqual({ size_u: 3, outlet_count: 8, socket_type: SOCKET_TYPES[0] });
});

it.each([
	['', { u: 1, rail: 'front' }],
	['u=12.5&rail=rear', { u: 12.5, rail: 'rear' }],
	['u=0&rail=side', { u: 1, rail: 'front' }],
	['u=0.5', { u: 1, rail: 'front' }],
	['u=2.25', { u: 1, rail: 'front' }],
	['u=Infinity', { u: 1, rail: 'front' }]
])('reads a slot from query %s', (query, expected) => {
	expect(slotFromQuery(new URLSearchParams(query))).toEqual(expected);
});

it('checks the full footprint of a slot against occupied rails and rack height', () => {
	const occupied: Placed[] = [{ kind: 'equipment', item: item(1, { size_u: 2, depth: 'half', rail: 'rear', u_position: 3.5 }) }];
	const fits = (u: number, size: number, rails: ('front' | 'rear')[]) => fitsSlot({ u, size, rails }, 6, occupied);
	expect(fits(1, 2, ['rear'])).toBe(true);
	expect(fits(2.5, 1, ['rear'])).toBe(true);
	expect(fits(3, 1, ['rear'])).toBe(false);
	expect(fits(3, 1, ['front'])).toBe(true);
	expect(fits(3, 1, ['front', 'rear'])).toBe(false);
	expect(fits(5, 1, ['rear'])).toBe(false);
	expect(fits(5.5, 1, ['rear'])).toBe(true);
	expect(fits(6, 1, ['rear'])).toBe(true);
	expect(fits(6.5, 1, ['rear'])).toBe(false);
	expect(fits(0.5, 1, ['front'])).toBe(false);
});

it('rejects a slot hit by one of several mounted items, including either rail of a full-depth item', () => {
	const contents: Placed[] = [
		{ kind: 'equipment', item: item(1, { size_u: 1, depth: 'full', u_position: 3 }) },
		{ kind: 'equipment', item: item(2, { size_u: 1, depth: 'half', rail: 'front', u_position: 5 }) },
		{ kind: 'power-supply', item: item(3, { size_u: 1, mount_mode: '0u' }) }
	];
	expect(fitsSlot({ u: 3, size: 1, rails: ['rear'] }, 6, contents)).toBe(false);
	expect(fitsSlot({ u: 1, size: 1, rails: ['front'] }, 6, contents)).toBe(true);
});

describe('itemLabel', () => {
	it('names a full-depth item with its U, height, both rails and rack', () => {
		expect(itemLabel(p('server', item(1, { name: 'lyra-db1', u_position: 12, size: 2, depth: 'full' })), 'R1')).toBe('lyra-db1, U12, 2U, front and rear rails, rack R1');
	});
	it('names the one rail of a half-depth item or a power-supply', () => {
		expect(itemLabel(p('equipment', item(2, { name: 'sw1', u_position: 3.5, size_u: 1, depth: 'half', rail: 'front' })), 'R2')).toBe('sw1, U3.5, 1U, front rail, rack R2');
		expect(itemLabel(p('power-supply', item(3, { name: 'pdu', u_position: 1, size_u: 1 })), 'R2')).toBe('pdu, U1, 1U, rear rail, rack R2');
	});
	it('says 0U for an item off the grid', () => {
		expect(itemLabel(p('power-supply', item(4, { name: 'pdu0', u_position: null, size_u: 1 })), 'R3')).toBe('pdu0, 0U, rack R3');
	});
	it('never says rack twice', () => {
		expect(itemLabel(p('power-supply', item(4, { name: 'pdu0', u_position: null, size_u: 1 })), 'Rack 3')).toBe('pdu0, 0U, Rack 3');
	});
});

describe('neighbours', () => {
	const list = [
		p('server', item(1, { name: 'low', u_position: 2 })),
		p('power-supply', item(2, { name: 'pdu10' })),
		p('equipment', item(1, { name: 'top', u_position: 40 })),
		p('power-supply', item(3, { name: 'pdu2' })),
		p('server', item(4, { name: 'b', u_position: 10 })),
		p('equipment', item(5, { name: 'a', u_position: 10 }))
	];
	// top U first, same U by name, no U last by name: top, a, b, low, pdu2, pdu10
	it('reads top U first, then by name, items with no U last', () => {
		expect(neighbours(list, 'equipment:1')).toEqual({ prev: undefined, next: list[5] });
		expect(neighbours(list, 'equipment:5')).toEqual({ prev: list[2], next: list[4] });
		expect(neighbours(list, 'server:4')).toEqual({ prev: list[5], next: list[0] });
		expect(neighbours(list, 'server:1')).toEqual({ prev: list[4], next: list[3] });
		expect(neighbours(list, 'power-supply:3')).toEqual({ prev: list[0], next: list[1] });
		expect(neighbours(list, 'power-supply:2')).toEqual({ prev: list[3], next: undefined });
	});
	it('has none for a key not in the list, and leaves the list as given', () => {
		const given = [...list];
		expect(neighbours(list, 'server:9')).toStrictEqual({});
		expect(neighbours([], 'server:1')).toStrictEqual({});
		expect(list).toEqual(given);
	});
});
