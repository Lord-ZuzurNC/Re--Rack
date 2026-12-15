import { describe, expect, it } from 'vitest';
import { drawText, feeds, inputText, overloads, rackPower, racksInRoom, supplyGroups, label, MAINS, maxCables, outletsFull, pluggedInto, POWER_UNITS, powerFields, powerLinks, preview, providers, watts, type Cable, type Load, type Power } from './power';

const p = (value: number, unit: Power['unit']): Power => ({ value, unit });
const load = (load_watts: number, maximum_watts: number | null): Load => ({
	power_alert: false,
	load_watts,
	maximum_watts,
	load_uncomputed: '',
	incomparable_loads: []
});

describe('constants', () => {
	it('match the server', () => {
		expect(MAINS).toBe(230);
		expect(POWER_UNITS).toEqual(['W', 'kW', 'VA', 'kVA', 'A', 'V']);
	});
});

describe('watts', () => {
	it.each<[Power, number | null]>([
		[p(400, 'W'), 400],
		[p(1.5, 'kW'), 1500],
		[p(300, 'VA'), 300],
		[p(2.5, 'kVA'), 2500],
		[p(2, 'A'), 460],
		[p(0.5, 'A'), 115],
		[p(230, 'V'), null],
		[p(0.0004, 'W'), 0],
		[p(0.0006, 'W'), 0.001],
		[p(0.1234, 'kW'), 123.4]
	])('%o -> %s', (power, want) => {
		expect(watts(power)).toBe(want);
	});
});

describe('preview', () => {
	it.each<[string, Load, Power | null | undefined, ReturnType<typeof preview>]>([
		['400 + 700 over 1000', load(400, 1000), p(700, 'W'), { watts: 1100, alert: true, skipped: '' }],
		['exactly at the maximum', load(400, 1000), p(0.6, 'kW'), { watts: 1000, alert: false, skipped: '' }],
		['2 A lands as 460 W', load(500, 1000), p(2, 'A'), { watts: 960, alert: false, skipped: '' }],
		['2 A pushes it over', load(541, 1000), p(2, 'A'), { watts: 1001, alert: true, skipped: '' }],
		['decimals compare exactly', load(0.1, 0.3), p(0.2, 'W'), { watts: 0.3, alert: false, skipped: '' }],
		['V adds nothing', load(990, 1000), p(48, 'V'), { watts: 990, alert: false, skipped: 'declared in volts' }],
		['V on an already over load', load(1200, 1000), p(48, 'V'), { watts: 1200, alert: true, skipped: 'declared in volts' }],
		['no usage adds nothing', load(10, 1000), null, { watts: 10, alert: false, skipped: 'no declared draw' }],
		['undefined usage too', load(10, 1000), undefined, { watts: 10, alert: false, skipped: 'no declared draw' }],
		['no maximum: never an alert', load(5000, null), p(1, 'kW'), { watts: 6000, alert: false, skipped: '' }]
	])('%s', (_, l, usage, want) => {
		expect(preview(l, usage)).toEqual(want);
	});
});

describe('maxCables', () => {
	it.each<[string | undefined, number]>([
		['single', 1],
		['redundant', 2],
		[undefined, 1],
		['', 1]
	])('%s -> %d', (mode, want) => {
		expect(maxCables(mode)).toBe(want);
	});
});

describe('label', () => {
	it.each<[Power, string]>([
		[p(400, 'W'), '400 W'],
		[p(2, 'A'), '2 A (460 W)'],
		[p(1.2, 'kVA'), '1.2 kVA (1200 W)'],
		[p(48, 'V'), '48 V']
	])('%o -> %s', (power, want) => {
		expect(label(power)).toBe(want);
	});
});

describe('powerFields', () => {
	it('puts power_usage on a server or equipment, maximum_draw on a power-supply', () => {
		expect(powerFields('server', 'redundant', 400, 'W')).toEqual({ power_mode: 'redundant', power_usage: { value: 400, unit: 'W' } });
		expect(powerFields('equipment', 'single', 2, 'A')).toEqual({ power_mode: 'single', power_usage: { value: 2, unit: 'A' } });
		expect(powerFields('non-rack-equipment', 'redundant', 60, 'W')).toEqual({ power_mode: 'redundant', power_usage: { value: 60, unit: 'W' } });
		expect(powerFields('power-supply', 'single', 16, 'A')).toEqual({ power_mode: 'single', maximum_draw: { value: 16, unit: 'A' } });
	});
	it.each([null, undefined, 0])('leaves the power unset for %s', (value) => {
		expect(powerFields('server', 'single', value, 'W')).toEqual({ power_mode: 'single', power_usage: null });
	});
});

