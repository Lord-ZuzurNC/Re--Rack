import { describe, expect, it } from 'vitest';
import { PROJECT_COLORS, type Project } from './ownership';
import type { Placed } from './rack';
import {
	chips,
	indexInventory,
	groupRacks,
	KIND_LABELS,
	placeLabel,
	rackNote,
	RACK_NOTES,
	countText,
	ofKinds,
	footprint,
	varying,
	COLUMNS,
	columnsFor,
	NOT_RACKABLE_COLUMNS,
	RACK_COLUMNS,
	RACKABLE_COLUMNS,
	exportQuery,
	contentsOf,
	freeU,
	freeRuns,
	largestRun,
	gridRow,
	objectHref,
	placeHref,
	inScope,
	litPlaces,
	keyOf,
	locate,
	matches,
	HOLDERS,
	RACK_HOLDERS,
	SHAPES,
	OBJ_PATHS,
	PLACE_PATHS,
	projectColor,
	projectFill,
	NEUTRAL,
	INK_ON,
	rackColors,
	rackSpaceColors,
	COLORS,
	rackOf,
	readFilter,
	reservationStatus,
	kindLabel,
	readSort,
	rowOf,
	toCsv,
	withSort,
	scope,
	sortRows,
	wattsOf,
	withFilter,
	type Ctx,
	type Entry,
	type Filter,
	type Obj,
	type ObjKind,
	type Places,
	type Column,
	type Row
} from './scope';

const obj = (id: number, fields: Partial<Obj> = {}): Obj => ({ id, name: `o${id}`, parent_type: 'stock-area', parent_id: 1, tags: [], ...fields });
const e = (kind: ObjKind, item: Obj): Entry => ({ kind, item });
const NONE: Filter = { project: '', tag: '', name: '', freeU: null, power: null, reservation: '' };
const acme: Project = { id: 1, project_name: 'Acme', tag: 'acme', color: 'red', tags: ['noc'] };
const vega: Project = { id: 2, project_name: 'Vega', tag: 'vega', color: 'pink' };
const projects = [acme, vega];
const ctx: Ctx = { projects, free: new Map([[10, 4]]), today: '2026-06-15' };

describe('HOLDERS', () => {
	it("is the server's parents of each kind but a rack", () => {
		expect(HOLDERS).toEqual({
			server: ['rack', 'stock-area'],
			equipment: ['rack', 'stock-area'],
			'power-supply': ['rack', 'stock-area', 'power-socket'],
			'non-rack-equipment': ['table', 'stock-area']
		});
	});
});

describe('RACK_HOLDERS and SHAPES', () => {
	it("are the server's parents of a rack and its shapes", () => {
		expect(RACK_HOLDERS).toEqual(['rack-space', 'stock-area']);
		expect(SHAPES).toEqual(['2-posts', '4-posts']);
	});
});

describe('PLACE_PATHS', () => {
	it('is the API resource of each container kind', () => {
		expect(PLACE_PATHS).toEqual({ building: 'buildings', floor: 'floors', room: 'rooms', 'rack-space': 'rack-spaces', table: 'tables', 'stock-area': 'stock-areas', 'power-socket': 'power-sockets' });
	});
});

describe('OBJ_PATHS', () => {
	it('maps the five object kinds to API resources', () => {
		expect(OBJ_PATHS).toEqual({ rack: 'racks', server: 'servers', equipment: 'equipment', 'power-supply': 'power-supplies', 'non-rack-equipment': 'non-rack-equipment' });
	});
});

describe('keyOf', () => {
	it('is kind:id', () => expect(keyOf(e('server', obj(3)))).toBe('server:3'));
});

describe('readFilter', () => {
	it('reads every field', () => {
		const q = new URLSearchParams('project=2&tag=+noc+&name=+Db+&free_u=4&power=0&reservation=active');
		expect(readFilter(q)).toEqual({ project: '2', tag: 'noc', name: 'Db', freeU: 4, power: 0, reservation: 'active' });
	});
	it('reads missing, empty and invalid as no filter', () => {
		expect(readFilter(new URLSearchParams())).toEqual(NONE);
		expect(readFilter(new URLSearchParams('free_u=&power=abc&reservation=soon'))).toEqual(NONE);
	});
	it.each(['none', 'upcoming', 'active', 'expired'])('reservation %s', (r) => {
		expect(readFilter(new URLSearchParams({ reservation: r })).reservation).toBe(r);
	});
});

describe('withFilter', () => {
	it('writes set fields, drops empty ones, keeps other parameters', () => {
		const q = new URLSearchParams('building=1&floor=2&tag=old&name=x&power=7');
		const f: Filter = { ...NONE, project: '3', freeU: 0, reservation: 'none' };
		expect(withFilter(q, f).toString()).toBe('building=1&floor=2&project=3&free_u=0&reservation=none');
		expect(withFilter(q, { ...f, power: 100.5 }).get('power')).toBe('100.5');
		expect(q.toString()).toBe('building=1&floor=2&tag=old&name=x&power=7');
	});
	it('round-trips through readFilter', () => {
		const f: Filter = { project: '1', tag: 'noc', name: 'db', freeU: 2.5, power: 10, reservation: 'expired' };
		expect(readFilter(withFilter(new URLSearchParams(), f))).toEqual(f);
	});
});

describe('reservationStatus', () => {
	const T = '2026-06-15';
	it.each<[string, Partial<Obj>, string]>([
		['no window', {}, 'none'],
		['from alone is no window', { reservation_from: '2026-01-01T00:00:00Z' }, 'none'],
		['to alone, ahead', { reservation_to: '2026-06-15T00:00:00Z' }, 'active'],
		['to alone, passed', { reservation_to: '2026-06-14T23:59:59Z' }, 'expired'],
		['from tomorrow', { reservation_from: '2026-06-16T00:00:00Z', reservation_to: '2026-07-01T00:00:00Z' }, 'upcoming'],
		['from today', { reservation_from: '2026-06-15T23:00:00Z', reservation_to: '2026-07-01T00:00:00Z' }, 'active'],
		['to yesterday', { reservation_from: '2026-01-01T00:00:00Z', reservation_to: '2026-06-14T00:00:00Z' }, 'expired']
	])('%s', (_, fields, want) => {
		expect(reservationStatus(obj(1, fields), T)).toBe(want);
	});
});

