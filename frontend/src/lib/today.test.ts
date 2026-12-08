import { describe, expect, it } from 'vitest';
import { todayCounts } from './today';
import type { Request } from './requests';
import type { Entry } from './scope';

const e = (kind: Entry['kind'], item: Record<string, unknown>) => ({ kind, item: { id: 1, name: 'x', tags: [], ...item } }) as unknown as Entry;

describe('todayCounts', () => {
	it('counts what needs a look today', () => {
		const requests = [
			{ can_approve: true, status: 'pending' },
			{ can_approve: true, status: 'pending' },
			{ can_approve: true, status: 'approved' }, // decided: an override, not a to-do
			{ can_approve: false, status: 'pending' } // someone else's to decide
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
		expect(todayCounts(requests, entries, '2026-12-03')).toEqual({ approve: 2, frozen: 3, expiring: 2, power: 2 });
		expect(todayCounts([], [], '2026-12-03')).toEqual({ approve: 0, frozen: 0, expiring: 0, power: 0 });
	});
});