describe('providers', () => {
	it.each<[string, string[]]>([
		['server', ['power-supply', 'power-socket']],
		['equipment', ['power-supply', 'power-socket']],
		['non-rack-equipment', ['power-supply', 'power-socket']],
		['power-supply', ['power-socket']]
	])('%s draws from %o', (kind, want) => {
		expect(providers(kind)).toEqual(want);
	});
});

describe('cables on a provider', () => {
	const c = (id: number, consumer_kind: string, provider_kind: Cable['provider_kind'], provider_id: number): Cable => ({
		id,
		consumer_kind,
		consumer_id: id,
		provider_kind,
		provider_id
	});
	// psu 1 has 2 object cables and its own upstream one on socket 1, where a server is too.
	const cables = [
		c(1, 'server', 'power-supply', 1),
		c(2, 'non-rack-equipment', 'power-supply', 1),
		c(3, 'power-supply', 'power-socket', 1),
		c(4, 'server', 'power-socket', 1),
		c(5, 'equipment', 'power-supply', 2)
	];
	it('counts every cable on a socket, any kind, and only object cables on a power-supply', () => {
		expect(pluggedInto(cables, 'power-socket', 1)).toBe(2);
		expect(pluggedInto(cables, 'power-supply', 1)).toBe(2);
		expect(pluggedInto(cables, 'power-supply', 2)).toBe(1);
		expect(pluggedInto(cables, 'power-socket', 2)).toBe(0);
		expect(pluggedInto([], 'power-supply', 1)).toBe(0);
	});
	it.each<[number, number | undefined, boolean]>([
		[1, 2, true],
		[1, 3, false],
		[1, 1, true],
		[2, 2, false],
		[2, 1, true],
		[3, 1, false],
		[3, undefined, true]
	])('power-supply %d with outlet_count %s full: %s', (id, outlet_count, want) => {
		expect(outletsFull(cables, { id, name: 'p', outlet_count })).toBe(want);
	});
});

describe('powerLinks', () => {
	// Rack 5 in rack-space 10, rack 6 in rack-space 11, rack 7 in a stock-area (id 10 too).
	const racks = [
		{ id: 7, parent_type: 'stock-area', parent_id: 10 },
		{ id: 5, parent_type: 'rack-space', parent_id: 10 },
		{ id: 6, parent_type: 'rack-space', parent_id: 11 }
	];
	// Supplies 1, 2 in rack 5, 3 in rack 6, 4 in a stock-area, 8 in rack 7 (in the stock-area).
	const supplies = [
		{ id: 1, parent_type: 'rack', parent_id: 5 },
		{ id: 2, parent_type: 'rack', parent_id: 5 },
		{ id: 3, parent_type: 'rack', parent_id: 6 },
		{ id: 4, parent_type: 'stock-area', parent_id: 5 },
		{ id: 8, parent_type: 'rack', parent_id: 7 }
	];
	let n = 0;
	const cable = (consumer_kind: string, consumer_id: number, provider_kind: Cable['provider_kind'], provider_id: number): Cable => ({ id: ++n, consumer_kind, consumer_id, provider_kind, provider_id });
	it('links the rack-space of a rack whose power-supply is cabled to a socket', () => {
		expect(powerLinks(racks, supplies, [cable('power-supply', 1, 'power-socket', 20)])).toEqual([{ rackSpace: 10, socket: 20 }]);
	});
	it('links each socket of a redundant supply, and each rack-space, once per pair', () => {
		const cables = [
			cable('power-supply', 1, 'power-socket', 20),
			cable('power-supply', 1, 'power-socket', 21),
			cable('power-supply', 2, 'power-socket', 20),
			cable('power-supply', 3, 'power-socket', 20)
		];
		expect(powerLinks(racks, supplies, cables)).toEqual([
			{ rackSpace: 10, socket: 20 },
			{ rackSpace: 10, socket: 21 },
			{ rackSpace: 11, socket: 20 }
		]);
	});
	it.each([
		// Server 1 shares supply 1's id; supply 3 shares socket ids with nothing.
		['an object cabled to a socket', cable('server', 1, 'power-socket', 20)],
		['a cable into a power-supply', cable('power-supply', 1, 'power-supply', 3)],
		['a supply outside any rack (its parent_id names a rack)', cable('power-supply', 4, 'power-socket', 20)],
		['a supply in a rack outside any rack-space', cable('power-supply', 8, 'power-socket', 20)],
		['no such supply', cable('power-supply', 9, 'power-socket', 20)]
	])('links nothing for %s', (_, c) => {
		expect(powerLinks(racks, supplies, [c])).toEqual([]);
	});
	it('links nothing for a supply whose rack is gone', () => {
		expect(powerLinks([], supplies, [cable('power-supply', 1, 'power-socket', 20)])).toEqual([]);
	});
});

