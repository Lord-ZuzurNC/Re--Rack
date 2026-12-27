import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { alternatives, capacityActive, capacityChips, capacityScope, delayed, freeIn, headroom, holds, meets, newConflicts, orderPeriod, periodOf, rackFit, readCapacity, shiftDay, unknownSpace, withCapacity, type Capacity, type Fit } from './capacity';
import type { Placed } from './rack';
import type { Request } from './requests';
import type { Scope } from './scope';

const ts = (day: string | null) => (day ? `${day}T00:00:00Z` : null);
const srv = (id: number, u: number | null, size = 1, more: Record<string, unknown> = {}, rack = 1): Placed =>
	({ kind: 'server', item: { id, name: `s${id}`, parent_type: 'rack', parent_id: rack, u_position: u, size, depth: 'full', rail: null, tags: [], ...more } }) as unknown as Placed;
const psu = (id: number, max: unknown, more: Record<string, unknown> = {}, rack = 1): Placed =>
	({ kind: 'power-supply', item: { id, name: `p${id}`, parent_type: 'rack', parent_id: rack, u_position: null, mount_mode: '0u', size_u: 1, maximum_draw: max, tags: [], ...more } }) as unknown as Placed;
const req = (id: number, u: number | null, from: string | null, to: string | null, more: Partial<Request> = {}, item: Record<string, unknown> = {}): Request =>
	({ id, status: 'pending', type: 'rack-position', rack_id: 1, item_kind: 'server', item: { name: `r${id}`, size: 2, depth: 'full', rail: null, u_position: u, ...item }, reservation_from: ts(from), reservation_to: ts(to), ...more }) as Request;
const sizes = (runs: { from: number; to: number; size: number }[]) => runs.map((r) => [r.from, r.to, r.size]);
const none: Capacity = { from: '', to: '', budget: null };

// An empty period start is today (UTC): late on 27 Dec in UTC, already the 28th east of it.
beforeEach(() => {
	vi.useFakeTimers({ toFake: ['Date'] });
	vi.setSystemTime(new Date('2026-12-27T23:30:00Z'));
});
afterEach(() => vi.useRealTimers());

describe('meets', () => {
	const w = { reservation_from: ts('2027-01-10'), reservation_to: ts('2027-01-20') };
	it.each([
		['2027-01-20', '2027-01-25', true], // starts on the release day
		['2027-01-21', '2027-01-25', false], // the day after
		['2027-01-01', '2027-01-10', true], // ends on the first day
		['2027-01-01', '2027-01-09', false], // the day before
		['', '2027-01-09', false],
		['', '2027-01-10', true],
		['2027-01-21', '', false],
		['2027-01-20', '', true],
		['', '', true]
	])('%s..%s -> %s', (from, to, want) => expect(meets(w, { from, to })).toBe(want));
	it('reads an open window as from now, for good', () => {
		expect(meets({ reservation_from: null, reservation_to: ts('2027-01-20') }, { from: '2026-01-01', to: '2026-01-02' })).toBe(true);
		expect(meets({ reservation_from: null, reservation_to: ts('2027-01-20') }, { from: '2027-01-21', to: '' })).toBe(false);
		expect(meets({ reservation_from: ts('2027-01-10'), reservation_to: null }, { from: '2030-01-01', to: '2030-01-02' })).toBe(true);
		expect(meets({ reservation_from: ts('2027-01-10'), reservation_to: null }, { from: '', to: '2027-01-09' })).toBe(false);
	});
	it('reads an empty period start as today, UTC: a window ended before it holds nothing', () => {
		const ended = { reservation_from: ts('2026-01-01'), reservation_to: ts('2026-12-26') };
		expect(meets(ended, { from: '', to: '' })).toBe(false);
		expect(meets(ended, { from: '', to: '2027-01-31' })).toBe(false);
		expect(meets({ ...ended, reservation_to: ts('2026-12-27') }, { from: '', to: '' })).toBe(true);
		expect(meets(ended, { from: '2026-12-26', to: '' })).toBe(true); // an explicit start is kept
		expect(holds([req(1, 3, '2026-01-01', '2026-12-26')], 1, { from: '', to: '2027-01-31' })).toEqual({ slots: [], unknown: [] });
	});
	it('takes a window as its days', () => {
		expect(periodOf({ reservation_from: '2027-01-10T08:00:00Z', reservation_to: null })).toEqual({ from: '2027-01-10', to: '' });
		expect(periodOf({ reservation_from: null, reservation_to: '2027-01-12T18:00:00Z' })).toEqual({ from: '', to: '2027-01-12' });
	});
});