describe('wattsOf', () => {
	it.each<[string, Entry, number | null]>([
		['power-supply: its load', e('power-supply', obj(1, { load_watts: 120, power_usage: { value: 1, unit: 'W' } })), 120],
		['power-supply without a load', e('power-supply', obj(1)), null],
		['server: its usage in W', e('server', obj(1, { power_usage: { value: 2, unit: 'A' }, load_watts: 5 })), 460],
		['usage in V', e('equipment', obj(1, { power_usage: { value: 230, unit: 'V' } })), null],
		['no usage', e('non-rack-equipment', obj(1)), null],
		['rack', e('rack', obj(1)), null]
	])('%s', (_, entry, want) => {
		expect(wattsOf(entry)).toBe(want);
	});
});

describe('rackOf', () => {
	it.each<[string, Entry, number | null]>([
		['a rack is its own', e('rack', obj(7, { parent_type: 'rack-space', parent_id: 3 })), 7],
		['mounted', e('server', obj(1, { parent_type: 'rack', parent_id: 9 })), 9],
		['in stock', e('server', obj(1)), null]
	])('%s', (_, entry, want) => {
		expect(rackOf(entry)).toBe(want);
	});
});

describe('contentsOf', () => {
	it('lists what is mounted in that rack only', () => {
		const a = e('server', obj(1, { parent_type: 'rack', parent_id: 9 }));
		const b = e('equipment', obj(2, { parent_type: 'rack', parent_id: 8 }));
		const c = e('server', obj(3, { parent_type: 'stock-area', parent_id: 9 }));
		const r = e('rack', obj(9, { parent_type: 'rack-space' }));
		expect(contentsOf([a, b, c, r], 9)).toEqual([a]);
	});
});

describe('freeU', () => {
	const p = (kind: Placed['kind'], fields: Partial<Obj>) => ({ kind, item: obj(1, { parent_type: 'rack', ...fields }) }) as Placed;
	it('finds runs, preserves the first tie and counts pending overlap once', () => {
		const rear = p('server', { u_position: 3, size: 2, depth: 'half', rail: 'rear' });
		const pending = [{ u: 1.5, size: 2 }, { u: 2, size: 1 }, { u: 5, size: 0.5, rails: ['rear'] }];
		expect(freeRuns(6, [rear], pending)).toEqual([
			{ from: 1, to: 2, size: 2, pendingU: 1.5 },
			{ from: 5, to: 6, size: 2, pendingU: 0.5 }
		]);
		expect(largestRun(6, [rear], pending)).toEqual({ from: 5.5, to: 6, size: 1.5, pendingU: 0 });
		expect(largestRun(6, [rear], pending, 'front')?.size).toBe(3.5);
		expect(largestRun(1, [], [{ u: 1, size: 1 }])).toBeUndefined();
		expect(largestRun(6, [rear])?.from).toBe(1);
		expect(largestRun(7, [rear])?.from).toBe(5);
		expect(freeRuns(6, [rear], pending, 'front')).toEqual([{ from: 1, to: 6, size: 6, pendingU: 2 }]);
		expect(largestRun(2, [p('server', { u_position: 1, size: 2, depth: 'full' })])).toBeUndefined();
		expect(freeRuns(1, [p('server', { u_position: 1, size: 0.5, depth: 'full' })])).toEqual([{ from: 1.5, to: 1.5, size: 0.5, pendingU: 0 }]);
		expect(freeRuns(4, [])).toEqual([{ from: 1, to: 4, size: 4, pendingU: 0 }]);
		expect(freeRuns(2, [p('server', { u_position: 1, size: 0.5, depth: 'full' })])).toEqual([{ from: 1.5, to: 2, size: 1.5, pendingU: 0 }]);
	});
	it('is the height when empty', () => expect(freeU(12, [])).toBe(12));
	it('takes out every U covered on any rail, overlaps once, half U included', () => {
		const contents = [
			p('server', { u_position: 1, size: 2, depth: 'half', rail: 'front' }), // U1-2
			p('equipment', { u_position: 2, size_u: 1, depth: 'half', rail: 'rear' }), // U2, overlaps on the other rail
			p('power-supply', { u_position: 5.5, size_u: 1, mount_mode: 'rack-u' }), // U5.5-6.5
			p('power-supply', { u_position: null, size_u: 3, mount_mode: '0u' }) // 0U: no U
		];
		expect(freeU(12, contents)).toBe(12 - 2 - 1);
	});
});

