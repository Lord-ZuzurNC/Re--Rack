import { describe, expect, it } from 'vitest';
import { unknownStakes, deleteStakes, holdCalendarHref, moveStakes, moveTargets, objectHolds, projectMilestones, requestHref, reservationOf } from './move';
import type { Obj, Places } from './scope';
import type { Milestone } from './milestones';
import type { Request } from './requests';

const today = '2026-12-07';
const req = (over: Partial<Request>): Request => ({ id: 12, status: 'approved', item_kind: 'server', item_id: 5, requester: 'Night shift', ...over }) as Request;
const ev = (over: Partial<Milestone>): Milestone => ({ id: 1, project_id: 3, name: 'go-live', from: '2026-12-01T00:00:00Z', to: '2026-12-10T00:00:00Z', advance_days: 1, ...over });

describe('moveStakes', () => {
	it('names nothing for an unreserved item of a quiet project', () => {
		expect(moveStakes('server', { id: 5, project_id: 3 }, [], [], 'Orion', today)).toEqual([]);
	});

	it('names the reservation and the approved request behind it', () => {
		const item = { id: 5, project_id: 3, reservation_from: '2026-12-06T00:00:00Z', reservation_to: '2026-12-20T00:00:00Z' };
		expect(moveStakes('server', item, [req({ status: 'pending', id: 9 }), req({})], [], 'Orion', today)).toEqual([
			'It is reserved from 6 Dec 2026 to 20 Dec 2026, by request #12 filed by Night shift.'
		]);
		expect(moveStakes('equipment', item, [req({})], [], 'Orion', today)).toEqual(['It is reserved from 6 Dec 2026 to 20 Dec 2026.']);
		expect(moveStakes('server', item, [req({ item_id: 6 })], [], 'Orion', today)).toEqual(['It is reserved from 6 Dec 2026 to 20 Dec 2026.']);
	});

	it('counts a reservation ending today, and one with no start as from now', () => {
		expect(moveStakes('server', { id: 5, reservation_to: '2026-12-07T00:00:00Z' }, [], [], '', today)).toEqual(['It is reserved from now to 7 Dec 2026.']);
	});

	it('leaves out a reservation that ended', () => {
		expect(moveStakes('server', { id: 5, reservation_to: '2026-12-06T00:00:00Z' }, [], [], '', today)).toEqual([]);
	});

	it("names its project's milestone windows on now or ahead, not others", () => {
		const events = [ev({}), ev({ id: 5, name: 'cutover', from: '2026-12-07T00:00:00Z', to: '2026-12-07T00:00:00Z' }), ev({ id: 2, name: 'audit', from: '2027-01-04T00:00:00Z', to: '2027-01-05T00:00:00Z' }), ev({ id: 3, to: '2026-12-01T00:00:00Z' }), ev({ id: 4, project_id: 8 })];
		expect(moveStakes('server', { id: 5, project_id: 3 }, [], events, 'Orion', today)).toEqual([
			'Orion\'s milestone “go-live” says not to touch it now, until 10 Dec 2026.',
			'Orion\'s milestone “cutover” says not to touch it now, until 7 Dec 2026.',
			'Orion\'s milestone “audit” says not to touch it from 4 Jan 2027 to 5 Jan 2027.'
		]);
	});
});

describe('reservationOf', () => {
	it('is null unreserved, or once the window ended', () => {
		expect(reservationOf('server', { id: 5 }, [], today)).toBeNull();
		expect(reservationOf('server', { id: 5, reservation_to: '2026-12-06T00:00:00Z' }, [], today)).toBeNull();
	});
	it('says until when under way, with the approved request behind it', () => {
		const item = { id: 5, reservation_from: '2026-12-06T00:00:00Z', reservation_to: '2026-12-20T00:00:00Z' };
		expect(reservationOf('server', item, [req({ status: 'pending', id: 9 }), req({})], today)).toEqual({ window: 'Reserved until 20 Dec 2026', request: req({}) });
		expect(reservationOf('server', { id: 5, reservation_to: '2026-12-07T00:00:00Z' }, [req({})], today)).toEqual({ window: 'Reserved until 7 Dec 2026', request: req({}) });
		expect(reservationOf('equipment', item, [req({})], today)).toEqual({ window: 'Reserved until 20 Dec 2026', request: null });
	});
	it('says from and to when it starts later', () => {
		expect(reservationOf('server', { id: 5, reservation_from: '2026-12-07T09:00:00Z', reservation_to: '2026-12-20T00:00:00Z' }, [], today)?.window).toBe('Reserved until 20 Dec 2026'); // starts today
		expect(reservationOf('server', { id: 5, reservation_from: '2026-12-08T00:00:00Z', reservation_to: '2026-12-20T00:00:00Z' }, [], today)?.window).toBe('Reserved from 8 Dec 2026 to 20 Dec 2026');
	});
});

