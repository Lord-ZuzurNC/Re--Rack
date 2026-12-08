import { describe, expect, it } from 'vitest';
import { addMonths, breathes, breathing, breathingPlaces, calendarEvents, covers, due, frozen, monthGrid, type CalEvent, type Milestone } from './milestones';
import type { Request } from './requests';
import type { Entry } from './scope';

const ev = (id: number, project_id: number, from: string, to: string): Milestone => ({
	id,
	project_id,
	name: `m${id}`,
	from: `${from}T00:00:00Z`,
	to: `${to}T00:00:00Z`,
	advance_days: 3
});

describe('covers', () => {
	const m = ev(1, 1, '2026-12-10', '2026-12-12');
	it.each([
		['2026-12-09', false],
		['2026-12-10', true],
		['2026-12-11', true],
		['2026-12-12', true],
		['2026-12-13', false]
	])('%s -> %s, both ends whole days', (day, want) => expect(covers(m, day)).toBe(want));
	it('a late timestamp still counts as its day', () => {
		expect(covers({ ...m, to: '2026-12-12T23:59:00Z' }, '2026-12-12')).toBe(true);
		expect(covers({ ...m, from: '2026-12-10T23:59:00Z' }, '2026-12-10')).toBe(true);
	});
	it('bare dates work too', () => {
		expect(covers({ ...m, from: '2026-12-10', to: '2026-12-12' }, '2026-12-12')).toBe(true);
		expect(covers({ ...m, from: '2026-12-10', to: '2026-12-12' }, '2026-12-13')).toBe(false);
	});
});

describe('breathing', () => {
	const events = [ev(1, 1, '2026-12-10', '2026-12-12'), ev(2, 2, '2026-12-12', '2026-12-20'), ev(3, 3, '2026-11-01', '2026-11-02')];
	it('projects with a window on today', () => {
		expect([...breathing(events, '2026-12-12')]).toEqual([1, 2]);
		expect([...breathing(events, '2026-12-13')]).toEqual([2]);
		expect([...breathing(events, '2026-12-09')]).toEqual([]);
	});
});

const entry = (kind: Entry['kind'], id: number, project_id: number | null, parent_type: string, parent_id: number): Entry =>
	({ kind, item: { id, name: `${kind}${id}`, project_id, parent_type, parent_id, tags: project_id ? [] : ['internal', 'p::srv'] } }) as unknown as Entry;

describe('breathes / breathingPlaces', () => {
	const entries = [
		entry('rack', 1, 1, 'rack-space', 10),
		entry('server', 2, 1, 'rack', 1),
		entry('rack', 3, null, 'rack-space', 11), // internal, carries a relation: owned by no one
		entry('non-rack-equipment', 4, 2, 'table', 5),
		entry('server', 5, 3, 'stock-area', 6)
	];
	const on = new Set([1, 2]);
	it('owned by a breathing project only', () => {
		expect(entries.map((e) => breathes(e, on))).toEqual([true, true, false, true, false]);
	});
	it('the places holding one, with its color', () => {
		const got = breathingPlaces(entries, on, (e) => `c${e.item.project_id}`);
		expect([...got]).toEqual([
			['rack-space:10', 'c1'],
			['rack:1', 'c1'],
			['table:5', 'c2']
		]);
	});
});

describe('monthGrid', () => {
	it('December 2026 starts on a Tuesday, ends on a Thursday', () => {
		const g = monthGrid(2026, 12);
		expect(g).toHaveLength(5);
		expect(g[0]).toEqual(['', '2026-12-01', '2026-12-02', '2026-12-03', '2026-12-04', '2026-12-05', '2026-12-06']);
		expect(g[4]).toEqual(['2026-12-28', '2026-12-29', '2026-12-30', '2026-12-31', '', '', '']);
	});
	it('a month starting on Monday and ending on Sunday needs no padding', () => {
		const g = monthGrid(2027, 2); // Feb 2027: Mon 1 to Sun 28
		expect(g).toHaveLength(4);
		expect(g[0][0]).toBe('2027-02-01');
		expect(g[3][6]).toBe('2027-02-28');
	});
	it('a month starting on Sunday pads 6 days', () => {
		const g = monthGrid(2026, 11);
		expect(g[0]).toEqual(['', '', '', '', '', '', '2026-11-01']);
		expect(g.flat().filter(Boolean)).toHaveLength(30);
		expect(g.at(-1)).toEqual(['2026-11-30', '', '', '', '', '', '']);
	});
	it('leap February', () => expect(monthGrid(2028, 2).flat().filter(Boolean).at(-1)).toBe('2028-02-29'));
});