describe('unknownSpace', () => {
	it('trusts placed items and a 0U power-supply', () => {
		expect(unknownSpace(10, [srv(1, 2), srv(2, 4.5, 1, { depth: 'half', rail: 'rear' }), psu(3, null), psu(4, null, { u_position: 6, mount_mode: 'rack-u' })])).toEqual([]);
	});
	it.each([[undefined], [0], [NaN], ['10']])('flags rack height %s', (h) => expect(unknownSpace(h, [])).toEqual(['rack height']));
	it('flags an item with no position, height or rail', () => {
		expect(unknownSpace(10, [
			srv(1, null),
			srv(2, 3, 0),
			srv(3, 3, 1, { size: undefined }),
			srv(4, 5, 1, { depth: 'half', rail: null }),
			srv(5, 6, 1, { depth: 'half', rail: 'side' }),
			psu(6, null, { mount_mode: 'rack-u' }),
			{ ...srv(7, null), kind: 'equipment' } as Placed,
			psu(8, null, { u_position: 2, size_u: 0, mount_mode: 'rack-u' }),
			{ kind: 'server', item: { ...psu(9, null).item, size: 1 } } as Placed,
			psu(10, null, { u_position: 2, size_u: 0 }) // a 0U power-supply given a U is checked
		])).toEqual(['s1: no position', 's2: no height', 's3: no height', 's4: unknown rail', 's5: unknown rail', 'p6: no position', 's7: no position', 'p8: no height', 'p9: no position', 'p10: no height']);
	});
	it('needs no rail from a power-supply at a U', () => {
		expect(unknownSpace(10, [psu(1, null, { u_position: 2, mount_mode: 'rack-u', depth: 'half', rail: null })])).toEqual([]);
	});
});

describe('holds', () => {
	const period = { from: '2027-01-10', to: '2027-01-20' };
	it('keeps pending and approved windows meeting the period, never a rejected one', () => {
		const list = [
			req(1, 3, '2027-01-20', '2027-01-30'),
			req(2, 6, '2027-01-01', '2027-01-10', { status: 'approved' }),
			req(3, 9, '2027-01-12', '2027-01-13', { status: 'rejected' }),
			req(4, 12, '2027-01-21', '2027-01-30'),
			req(5, 15, '2027-01-12', '2027-01-13', { rack_id: 2 }),
			req(6, 18, '2027-01-12', '2027-01-13', { type: 'item-reservation' }),
			req(7, 20, null, null, {}, { size: undefined, size_u: 3, depth: 'half', rail: 'rear' })
		];
		expect(holds(list, 1, period)).toEqual({
			slots: [{ u: 3, size: 2, rails: ['front', 'rear'] }, { u: 6, size: 2, rails: ['front', 'rear'] }, { u: 20, size: 3, rails: ['rear'] }],
			unknown: []
		});
		expect(holds(list, 1, null)).toEqual({ slots: [], unknown: [] });
	});
	it('holds both rails when the rail is unknown, the rear for a power-supply', () => {
		expect(holds([req(1, 3, null, null, {}, { depth: 'half', rail: null }), req(2, 5, null, null, { item_kind: 'power-supply' }, { depth: undefined })], 1, period).slots)
			.toEqual([{ u: 3, size: 2 }, { u: 5, size: 2, rails: ['rear'] }]);
	});
	it('skips a 0U power-supply and flags what has no position or height', () => {
		expect(holds([
			req(1, null, null, null, { item_kind: 'power-supply' }),
			req(2, null, null, null),
			req(3, 4, null, null, {}, { size: 0 }),
			req(4, 4, null, null, { item: null }),
			req(5, 4, null, null, { item: null, item_kind: 'power-supply' }),
			req(6, 4, null, null, {}, { size: undefined })
		], 1, period)).toEqual({ slots: [], unknown: ['request #2: no position', 'request #3: no position', 'request #4: no position', 'request #5: no position', 'request #6: no position'] });
	});
});