describe('deleteStakes', () => {
	const item = { id: 5, reservation_from: '2026-12-06T00:00:00Z', reservation_to: '2026-12-20T00:00:00Z' };
	it('names nothing when nothing goes with it', () => {
		expect(deleteStakes('server', { id: 5 }, [req({})], today, 0, 0, [], [], '')).toEqual([]);
		expect(deleteStakes('server', { id: 5, reservation_to: '2026-12-06T00:00:00Z' }, [], today, 0, 0, [], [], '')).toEqual([]);
	});
	it('names the reservation, its cables, what it feeds and the VMs it hosts', () => {
		expect(deleteStakes('server', item, [req({})], today, 2, 3, ['Orion', 'Vega'], [], '')).toEqual([
			'It is reserved from 6 Dec 2026 to 20 Dec 2026, by request #12 filed by Night shift.',
			'Its 2 power cables go with it.',
			'3 items plugged into it lose their cables.',
			'It stops hosting VMs for Orion, Vega.'
		]);
	});
	it('counts one of each in the singular, and a reservation ending today', () => {
		expect(deleteStakes('server', { id: 5, reservation_to: '2026-12-07T00:00:00Z' }, [], today, 1, 0, [], [], '')).toEqual(['It is reserved from now to 7 Dec 2026.', 'Its 1 power cable goes with it.']);
		expect(deleteStakes('power-supply', { id: 5 }, [], today, 0, 1, [], [], '')).toEqual(['1 item plugged into it loses its cable.']);
		expect(deleteStakes('server', { id: 5 }, [], today, 0, 0, ['Orion'], [], '')).toEqual(['It stops hosting VMs for Orion.']);
	});
});

