import { describe, expect, it } from 'vitest';
import { addMonths, breathes, breathing, breathingPlaces, covers, monthGrid, type Milestone } from './milestones';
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