describe('matches', () => {
	const m = (entry: Entry, f: Partial<Filter>, c = ctx) => matches(entry, { ...NONE, ...f }, c);
	const mine = e('server', obj(1, { name: 'DB-01', project_id: 1, parent_type: 'rack', parent_id: 10 }));

	it('passes anything with no filter', () => {
		expect(m(mine, {})).toBe(true);
		expect(m(e('rack', obj(2, { project_id: null, tags: ['internal'] })), {})).toBe(true);
	});

	it.each<[string, Entry, string, boolean]>([
		['owned', mine, '1', true],
		['owned by another', mine, '2', false],
		['unknown project', e('rack', obj(2, { project_id: null })), '99', false],
		['internal, with a relation to it', e('rack', obj(2, { project_id: null, tags: ['internal', 'acme::srv'] })), '1', true],
		['internal, a relation to another', e('rack', obj(2, { project_id: null, tags: ['internal', 'vega::srv'] })), '1', false],
		['a tag only starting with its tag', e('server', obj(2, { project_id: null, tags: ['acme'] })), '1', false],
		['internal, nothing to it', e('server', obj(2, { project_id: null, tags: ['internal'] })), '1', false]
	])('project: %s', (_, entry, project, want) => {
		expect(m(entry, { project })).toBe(want);
	});

	it.each<[string, Entry, string, boolean]>([
		['own tag', e('server', obj(2, { project_id: 2, tags: ['noc'] })), 'noc', true],
		["its project's tag", mine, 'acme', true],
		["a tag of its project", mine, 'noc', true],
		['VM host by project tag', e('server', obj(2, { project_id: null, tags: ['internal', 'acme::vm'] })), 'acme', true],
		['shared rack by project tag', e('rack', obj(2, { project_id: null, tags: ['internal', 'acme::srv'] })), 'acme', true],
		['exact relation tag', e('server', obj(2, { project_id: null, tags: ['internal', 'acme::vm'] })), 'acme::vm', true],
		['relation on wrong kind', e('server', obj(2, { project_id: null, tags: ['acme::srv'] })), 'acme', false],
		['VM relation on a rack', e('rack', obj(2, { project_id: null, tags: ['acme::vm'] })), 'acme', false],
		['unrelated kind', e('equipment', obj(2, { project_id: null, tags: ['acme::vm'] })), 'acme', false],
		['unknown project prefix', e('server', obj(2, { project_id: null, tags: ['ghost::vm'] })), 'ghost', false],
		['neither', mine, 'vega', false],
		['project without tags', e('server', obj(2, { project_id: 2 })), 'noc', false],
		['no project', e('server', obj(2, { project_id: null, tags: ['internal'] })), 'noc', false]
	])('tag: %s', (_, entry, tag, want) => {
		expect(m(entry, { tag })).toBe(want);
	});

	it.each<[string, boolean]>([
		['db', true],
		['B-0', true],
		['DB-02', false]
	])('name %s', (name, want) => {
		expect(m(mine, { name })).toBe(want);
	});

	it.each<[string, Entry, number, boolean]>([
		['mounted, enough', mine, 4, false],
		['mounted, not enough', mine, 4.5, false],
		['the rack itself, exact threshold', e('rack', obj(10)), 4, true],
		['the rack itself, above threshold', e('rack', obj(10)), 4.5, false],
		['rack missing from map', e('rack', obj(11)), 0, false],
		['invalid threshold', mine, Infinity, true],
		['outside any rack', e('server', obj(3)), 0, false]
	])('free U: %s', (_, entry, freeU, want) => {
		expect(m(entry, { freeU })).toBe(want);
	});

	it.each<[string, Entry, number, boolean]>([
		['at the bound', e('server', obj(3, { power_usage: { value: 100, unit: 'W' } })), 100, true],
		['under', e('server', obj(3, { power_usage: { value: 99, unit: 'W' } })), 100, false],
		['none declared, bound 0', e('server', obj(3)), 0, false],
		['power-supply load', e('power-supply', obj(3, { load_watts: 0 })), 0, true]
	])('power: %s', (_, entry, power, want) => {
		expect(m(entry, { power })).toBe(want);
	});

	it.each<[string, boolean]>([
		['none', false],
		['upcoming', true]
	])('reservation %s', (reservation, want) => {
		const entry = e('server', obj(3, { reservation_from: '2027-01-01', reservation_to: '2027-02-01' }));
		expect(m(entry, { reservation: reservation as Filter['reservation'] })).toBe(want);
	});

	it('needs every dimension to pass', () => {
		expect(m(mine, { project: '1', name: 'db', tag: 'noc', freeU: -1 })).toBe(true);
		expect(m(mine, { project: '1', name: 'zz' })).toBe(false);
		expect(m(mine, { project: '2', name: 'db' })).toBe(false);
		expect(m(mine, { name: 'db', tag: 'x' })).toBe(false);
		expect(m(mine, { name: 'db', freeU: 99 })).toBe(false);
		expect(m(mine, { name: 'db', power: 0 })).toBe(false);
		expect(m(mine, { name: 'db', reservation: 'active' })).toBe(false);
	});
});

describe('scope', () => {
	const rack = (id: number, project_id: number | null, height = 10) => e('rack', obj(id, { project_id, height, parent_type: 'rack-space', parent_id: id }));
	const srv = (id: number, rackId: number, project_id: number, u: number) =>
		e('server', obj(id, { project_id, parent_type: 'rack', parent_id: rackId, u_position: u, size: 2, depth: 'full', rail: null }));
	const entries = [rack(1, 1), rack(2, 2), rack(3, 2, 6), srv(11, 2, 1, 1), srv(12, 1, 2, 1), e('non-rack-equipment', obj(20, { project_id: 1 }))];

	it('keeps the racks passing, and those holding an object that passes', () => {
		const s = scope(entries, projects, { ...NONE, project: '1' }, '2026-01-01');
		expect([...s.items].sort()).toEqual(['non-rack-equipment:20', 'rack:1', 'server:11']);
		expect([...s.racks].sort()).toEqual([1, 2]);
	});
	it('puts in scope a passing object, or a rack holding one; lights where they sit', () => {
		const s = scope(entries, projects, { ...NONE, project: '1' }, '2026-01-01');
		expect(entries.filter((x) => inScope(x, s)).map(keyOf)).toEqual(['rack:1', 'rack:2', 'server:11', 'non-rack-equipment:20']);
		expect(litPlaces(entries, s)).toEqual(new Set(['rack-space:1', 'rack-space:2', 'rack:2', 'stock-area:1']));
	});
	it('computes free U per rack from its contents', () => {
		const s = scope(entries, projects, { ...NONE, freeU: 7 }, '2026-01-01');
		expect(s.free).toEqual(new Map([[1, 8], [2, 8], [3, 6]]));
		expect([...s.racks].sort()).toEqual([1, 2]);
		expect([...s.items].sort()).toEqual(['rack:1', 'rack:2']);
	});
	it('lets only racks pass Free U, whatever their id; a full rack has 0 free', () => {
		const roomy = e('rack', obj(5, { height: 2 }));
		const twin = e('server', obj(5));
		const full = e('rack', obj(7, { height: 1 }));
		const inside = e('server', obj(8, { parent_type: 'rack', parent_id: 7, u_position: 1, size: 1, depth: 'full' }));
		const s = scope([roomy, twin, full, inside], projects, { ...NONE, freeU: 1 }, '2026-01-01');
		expect(s.free).toEqual(new Map([[5, 2], [7, 0]]));
		expect([...s.items]).toEqual(['rack:5']);
	});
	it('passes the date on', () => {
		const dated = [e('server', obj(1, { reservation_to: '2026-03-01' }))];
		expect(scope(dated, projects, { ...NONE, reservation: 'expired' }, '2026-03-02').items.size).toBe(1);
		expect(scope(dated, projects, { ...NONE, reservation: 'expired' }, '2026-03-01').items.size).toBe(0);
	});
});