describe('objectHolds', () => {
	const hosts = [{ id: 4, project_name: 'Vega' }];
	it('says nothing holds a quiet object', () => {
		expect(objectHolds('server', { id: 5, project_id: 3 }, [], [], today, hosts)).toEqual([]);
	});

	it('lists the reservation with its approved request, else a calendar link', () => {
		const item = { id: 5, project_id: 3, reservation_from: '2026-12-06T00:00:00Z', reservation_to: '2026-12-20T00:00:00Z' };
		expect(objectHolds('server', item, [req({})], [], today, hosts)).toEqual([
			{ label: 'Approved: request #12', window: 'Reserved until 20 Dec 2026', href: '/requests/?request=12', upcoming: false }
		]);
		expect(objectHolds('equipment', item, [req({})], [], today, hosts)).toEqual([
			{ label: 'Reservation', window: 'Reserved until 20 Dec 2026', href: '/calendar/?month=2026-12&date=2026-12-06&project=3#day-2026-12-06', upcoming: false }
		]);
		expect(objectHolds('equipment', { id: 5, reservation_to: '2026-12-20T00:00:00Z' }, [], [], today, hosts)[0].href)
			.toBe('/calendar/?month=2026-12&date=2026-12-07#day-2026-12-07');
	});

	it('lists pending requests for the item or a VM on the server, not other ones', () => {
		const requests = [
			req({ id: 1, status: 'pending', reservation_from: '2026-12-08T00:00:00Z', reservation_to: '2026-12-09T00:00:00Z' }),
			req({ id: 2, status: 'pending', type: 'vm', item_kind: undefined, item_id: undefined, server_id: 5 }),
			req({ id: 3, status: 'pending', item_id: 6 }),
			req({ id: 4, status: 'pending', item_kind: 'equipment' }),
			req({ id: 7, status: 'pending', type: 'vm', item_kind: undefined, item_id: undefined, server_id: 6 })
		];
		expect(objectHolds('server', { id: 5 }, requests, [], today, hosts)).toEqual([
			{ label: 'Pending: request #1', window: '8 Dec 2026 – 9 Dec 2026', href: '/requests/?request=1', upcoming: false },
			{ label: 'Pending: request #2', window: 'No window', href: '/requests/?request=2', upcoming: false }
		]);
		expect(objectHolds('equipment', { id: 5 }, [req({ id: 2, status: 'pending', type: 'vm', server_id: 5, item_kind: undefined, item_id: undefined })], [], today, hosts)).toEqual([]);
	});

	it('lists an approved VM hosting window on or ahead, for a known project only', () => {
		const vm = (over: Partial<Request>) => req({ type: 'vm', item_kind: undefined, item_id: undefined, server_id: 5, project_id: 4, ...over });
		const requests = [
			vm({ id: 20, reservation_to: '2026-12-07T00:00:00Z' }),
			vm({ id: 21, reservation_to: '2026-12-06T00:00:00Z' }),
			vm({ id: 22, reservation_to: null }),
			vm({ id: 23, project_id: 9 }),
			vm({ id: 24, status: 'rejected' }),
			vm({ id: 25, server_id: 6 })
		];
		expect(objectHolds('server', { id: 5 }, requests, [], today, hosts)).toEqual([
			{ label: 'VM hosting for Vega · request #20', window: 'Until 7 Dec 2026', href: '/requests/?request=20', upcoming: false },
			{ label: 'VM hosting for Vega · request #22', window: 'No window', href: '/requests/?request=22', upcoming: false }
		]);
		expect(objectHolds('rack', { id: 5 }, requests, [], today, hosts)).toEqual([]);
	});

	it("lists its project's milestones on now or ahead, linked to today or their start", () => {
		const events = [ev({}), ev({ id: 2, name: 'audit', from: '2027-01-04T00:00:00Z', to: '2027-01-05T00:00:00Z' }), ev({ id: 3, to: '2026-12-01T00:00:00Z' }), ev({ id: 4, project_id: 8 })];
		expect(objectHolds('server', { id: 5, project_id: 3 }, [], events, today, hosts)).toEqual([
			{ label: 'Milestone: go-live', window: 'Now, until 10 Dec 2026', href: '/calendar/?month=2026-12&date=2026-12-07&project=3#day-2026-12-07', upcoming: false },
			{ label: 'Milestone: audit', window: '4–5 Jan 2027 (in 28 days)', href: '/calendar/?month=2027-01&date=2027-01-04&project=3#day-2027-01-04', upcoming: true }
		]);
		expect(objectHolds('server', { id: 5, project_id: 3 }, [], [ev({ from: '2026-12-08T00:00:00Z' })], today, hosts)[0].window).toBe('8–10 Dec 2026 (in 1 day)');
		const later = { id: 5, project_id: 3, reservation_from: '2026-12-08T00:00:00Z', reservation_to: '2026-12-20T00:00:00Z' };
		expect(objectHolds('server', later, [], [], today, hosts)[0].upcoming).toBe(true);
		expect(objectHolds('server', { ...later, reservation_from: '2026-12-07T09:00:00Z' }, [], [], today, hosts)[0].upcoming).toBe(false);
	});
});

describe('moveStakes context', () => {
	it('names hosted VMs, cables and plugged items, and nothing for an empty context', () => {
		expect(moveStakes('server', { id: 5 }, [], [], '', today, { hosts: ['Orion', 'Vega'], cables: 2, fed: 1 })).toEqual([
			'It hosts VMs for Orion, Vega.', 'Check 2 connected power cables before moving.', 'Check 1 item plugged into it before moving.'
		]);
		expect(moveStakes('server', { id: 5 }, [], [], '', today, {})).toEqual([]);
		expect(moveStakes('server', { id: 5 }, [], [], '', today, { hosts: [] })).toEqual([]);
	});

	it('does not count a non-VM request naming the server as VM hosting', () => {
		const other = req({ id: 30, status: 'pending', type: 'rack-position', item_kind: 'equipment', item_id: 9, server_id: 5 });
		expect(objectHolds('server', { id: 5 }, [other], [], today, [])).toEqual([]);
	});
});

