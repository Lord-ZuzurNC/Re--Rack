import { describe, expect, it } from 'vitest';
import { decisions, itemReservationRequest, rackProject, releaseOn, rackPositionRequest, rackSpaceRequest, pickedId, reserveHref, slotReserveHref, splitRequests, targetOf, toTimestamp, typeOf, TYPES, vmRequest, type Request } from './requests';

const filing = { projectId: 3, name: 'n', from: '2099-01-01', to: '2099-02-01' };
const window = { reservation_from: '2099-01-01T00:00:00Z', reservation_to: '2099-02-01T00:00:00Z' };

describe('toTimestamp', () => {
	it.each([
		['2099-01-31', '2099-01-31T00:00:00Z'],
		['', null]
	])('%j -> %j', (d, want) => {
		expect(toTimestamp(d)).toBe(want);
	});
});

describe('releaseOn', () => {
	it('clears a release before the start, keeps the same day, a later one, or any without a start', () => {
		expect(releaseOn('2099-01-10', '2099-01-05')).toBe('');
		expect(releaseOn('2099-01-10', '2099-01-10')).toBe('2099-01-10');
		expect(releaseOn('2099-01-10', '2099-02-01')).toBe('2099-02-01');
		expect(releaseOn('', '2099-01-05')).toBe('2099-01-05');
		expect(releaseOn('2099-01-10', '')).toBe('');
	});
});

describe('rackProject', () => {
	const mine = [{ id: 3 }, { id: 7 }];
	it("is the rack's own project when the filer holds a role on it", () => {
		expect(rackProject({ project_id: 7, tags: ['noc'] }, mine)).toBe(7);
	});
	it('is 0 for an internal rack, one of no project, or one of a project not the filer’s', () => {
		expect(rackProject({ project_id: 7, tags: ['internal'] }, mine)).toBe(0);
		expect(rackProject({ project_id: null, tags: [] }, mine)).toBe(0);
		expect(rackProject({ tags: [] }, mine)).toBe(0);
		expect(rackProject({ project_id: 5, tags: [] }, mine)).toBe(0);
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
	it('files a vm request with no item but the VMs name, with the window of its hosting', () => {
		expect(vmRequest(filing, 7)).toEqual({ type: 'vm', project_id: 3, ...window, server_id: 7, item: { name: filing.name } });
		expect(vmRequest({ ...filing, from: '', to: '' }, 7)).toEqual({ type: 'vm', project_id: 3, reservation_from: null, reservation_to: null, server_id: 7, item: { name: filing.name } });
	});
	it.each<[Partial<Request>, string]>([
		[{ type: 'rack-space', rack_space_id: 4 }, 'rack-space 4'],
		[{ type: 'rack-position', rack_id: 5 }, 'rack 5'],
		[{ type: 'vm', server_id: 6 }, 'server 6'],
		[{ type: 'item-reservation', item_kind: 'equipment', item_id: 8 }, 'equipment 8']
	])('%j -> %s', (r, want) => {
		expect(targetOf(r as Request)).toBe(want);
	});
});

describe('itemReservationRequest', () => {
	it('names the existing object and its window, no item to create, no name', () => {
		expect(itemReservationRequest(filing, 'server', 9)).toEqual({ type: 'item-reservation', project_id: 3, ...window, item_kind: 'server', item_id: 9 });
	});
	it('leaves an unset reservation date null', () => {
		expect(itemReservationRequest({ ...filing, from: '' }, 'rack', 2)).toMatchObject({ reservation_from: null, reservation_to: '2099-02-01T00:00:00Z' });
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
		['type=item-reservation', 'item-reservation'],
		['type=rack', ''],
		['', '']
	])('%s -> %j', (q, want) => {
		expect(typeOf(new URLSearchParams(q))).toBe(want);
	});
});

describe('reserveHref', () => {
	it.each([
		['server', '/requests/?type=item-reservation&kind=server&id=4'],
		['equipment', '/requests/?type=item-reservation&kind=equipment&id=4'],
		['power-supply', '/requests/?type=item-reservation&kind=power-supply&id=4'],
		['rack', '/requests/?type=item-reservation&kind=rack&id=4'],
		['non-rack-equipment', '/requests/?type=item-reservation&kind=non-rack-equipment&id=4'],
		['rack-space', null],
		['toString', null]
	])('%s -> %j', (kind, want) => {
		expect(reserveHref(kind, 4)).toBe(want);
	});
});

describe('slotReserveHref', () => {
	it.each([
		['rack', ['internal'], '/requests/?type=rack-position&rack=4'],
		['server', ['noc', 'internal'], '/requests/?type=vm&server=4'],
		['rack', ['acme'], null],
		['server', [], null],
		['equipment', ['internal'], null],
		['power-supply', ['internal'], null]
	])('%s tagged %j -> %j', (kind, tags, want) => {
		expect(slotReserveHref(kind, { id: 4, tags })).toBe(want);
	});
});

describe('pickedId', () => {
	const list = [{ id: 3 }, { id: 9 }];
	it.each([
		['rack=9', 'rack', 9],
		['server=3', 'server', 3],
		['rack=9', 'server', 0],
		['rack=5', 'rack', 0],
		['rack=abc', 'rack', 0],
		['', 'rack', 0]
	])('%s, %s -> %d', (q, param, want) => {
		expect(pickedId(new URLSearchParams(q), param, list)).toBe(want);
	});
});