describe('locate, placeHref, objectHref, rowOf', () => {
	const places: Places = {
		building: [{ id: 1, name: 'HQ' }],
		floor: [{ id: 2, name: 'F0', building_id: 1 }],
		room: [{ id: 3, name: 'R1', floor_id: 2 }],
		'rack-space': [{ id: 4, name: 'RS1', room_id: 3 }],
		'stock-area': [
			{ id: 5, name: 'S1', parent_type: 'room', parent_id: 3 },
			{ id: 7, name: 'hall', parent_type: 'floor', parent_id: 2 }
		],
		table: [{ id: 6, name: 'T1', room_id: 3 }]
	};
	const rack = e('rack', obj(9, { name: 'r9', height: 42, parent_type: 'rack-space', parent_id: 4, project_id: 1 }));
	const mounted = e('server', obj(1, { name: 'db', parent_type: 'rack', parent_id: 9, u_position: 12.5, project_id: 2, size: 2, depth: 'full', power_usage: { value: 300, unit: 'W' }, reservation_to: '2027-01-06T00:00:00Z' }));
	const zeroU = e('power-supply', obj(2, { name: 'pdu', parent_type: 'rack', parent_id: 9, u_position: null, size_u: 1, mount_mode: '0u', load_watts: 450 }));
	const onTable = e('non-rack-equipment', obj(3, { name: 'ws', parent_type: 'table', parent_id: 6, project_id: 1 }));
	const lost = e('server', obj(4, { name: 'lost', parent_type: 'rack', parent_id: 77, project_id: 99 }));
	const entries = [e('equipment', obj(9)), rack, mounted, zeroU, onTable]; // ids repeat across kinds
	const [hq, f0, r1, rs1, t1] = [places.building[0], places.floor[0], places.room[0], places['rack-space'][0], places.table[0]];

	it('walks a mounted object up through its rack', () => {
		expect(locate(mounted, entries, places)).toEqual({ rack: rack.item, rackSpace: rs1, holder: rs1, room: r1, floor: f0, building: hq });
		expect(locate(rack, entries, places)).toEqual({ rack: rack.item, rackSpace: rs1, holder: rs1, room: r1, floor: f0, building: hq });
	});
	it('walks a non-rack object up from its table, no rack-space', () => {
		expect(locate(onTable, entries, places)).toEqual({ rack: undefined, rackSpace: undefined, holder: t1, room: r1, floor: f0, building: hq });
	});
	it('walks a stocked object up from its stock-area, in a room or on the floor', () => {
		const inRoom = e('server', obj(5, { parent_type: 'stock-area', parent_id: 5 }));
		const onFloor = e('server', obj(6, { parent_type: 'stock-area', parent_id: 7 }));
		const [s1, hall] = places['stock-area'];
		expect(locate(inRoom, entries, places)).toEqual({ rack: undefined, rackSpace: undefined, holder: s1, room: r1, floor: f0, building: hq });
		expect(locate(onFloor, entries, places)).toEqual({ rack: undefined, rackSpace: undefined, holder: hall, room: undefined, floor: f0, building: hq });
		expect(placeHref(locate(onFloor, entries, places))).toBe('/building/?id=1&floor=2');
	});
	it('stops where the chain breaks', () => {
		expect(locate(lost, entries, places)).toEqual({ rack: undefined, rackSpace: undefined, holder: undefined, room: undefined, floor: undefined, building: undefined });
	});
	it('finds where it is: the rack page, else the building plan on the room, else nowhere', () => {
		expect(placeHref(locate(mounted, entries, places))).toBe('/rack/?id=9');
		expect(placeHref(locate(onTable, entries, places))).toBe('/building/?id=1&floor=2&room=3');
		expect(placeHref({})).toBe('');
	});
	it('links every object to its own page, never to its container', () => {
		expect(objectHref(rack)).toBe('/rack/?id=9');
		expect(objectHref(mounted)).toBe('/object/?kind=server&id=1');
		expect(objectHref(zeroU)).toBe('/object/?kind=power-supply&id=2');
		expect(objectHref(onTable)).toBe('/object/?kind=non-rack-equipment&id=3');
	});
	it('fills the device-list columns', () => {
		const row = (x: Entry) => rowOf(x, locate(x, entries, places), projects, entries);
		expect(row(rack)).toEqual({ key: 'rack:9', href: '/rack/?id=9', name: 'r9', kind: 'Rack', rack: '', position: '', size: '42U', free: '28.5U', rackSpace: 'RS1', location: 'RS1', room: 'R1', building: 'HQ', reservation: '', power: '', project: 'Acme', color: COLORS.red, order: { reservation: '' } });
		expect(row(mounted)).toMatchObject({ rack: 'r9', position: 'U12.5', size: '2U', free: '', reservation: 'until 6 Jan 2027', power: '300 W', project: 'Vega', color: COLORS.pink, order: { reservation: '2027-01-06T00:00:00Z' } });
		expect(rowOf({ ...mounted, item: { ...mounted.item, reservation_from: '2027-01-02T00:00:00Z' } }, { rack: rack.item }, projects, entries).reservation).toBe('2 Jan 2027 – 6 Jan 2027');
		expect(rowOf({ ...zeroU, item: { ...zeroU.item, load_watts: 0 } }, { rack: rack.item }, projects, entries).power).toBe('');
		expect(rowOf({ ...rack, item: { ...rack.item, height: 0 } }, {}, projects, []).free).toBe('0U');
		expect(rowOf({ ...zeroU, item: { ...zeroU.item, mount_mode: 'rack-u', u_position: 5, load_watts: 10 } }, { rack: rack.item }, projects, entries)).toMatchObject({ size: '1U', position: 'U5', power: '10 W' });
		expect(rowOf({ ...mounted, item: { ...mounted.item, power_usage: { unit: 'W', value: 0 } } }, { rack: rack.item }, projects, entries).power).toBe('0 W');
		expect(row(zeroU)).toMatchObject({ position: 'frame', size: '0U', power: '450 W', kind: 'Power supply', project: 'Internal', color: '#9e9e9e', order: { reservation: '', project: '\uffff' } });
		expect(row(onTable)).toEqual({ key: 'non-rack-equipment:3', href: '/object/?kind=non-rack-equipment&id=3', name: 'ws', kind: 'Non-rack equipment', rack: '', position: '', size: '', free: '', rackSpace: '', location: 'T1', room: 'R1', building: 'HQ', reservation: '', power: '', project: 'Acme', color: COLORS.red, order: { reservation: '' } });
		expect(row(lost)).toMatchObject({ rack: '', position: '', size: '', location: '', room: '', building: '', href: '/object/?kind=server&id=4' });
	});
});