describe('hold links', () => {
	it('builds request and calendar links', () => {
		expect(requestHref(9)).toBe('/requests/?request=9');
		expect(holdCalendarHref('2026-12-07T10:00:00Z', 3)).toBe('/calendar/?month=2026-12&date=2026-12-07&project=3#day-2026-12-07');
		expect(holdCalendarHref('2026-12-07', null)).toBe('/calendar/?month=2026-12&date=2026-12-07#day-2026-12-07');
		expect(holdCalendarHref('2026-12-07', 0)).toBe('/calendar/?month=2026-12&date=2026-12-07&project=0#day-2026-12-07');
	});

	it('keeps milestones of the same project ending today or later', () => {
		expect(projectMilestones({ id: 1, project_id: 3 }, [ev({ to: '2026-12-07T00:00:00Z' }), ev({ id: 2, to: '2026-12-06T23:00:00Z' }), ev({ id: 3, project_id: 4 })], today).map((e) => e.id)).toEqual([1]);
	});
});

describe('incomplete stakes', () => {
	it.each([
		[true, false, false, 'Holds unknown: requests could not load.'],
		[false, true, false, 'Holds unknown: events could not load.'],
		[false, false, true, 'Power connections unknown: cables could not load.']
	] as const)('identifies each failed feed (%s, %s, %s)', (requests, events, cables, message) => {
		expect(unknownStakes(requests, events, cables)).toEqual([message]);
	});
	it('keeps independent warnings until their own retry succeeds', () => {
		expect(unknownStakes(true, true, true)).toEqual([
			'Holds unknown: requests could not load.',
			'Holds unknown: events could not load.',
			'Power connections unknown: cables could not load.'
		]);
		expect(unknownStakes(false, false, false)).toEqual([]);
	});
});

describe('moveTargets', () => {
	const places: Places = {
		building: [{ id: 1, name: 'HQ' }],
		floor: [{ id: 1, name: 'Ground', building_id: 1 }],
		room: [{ id: 1, name: 'Room 2', floor_id: 1 }, { id: 2, name: 'Room 10', floor_id: 1 }],
		'rack-space': [{ id: 1, name: 'RS1', room_id: 2 }, { id: 2, name: 'RS2', room_id: 1 }],
		'stock-area': [{ id: 7, name: 'Shelf', parent_type: 'room', parent_id: 1 }, { id: 8, name: 'Dock', parent_type: 'floor', parent_id: 1 }, { id: 9, name: 'Lost', parent_type: 'room', parent_id: 99 }]
	};
	const rack = (id: number, name: string, space: number) => ({ id, name, tags: [], parent_type: 'rack-space', parent_id: space, height: 42, shape: '4-posts' }) as Obj;
	const racks = [rack(1, 'Rack 1', 1), rack(2, 'A1', 2), rack(7, 'Spare', 99)];

	it('groups every holder by its place, in reading order, marking the current one', () => {
		expect(moveTargets(['rack', 'stock-area', 'table'], racks, places, { parent_type: 'stock-area', parent_id: 7 })).toEqual([
			{ label: 'HQ › Ground', options: [{ value: 'stock-area:8', label: 'stock area Dock' }] },
			{ label: 'HQ › Room 2', options: [{ value: 'rack:2', label: 'rack A1 (42U, 4-posts)' }, { value: 'stock-area:7', label: 'stock area Shelf (current)' }] },
			{ label: 'HQ › Room 10', options: [{ value: 'rack:1', label: 'Rack 1 (42U, 4-posts)' }] },
			{ label: 'Not on a plan', options: [{ value: 'rack:7', label: 'rack Spare (42U, 4-posts)' }, { value: 'stock-area:9', label: 'stock area Lost' }] }
		]);
		// The same id under another kind is not the current place.
		expect(moveTargets(['rack'], [rack(7, 'Spare', 99)], places, { parent_type: 'stock-area', parent_id: 7 })[0].options[0].label).toBe('rack Spare (42U, 4-posts)');
		expect(moveTargets(['stock-area'], [], places, { parent_type: 'rack', parent_id: 8 })[0].options[0].label).toBe('stock area Dock');
	});
	it('keeps the targets whose place or name contains the query, whatever its case and spacing', () => {
		expect(moveTargets(['rack', 'stock-area'], racks, places, { parent_type: 'rack', parent_id: 0 }, '  room 10 ').map((g) => g.label)).toEqual(['HQ › Room 10']);
		expect(moveTargets(['rack', 'stock-area'], racks, places, { parent_type: 'rack', parent_id: 0 }, 'SHELF')).toEqual([{ label: 'HQ › Room 2', options: [{ value: 'stock-area:7', label: 'stock area Shelf' }] }]);
		expect(moveTargets(['rack'], racks, places, { parent_type: 'rack', parent_id: 0 }, 'nothing')).toEqual([]);
	});
});