describe('addMonths', () => {
	it.each([
		['2026-12', 1, '2027-01'],
		['2026-01', -1, '2025-12'],
		['2026-05', 0, '2026-05'],
		['2026-05', 14, '2027-07']
	])('%s + %d = %s', (ym, n, want) => expect(addMonths(ym, n)).toBe(want));
});

describe('calendarEvents', () => {
	const obj = (kind: Entry['kind'], id: number, project_id: number | undefined, reservation_from: string | null, reservation_to: string | null, more = {}): Entry =>
		({ kind, item: { id, name: `${kind}${id}`, project_id, reservation_from, reservation_to, tags: [], ...more } }) as unknown as Entry;
	const req = (id: number, type: Request['type'], status: Request['status'], to: string | null, item: Request['item'], from: string | null = '2026-12-01T00:00:00Z', more = {}): Request =>
		({ id, type, status, project_id: 7, server_id: 40 + id, rack_id: 5, target_name: '', item, reservation_from: from, reservation_to: to, ...more }) as unknown as Request;
	const today = '2026-12-03';
	it('milestones, object windows, approved vm windows, then pending windows', () => {
		const got = calendarEvents(
			[ev(1, 2, '2026-12-10', '2026-12-12')],
			[
				obj('server', 3, 4, '2026-12-02T00:00:00Z', '2026-12-05T00:00:00Z', { parent_type: 'rack', parent_id: 5, u_position: 12 }),
				obj('rack', 5, undefined, null, '2026-12-09T00:00:00Z'), // no reservation date, no project: from today
				obj('equipment', 6, 4, null, null), // no window
				obj('server', 7, 4, null, '2026-12-01T00:00:00Z', { parent_type: 'rack', parent_id: 3, u_position: null }) // released before today: its day alone; server 3 is no rack
			],
			[
				req(1, 'vm', 'approved', '2026-12-20T00:00:00Z', { name: 'ci runners' }, undefined, { target_name: 'host' }),
				req(2, 'vm', 'approved', '2026-12-21T00:00:00Z', null, null),
				req(3, 'vm', 'pending', '2026-12-20T00:00:00Z', { name: 'p', u_position: 9 }), // a U on a vm request means nothing
				req(4, 'vm', 'rejected', '2026-12-20T00:00:00Z', { name: 'r' }),
				req(5, 'vm', 'approved', null, { name: 'no window' }),
				req(6, 'rack-space', 'approved', '2026-12-20T00:00:00Z', { name: 'its item carries it' }),
				req(8, 'rack-position', 'pending', '2026-12-30T00:00:00Z', { name: 'cache', u_position: 30 }, null, { target_name: 'R01' }),
				req(9, 'item-reservation', 'pending', '2026-12-30T00:00:00Z', null, undefined, { item_kind: 'server', item_id: 3, target_name: 'server3' })
			],
			today
		);
		expect(got).toEqual([
			{ key: 'milestone:1', kind: 'milestone', project_id: 2, label: 'm1', from: '2026-12-10T00:00:00Z', to: '2026-12-12T00:00:00Z', where: '', href: '' },
			{ key: 'server:3', kind: 'reservation', project_id: 4, label: 'server3', from: '2026-12-02T00:00:00Z', to: '2026-12-05T00:00:00Z', where: 'rack5 U12', href: '/object/?kind=server&id=3' },
			{ key: 'rack:5', kind: 'reservation', project_id: null, label: 'rack5', from: '2026-12-03', to: '2026-12-09T00:00:00Z', where: '', href: '/rack/?id=5' },
			{ key: 'server:7', kind: 'reservation', project_id: 4, label: 'server7', from: '2026-12-01T00:00:00Z', to: '2026-12-01T00:00:00Z', where: 'rack #3', href: '/object/?kind=server&id=7' },
			{ key: 'request:1', kind: 'reservation', project_id: 7, label: 'ci runners', from: '2026-12-01T00:00:00Z', to: '2026-12-20T00:00:00Z', where: 'server host', href: '/requests/' },
			{ key: 'request:2', kind: 'reservation', project_id: 7, label: 'VMs on server 42', from: '2026-12-03', to: '2026-12-21T00:00:00Z', where: 'server #42', href: '/requests/' },
			{ key: 'request:3', kind: 'pending', project_id: 7, label: 'p', from: '2026-12-01T00:00:00Z', to: '2026-12-20T00:00:00Z', where: 'server #43', href: '/requests/' },
			{ key: 'request:8', kind: 'pending', project_id: 7, label: 'cache', from: '2026-12-03', to: '2026-12-30T00:00:00Z', where: 'rack R01 U30', href: '/requests/' },
			{ key: 'request:9', kind: 'pending', project_id: 7, label: 'server server3', from: '2026-12-01T00:00:00Z', to: '2026-12-30T00:00:00Z', where: 'server server3', href: '/requests/' }
		]);
	});
	it('a vm request with an empty name falls back to its server, by name when known', () => {
		expect(calendarEvents([], [], [req(1, 'vm', 'approved', '2026-12-20T00:00:00Z', { name: '' })], today)[0].label).toBe('VMs on server 41');
		expect(calendarEvents([], [], [req(1, 'vm', 'approved', '2026-12-20T00:00:00Z', { name: '' }, undefined, { target_name: 'h' })], today)[0].label).toBe('VMs on server h');
	});
	it('a rack-position request at 0U, or with no item, names its rack alone', () => {
		expect(calendarEvents([], [], [req(1, 'rack-position', 'pending', '2026-12-20T00:00:00Z', { name: 'x', u_position: null }, undefined, { target_name: 'R1' })], today)[0].where).toBe('rack R1');
		expect(calendarEvents([], [], [req(1, 'rack-position', 'pending', '2026-12-20T00:00:00Z', null, undefined, { target_name: 'R1' })], today)[0]).toMatchObject({ where: 'rack R1', label: 'rack R1' });
	});
});