describe('freeIn', () => {
	const rack = { id: 1, height: 10 };
	const period = { from: '2027-01-10', to: '2027-01-20' };
	it('ignores requests without a period', () => {
		expect(sizes(freeIn(rack, [srv(1, 5)], [req(1, 1, null, null)], null).runs)).toEqual([[1, 4, 4], [6, 10, 5]]);
	});
	it('holds a request slot that meets the period, and frees it the day after', () => {
		const list = [req(1, 1, '2027-01-01', '2027-01-10')];
		expect(sizes(freeIn(rack, [srv(1, 5)], list, period).runs)).toEqual([[3, 4, 2], [6, 10, 5]]);
		expect(sizes(freeIn(rack, [srv(1, 5)], list, { from: '2027-01-11', to: '2027-01-20' }).runs)).toEqual([[1, 4, 4], [6, 10, 5]]);
	});
	it('keeps a mounted item in place whatever its reservation, active or expired', () => {
		const active = srv(1, 5, 1, { reservation_from: ts('2027-01-01'), reservation_to: ts('2027-01-31') });
		const expired = srv(1, 5, 1, { reservation_from: ts('2026-01-01'), reservation_to: ts('2026-01-31') });
		for (const item of [active, expired]) expect(sizes(freeIn(rack, [item], [], period).runs)).toEqual([[1, 4, 4], [6, 10, 5]]);
	});
	it('needs both rails for a free half-U, one when a rail is asked', () => {
		const contents = [srv(1, 2.5, 1, { depth: 'half', rail: 'front' })];
		const list = [req(1, 6, null, null, {}, { size: 1, depth: 'half', rail: 'rear' })];
		expect(sizes(freeIn(rack, contents, list, period).runs)).toEqual([[1, 2, 1.5], [3.5, 5, 2.5], [7, 10, 4]]);
		expect(sizes(freeIn(rack, contents, list, period, 'front').runs)).toEqual([[1, 2, 1.5], [3.5, 10, 7.5]]);
		expect(sizes(freeIn(rack, contents, list, period, 'rear').runs)).toEqual([[1, 5, 5], [7, 10, 4]]);
	});
	it('gives no run once anything is unknown', () => {
		expect(freeIn(rack, [srv(1, null)], [], null)).toEqual({ runs: [], unknown: ['s1: no position'] });
		expect(freeIn(rack, [], [req(2, null, null, null)], period)).toEqual({ runs: [], unknown: ['request #2: no position'] });
		expect(freeIn({ id: 1 }, [], [], null)).toEqual({ runs: [], unknown: ['rack height'] });
		expect(freeIn(rack, [srv(1, null)], [req(2, null, null, null)], period).unknown).toEqual(['s1: no position', 'request #2: no position']);
	});
});

describe('headroom', () => {
	const load = (id: number, usage: unknown) => srv(id, id, 1, { power_usage: usage });
	it('subtracts declared loads from the power-supplies’ maxima, converted as SPEC §8', () => {
		expect(headroom([psu(1, { value: 16, unit: 'A' }), psu(2, { value: 1, unit: 'kVA' }), load(3, { value: 0.5, unit: 'kW' }), load(4, { value: 200.1, unit: 'VA' }), load(5, null)])).toBe(3979.9);
		expect(headroom([psu(1, { value: 0.3, unit: 'W' }), load(2, { value: 0.1, unit: 'W' }), load(3, { value: 0.2, unit: 'W' })])).toBe(0);
		expect(headroom([psu(1, { value: 100, unit: 'W' }), load(2, { value: 150, unit: 'W' })])).toBe(-50);
	});
	it('is unknown without a declared maximum', () => {
		expect(headroom([])).toBeNull();
		expect(headroom([psu(1, null), load(2, { value: 100, unit: 'W' })])).toBeNull();
	});
	it('counts a power-supply declaring none as nothing beside one that does', () => {
		expect(headroom([psu(1, null), psu(2, { value: 500, unit: 'W' })])).toBe(500);
	});
	it.each([
		['a maximum in V', [psu(1, { value: 230, unit: 'V' }), psu(2, { value: 500, unit: 'W' })]],
		['a load in V', [psu(1, { value: 500, unit: 'W' }), load(2, { value: 12, unit: 'V' })]],
		['an unconvertible unit', [psu(1, { value: 500, unit: 'W' }), load(2, { value: 3, unit: 'BTU' })]],
		['a value that is no number', [psu(1, { value: 500, unit: 'W' }), load(2, { value: NaN, unit: 'W' })]]
	])('is unknown with %s', (_, contents) => expect(headroom(contents)).toBeNull());
	it('reads a power-supply’s maximum, not a usage on it', () => {
		expect(headroom([psu(1, { value: 500, unit: 'W' }, { power_usage: { value: 100, unit: 'W' } })])).toBe(500);
	});
	it('takes the larger of the mounted and the wired load, never their sum', () => {
		const wired = (id: number, max: number, loadW: number) => psu(id, { value: max, unit: 'W' }, { load_watts: loadW });
		// another rack or a redundant feed draws more through the cables than is mounted here
		expect(headroom([wired(1, 500, 300.25), wired(2, 500, 100), load(3, { value: 200, unit: 'W' })])).toBe(599.75);
		// the mounted item is cabled to them: counted once
		expect(headroom([wired(1, 500, 150), load(2, { value: 200, unit: 'W' })])).toBe(300);
		expect(headroom([wired(1, 500, 0.5)])).toBe(499.5);
		// only power-supplies carry the wired load
		expect(headroom([wired(1, 500, 0), srv(2, 2, 1, { power_usage: { value: 100, unit: 'W' }, load_watts: 400 })])).toBe(400);
		expect(headroom([psu(1, null, { load_watts: 300 }), load(2, null)])).toBeNull();
	});
	it('is unknown when a power-supply’s wired load left out a consumer in V, even in another rack', () => {
		const volts = [{ kind: 'server', id: 9, name: 'elsewhere' }];
		expect(headroom([psu(1, { value: 500, unit: 'W' }, { load_watts: 100, incomparable_loads: [] }), psu(2, null, { incomparable_loads: volts })])).toBeNull();
		expect(headroom([psu(1, { value: 500, unit: 'W' }, { load_watts: 100, incomparable_loads: [] })])).toBe(400);
	});
});