describe('kindLabel', () => {
	it('names a kind, and leaves anything else the URL carries as written', () => {
		expect(kindLabel('power-supply')).toBe('Power supply');
		expect(kindLabel('rack')).toBe('Rack');
		expect(kindLabel('constructor')).toBe('constructor');
		expect(kindLabel('')).toBe('');
	});
});

describe('readSort, withSort', () => {
	const q = (s: string) => new URLSearchParams(s);
	it('reads a column of the list, else the name; descending only as desc=1', () => {
		expect(readSort(q('sort=size&desc=1'), ['name', 'size'])).toEqual({ col: 'size', desc: true });
		expect(readSort(q('sort=size&desc=0'), ['name', 'size'])).toEqual({ col: 'size', desc: false });
		expect(readSort(q('sort=power'), ['name', 'size'])).toEqual({ col: 'name', desc: false });
		expect(readSort(q(''), ['name', 'size'])).toEqual({ col: 'name', desc: false });
	});
	it('flips the sorted column, sorts another ascending, and writes nothing for the default', () => {
		const src = q('kind=rack&sort=size&desc=1');
		expect(`${withSort(src, 'size', { col: 'size', desc: true })}`).toBe('kind=rack');
		expect(`${withSort(q('kind=rack&sort=size'), 'size', { col: 'size', desc: false })}`).toBe('kind=rack&sort=size&desc=1');
		expect(`${withSort(src, 'free', { col: 'size', desc: true })}`).toBe('kind=rack&sort=free');
		expect(`${withSort(q('kind=rack&sort=size'), 'free', { col: 'size', desc: false })}`).toBe('kind=rack&sort=free');
		expect(`${withSort(src, 'name', { col: 'size', desc: true })}`).toBe('kind=rack');
		expect(`${withSort(q(''), 'name', { col: 'name', desc: false })}`).toBe('desc=1');
		expect(`${withSort(q('desc=1'), 'name', { col: 'name', desc: true })}`).toBe('');
		expect(`${src}`).toBe('kind=rack&sort=size&desc=1');
	});
});

describe('toCsv', () => {
	const titles = { name: 'Name', size: 'Size' } as Record<Column, string>;
	const r = (name: string, size = '1U') => ({ name, size }) as Row;
	const body = (name: string) => toCsv([r(name)], ['name'], titles).slice('Name\r\n'.length);
	it('writes the titles then a line per row, the asked columns in order', () => {
		expect(toCsv([r('a', '2U'), r('b')], ['size', 'name'], titles)).toBe('Size,Name\r\n2U,a\r\n1U,b');
		expect(toCsv([], ['name'], titles)).toBe('Name');
	});
	it('quotes a field holding a comma, a quote or a line break, doubling its quotes', () => {
		expect(body('a,b')).toBe('"a,b"');
		expect(body('a"b')).toBe('"a""b"');
		expect(body('"a" "b"')).toBe('"""a"" ""b"""');
		expect(body('a\nb')).toBe('"a\nb"');
		expect(body('a\rb')).toBe('"a\rb"');
		expect(body('a b')).toBe('a b');
	});
	it('defuses a field a spreadsheet would run as a formula, and only at its start', () => {
		expect(body('=1+1')).toBe("'=1+1");
		expect(body('+1')).toBe("'+1");
		expect(body('-1')).toBe("'-1");
		expect(body('@x')).toBe("'@x");
		expect(body('\tx')).toBe("'\tx");
		expect(body('\rx')).toBe('"\'\rx"');
		expect(body('=a,b')).toBe('"\'=a,b"');
		expect(body('a=1')).toBe('a=1');
		expect(body('a-b')).toBe('a-b');
	});
});

