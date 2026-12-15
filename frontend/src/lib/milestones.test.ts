import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { agendaDays, projectReturn, windowDates, addMonths, breathes, breathing, breathingPlaces, calendarEvents, covers, dayLabel, due, frozen, frozenMilestones, groupPending, layoutWeek, milestoneScope, monthGrid, moveDay, validMonth, type CalEvent, type Milestone } from './milestones';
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
	it('holds the shared project highlight still at peak under reduced motion', () => {
		const css = readFileSync(new URL('../app.css', import.meta.url), 'utf8');
		const reduced = css.match(/@media\s*\(prefers-reduced-motion:\s*reduce\)\s*\{\s*\.breathing\s*\{([^}]+)\}/)?.[1];
		expect(reduced).toContain('animation: none');
		expect(reduced).toContain('--breathe-level: 1');
	});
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
			{ key: 'milestone:1', kind: 'milestone', project_id: 2, label: 'm1', from: '2026-12-10T00:00:00Z', to: '2026-12-12T00:00:00Z', where: '', href: '/device-list/?project=2&milestone=1' },
			{ key: 'server:3', kind: 'reservation', project_id: 4, label: 'server3', from: '2026-12-02T00:00:00Z', to: '2026-12-05T00:00:00Z', where: 'rack5 U12', href: '/object/?kind=server&id=3' },
			{ key: 'rack:5', kind: 'reservation', project_id: null, label: 'rack5', from: '2026-12-03', to: '2026-12-09T00:00:00Z', where: '', href: '/rack/?id=5' },
			{ key: 'server:7', kind: 'reservation', project_id: 4, label: 'server7', from: '2026-12-01T00:00:00Z', to: '2026-12-01T00:00:00Z', where: 'rack #3', href: '/object/?kind=server&id=7' },
			{ key: 'request:1', kind: 'reservation', project_id: 7, label: 'ci runners', from: '2026-12-01T00:00:00Z', to: '2026-12-20T00:00:00Z', where: 'server host', href: '/requests/' },
			{ key: 'request:2', kind: 'reservation', project_id: 7, label: 'VMs on server 42', from: '2026-12-03', to: '2026-12-21T00:00:00Z', where: 'server #42', href: '/requests/' },
			{ key: 'request:3', kind: 'pending', project_id: 7, label: 'p', from: '2026-12-01T00:00:00Z', to: '2026-12-20T00:00:00Z', where: 'server #43', href: '/requests/', requestIds: [3] },
			{ key: 'request:8', kind: 'pending', project_id: 7, label: 'cache', from: '2026-12-03', to: '2026-12-30T00:00:00Z', where: 'R01 U30', href: '/requests/', requestIds: [8], rackId: 5, rackName: 'R01' },
			{ key: 'request:9', kind: 'pending', project_id: 7, label: 'server server3', from: '2026-12-01T00:00:00Z', to: '2026-12-30T00:00:00Z', where: 'server server3', href: '/requests/', requestIds: [9] }
		]);
	});
	it('a vm request with an empty name falls back to its server, by name when known', () => {
		expect(calendarEvents([], [], [req(1, 'vm', 'approved', '2026-12-20T00:00:00Z', { name: '' })], today)[0].label).toBe('VMs on server 41');
		expect(calendarEvents([], [], [req(1, 'vm', 'approved', '2026-12-20T00:00:00Z', { name: '' }, undefined, { target_name: 'h' })], today)[0].label).toBe('VMs on server h');
	});
	it('a rack-position request at 0U, or with no item, names its rack alone', () => {
		expect(calendarEvents([], [], [req(1, 'rack-position', 'pending', '2026-12-20T00:00:00Z', { name: 'x', u_position: null }, undefined, { target_name: 'R1' })], today)[0].where).toBe('R1');
		expect(calendarEvents([], [], [req(1, 'rack-position', 'pending', '2026-12-20T00:00:00Z', null, undefined, { target_name: 'R1' })], today)[0]).toMatchObject({ where: 'R1', label: 'R1' });
	});
	it('omits rack grouping metadata when the target rack is missing', () => {
		const request = req(1, 'rack-position', 'pending', '2026-12-20T00:00:00Z', null, undefined, { rack_id: null });
		const [event] = calendarEvents([], [], [request], today);
		expect(event).toMatchObject({ kind: 'pending', requestIds: [1] });
		expect(event).not.toHaveProperty('rackId');
		expect(event).not.toHaveProperty('rackName');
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

describe('validMonth', () => {
	it.each(['2027-01', '2027-09', '2027-10', '2027-12', '0001-05'])('%s is a month', (m) => expect(validMonth(m, 'fb')).toBe(m));
	it.each(['', '2027-13', '2027-00', '2027-20', '2027-1', '2027-1a', '2027-0a', '202-01', '20277-01', 'abcd-01', 'x2027-01', '2027-011', '2027-1', '202701', '2027-19', '2027-a1'])(
		'%j falls back',
		(m) => expect(validMonth(m, 'fb')).toBe('fb')
	);
});

describe('moveDay', () => {
	// 2027-06-16 is a Wednesday.
	it.each([
		['2027-06-16', 'ArrowLeft', '2027-06-15'],
		['2027-06-16', 'ArrowRight', '2027-06-17'],
		['2027-06-16', 'ArrowUp', '2027-06-09'],
		['2027-06-16', 'ArrowDown', '2027-06-23'],
		['2027-06-01', 'ArrowLeft', '2027-05-31'],
		['2027-12-31', 'ArrowRight', '2028-01-01'],
		['2027-06-16', 'Home', '2027-06-14'],
		['2027-06-16', 'End', '2027-06-20'],
		['2027-06-14', 'Home', '2027-06-14'],
		['2027-06-20', 'End', '2027-06-20'],
		['2027-06-20', 'Home', '2027-06-14'], // a Sunday ends its week
		['2027-06-16', 'PageUp', '2027-05-16'],
		['2027-06-16', 'PageDown', '2027-07-16'],
		['2027-03-31', 'PageUp', '2027-02-28'],
		['2027-01-31', 'PageDown', '2027-02-28'],
		['2028-01-31', 'PageDown', '2028-02-29'],
		['2027-05-31', 'PageDown', '2027-06-30'],
		['2027-12-15', 'PageDown', '2028-01-15'],
		['2027-06-16', 'Enter', null],
		['2027-06-16', 'toString', null],
		['2027-06-16', 'a', null]
	])('%s %s -> %j', (day, key, want) => expect(moveDay(day, key)).toBe(want));
});

describe('layoutWeek', () => {
	const week = ['2027-06-14', '2027-06-15', '2027-06-16', '2027-06-17', '2027-06-18', '2027-06-19', '2027-06-20'];
	const ce = (key: string, kind: CalEvent['kind'], from: string, to: string): CalEvent => ({ key, kind, project_id: 1, label: key, from: `${from}T00:00:00Z`, to: `${to}T00:00:00Z`, where: '', href: '' });
	const keys = (days: ReturnType<typeof layoutWeek>) => days.map((d) => d.rows.map((s) => (s ? s.ev.key + (s.lead ? '<' : '') + (s.end ? '>' : '') : null)));

	it('an empty week has seven empty days', () => {
		expect(layoutWeek(week, [], 3)).toEqual(week.map(() => ({ rows: [], more: 0, pendingMore: 0 })));
	});
	it('a span keeps its lane across the week, with its lead and end marked', () => {
		const out = layoutWeek(week, [ce('r', 'reservation', '2027-06-15', '2027-06-17')], 3);
		expect(keys(out)).toEqual([[], ['r<'], ['r'], ['r>'], [], [], []]);
		expect(out.slice(1, 4).map((d) => d.rows[0]?.span)).toEqual([3, 2, 1]);
	});
	it('a single day is both lead and end', () => {
		expect(keys(layoutWeek(week, [ce('r', 'reservation', '2027-06-20', '2027-06-20')], 3))[6]).toEqual(['r<>']);
	});
	it('a span from before the week to after it leads on Monday and ends on Sunday', () => {
		const out = keys(layoutWeek(week, [ce('r', 'reservation', '2027-06-01', '2027-06-30')], 3));
		expect(out[0]).toEqual(['r<']);
		expect(out[3]).toEqual(['r']);
		expect(out[6]).toEqual(['r>']);
	});
	it("days outside the month ('') hold nothing, and the lead is the first real day", () => {
		const out = keys(layoutWeek(['', '', '2027-06-01', '2027-06-02', '', '', ''], [ce('r', 'reservation', '2027-05-20', '2027-06-10')], 3));
		expect(out).toEqual([[], [], ['r<'], ['r>'], [], [], []]);
	});
	it('reservations first, then milestones, then one pending group, each by start then key, whatever the order given', () => {
		const out = layoutWeek(
			week,
			[
				ce('m', 'milestone', '2027-06-14', '2027-06-14'),
				ce('p', 'pending', '2027-06-14', '2027-06-14'),
				ce('r2', 'reservation', '2027-06-14', '2027-06-14'),
				ce('r1', 'reservation', '2027-06-14', '2027-06-14'),
				ce('r0', 'reservation', '2027-06-13', '2027-06-14'),
				ce('p0', 'pending', '2027-06-10', '2027-06-14')
			],
			9
		);
		expect(keys(out)[0]).toEqual(['r0<>', 'r1<>', 'r2<>', 'm<>', 'p0<>']);
	});
	it('takes the lowest lane free on all its days, leaving null under a taken lane', () => {
		const out = keys(
			layoutWeek(week, [ce('a', 'reservation', '2027-06-14', '2027-06-15'), ce('b', 'reservation', '2027-06-15', '2027-06-17'), ce('c', 'reservation', '2027-06-16', '2027-06-16')], 3)
		);
		expect(out.slice(0, 4)).toEqual([['a<'], ['a>', 'b<'], ['c<>', 'b'], [null, 'b>']]);
		expect(0 in out[3]).toBe(true); // null, not a hole
	});
	it('reuses a lane once it is free', () => {
		const out = keys(layoutWeek(week, [ce('a', 'reservation', '2027-06-14', '2027-06-14'), ce('b', 'reservation', '2027-06-15', '2027-06-15')], 3));
		expect(out.slice(0, 2)).toEqual([['a<>'], ['b<>']]);
	});
	it('folds complete milestone spans, counting the underlying requests in a hidden pending group', () => {
		const out = layoutWeek(
			week,
			[
				ce('r1', 'reservation', '2027-06-14', '2027-06-14'),
				ce('r2', 'reservation', '2027-06-14', '2027-06-14'),
				{ ...ce('p', 'pending', '2027-06-14', '2027-06-14'), requestIds: [3, 4] },
				ce('m1', 'milestone', '2027-06-14', '2027-06-15'),
				ce('m2', 'milestone', '2027-06-14', '2027-06-14'),
				ce('m3', 'milestone', '2027-06-15', '2027-06-15')
			],
			2
		);
		expect(keys(out).slice(0, 2)).toEqual([['r1<>', 'r2<>'], ['m3<>']]);
		expect(out.map((d) => d.more)).toEqual([2, 1, 0, 0, 0, 0, 0]);
		expect(out.map((d) => d.pendingMore)).toEqual([2, 0, 0, 0, 0, 0, 0]);
	});
	it('shows a milestone in the last lane under max', () => {
		const out = layoutWeek(week, [ce('r', 'reservation', '2027-06-14', '2027-06-14'), ce('m1', 'milestone', '2027-06-14', '2027-06-14'), ce('m2', 'milestone', '2027-06-14', '2027-06-14')], 2);
		expect(keys(out)[0]).toEqual(['r<>', 'm1<>']);
		expect(out[0].more).toBe(1);
	});
	it('keeps a milestone in its weekly lane across reservation gaps and restarts on Monday before pending', () => {
		const events = [
			ce('p', 'pending', '2027-06-18', '2027-06-21'),
			ce('m', 'milestone', '2027-06-18', '2027-06-21'),
			ce('r', 'reservation', '2027-06-19', '2027-06-19')
		];
		const out = layoutWeek(week, events, 2);
		expect(keys(out).slice(4)).toEqual([[null, 'm<'], ['r<>', 'm'], [null, 'm>']]);
		expect(out.slice(4).map(d => d.pendingMore)).toEqual([1, 1, 1]);
		expect(keys(layoutWeek(['2027-06-21'], events, 2))).toEqual([['m<>', 'p<>']]);
		expect(keys(layoutWeek(week, events, 0))[5]).toEqual(['r<>']);
	});
	it('lists only occupied days on phones, including all groups', () => {
		const day = '2027-06-18';
		const events = [ce('p', 'pending', day, day), ce('r', 'reservation', day, day), ce('m', 'milestone', day, day)];
		const dates = new Map(monthGrid(2027, 6).flat().map(d => [d, d === day ? events : []]));
		expect(agendaDays(dates)).toEqual([[day, events]]);
		expect(agendaDays(new Map())).toEqual([]);
	});
	it('leaves the list it was given in its order', () => {
		const list = [ce('m', 'milestone', '2027-06-14', '2027-06-14'), ce('r', 'reservation', '2027-06-14', '2027-06-14')];
		layoutWeek(week, list, 3);
		expect(list.map((e) => e.key)).toEqual(['m', 'r']);
	});
});

describe('dayLabel', () => {
	const ce = (kind: CalEvent['kind']): CalEvent => ({ key: kind, kind, project_id: 1, label: 'x', from: '2027-06-14', to: '2027-06-14', where: '', href: '' });
	it.each([
		[[], '2027-06-15', 'Monday 14 June 2027, nothing scheduled'],
		[[], '2027-06-14', 'Monday 14 June 2027, today, nothing scheduled'],
		[[ce('milestone')], '2027-06-15', 'Monday 14 June 2027, milestone x starts and ends'],
		[[ce('pending'), ce('pending')], '2027-06-15', 'Monday 14 June 2027, pending x starts and ends, pending x starts and ends'],
		[
			[ce('milestone'), ce('reservation'), ce('pending'), ce('reservation'), ce('milestone'), ce('milestone')],
			'2027-06-14',
			'Monday 14 June 2027, today, milestone x starts and ends, reservation x starts and ends, pending x starts and ends, reservation x starts and ends, milestone x starts and ends, milestone x starts and ends'
		]
	])('%#', (list, today, want) => expect(dayLabel('2027-06-14', list, today)).toBe(want));
});

describe('milestoneScope', () => {
	const today = '2027-06-14';
	const names = (l: Milestone[]) => l.map((m) => m.id);
	it('shows what touches the month or has not ended; the rest is past; both by start', () => {
		const list = [
			ev(1, 1, '2027-07-01', '2027-07-02'), // upcoming, another month
			ev(2, 1, '2027-06-14', '2027-06-14'), // ends today
			ev(3, 1, '2027-06-01', '2027-06-13'), // ended yesterday, in the month shown
			ev(4, 1, '2027-05-01', '2027-05-31'), // past, the month before
			ev(5, 1, '2027-01-01', '2027-01-02') // past
		];
		const out = milestoneScope(list, '2027-06', today);
		expect(names(out.shown)).toEqual([3, 2, 1]);
		expect(names(out.past)).toEqual([5, 4]);
		expect(names(list)).toEqual([1, 2, 3, 4, 5]);
	});
	it('a past month shows its own milestones, and a window across it', () => {
		const list = [ev(1, 1, '2027-03-31', '2027-03-31'), ev(2, 1, '2027-01-15', '2027-05-15'), ev(3, 1, '2027-02-01', '2027-02-28'), ev(4, 1, '2027-04-01', '2027-04-01'), ev(5, 1, '2027-03-01', '2027-03-01')];
		const out = milestoneScope(list, '2027-03', today);
		expect(names(out.shown)).toEqual([2, 5, 1]);
		expect(names(out.past)).toEqual([3, 4]);
	});
	it('a window that started in the month shown, or ends in it, counts', () => {
		const out = milestoneScope([ev(1, 1, '2027-03-20', '2027-04-02'), ev(2, 1, '2027-02-20', '2027-03-02')], '2027-03', today);
		expect(names(out.shown)).toEqual([2, 1]);
	});
	it('a bare day ending today has not ended', () => {
		const out = milestoneScope([{ ...ev(1, 1, '2027-06-14', '2027-06-14'), to: today }], '2027-01', today);
		expect(names(out.shown)).toEqual([1]);
	});
});

describe('groupPending', () => {
	it('combines windows on the same rack and keeps dates, racks, and other kinds distinct', () => {
		const pending: CalEvent = {
			key: 'request:2', kind: 'pending', project_id: 1, label: 'item', from: '2027-06-14',
			to: '2027-06-16T00:00:00Z', href: '/requests/', where: 'Rack 3 U2',
			rackId: 3, rackName: 'Rack 3', requestIds: [2]
		};
		const other = { ...pending, key: 'request:3', from: '2027-06-14T00:00:00Z', to: '2027-06-16', requestIds: [3] };
		const mixed = { ...other, key: 'request:4', project_id: 4, requestIds: [4] };
		const noRack = { ...pending, key: 'request:5', rackId: undefined };
		const reserved = { ...pending, key: 'request:6', kind: 'reservation' as const };
		const out = groupPending([pending, other, mixed, noRack, reserved,
			{ ...pending, rackId: 1, rackName: 'Rack 1' }, { ...pending, from: '2027-06-15' }, { ...pending, to: '2027-06-17' }]);
		expect(out).toHaveLength(6);
		expect(out[0]).toEqual({
			...pending, key: 'pending:3:2027-06-14:2027-06-16', project_id: null, requestIds: [2, 3, 4],
			label: '3 pending · Rack 3', where: '', href: '/requests/?for_rack=3&status=pending'
		});
		expect(out.slice(1, 3)).toEqual([noRack, reserved]);
		expect(out.slice(3).map((e) => e.label)).toEqual(['1 pending · Rack 1', '1 pending · Rack 3', '1 pending · Rack 3']);
		expect(groupPending([pending, other])[0].project_id).toBe(1);
		expect(pending.requestIds).toEqual([2]);
	});
});

it('lists each frozen project once, counts owned items, and links the milestone with the latest end', () => {
	const entries = [
		{ kind: 'server', item: { project_id: 2 } },
		{ kind: 'rack', item: { project_id: 2 } },
		{ kind: 'equipment', item: { tags: ['project::srv'] } }
	] as Entry[];
	expect(frozenMilestones([
		ev(1, 2, '2027-06-10', '2027-06-15'), ev(2, 2, '2027-06-21', '2027-06-24'),
		ev(3, 2, '2027-06-14', '2027-06-22'), ev(4, 3, '2027-06-10', '2027-06-13'),
		ev(5, 4, '2027-06-22', '2027-06-24'), ev(6, 5, '2027-06-14', '2027-06-14')
	], entries, '2027-06-14')).toEqual([
		{ projectId: 2, count: 2, from: '2027-06-10T00:00:00Z', until: '2027-06-24T00:00:00Z', href: '/device-list/?project=2&milestone=2' },
		{ projectId: 5, count: 0, from: '2027-06-14T00:00:00Z', until: '2027-06-14T00:00:00Z', href: '/device-list/?project=5&milestone=6' }
	]);
});

it('sorts numeric pending lanes and counts an individual folded window', () => {
	const day = '2027-06-14';
	const pending: CalEvent = { key: 'request:10', kind: 'pending', project_id: null, label: 'ten', from: day, to: day, where: '', href: '' };
	const [out] = layoutWeek([day], [pending, { ...pending, key: 'request:2', label: 'two' }], 1);
	expect(out.rows[0]?.ev.label).toBe('two');
	expect(out.pendingMore).toBe(1);
});

it('starts a frozen project at its earliest window, whatever the order', () => {
	const events = [ev(1, 2, '2027-06-16', '2027-06-20'), ev(2, 2, '2027-06-12', '2027-06-13'), ev(3, 2, '2027-06-15', '2027-06-18')];
	expect(frozenMilestones(events, [], '2027-06-12').map((line) => line.from)).toEqual(['2027-06-12T00:00:00Z']);
});

it('links the first frozen milestone when two milestones for a project end together', () => {
	const events = [ev(1, 2, '2027-06-10', '2027-06-20'), ev(2, 2, '2027-06-14', '2027-06-20')];
	expect(frozenMilestones(events, [], '2027-06-14').map((event) => event.href)).toEqual([
		'/device-list/?project=2&milestone=1'
	]);
});

it('distinguishes a start, an end and an ongoing event in the day label', () => {
	const ongoing: CalEvent = { key: 'o', kind: 'reservation', project_id: 1, label: 'Host', from: '2027-06-13', to: '2027-06-15', href: '', where: '' };
	const label = dayLabel('2027-06-14', [
		ongoing, { ...ongoing, label: 'Rack', from: '2027-06-14T09:00:00Z' }, { ...ongoing, label: 'Supply', to: '2027-06-14T18:00:00Z' }
	], '2027-06-15');
	expect(label).toBe('Monday 14 June 2027, reservation Host, reservation Rack starts, reservation Supply ends');
});

it('accepts only a projects page return with optional query or fragment', () => {
	for (const url of ['/projects/', '/projects/?project=3#events', '/projects/#project-1']) expect(projectReturn(url)).toBe(url);
	for (const url of [null, '', 'https://other/projects/', '//other/', '/projects/../login/', '/projects/other', '/projectsX', '/projects', '/projects/x?foo', 'x/projects/?', '/projects/xx#', '/projects/.']) expect(projectReturn(url)).toBeNull();
});

it('formats a single calendar date once regardless of time', () => {
	expect(windowDates('2027-06-14', '2027-06-14T18:00:00Z')).toBe('14 Jun 2027');
	expect(windowDates('2027-06-14T00:00:00Z', '2027-06-14')).toBe('14 Jun 2027');
	expect(windowDates('2027-06-14T12:00:00Z', '2027-06-15')).toBe('14 Jun 2027 – 15 Jun 2027');
});