describe('the search in the URL', () => {
	const q = (s: string) => new URLSearchParams(s);
	it('reads days and a positive headroom', () => {
		expect(readCapacity(q('period_from=2027-01-10&period_to=2027-01-20&budget=1500.5'))).toEqual({ from: '2027-01-10', to: '2027-01-20', budget: 1500.5 });
		expect(readCapacity(q(''))).toEqual(none);
		expect(readCapacity(q('period_from=2027-01-10&period_to=2027-01-10')).to).toBe('2027-01-10');
		expect(readCapacity(q('period_from=2028-02-29')).from).toBe('2028-02-29');
	});
	it.each([['10/01/2027'], ['2027-13-45'], ['2027-02-30'], ['2027-02-29'], ['x2027-01-10'], [' 2027-01-10'], ['2027-1-10'], ['2027-01-10T00:00:00Z'], ['']])('drops the malformed day %s', (v) => {
		expect(readCapacity(q(`period_from=${v}&period_to=${v}`))).toEqual(none);
	});
	it('drops an end before its start', () => {
		expect(readCapacity(q('period_from=2027-01-10&period_to=2027-01-09'))).toEqual({ from: '2027-01-10', to: '', budget: null });
		expect(readCapacity(q('period_to=2027-01-09'))).toEqual({ from: '', to: '2027-01-09', budget: null });
	});
	it.each([['0'], ['-5'], ['abc'], ['Infinity'], ['']])('reads headroom %s as none', (v) => expect(readCapacity(q(`budget=${v}`)).budget).toBeNull());
	it('reads a form’s missing fields as none', () => expect(readCapacity({ get: () => null })).toEqual(none));
	it('writes set fields and drops empty ones, keeping the rest', () => {
		const out = withCapacity(q('name=a&period_to=2027-01-01&budget=3'), { from: '2027-01-10', to: '', budget: null });
		expect(out.toString()).toBe('name=a&period_from=2027-01-10');
		expect(withCapacity(q('period_from=2027-01-01'), { from: '', to: '2027-01-20', budget: 250 }).toString()).toBe('period_to=2027-01-20&budget=250');
	});
	it('is active with any field', () => {
		expect(capacityActive(none)).toBe(false);
		expect(capacityActive({ ...none, from: '2027-01-10' })).toBe(true);
		expect(capacityActive({ ...none, to: '2027-01-10' })).toBe(true);
		expect(capacityActive({ ...none, budget: 1 })).toBe(true);
	});
	it('names each set field on a chip', () => {
		expect(capacityChips(none)).toEqual([]);
		expect(capacityChips({ from: '2027-01-10', to: '2027-01-20', budget: 250 })).toEqual([
			{ key: 'period_from', label: 'Free from 10 Jan 2027' },
			{ key: 'period_to', label: 'Free until 20 Jan 2027' },
			{ key: 'budget', label: 'Power headroom ≥ 250 W' }
		]);
		expect(capacityChips({ ...none, to: '2027-01-20' })).toEqual([{ key: 'period_to', label: 'Free until 20 Jan 2027' }]);
	});
});