describe('sortRows', () => {
	const r = (name: string, position: string) => ({ name, position, order: {} }) as Row;
	const rows = [r('b', 'U10'), r('a', 'U9'), r('c', '')];
	it('rejects invalid power thresholds', () => {
		for (const power of ['-5', 'Infinity']) expect(readFilter(new URLSearchParams({ power })).power).toBeNull();
		expect(readFilter(new URLSearchParams('power=0')).power).toBe(0);
	});
	it('breaks ties by natural ascending name even on descending sorts', () => {
		for (const desc of [true, false]) {
			expect(sortRows([r('x10', ''), r('x2', ''), r('d', 'U1'), r('a', 'U1')], 'position', desc).map(x => x.name)).toEqual(['a', 'd', 'x2', 'x10']);
		}
		expect(sortRows([r('x', 'U1'), r('y', 'U1'), r('z', 'U1')], 'position', false).map((x) => x.name)).toEqual(['x', 'y', 'z']);
	});
	it('sorts text, numbers in numeric order, either way, without touching the input', () => {
		expect(sortRows(rows, 'position', false).map((x) => x.position)).toEqual(['U9', 'U10', '']);
		expect(sortRows(rows, 'position', true).map((x) => x.position)).toEqual(['U10', 'U9', '']);
		expect(sortRows(rows, 'name', false).map((x) => x.name)).toEqual(['a', 'b', 'c']);
		expect(rows.map((x) => x.name)).toEqual(['b', 'a', 'c']);
	});
	it('puts rows of no project after every named one', () => {
		const p = (project: string, order = {}) => ({ project, order }) as Row;
		expect(sortRows([p('Internal', { project: '\uffff' }), p('Zeta'), p('Acme')], 'project', false).map((x) => x.project)).toEqual(['Acme', 'Zeta', 'Internal']);
	});
	it("sorts on a row's order value where it has one: a reservation by its ISO end, not its text", () => {
		const res = (name: string, text: string, iso: string) => ({ name, reservation: text, order: { reservation: iso } }) as Row;
		const list = [res('a', 'until 11 Dec 2026', '2026-12-11'), res('b', 'until 6 Jan 2027', '2027-01-06'), res('c', 'until 9 Dec 2026', '2026-12-09')];
		expect(sortRows(list, 'reservation', false).map((x) => x.name)).toEqual(['c', 'a', 'b']);
	});
	it('lists the device-list columns', () => {
		expect(COLUMNS).toEqual(['name', 'kind', 'rack', 'position', 'size', 'free', 'rackSpace', 'room', 'building', 'reservation', 'power', 'project']);
	});
	it('drops Room and Building when every row (2 or more) shares one, naming it', () => {
		const at = (room: string, building: string) => ({ room, building }) as Row;
		expect(varying([at('A', 'HQ'), at('A', 'HQ')], COLUMNS)).toEqual({ cols: COLUMNS.filter((c) => c !== 'room' && c !== 'building'), same: ['A', 'HQ'] });
		expect(varying([at('A', 'HQ'), at('B', 'HQ')], COLUMNS)).toEqual({ cols: COLUMNS.filter((c) => c !== 'building'), same: ['HQ'] });
		expect(varying([at('A', 'HQ')], COLUMNS)).toEqual({ cols: [...COLUMNS], same: [] }); // one row: nothing to factor out
		expect(varying([at('', ''), at('', '')], COLUMNS)).toEqual({ cols: [...COLUMNS], same: [] }); // all blank: nothing to say
		expect(varying([], COLUMNS)).toEqual({ cols: [...COLUMNS], same: [] });
	});
	it('trims what each sidebar list makes redundant, and only there', () => {
		expect(RACK_COLUMNS).toEqual(['name', 'size', 'free', 'rackSpace', 'room', 'building', 'reservation', 'project']);
		expect(RACKABLE_COLUMNS).toEqual(['name', 'kind', 'rack', 'position', 'size', 'room', 'building', 'reservation', 'power', 'project']);
		expect(NOT_RACKABLE_COLUMNS).toEqual(['name', 'location', 'room', 'building', 'reservation', 'power', 'project']);
		expect(columnsFor('rack')).toBe(RACK_COLUMNS);
		expect(columnsFor('server,equipment,power-supply')).toBe(RACKABLE_COLUMNS);
		expect(columnsFor('non-rack-equipment')).toBe(NOT_RACKABLE_COLUMNS);
		for (const k of ['', 'server', 'equipment,server,power-supply', 'server,non-rack-equipment', 'constructor']) expect(columnsFor(k)).toBe(COLUMNS);
	});
});

describe('projectColor', () => {
	const projects = PROJECT_COLORS.map((color, i) => ({ id: i + 1, project_name: color, tag: color, color }));
	it("is the owning project's color, grey with no project or an unknown one", () => {
		expect(projectColor(null, projects)).toBe('#9e9e9e');
		expect(projectColor(undefined, projects)).toBe('#9e9e9e');
		expect(projectColor(99, projects)).toBe('#9e9e9e');
		expect(projectColor(1, projects)).toBe('#e53935');
		expect(projects.map((p) => projectColor(p.id, projects))).toEqual(['#e53935', '#fbc02d', '#fb8c00', '#29b6f6', '#1565c0', '#7cb342', '#2e7d32', '#8e24aa', '#ec407a', '#8d5524']);
	});
	it('has one distinct hex per name, none of them grey', () => {
		expect(Object.keys(COLORS)).toEqual([...PROJECT_COLORS]);
		expect(new Set([...Object.values(COLORS), '#9e9e9e']).size).toBe(11);
	});
});

describe('projectFill', () => {
	const projects = PROJECT_COLORS.map((color, i) => ({ id: i + 1, project_name: color, tag: color, color }));
	it("is the owning project's color, with black text on the light ones and white on the dark", () => {
		expect(projects.map((p) => projectFill(p.id, projects))).toEqual(PROJECT_COLORS.map((c) => ({ fill: COLORS[c], ink: INK_ON[c] })));
		expect(INK_ON).toEqual({
			red: '#000',
			yellow: '#000',
			orange: '#000',
			'light-blue': '#000',
			'light-green': '#000',
			pink: '#000',
			'dark-blue': '#fff',
			'dark-green': '#fff',
			purple: '#fff',
			brown: '#fff'
		});
	});
	it('is the neutral grey, black text, with no project or an unknown one', () => {
		expect(NEUTRAL).toEqual({ fill: '#9e9e9e', ink: '#000' });
		expect(projectFill(null, projects)).toBe(NEUTRAL);
		expect(projectFill(undefined, projects)).toBe(NEUTRAL);
		expect(projectFill(99, projects)).toBe(NEUTRAL);
	});
});

describe('rackSpaceColors', () => {
	it("is each rack-space's rack in its project's color, internal grey; nothing for a rack elsewhere", () => {
		const entries = [
			e('rack', obj(1, { parent_type: 'rack-space', parent_id: 10, project_id: 2 })),
			e('rack', obj(2, { parent_type: 'rack-space', parent_id: 11, project_id: null })),
			e('rack', obj(3, { parent_type: 'stock-area', parent_id: 12, project_id: 1 })),
			e('server', obj(4, { parent_type: 'rack-space', parent_id: 13, project_id: 1 })) // not a rack: never in one, but kind decides
		];
		expect(rackSpaceColors(entries, projects)).toEqual(
			new Map([
				[10, '#ec407a'],
				[11, '#9e9e9e']
			])
		);
	});
});

describe('rackColors', () => {
	it('colors from the plain rack list the building editor loads', () => {
		const racks = [
			{ parent_type: 'rack-space', parent_id: 10, project_id: 2 },
			{ parent_type: 'rack-space', parent_id: 11 },
			{ parent_type: 'stock-area', parent_id: 12, project_id: 1 }
		];
		expect(rackColors(racks, projects)).toEqual(
			new Map([
				[10, '#ec407a'],
				[11, '#9e9e9e']
			])
		);
	});
});

