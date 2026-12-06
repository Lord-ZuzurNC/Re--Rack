import { describe, expect, it } from 'vitest';
import { mountFormOf, type Item } from './rack';
import { decisions, rackPositionRequest, rackSpaceRequest, reserveHref, slotOf, splitRequests, targetOf, toDate, toTimestamp, typeOf, TYPES, vmRequest, type Request } from './requests';

const filing = { projectId: 3, name: 'n', from: '2099-01-01', to: '2099-02-01' };
const window = { reservation_from: '2099-01-01T00:00:00Z', reservation_to: '2099-02-01T00:00:00Z' };

describe('toTimestamp / toDate', () => {
	it.each([
		['2099-01-31', '2099-01-31T00:00:00Z'],
		['', null]
	])('%j -> %j', (d, want) => {
		expect(toTimestamp(d)).toBe(want);
	});
	it.each([
		['2099-01-31T00:00:00Z', '2099-01-31'],
		[null, '']
	])('%j -> %j', (ts, want) => {
		expect(toDate(ts)).toBe(want);
	});
});

describe('rackSpaceRequest', () => {
	it('asks for a rack in the rack-space', () => {
		expect(rackSpaceRequest(filing, 7, 24, '2-posts')).toEqual({
			type: 'rack-space',
			project_id: 3,
			...window,
			rack_space_id: 7,
			item_kind: 'rack',
			item: { name: 'n', height: 24, shape: '2-posts' }
		});
	});
	it('sends no window when the dates are empty', () => {
		const r = rackSpaceRequest({ ...filing, from: '', to: '' }, 7, 6, '4-posts');
		expect([r.reservation_from, r.reservation_to]).toEqual([null, null]);
	});
});

describe('rackPositionRequest', () => {
	it('asks for an item at a position, its fields from mountFields', () => {
		const m = { size: 1, depth: 'half', rail: 'front', outlets: 8, socketType: 'x', mountMode: 'rack-u', uPosition: 5 };
		expect(rackPositionRequest(filing, 2, 'server', m)).toEqual({
			type: 'rack-position',
			project_id: 3,
			...window,
			rack_id: 2,
			item_kind: 'server',
			item: { name: 'n', size: 1, depth: 'half', u_position: 5, rail: 'front' }
		});
	});
});

describe('vmRequest, targetOf', () => {
	it('files a vm request with no item, with the window of its hosting', () => {
		expect(vmRequest(filing, 7)).toEqual({ type: 'vm', project_id: 3, ...window, server_id: 7 });
		expect(vmRequest({ ...filing, from: '', to: '' }, 7)).toEqual({ type: 'vm', project_id: 3, reservation_from: null, reservation_to: null, server_id: 7 });
	});
	it.each<[Partial<Request>, string]>([
		[{ type: 'rack-space', rack_space_id: 4 }, 'rack-space 4'],
		[{ type: 'rack-position', rack_id: 5 }, 'rack 5'],
		[{ type: 'vm', server_id: 6 }, 'server 6']
	])('%j -> %s', (r, want) => {
		expect(targetOf(r as Request)).toBe(want);
	});
});

describe('splitRequests', () => {
	const r = (id: number, account_id: number, can_approve: boolean) => ({ id, account_id, can_approve }) as Request;
	it('splits by filer and by what may be decided', () => {
		const list = [r(1, 5, false), r(2, 6, true), r(3, 5, true), r(4, 6, false)];
		expect(splitRequests(list, 5)).toEqual({ mine: [list[0], list[2]], toDecide: [list[1], list[2]] });
	});
});

describe('decisions', () => {
	const r = (status: Request['status'], can_approve: boolean) => ({ status, can_approve }) as Request;
	it.each([
		['pending', true, ['approve', 'reject']],
		['approved', true, ['reject']],
		['rejected', true, ['approve']],
		['pending', false, []],
		['approved', false, []],
		['rejected', false, []]
	] as const)('%s, can_approve %s -> %j', (status, can, want) => {
		expect(decisions(r(status, can))).toEqual(want);
	});
});

describe('typeOf', () => {
	it('lays the types out rack-space, rack-position, vm', () => {
		expect(TYPES).toEqual(['rack-space', 'rack-position', 'vm']);
	});
	it.each([
		['type=rack-space', 'rack-space'],
		['type=rack-position', 'rack-position'],
		['type=vm', 'vm'],
		['type=rack', ''],
		['', '']
	])('%s -> %j', (q, want) => {
		expect(typeOf(new URLSearchParams(q))).toBe(want);
	});
});

describe('reserveHref', () => {
	it.each([
		['server', '/requests/?type=rack-position&kind=server&id=4'],
		['equipment', '/requests/?type=rack-position&kind=equipment&id=4'],
		['power-supply', '/requests/?type=rack-position&kind=power-supply&id=4'],
		['rack', null],
		['non-rack-equipment', null],
		['toString', null]
	])('%s -> %j', (kind, want) => {
		expect(reserveHref(kind, 4)).toBe(want);
	});
});

describe('slotOf', () => {
	const server = { id: 1, name: 's', parent_type: 'rack', parent_id: 2, u_position: 7, size: 2, depth: 'full' } as Item;
	it("is the object's rack, kind and mount", () => {
		const p = { kind: 'server', item: server } as const;
		expect(slotOf(p)).toEqual({ rackId: 2, kind: 'server', m: mountFormOf(p) });
	});
	it('picks no rack for an object off a rack', () => {
		expect(slotOf({ kind: 'equipment', item: { ...server, parent_type: 'stock-area' } }).rackId).toBe(0);
	});
});