describe('orderPeriod', () => {
	const q = (from: string, to: string, more = '') => new URLSearchParams(`period_from=${from}&period_to=${to}${more}`);
	it('swaps a settled end before its start, keeping the other fields', () => {
		expect(`${orderPeriod(q('2027-02-01', '2027-01-10', '&budget=5'))}`).toBe('period_from=2027-01-10&period_to=2027-02-01&budget=5');
	});
	it('leaves an ordered, one-sided or same-day period alone', () => {
		for (const [from, to] of [['2027-01-10', '2027-02-01'], ['2027-01-10', '2027-01-10'], ['', '2027-01-10'], ['2027-01-10', '']]) {
			expect(`${orderPeriod(q(from, to), q('2026-01-01', '2026-01-02'))}`).toBe(`${q(from, to)}`);
		}
		expect(`${orderPeriod(new URLSearchParams('name=a'))}`).toBe('name=a');
		for (const one of ['period_to=2027-01-10', 'period_from=2027-01-10']) {
			expect(`${orderPeriod(new URLSearchParams(one))}`).toBe(one);
		}
	});
	it('keeps the URL period while an inverted pair is still being typed', () => {
		expect(`${orderPeriod(q('2027-02-01', '0002-01-10'), q('2027-01-05', '2027-02-01'))}`).toBe(`${q('2027-01-05', '2027-02-01')}`);
		expect(`${orderPeriod(q('2027-02-01', '0002-01-10'), new URLSearchParams())}`).toBe(`${q('', '')}`);
	});
});

describe('rackFit', () => {
	const rack = { id: 1, height: 10 };
	const contents = [srv(1, 5), psu(2, { value: 500, unit: 'W' })];
	const list = [req(1, 6, '2027-01-10', '2027-01-20', {}, { size: 5 })];
	it('measures the largest run in the period and the headroom', () => {
		expect(rackFit(rack, contents, list, none)).toEqual({ run: 4, headroom: 500, unknown: [] });
		expect(rackFit(rack, contents, list, { ...none, from: '2027-01-20' })).toEqual({ run: 4, headroom: 500, unknown: [] });
		expect(rackFit(rack, contents, list, { ...none, to: '2027-01-10' })).toEqual({ run: 4, headroom: 500, unknown: [] });
		expect(rackFit(rack, contents, list, { ...none, to: '2027-01-09' }).run).toBe(5);
	});
	it('reads a headroom alone as from now for good: a later request holds, an ended one does not', () => {
		expect(rackFit(rack, contents, list, { ...none, budget: 100 })).toEqual({ run: 4, headroom: 500, unknown: [] });
		const ended = [req(1, 6, '2026-01-01', '2026-12-26', {}, { size: 5 })];
		expect(rackFit(rack, contents, ended, { ...none, budget: 100 }).run).toBe(5);
		expect(rackFit(rack, contents, [req(2, null, '2027-01-10', null)], { ...none, budget: 100 }).unknown).toEqual(['request #2: no position']);
	});
	it('has no run in a full rack', () => expect(rackFit(rack, [srv(1, 1, 10)], [], none).run).toBe(0));
	it('flags unknown power only when a headroom is asked', () => {
		expect(rackFit(rack, [srv(1, 5)], [], none)).toEqual({ run: 5, headroom: null, unknown: [] });
		expect(rackFit(rack, [srv(1, 5)], [], { ...none, budget: 100 })).toEqual({ run: 5, headroom: null, unknown: ['power budget'] });
		expect(rackFit(rack, contents, [], { ...none, budget: 100 }).unknown).toEqual([]);
		expect(rackFit(rack, [srv(1, null)], [], { ...none, budget: 100 })).toEqual({ run: 0, headroom: null, unknown: ['s1: no position', 'power budget'] });
	});
});

