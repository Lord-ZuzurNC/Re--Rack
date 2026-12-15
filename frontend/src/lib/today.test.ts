import { describe, expect, it } from 'vitest';
import { endingSoon, freezeText, todayCounts, todayMilestones } from './today';
import type { Request } from './requests';
import type { Entry } from './scope';

const e = (kind: Entry['kind'], item: Record<string, unknown>) => ({ kind, item: { id: 1, name: 'x', tags: [], ...item } }) as unknown as Entry;

describe('todayCounts', () => {
	it('counts what needs a look today', () => {
		const requests = [
			{ can_approve: true, status: 'pending' },
			{ can_approve: true, status: 'pending', account_id: 7 }, // a lead's own, self-decidable: to decide, not waiting
			{ can_approve: true, status: 'approved' }, // decided: an override, not a to-do
			{ can_approve: false, status: 'pending', account_id: 7 },
			{ can_approve: false, status: 'pending', account_id: 7 },
			{ can_approve: false, status: 'pending', account_id: 8 },
			{ can_approve: false, status: 'rejected', account_id: 7 }, // mine but decided: not waiting
			{ can_approve: false, status: 'rejected', account_id: 7 },
			{ can_approve: false, status: 'approved', account_id: 7, type: 'vm', id: 2, server_id: 4, reservation_to: '2026-12-03' }
		] as Request[];
		const entries = [
			e('server', { reservation_from: '2026-12-01T00:00:00Z', reservation_to: '2026-12-10T12:00:00Z' }), // under way, ends in 7 days (at noon: still that day)
			e('server', { reservation_from: null, reservation_to: '2026-12-04T00:00:00Z' }), // under way, ends tomorrow
			e('server', { reservation_from: null, reservation_to: '2026-12-11T00:00:00Z' }), // under way, ends in 8
			e('rack', { reservation_from: '2026-12-05T00:00:00Z', reservation_to: '2026-12-06T00:00:00Z' }), // not yet
			e('equipment', { reservation_from: null, reservation_to: '2026-12-02T00:00:00Z' }), // over
			e('power-supply', { power_alert: true }),
			e('power-supply', { power_alert: true }),
			e('power-supply', { power_alert: false }),
			e('server', { power_alert: true }) // only a power-supply alerts
		];
		expect(todayCounts(requests, entries, '2026-12-03', 7)).toEqual({ approve: 2, mine: 2, expiring: 3, power: 2 });
		expect(todayCounts([], [], '2026-12-03', 7)).toEqual({ approve: 0, mine: 0, expiring: 0, power: 0 });
	});
});

describe('endingSoon', () => {
	it('includes both release-day boundaries and excludes other events and inactive windows', () => {
		const today = '2026-12-03';
		const event = { key: 'test', kind: 'reservation', project_id: null, label: '', from: today, to: '2026-12-10', where: '', href: '' } as const;
		expect(endingSoon(event, today)).toBe(true);
		expect(endingSoon({ ...event, to: today }, today)).toBe(true);
		expect(endingSoon({ ...event, to: '2026-12-11' }, today)).toBe(false);
		expect(endingSoon({ ...event, to: '2026-12-02' }, today)).toBe(false);
		expect(endingSoon({ ...event, from: '2026-12-04' }, today)).toBe(false);
		expect(endingSoon({ ...event, kind: 'pending' }, today)).toBe(false);
	});
});

describe('todayMilestones', () => {
	const ev = (id: number, project_id: number, from: string, to: string) => ({ id, project_id, name: String(id), from, to, advance_days: 3 });
	const entries = [e('server', { project_id: 1 })];
	it('keeps upcoming freezes on populated projects and does not repeat a listed freeze as the next milestone', () => {
		const now = ev(1, 1, '2026-12-03T08:00:00Z', '2026-12-05');
		const soon = ev(2, 1, '2026-12-06', '2026-12-07'); // listed as project 1's freeze
		const empty = ev(3, 2, '2026-12-08', '2026-12-11'); // soon, but its project holds nothing: no freeze line
		const far = ev(4, 1, '2026-12-20', '2026-12-21');
		expect(todayMilestones([far, empty, now, soon], entries, '2026-12-03')).toEqual({
			next: empty,
			freezes: [{ projectId: 1, count: 1, from: '2026-12-03T08:00:00Z', until: '2026-12-07', href: '/device-list/?project=1&milestone=2' }]
		});
		expect(todayMilestones([far, now, soon], entries, '2026-12-03').next).toEqual(far);
		expect(todayMilestones([now, soon], entries, '2026-12-03').next).toBeUndefined();
		expect(todayMilestones([now], [], '2026-12-03').next).toBeUndefined(); // under way: not "next"
		expect(todayMilestones([far, { ...far, id: 5, from: '2026-12-19' }], [], '2026-12-03').next?.id).toBe(5);
		// Two freeze lines: a milestone soon is covered by its own project's line alone.
		const both = [...entries, e('rack', { project_id: 2 })];
		expect(todayMilestones([far, empty, now, soon], both, '2026-12-03').next).toEqual(far);
	});
});

describe('freezeText', () => {
	it('announces a future window and states a current one', () => {
		const line = { from: '2026-12-18T00:00:00Z', until: '2026-12-20T00:00:00Z' };
		expect(freezeText(line, '2026-12-17')).toBe('Freeze from 18 Dec 2026 to 20 Dec 2026');
		expect(freezeText(line, '2026-12-18')).toBe('Frozen until 20 Dec 2026');
		expect(freezeText(line, '2026-12-19')).toBe('Frozen until 20 Dec 2026');
	});
});