// The editor once drew every rack-space edge red because it never passed rackColors:
// every page that draws a Plan must hand it the rack colors.
describe('pages drawing a Plan', () => {
	const pages = import.meta.glob('/src/routes/**/*.svelte', { query: '?raw', import: 'default', eager: true }) as Record<string, string>;
	const plans = Object.entries(pages).flatMap(([path, src]) => [...src.matchAll(/<Plan\b[\s\S]*?\/>/g)].map((m) => [path, m[0]] as const));
	it('includes the building editor', () => {
		expect(plans.map(([path]) => path)).toContain('/src/routes/building/+page.svelte');
	});
	it.each(plans)('%s passes rackColors', (_, tag) => {
		expect(tag).toMatch(/\brackColors=/);
	});
});

describe('gridRow', () => {
	it.each<[number, number, number, string]>([
		[42, 42, 1, '1 / 3'],
		[42, 1, 1, '83 / 85'],
		[10, 1.5, 1, '18 / 20'],
		[10, 1, 10, '1 / 21']
	])('rack %iU, at U%s, %iU high', (height, u, h, want) => {
		expect(gridRow(height, u, h)).toBe(want);
	});
});

describe('exportQuery', () => {
	const f = { project: '2', tag: 'a::srv', name: '', freeU: 1.5, power: null, reservation: 'active' } as const;
	it('writes the filter, the plan state when it is ids, the extras and the format', () => {
		const q = new URLSearchParams('building=3&floor=12&project=9&name=stale&other=x');
		expect(exportQuery(q, f, 'svg').toString()).toBe('project=2&tag=a%3A%3Asrv&free_u=1.5&reservation=active&building=3&floor=12&format=svg');
		expect(exportQuery(new URLSearchParams(), f, 'pdf', { sort: 'height', desc: '1' }).toString()).toBe(
			'project=2&tag=a%3A%3Asrv&free_u=1.5&reservation=active&sort=height&desc=1&format=pdf'
		);
	});
	it('drops a building or floor that is not an id, as the view falls back to the first', () => {
		for (const bad of ['x', '1x', 'x1', '-1', '1.5', '']) {
			expect(exportQuery(new URLSearchParams({ building: bad, floor: bad }), { ...f, project: '' }, 'pdf').toString()).toBe('tag=a%3A%3Asrv&free_u=1.5&reservation=active&format=pdf');
		}
	});
});

describe('footprint', () => {
	it('counts racks, rackable and other items, and those reserved today', () => {
		const list = [
			e('rack', obj(1)),
			e('server', obj(2, { reservation_to: '2026-12-20' })),
			e('equipment', obj(3, { reservation_from: '2026-12-10', reservation_to: '2026-12-20' })), // upcoming
			e('power-supply', obj(4)),
			e('non-rack-equipment', obj(5, { reservation_to: '2026-12-08' })),
			e('non-rack-equipment', obj(6))
		];
		expect(footprint(list, '2026-12-08')).toEqual({ racks: 1, rackable: 3, other: 2, reserved: 2 });
		expect(footprint([], '2026-12-08')).toEqual({ racks: 0, rackable: 0, other: 0, reserved: 0 });
	});
});

describe('chips', () => {
	it('is empty with no filter', () => {
		expect(chips(NONE, projects)).toEqual([]);
	});
	it('names every filter set, in the bar order, under its URL parameter', () => {
		expect(chips({ project: '2', tag: 'noc', name: 'r1', freeU: 0, power: 300, reservation: 'active' }, projects)).toEqual([
			{ key: 'project', label: 'Project: Vega' },
			{ key: 'tag', label: 'Tag: noc' },
			{ key: 'name', label: 'Name: r1' },
			{ key: 'free_u', label: 'Free U ≥ 0' },
			{ key: 'power', label: 'Power ≥ 300 W' },
			{ key: 'reservation', label: 'Reservation: active' }
		]);
	});
	it('shows the raw id of a project that is gone, and only what is set', () => {
		expect(chips({ ...NONE, project: '9' }, projects)).toEqual([{ key: 'project', label: 'Project: 9' }]);
		expect(chips({ ...NONE, power: 0 }, projects)).toEqual([{ key: 'power', label: 'Power ≥ 0 W' }]);
	});
});

describe('ofKinds', () => {
	const all = [e('rack', obj(1)), e('server', obj(2)), e('equipment', obj(3))];
	it('keeps every entry with no kind', () => {
		expect(ofKinds(all, [])).toBe(all);
	});
	it('keeps only the entries of the kinds given', () => {
		expect(ofKinds(all, ['server', 'equipment'])).toEqual([all[1], all[2]]);
		expect(ofKinds(all, ['table'])).toEqual([]);
	});
});

describe('countText', () => {
	it('counts objects when no rack is among them', () => {
		expect(countText([])).toBe('0 objects');
		expect(countText([e('server', obj(1))])).toBe('1 object');
	});
	it('counts racks when there is nothing else', () => {
		expect(countText([e('rack', obj(1))])).toBe('1 rack');
		expect(countText([e('rack', obj(1)), e('rack', obj(2))])).toBe('2 racks');
	});
	it('counts the racks among them all otherwise', () => {
		expect(countText([e('rack', obj(1)), e('server', obj(2)), e('server', obj(3))])).toBe('1 rack, 3 objects in all');
	});
});