describe('capacityScope', () => {
	const s: Scope = { items: new Set(['rack:1', 'rack:2', 'rack:3', 'rack:5', 'server:1']), racks: new Set([1, 2, 3, 4, 5]), free: new Map() };
	const fit = (run: number, room: number | null, unknown: string[] = []): Fit => ({ run, headroom: room, unknown });
	const fits = new Map([[1, fit(4, 500)], [2, fit(2, 100)], [3, fit(8, null, ['power budget'])], [4, fit(9, 900)], [5, fit(0, 900)]]);
	it('keeps the racks passing the filter that fit, and names the unknown apart', () => {
		const out = capacityScope(s, fits, { ...none, budget: 100 }, 2);
		expect([...out.scope.racks]).toEqual([1, 2]);
		expect([...out.scope.items]).toEqual(['rack:1', 'rack:2']);
		expect(out.unknown).toEqual([3]);
		expect([...out.scope.free]).toEqual([[1, 4], [2, 2], [3, 8], [4, 9], [5, 0]]);
	});
	it('asks for the run and the headroom, both inclusive', () => {
		expect([...capacityScope(s, fits, { ...none, budget: 100.5 }, 2).scope.racks]).toEqual([1]);
		expect([...capacityScope(s, fits, { ...none, budget: 500 }, 2.5).scope.racks]).toEqual([1]);
		expect([...capacityScope(s, fits, { ...none, budget: 500.5 }, null).scope.racks]).toEqual([]);
	});
	it('keeps a rack already over its power when no headroom is asked', () => {
		expect([...capacityScope(s, new Map([[1, fit(4, -50)]]), none, null).scope.racks]).toEqual([1]);
	});
	it('asks for half a U when no size is, and takes 0 as asked', () => {
		const half = new Map([[1, fit(0.5, null)], [5, fit(0, null)]]);
		expect([...capacityScope(s, half, none, null).scope.racks]).toEqual([1]);
		expect([...capacityScope(s, half, none, 0).scope.racks]).toEqual([1, 5]);
	});
});

describe('a delay', () => {
	it('moves a day or timestamp, keeping its time part', () => {
		expect(shiftDay('2026-12-28T00:00:00Z', 7)).toBe('2027-01-04T00:00:00Z');
		expect(shiftDay('2027-02-25', 7)).toBe('2027-03-04');
		expect(shiftDay('2027-01-10T00:00:00Z', -1)).toBe('2027-01-09T00:00:00Z');
		expect(shiftDay('2027-01-10T02:00:00+05:00', 7)).toBe('2027-01-17T02:00:00+05:00'); // the written day, not the UTC one
		expect(shiftDay(null, 7)).toBeNull();
		expect(shiftDay('', 7)).toBeNull();
	});
	it('moves both ends 7 days by default and keeps an open end open', () => {
		expect(delayed(req(1, 3, '2027-01-10', '2027-01-20'))).toMatchObject({ id: 1, reservation_from: ts('2027-01-17'), reservation_to: ts('2027-01-27') });
		expect(delayed(req(1, 3, null, '2027-01-20'), 1)).toMatchObject({ reservation_from: null, reservation_to: ts('2027-01-21') });
		expect(delayed(req(1, 3, '2027-01-10', null))).toMatchObject({ reservation_from: ts('2027-01-17'), reservation_to: null });
	});
	const r = req(1, 3, '2027-01-10', '2027-01-20');
	it('lists only the conflicts it adds', () => {
		const list = [
			r,
			req(2, 3, '2027-01-27', '2027-01-30'), // new: meets on the delayed release day
			req(3, 3, '2027-01-28', '2027-01-30'), // the day after: still clear
			req(4, 4, '2027-01-15', '2027-01-22'), // pre-existing, before and after
			req(5, 3, '2027-01-01', '2027-01-12'), // pre-existing only: the delay clears it
			req(6, 3, '2027-01-22', '2027-01-30', { status: 'approved' }), // new, approved
			req(7, 3, '2027-01-22', '2027-01-30', { status: 'rejected' }),
			req(8, 5, '2027-01-22', '2027-01-30'), // another U
			req(9, 3, '2027-01-22', '2027-01-30', { rack_id: 2 })
		];
		expect(newConflicts(r, list).map((o) => o.id)).toEqual([2, 6]);
		expect(newConflicts(r, list, 8).map((o) => o.id)).toEqual([2, 3, 6]);
	});
	it('never conflicts with itself, and VM hosting never conflicts', () => {
		const open = req(1, 3, null, null);
		expect(newConflicts(open, [open, req(2, 3, null, null)])).toEqual([]);
		// a stale copy of itself in the list, at the window the delay reaches
		expect(newConflicts(r, [{ ...r, reservation_from: ts('2027-01-27'), reservation_to: ts('2027-01-30') }])).toEqual([]);
		const vm = (id: number, from: string) => req(id, null, from, '2027-01-30', { type: 'vm', server_id: 3, rack_id: null });
		expect(newConflicts(vm(1, '2027-01-01'), [vm(2, '2027-01-25')], 30)).toEqual([]);
		expect(newConflicts({ ...r, id: 2 }, [{ ...r, reservation_from: ts('2027-01-27'), reservation_to: ts('2027-01-30') }]).map((o) => o.id)).toEqual([1]);
	});
});