describe('drawText, inputText', () => {
	it('says a declared draw as its label, else that none is declared', () => {
		expect(drawText(p(2, 'A'))).toBe('2 A (460 W)');
		expect(drawText(null)).toBe('not declared');
		expect(drawText(undefined)).toBe('not declared');
	});
	it('says the input mode with its cables', () => {
		expect(inputText('redundant')).toBe('redundant input (up to 2 cables)');
		expect(inputText('single')).toBe('single input (1 cable)');
		expect(inputText(undefined)).toBe('single input (1 cable)');
	});
});

describe('supplyGroups', () => {
	const s = (id: number, parent_type: string, parent_id: number) => ({ id, name: `pdu${id}`, parent_type, parent_id });
	const racks = [{ id: 1, name: 'Rack 10' }, { id: 2, name: 'R2' }, { id: 3, name: 'Rack 9' }, { id: 4, name: 'empty' }];
	const all = [s(1, 'rack', 3), s(2, 'stock-area', 2), s(3, 'rack', 2), s(4, 'rack', 1), s(5, 'rack', 2), s(6, 'rack', 99)];

	it("puts the consumer's rack first, other racks by name, the rest last, no empty group", () => {
		expect(supplyGroups(all, racks, 2)).toEqual([
			{ label: 'In this rack', supplies: [all[2], all[4]], far: false },
			{ label: 'Elsewhere: Rack 9', supplies: [all[0]], far: false },
			{ label: 'Elsewhere: Rack 10', supplies: [all[3]], far: false },
			{ label: 'Not in a rack', supplies: [all[1], all[5]], far: false }
		]);
	});
	it('has no own rack for a consumer outside any, and keeps the given order of racks untouched', () => {
		const given = [...racks];
		expect(supplyGroups(all, racks, undefined).map((g) => g.label)).toEqual(['Elsewhere: rack R2', 'Elsewhere: Rack 9', 'Elsewhere: Rack 10', 'Not in a rack']);
		expect(racks).toEqual(given);
		expect(supplyGroups([], racks, 2)).toEqual([]);
	});
	it("leads with the racks of the consumer's room and marks every other group far", () => {
		expect(supplyGroups(all, racks, 2, [2, 1])).toEqual([
			{ label: 'In this rack', supplies: [all[2], all[4]], far: false },
			{ label: 'Same room: Rack 10', supplies: [all[3]], far: false },
			{ label: 'Elsewhere: Rack 9', supplies: [all[0]], far: true },
			{ label: 'Not in a rack', supplies: [all[1], all[5]], far: true }
		]);
		expect(supplyGroups(all, racks, undefined, []).map((g) => g.far)).toEqual([true, true, true, true]);
		expect(supplyGroups(all, racks, undefined, [3, 1]).map((g) => g.label)).toEqual(['Same room: Rack 9', 'Same room: Rack 10', 'Elsewhere: rack R2', 'Not in a rack']);
	});
});