describe('placeLabel, groupRacks', () => {
	const places: Places = {
		building: [{ id: 1, name: 'HQ' }, { id: 2, name: 'Annex' }],
		floor: [{ id: 1, name: 'F0', building_id: 1 }, { id: 2, name: 'G', building_id: 2 }],
		room: [{ id: 1, name: 'Room 10', floor_id: 1 }, { id: 2, name: 'Room 9', floor_id: 1 }],
		'rack-space': [{ id: 1, name: 'RS1', room_id: 1 }, { id: 2, name: 'RS2', room_id: 2 }, { id: 3, name: 'RS3', room_id: 1 }],
		'stock-area': [{ id: 1, name: 'hall', parent_type: 'floor', parent_id: 2 }]
	};
	const rack = (id: number, parent_type: string, parent_id: number) => e('rack', obj(id, { parent_type, parent_id }));
	const [a, b, c, stocked, lost] = [rack(1, 'rack-space', 1), rack(2, 'rack-space', 2), rack(3, 'rack-space', 3), rack(4, 'stock-area', 1), rack(5, 'rack-space', 99)];
	const all = [a, b, c, stocked, lost];

	it('names the building then the room, the floor outside any room, nothing on no plan', () => {
		expect(placeLabel(locate(a, all, places))).toBe('HQ › Room 10');
		expect(placeLabel(locate(stocked, all, places))).toBe('Annex › G');
		expect(placeLabel(locate(lost, all, places))).toBe('');
	});
	it('groups racks by place, places in numeric reading order, each keeping its racks in order', () => {
		expect(groupRacks(all, all, places)).toEqual([
			{ label: 'Annex › G', racks: [stocked] },
			{ label: 'HQ › Room 9', racks: [b] },
			{ label: 'HQ › Room 10', racks: [a, c] },
			{ label: 'Not on a plan', racks: [lost] }
		]);
		expect(groupRacks([], all, places)).toEqual([]);
	});
});

describe('KIND_LABELS', () => {
	it('names every kind', () => {
		expect(KIND_LABELS).toEqual({ rack: 'Rack', server: 'Server', equipment: 'Equipment', 'power-supply': 'Power supply', 'non-rack-equipment': 'Non-rack equipment' });
	});
});

describe('rackNote', () => {
	const T = '2026-06-15';
	const rack = e('rack', obj(9, { height: 10, parent_type: 'rack-space', parent_id: 4 }));
	const inside = (kind: ObjKind, id: number, fields: Partial<Obj>) => e(kind, obj(id, { parent_type: 'rack', parent_id: 9, ...fields }));
	const entries = [
		rack,
		inside('server', 1, { u_position: 1, size: 2, depth: 'full', power_usage: { value: 300.4, unit: 'W' }, reservation_to: '2026-07-01T00:00:00Z' }),
		inside('equipment', 2, { u_position: 5, size_u: 1, depth: 'full', power_usage: { value: 0.2, unit: 'kW' }, reservation_from: '2026-08-01T00:00:00Z', reservation_to: '2026-09-01T00:00:00Z' }),
		inside('equipment', 3, { u_position: 7, size_u: 1, depth: 'full', reservation_to: '2026-01-01T00:00:00Z' }),
		inside('power-supply', 4, { u_position: null, load_watts: 700 }),
		e('server', obj(5, { parent_type: 'rack', parent_id: 8, power_usage: { value: 999, unit: 'W' }, reservation_to: '2026-07-01T00:00:00Z' }))
	];
	it('lists what the plan can show', () => {
		expect(RACK_NOTES).toEqual({ free: 'Free U', power: 'Power', reservations: 'Reservations' });
	});
	it('free: the U left in the rack', () => {
		expect(rackNote(rack, entries, 'free', T)).toBe('6U · largest 3U');
		expect(rackNote(rack, [], 'free', T)).toBe('10U · largest 10U');
		expect(rackNote({ ...rack, item: { ...rack.item, height: 0 } }, [], 'free', T)).toBe('0U · largest 0U');
	});
	it("power: what its own contents declare, rounded, a power-supply's load left out", () => {
		expect(rackNote(rack, entries, 'power', T)).toBe('500W');
		expect(rackNote(e('rack', obj(7, { height: 4 })), entries, 'power', T)).toBe('0W');
	});
	it('reservations: under way or to come, the rack itself counted, expired ones not', () => {
		expect(rackNote(rack, [], 'reservations', T)).toBe('No reservations');
		expect(rackNote(rack, entries, 'reservations', T)).toBe('2 reservations');
		expect(rackNote(e('rack', obj(9, { height: 10, reservation_to: '2026-06-20T00:00:00Z' })), entries, 'reservations', T)).toBe('3 reservations');
		expect(rackNote(e('rack', obj(8, { height: 10 })), entries, 'reservations', T)).toBe('1 reservation');
	});
});

describe('inventory indexes', () => {
	it('preserves kind, parent and first-match semantics while grouping rack contents in input order', () => {
		const rack = e('rack', obj(1, { parent_type: 'rack-space', parent_id: 7, height: 4 }));
		const duplicate = e('rack', obj(1, { name: 'duplicate', height: 5 }));
		const server = e('server', obj(1, { parent_type: 'rack', parent_id: 1, u_position: 1 }));
		const equipment = e('equipment', obj(2, { parent_type: 'rack', parent_id: 1, u_position: 2 }));
		const outside = e('server', obj(3));
		const entries = [rack, duplicate, server, equipment, outside];
		const space = { id: 7, name: 'space', room_id: 1 };
		const places = { 'rack-space': [space, { id: 7, name: 'duplicate' }], room: [{ id: 1, name: 'room' }] };
		const index = indexInventory(entries, places);

		expect(index.byKey.get('rack:1')).toBe(rack);
		expect(index.byKey.get('server:1')).toBe(server);
		expect(index.byParent.get('stock-area:1')).toEqual([duplicate, outside]);
		expect(index.byParent.get('rack-space:7')).toEqual([rack]);
		expect(contentsOf(index, 1)).toEqual([server, equipment]);
		expect(contentsOf(index, 7)).toEqual([]);
		expect(locate(server, entries, places, index)).toEqual(locate(server, entries, places));
		expect(locate(server, entries, places, index).holder).toBe(space);
		expect(groupRacks([rack, duplicate], entries, places, index)).toEqual(groupRacks([rack, duplicate], entries, places));
		expect(scope(entries, projects, NONE, ctx.today, index)).toEqual(scope(entries, projects, NONE, ctx.today));
		expect(rowOf(rack, {}, projects, index)).toEqual(rowOf(rack, {}, projects, entries));
		expect(rackNote(rack, index, 'free', ctx.today)).toBe(rackNote(rack, entries, 'free', ctx.today));
	});
});