describe('frozen', () => {
	const at = (key: string, kind: CalEvent['kind'], from: string, to: string) => ({ key, kind, project_id: 1, label: key, from, to, where: '', href: '' }) as CalEvent;
	it('reservations under way or starting within SOON_DAYS, soonest first, under way marked', () => {
		const all = [
			at('later', 'reservation', '2026-12-10T12:00:00Z', '2026-12-20T00:00:00Z'), // starts SOON_DAYS ahead, at noon: that day still counts
			at('now', 'reservation', '2026-12-01T00:00:00Z', '2026-12-03T00:00:00Z'), // ends today
			at('too-late', 'reservation', '2026-12-11T00:00:00Z', '2026-12-20T00:00:00Z'),
			at('over', 'reservation', '2026-11-01T00:00:00Z', '2026-12-02T00:00:00Z'),
			at('m', 'milestone', '2026-12-03T00:00:00Z', '2026-12-04T00:00:00Z'),
			at('p', 'pending', '2026-12-03T00:00:00Z', '2026-12-04T00:00:00Z'),
			at('bare', 'reservation', '2026-12-02', '2026-12-03') // a bare day ending today: still under way
		];
		expect(frozen(all, '2026-12-03').map((e) => [e.key, e.now])).toEqual([
			['now', true],
			['bare', true],
			['later', false]
		]);
	});
});

describe('due', () => {
	const today = '2026-12-06';
	it.each([
		['2026-11-01', '2026-12-05T00:00:00Z', 'past'],
		['2026-11-01', '2026-12-05', 'past'],
		['2026-11-01', '2026-12-06', 'soon'], // ends today: not past yet
		['2026-12-01', '2026-12-08T00:00:00Z', 'soon'], // under way
		['2026-12-06T00:00:00Z', '2026-12-06T00:00:00Z', 'soon'],
		['2026-12-13T00:00:00Z', '2026-12-14T00:00:00Z', 'soon'], // 7 days ahead
		['2026-12-13T23:00:00Z', '2026-12-14T00:00:00Z', 'soon'], // still that day
		['2026-12-14T00:00:00Z', '2026-12-15T00:00:00Z', ''] // 8 days ahead
	])('from %s to %s -> %j', (from, to, want) => expect(due({ from, to }, today)).toBe(want));
});