describe('feeds', () => {
	const c = (id: number, consumer_kind: string, consumer_id: number, provider_kind: Cable['provider_kind'], provider_id: number): Cable => ({ id, consumer_kind, consumer_id, provider_kind, provider_id });
	const objects = [
		{ kind: 'server', item: { id: 1, name: 'web-1', power_usage: p(300, 'W') } },
		{ kind: 'equipment', item: { id: 1, name: 'sw-1', power_usage: null } }
	];
	it('lists the consumer of each cable landing on the supply, in cable order', () => {
		const cables = [c(1, 'equipment', 1, 'power-supply', 7), c(2, 'server', 1, 'power-socket', 7), c(3, 'server', 1, 'power-supply', 8), c(4, 'server', 1, 'power-supply', 7), c(5, 'server', 2, 'power-supply', 7)];
		expect(feeds(cables, 7, objects)).toEqual([
			{ kind: 'equipment', id: 1, name: 'sw-1', usage: null },
			{ kind: 'server', id: 1, name: 'web-1', usage: p(300, 'W') },
			{ kind: 'server', id: 2, name: '#2', usage: undefined }
		]);
	});
});

describe('rackPower', () => {
	const s = (name: string, f: Partial<Load>) => ({ id: 1, name, ...f });
	it('sums load and maximum exactly and names the supplies over theirs', () => {
		expect(rackPower([s('a', { load_watts: 0.1, maximum_watts: 1000.1, power_alert: false }), s('b', { load_watts: 0.2, maximum_watts: null, power_alert: true }), s('c', { maximum_watts: 0.2 })])).toEqual({ load: 0.3, maximum: 1000.3, over: ['b'] });
	});
	it('has no maximum when no supply has one', () => {
		expect(rackPower([s('a', { load_watts: 5, maximum_watts: null }), s('b', { load_watts: 5 })])).toEqual({ load: 10, maximum: null, over: [] });
		expect(rackPower([])).toEqual({ load: 0, maximum: null, over: [] });
	});
});

describe('overloads', () => {
	const c = (id: number, consumer_kind: string, consumer_id: number, provider_kind: Cable['provider_kind'], provider_id: number): Cable => ({ id, consumer_kind, consumer_id, provider_kind, provider_id });
	const pdu = (id: number, power_alert: boolean) => ({ id, name: `PDU ${id}`, power_alert, load_watts: 1200, maximum_watts: 1000 });
	it('names an overloaded power-supply on its own page, and nothing for one within its limit', () => {
		expect(overloads('power-supply', pdu(1, true), [], [])).toEqual([{ id: 1, label: 'Overloaded: 1200 W on a 1000 W limit' }]);
		expect(overloads('power-supply', pdu(1, false), [c(1, 'power-supply', 1, 'power-supply', 2)], [pdu(2, true)])).toEqual([]);
	});
	it('names each overloaded power-supply feeding an object, not sockets, other consumers or healthy supplies', () => {
		const cables = [
			c(1, 'server', 5, 'power-supply', 2), c(2, 'server', 5, 'power-supply', 3), c(3, 'server', 5, 'power-socket', 4),
			c(4, 'equipment', 5, 'power-supply', 4), c(5, 'server', 6, 'power-supply', 4)
		];
		expect(overloads('server', { id: 5, name: 'web' }, cables, [pdu(2, true), pdu(3, false), pdu(4, true)])).toEqual([
			{ id: 2, label: 'Fed by overloaded power supply PDU 2: 1200 W on a 1000 W limit' }
		]);
		expect(overloads('server', { id: 5, name: 'web' }, cables, [{ ...pdu(2, true), name: 'Power supply A' }])[0].label).toBe('Fed by overloaded Power supply A: 1200 W on a 1000 W limit');
	});
});

describe('racksInRoom', () => {
	const racks = [{ id: 1, parent_type: 'rack-space', parent_id: 10 }, { id: 2, parent_type: 'rack-space', parent_id: 11 }, { id: 3, parent_type: 'stock-area', parent_id: 10 }, { id: 4, parent_type: 'rack-space', parent_id: 99 }];
	const spaces = [{ id: 10, room_id: 5 }, { id: 11, room_id: 6 }];
	it('keeps the racks whose rack-space is in the room, and knows nothing without a room', () => {
		expect(racksInRoom(racks, spaces, 5)).toEqual([1]);
		expect(racksInRoom(racks, spaces, 7)).toEqual([]);
		expect(racksInRoom(racks, spaces, undefined)).toBeUndefined();
	});
});