describe('alternatives', () => {
	const racks = [{ id: 1, name: 'A1', height: 10, shape: '4-posts' }, { id: 2, name: 'A2', height: 6, shape: '4-posts' }];
	const period = { from: '2027-01-10', to: '2027-01-20' };
	const r = req(1, 3, '2027-01-10', '2027-01-20');
	const names = (out: ReturnType<typeof alternatives>) => out.fits.map((f) => `${f.name} ${f.from}-${f.to} of ${f.free}`);
	it('offers each run that takes its height, never its own slot', () => {
		const contents = [srv(1, 7), srv(2, 1, 5, {}, 2)];
		expect(names(alternatives(r, racks, contents, [r], period, null))).toEqual(['A1 1-2 of 2', 'A1 5-6 of 2', 'A1 8-9 of 3']);
		// a stale copy of itself elsewhere holds nothing: only its filed slot counts
		const stale = { ...r, item: { ...r.item!, u_position: 8 } };
		expect(names(alternatives(r, [racks[0]], [], [stale], period, null))).toEqual(['A1 1-2 of 2', 'A1 5-6 of 6']);
	});
	it('counts only what is mounted in the rack itself', () => {
		const elsewhere = srv(9, 5, 1, { parent_type: 'rack-space' }); // parent_id 1 too, but not a rack
		expect(names(alternatives({ ...r, rack_id: 9 }, [racks[0]], [elsewhere], [], period, null))).toEqual(['A1 1-2 of 10']);
	});
	it('offers a rack already over its power when no headroom is asked', () => {
		const over = [psu(1, { value: 100, unit: 'W' }), srv(2, 9, 1, { power_usage: { value: 150, unit: 'W' } })];
		expect(names(alternatives({ ...r, rack_id: 9 }, [racks[0]], over, [], period, null))).toEqual(['A1 1-2 of 8']);
	});
	it('holds its own slot even when not in the list or its window misses the period', () => {
		expect(names(alternatives(r, [racks[0]], [], [], { from: '2028-01-01', to: '2028-01-02' }, null))).toEqual(['A1 1-2 of 2', 'A1 5-6 of 6']);
		expect(names(alternatives({ ...r, status: 'approved' }, [racks[0]], [], [{ ...r, status: 'rejected' }], period, null))).toEqual(['A1 1-2 of 2', 'A1 5-6 of 6']);
	});
	it('leaves out what other requests hold in the period, not after it', () => {
		const other = req(2, 5, '2027-01-20', '2027-01-25', {}, { size: 6 });
		expect(names(alternatives(r, [racks[0]], [], [r, other], period, null))).toEqual(['A1 1-2 of 2']);
		expect(names(alternatives(r, [racks[0]], [], [r, other], { from: '2027-01-10', to: '2027-01-19' }, null))).toEqual(['A1 1-2 of 2', 'A1 5-6 of 6']);
		expect(names(alternatives(r, [racks[0]], [], [r, { ...other, status: 'rejected' }], period, null))).toEqual(['A1 1-2 of 2', 'A1 5-6 of 6']);
	});
	it('measures a half-depth request on its rail, a half-U start included', () => {
		const half = req(1, 9, null, null, {}, { size: 2, depth: 'half', rail: 'rear' });
		const contents = [srv(1, 1, 3.5, { depth: 'half', rail: 'rear' }), srv(2, 6.5, 2, { depth: 'half', rail: 'front' })];
		expect(names(alternatives(half, [racks[0]], contents, [], period, null))).toEqual(['A1 4.5-6 of 4.5']);
		expect(names(alternatives({ ...half, item: { ...half.item, rail: 'front' } }, [racks[0]], contents, [], period, null))).toEqual(['A1 1-2 of 5.5']);
	});
	it('asks both rails of a full-depth request or one whose rail is unknown, the rear of a power-supply', () => {
		const contents = [srv(1, 1, 8, { depth: 'half', rail: 'front' })];
		const at = (item: Record<string, unknown>, kind = 'server') => names(alternatives(req(1, 9, null, null, { item_kind: kind, rack_id: 9 }, item), [racks[0]], contents, [], period, null));
		expect(at({})).toEqual(['A1 9-10 of 2']);
		expect(at({ depth: 'half', rail: null })).toEqual(['A1 9-10 of 2']);
		expect(at({ depth: 'half', rail: 'rear' })).toEqual(['A1 1-2 of 10']);
		expect(at({ depth: undefined, size: undefined, size_u: 2 }, 'power-supply')).toEqual(['A1 1-2 of 10']);
	});
	it('offers a 2-posts rack to a front-rail request only', () => {
		const posts = [{ ...racks[0], shape: '2-posts' }];
		const at = (item: Record<string, unknown>) => alternatives(req(1, 3, null, null, { rack_id: 9 }, item), posts, [], [], period, null);
		expect(names(at({ depth: 'half', rail: 'front' }))).toEqual(['A1 1-2 of 10']);
		expect(at({ depth: 'half', rail: 'rear' })).toEqual({ fits: [], unknown: [] });
		expect(at({})).toEqual({ fits: [], unknown: [] });
	});
	it('asks for the headroom, inclusive, and lists racks whose power is unknown apart', () => {
		const contents = [psu(1, { value: 500, unit: 'W' }), srv(2, 9, 1, { power_usage: { value: 200, unit: 'W' } }), srv(3, 1, 1, {}, 2)];
		const far = { ...r, rack_id: 9 };
		expect(alternatives(far, racks, contents, [], period, 300)).toEqual({
			fits: [{ rack: 1, name: 'A1', from: 1, to: 2, free: 8 }],
			unknown: [{ rack: 2, name: 'A2', why: ['power budget'] }]
		});
		expect(alternatives(far, racks, contents, [], period, 300.5)).toEqual({ fits: [], unknown: [{ rack: 2, name: 'A2', why: ['power budget'] }] });
		expect(alternatives(far, racks, contents, [], period, null).unknown).toEqual([]);
		expect(names(alternatives(far, racks, contents, [], period, null))).toEqual(['A1 1-2 of 8', 'A2 2-3 of 5']);
	});
	it('lists a rack with unknown space or shape apart, never as a fit', () => {
		const out = alternatives({ ...r, rack_id: 9 }, [...racks, { id: 3, name: 'A3', height: 10 }], [srv(1, null), srv(2, 1, 1, { depth: 'half', rail: null }, 3)], [req(5, null, null, null, { rack_id: 2 })], period, 100);
		expect(out).toEqual({ fits: [], unknown: [
			{ rack: 1, name: 'A1', why: ['s1: no position', 'power budget'] },
			{ rack: 2, name: 'A2', why: ['request #5: no position', 'power budget'] },
			{ rack: 3, name: 'A3', why: ['rack shape', 's2: unknown rail', 'power budget'] }
		] });
	});
	it('has nothing for a request with no slot to move', () => {
		const empty = { fits: [], unknown: [] };
		expect(alternatives(req(1, 3, null, null, { type: 'item-reservation' }), racks, [], [], period, null)).toEqual(empty);
		expect(alternatives(req(1, 3, null, null, { item: null }), racks, [], [], period, null)).toEqual(empty);
		expect(alternatives(req(1, null, null, null, { item_kind: 'power-supply' }), racks, [], [], period, null)).toEqual(empty);
		expect(alternatives(req(1, 3, null, null, {}, { size: 0 }), racks, [], [], period, null)).toEqual(empty);
		expect(alternatives(req(1, 3, null, null, {}, { size: 11 }), racks, [], [], period, null)).toEqual(empty);
	});
	it('fits a run of exactly its height', () => {
		expect(names(alternatives(req(1, 3, null, null, { rack_id: 9 }, { size: 6 }), [racks[1]], [], [], period, null))).toEqual(['A2 1-6 of 6']);
		expect(names(alternatives(req(1, 3, null, null, { rack_id: 9 }, { size: 6.5 }), [racks[1]], [], [], period, null))).toEqual([]);
	});
});
