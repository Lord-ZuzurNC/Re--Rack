import { describe, expect, it } from 'vitest';
import { deleteStakes, moveStakes, reservationOf } from './move';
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
		expect(deleteStakes('server', { id: 5 }, [req({})], today, 0, 0, [])).toEqual([]);
		expect(deleteStakes('server', { id: 5, reservation_to: '2026-12-06T00:00:00Z' }, [], today, 0, 0, [])).toEqual([]);
	});
	it('names the reservation, its cables, what it feeds and the VMs it hosts', () => {
		expect(deleteStakes('server', item, [req({})], today, 2, 3, ['Orion', 'Vega'])).toEqual([
			'It is reserved from 6 Dec 2026 to 20 Dec 2026, by request #12 filed by Night shift.',
			'Its 2 power cables go with it.',
			'3 items plugged into it lose their cables.',
			'It stops hosting VMs for Orion, Vega.'
		]);
	});
	it('counts one of each in the singular, and a reservation ending today', () => {
		expect(deleteStakes('server', { id: 5, reservation_to: '2026-12-07T00:00:00Z' }, [], today, 1, 0, [])).toEqual(['It is reserved from now to 7 Dec 2026.', 'Its 1 power cable goes with it.']);
		expect(deleteStakes('power-supply', { id: 5 }, [], today, 0, 1, [])).toEqual(['1 item plugged into it loses its cable.']);
		expect(deleteStakes('server', { id: 5 }, [], today, 0, 0, ['Orion'])).toEqual(['It stops hosting VMs for Orion.']);
	});
});
