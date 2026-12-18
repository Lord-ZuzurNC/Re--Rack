import { describe, expect, it, vi } from 'vitest';
import { approvalChoice, remainingSelection, decisionCards, batchConflict, runBatch, approvalConflicts, itemReserveHref, clash, conflicts, pendingSlots, decisions, slotOf, itemReservationRequest, rackProject, releaseOn, rackPositionRequest, rackSpaceRequest, pickedId, reserveHref, slotReserveHref, splitRequests, targetOf, toTimestamp, typeOf, TYPES, vmRequest, filterRequests, filingProject, requestPage, requestWindow, type Request } from './requests';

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
		[{ type: 'rack-space', rack_space_id: 4, target_name: 'RS4' }, 'rack space RS4'],
		[{ type: 'rack-position', rack_id: 5, target_name: 'R01' }, 'rack R01'],
		[{ type: 'rack-position', rack_id: 5, target_name: 'Rack 3' }, 'Rack 3'],
		[{ type: 'vm', server_id: 6, target_name: 'host' }, 'server host'],
		[{ type: 'item-reservation', item_kind: 'equipment', item_id: 8, target_name: 'sw1' }, 'equipment sw1'],
		[{ type: 'rack-position', rack_id: 5, target_name: '' }, 'rack #5'], // gone since: its id
		[{ type: 'rack-space', rack_space_id: 4, target_name: '' }, 'rack space #4'],
		[{ type: 'vm', server_id: 6, target_name: '' }, 'server #6'],
		[{ type: 'item-reservation', item_kind: 'server', item_id: 8, target_name: '' }, 'server #8']
	])('%j -> %s', (r, want) => {
		expect(targetOf(r as Request)).toBe(want);
	});
});

describe('slotOf', () => {
	it.each<[Partial<Request>, string]>([
		[{ type: 'rack-position', item_kind: 'server', item: { size: 2, depth: 'half', rail: 'front', u_position: 30 } }, 'U30, 2U, front rail'],
		[{ type: 'rack-position', item_kind: 'equipment', item: { size_u: 1, depth: 'full', rail: null, u_position: 4.5 } }, 'U4.5, 1U, both rails'],
		[{ type: 'rack-position', item_kind: 'power-supply', item: { size_u: 1, u_position: 2 } }, 'U2, 1U, rear rail'],
		[{ type: 'rack-position', item_kind: 'power-supply', item: { size_u: 1, u_position: null } }, '0U, on the frame'],
		[{ type: 'rack-position', item_kind: 'server', item: null }, ''],
		[{ type: 'rack-space', item_kind: 'rack', item: { height: 42, shape: '4-posts' } }, '42U, 4-posts'],
		[{ type: 'vm', item_kind: '', item: { name: 'x' } }, '']
	])('%j -> %s', (r, want) => expect(slotOf(r as Request)).toBe(want));
});

describe('clash, conflicts', () => {
	const pos = (id: number, u: number | null, size: number, more: Partial<Request> = {}, item: Partial<NonNullable<Request['item']>> = {}) =>
		({ id, status: 'pending', type: 'rack-position', rack_id: 1, item_kind: 'server', item: { size, depth: 'half', rail: 'front', u_position: u, ...item }, reservation_from: null, reservation_to: null, ...more }) as Request;
	it('rack positions clash on a shared half-U of a shared rail, in the same rack', () => {
		expect(clash(pos(1, 10, 2), pos(2, 11, 1))).toBe(true);
		expect(clash(pos(1, 10, 2), pos(2, 12, 1))).toBe(false); // U10-11 then U12: touching, not shared
		expect(clash(pos(1, 12, 1), pos(2, 10, 2))).toBe(false);
		expect(clash(pos(1, 10, 2), pos(2, 11.5, 1))).toBe(true);
		expect(clash(pos(1, 10, 2), pos(2, 10, 2, { rack_id: 2 }))).toBe(false);
		expect(clash(pos(1, 10, 2), pos(2, 10, 2, {}, { rail: 'rear' }))).toBe(false); // half-depth, front and rear
		expect(clash(pos(1, 10, 2), pos(2, 10, 2, {}, { depth: 'full', rail: null }))).toBe(true);
		expect(clash(pos(1, 10, 2, {}, { depth: 'full', rail: null }), pos(2, 10, 2, {}, { rail: 'rear' }))).toBe(true); // full depth takes the rear too
		expect(clash(pos(1, 10, 2, {}, { rail: 'rear' }), pos(2, 10, 1, { item_kind: 'power-supply' }, { size: undefined, size_u: 1 }))).toBe(true);
		expect(clash(pos(1, null, 1), pos(2, null, 1))).toBe(false); // 0U: on the frame, no U
		expect(clash(pos(1, 10, 2, { item: null }), pos(2, 10, 2))).toBe(false);
		expect(clash(pos(1, 10, 2), pos(2, 10, 2, { item: null }))).toBe(false);
	});
	it('only when the windows meet: no start is from now, no end for good', () => {
		const w = (from: string | null, to: string | null) => ({ reservation_from: from, reservation_to: to });
		expect(clash(pos(1, 10, 1, w('2027-01-01', '2027-01-10')), pos(2, 10, 1, w('2027-01-10', '2027-02-01')))).toBe(true); // both have the 10th
		expect(clash(pos(2, 10, 1, w('2027-01-10', '2027-02-01')), pos(1, 10, 1, w('2027-01-01', '2027-01-10')))).toBe(true);
		expect(clash(pos(1, 10, 1, w('2027-02-02', null)), pos(2, 10, 1, w(null, null)))).toBe(true);
		expect(clash(pos(1, 10, 1, w('2027-01-01', '2027-01-09')), pos(2, 10, 1, w('2027-01-10', '2027-02-01')))).toBe(false);
		expect(clash(pos(1, 10, 1, w('2027-02-02', null)), pos(2, 10, 1, w('2027-01-10', '2027-02-01')))).toBe(false);
		expect(clash(pos(1, 10, 1, w(null, null)), pos(2, 10, 1, w('2030-01-10', '2030-02-01')))).toBe(true);
		expect(clash(pos(1, 10, 1, w(null, '2027-01-05')), pos(2, 10, 1, w(null, null)))).toBe(true);
	});
	it('rack-spaces and reserved objects clash on the same one; VM hosting never', () => {
		const space = (id: number, rs: number) => ({ id, status: 'pending', type: 'rack-space', rack_space_id: rs, item_kind: 'rack', item: {}, reservation_from: null, reservation_to: null }) as Request;
		const res = (id: number, kind: string, item: number) => ({ id, status: 'pending', type: 'item-reservation', item_kind: kind, item_id: item, item: null, reservation_from: null, reservation_to: null }) as Request;
		const vm = (id: number) => ({ id, status: 'pending', type: 'vm', server_id: 3, item_kind: '', item: { name: 'v' }, reservation_from: null, reservation_to: null }) as Request;
		expect(clash(space(1, 4), space(2, 4))).toBe(true);
		expect(clash(space(1, 4), space(2, 5))).toBe(false);
		expect(clash(res(1, 'server', 9), res(2, 'server', 9))).toBe(true);
		expect(clash(res(1, 'server', 9), res(2, 'rack', 9))).toBe(false);
		expect(clash(res(1, 'server', 9), res(2, 'server', 8))).toBe(false);
		expect(clash(vm(1), vm(2))).toBe(false);
		const placed = (r: Request) => ({ ...r, rack_id: 1, item: { size: 1, rail: 'front', u_position: 10 } }) as Request;
		expect(clash(placed(vm(1)), placed(vm(2)))).toBe(false); // whatever its fields
		expect(clash(space(1, 4), pos(2, 4, 1))).toBe(false); // different types
		expect(clash(pos(1, 10, 1), { ...pos(2, 10, 1), type: 'vm' })).toBe(false);
	});
	it('maps each pending request to the pending ones it clashes with, decided ones aside', () => {
		const list = [pos(1, 10, 2), pos(2, 11, 1), pos(3, 20, 1), pos(4, 10, 1, { status: 'approved' }), pos(5, 11, 1, { rack_id: 2 })];
		expect(conflicts(list)).toEqual(
			new Map([
				[1, [2]],
				[2, [1]]
			])
		);
		expect(conflicts([])).toEqual(new Map());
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

describe('filterRequests', () => {
	const r = (id: number, status: Request['status'], project_id: number, created_at = '2027-01-02T00:00:00Z') =>
		({ id, status, project_id, created_at }) as Request;
	const list = [r(1, 'approved', 3), r(2, 'pending', 3, '2027-01-01T00:00:00Z'), r(3, 'pending', 7), r(4, 'rejected', 7)];
	const ids = (rows: Request[]) => rows.map((row) => row.id);

	it('puts pending requests first, and sorts each group newest first, without changing its input', () => {
		expect(ids(filterRequests(list, '', '', 'pending-first'))).toEqual([3, 2, 4, 1]);
		expect(ids(list)).toEqual([1, 2, 3, 4]);
	});
	it('can sort the entire list by filing date either way, breaking timestamp ties by request number', () => {
		expect(ids(filterRequests(list, '', '', 'newest'))).toEqual([4, 3, 1, 2]);
		expect(ids(filterRequests(list, '', '', 'oldest'))).toEqual([2, 1, 3, 4]);
	});
	it('applies the status and project independently or together', () => {
		expect(ids(filterRequests(list, 'pending', '', 'newest'))).toEqual([3, 2]);
		expect(ids(filterRequests(list, '', 7, 'newest'))).toEqual([4, 3]);
		expect(ids(filterRequests(list, 'pending', 7, 'newest'))).toEqual([3]);
		expect(filterRequests(list, 'approved', 7, 'newest')).toEqual([]);
	});
});

describe('requestPage', () => {
	const list = Array.from({ length: 31 }, (_, i) => ({ id: i + 1 }) as Request);
	it('slices the first, interior and final pages', () => {
		expect(requestPage(list, 1)).toEqual({ page: 1, pages: 3, rows: list.slice(0, 15) });
		expect(requestPage(list, 2)).toEqual({ page: 2, pages: 3, rows: list.slice(15, 30) });
		expect(requestPage(list, 3)).toEqual({ page: 3, pages: 3, rows: list.slice(30) });
	});
	it('clamps the page when results shrink or are absent', () => {
		expect(requestPage(list.slice(0, 16), 3)).toEqual({ page: 2, pages: 2, rows: [list[15]] });
		expect(requestPage([], 3)).toEqual({ page: 1, pages: 1, rows: [] });
		expect(requestPage(list, 0).page).toBe(1);
	});
});

it('preserves a fileable project, selects a sole choice, and otherwise leaves the project empty', () => {
	const projects = [{ id: 3 }, { id: 7 }];
	expect(filingProject('', projects)).toBe('');
	expect(filingProject(5, projects)).toBe('');
	expect(filingProject(7, projects)).toBe(7);
	expect(filingProject(7, [])).toBe('');
	expect(filingProject(7, [{ id: 3 }])).toBe(3);
	expect(filingProject('', [{ id: 7 }])).toBe(7);
});

it('renders complete, one-sided and absent reservation windows without placeholder dates', () => {
	const from = '2027-04-06T00:00:00Z';
	const to = '2027-05-01T00:00:00Z';
	expect(requestWindow({ reservation_from: from, reservation_to: to })).toBe('6 Apr 2027 – 1 May 2027');
	expect(requestWindow({ reservation_from: null, reservation_to: to })).toBe('Until 1 May 2027');
	expect(requestWindow({ reservation_from: from, reservation_to: null })).toBe('From 6 Apr 2027');
	expect(requestWindow({ reservation_from: null, reservation_to: null })).toBe('No window');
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
		expect(slotReserveHref(kind, { id: 4, tags }, [{ id: 7 }])).toBe(want);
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

describe('pendingSlots', () => {
	const r = (o: Partial<Request>): Request => ({ id: 1, status: 'pending', type: 'rack-position', rack_id: 5, item_kind: 'server', item: { name: 'a', size: 2, depth: 'half', rail: 'rear', u_position: 30 }, ...o }) as Request;
	it("outlines a rack's pending rack-position requests on their rails", () => {
		expect(pendingSlots([r({ id: 7 })], 5)).toEqual([{ u: 30, size: 2, rails: ['rear'], label: '#7 a' }]);
		expect(pendingSlots([r({ item_kind: 'equipment', item: { name: 'b', size_u: 3, depth: 'full', u_position: 1 } })], 5)).toEqual([{ u: 1, size: 3, rails: ['front', 'rear'], label: '#1 b' }]);
	});
	it('skips another rack, a decided or other request, and a 0U one', () => {
		expect(pendingSlots([r({ rack_id: 6 }), r({ status: 'approved' }), r({ type: 'vm' }), r({ item: { name: 'c', size_u: 1, u_position: null } }), r({ item: null })], 5)).toEqual([]);
	});
});

it('offers item reservations on free or expired objects of a fileable project', () => {
	const item = { id: 4, project_id: 7 };
	const fileable = [{ id: 7 }, { id: 8 }];
	expect(itemReserveHref('equipment', item, fileable)).toBe('/requests/?type=item-reservation&kind=equipment&id=4');
	expect(itemReserveHref('equipment', item, [{ id: 8 }])).toBeNull();
	expect(itemReserveHref('equipment', { ...item, project_id: null }, fileable)).toBeNull();
	expect(itemReserveHref('equipment', { ...item, reservation_from: '2020-01-01' }, fileable)).toBeNull();
	vi.useFakeTimers();
	try {
		vi.setSystemTime(new Date('2026-12-18T12:00:00Z'));
		expect(itemReserveHref('equipment', { ...item, reservation_to: '2026-12-17T23:59:59Z' }, fileable)).toBe('/requests/?type=item-reservation&kind=equipment&id=4');
		expect(itemReserveHref('equipment', { ...item, reservation_to: '2026-12-18T00:00:00Z' }, fileable)).toBeNull();
		expect(itemReserveHref('equipment', { ...item, reservation_to: '2026-12-17T23:30:00-01:00' }, fileable)).toBeNull();
		expect(itemReserveHref('equipment', { ...item, reservation_to: '2026-12-19' }, fileable)).toBeNull();
	} finally {
		vi.useRealTimers();
	}
	expect(itemReserveHref('table', item, fileable)).toBeNull();
});

it('limits slot reservations to fileable projects and carries the chosen rail and U', () => {
	const rack = { id: 4, tags: [], project_id: 7 };
	expect(slotReserveHref('rack', rack, [{ id: 7 }], { u: 12.5, rail: 'rear' })).toBe('/requests/?type=rack-position&rack=4&u=12.5&rail=rear');
	expect(slotReserveHref('rack', rack, [{ id: 8 }])).toBeNull();
	expect(slotReserveHref('rack', { ...rack, tags: ['internal'] }, [])).toBeNull();
	expect(slotReserveHref('server', { ...rack, tags: ['internal'] }, [])).toBeNull();
	expect(slotReserveHref('rack', { ...rack, tags: ['internal'] }, [{ id: 8 }])).toBe('/requests/?type=rack-position&rack=4');
});

it('only offers rejection to a decider while an approved request blocks the slot', () => {
	const request = { status: 'pending', can_approve: true, blocked_by: 3 } as Request;
	expect(decisions(request)).toEqual(['reject']);
	expect(decisions({ ...request, can_approve: false })).toEqual([]);
	expect(decisions({ ...request, blocked_by: null })).toEqual(['approve', 'reject']);
});

it('names only overlapping pending competitors when overriding a rejection', () => {
	const candidate = {
		id: 1, type: 'rack-space', rack_space_id: 2, status: 'rejected',
		reservation_from: '2027-01-03T00:00:00Z', reservation_to: '2027-01-07T00:00:00Z'
	} as Request;
	const pending = { ...candidate, id: 2, status: 'pending' as const };
	const list: Request[] = [
		{ ...pending, id: 1 }, pending, { ...pending, id: 3, rack_space_id: 4 },
		{ ...pending, id: 4, reservation_to: '2027-01-02T00:00:00Z' },
		{ ...pending, id: 5, status: 'approved' }
	];
	expect(approvalConflicts(candidate, list)).toEqual([pending]);
});

describe('decision cards', () => {
	const row = (id: number, rack_space_id = 1) => ({ id, rack_space_id, type: 'rack-space', status: 'pending' }) as Request;
	const a = row(2), b = row(3), c = row(4), other = row(5, 2);
	it('pairs in queue order before pagination, leaving additional conflicts explicit', () => {
		expect(decisionCards([a, other, b, c])).toEqual([[a, b], [other], [c]]);
		expect(decisionCards([b, a])).toEqual([[b, a]]);
		expect(decisionCards([a, b, c, row(6)])).toEqual([[a,b],[c,row(6)]]);
		const decided = { ...a, status: 'approved' as const };
		expect(decisionCards([decided,b])).toEqual([[decided],[b]]);
	});
	it('identifies a conflict anywhere in the selection and allows unrelated requests', () => {
		expect(batchConflict([other,b,a,c])).toBe('#2 and #3 conflict; approve one');
		expect(batchConflict([a,other])).toBe('');
		expect(batchConflict([])).toBe('');
	});
	it('stops at cancellation or failure, leaving later rows untouched', async () => {
		const seen: number[] = [];
		await runBatch([a,b,c], async r => { seen.push(r.id); return r !== b; });
		expect(seen).toEqual([2,3]);
	});
});

it('uses exactly the confirmed rejection IDs for the action and payload', () => {
	expect(approvalChoice('Approve', 2, 3, [])).toEqual({ label: 'Approve #2 and reject #3', reject_ids: [3] });
	expect(approvalChoice('Approve', 3, 2, [7, 9])).toEqual({ label: 'Approve #3 and reject #2, #7, #9', reject_ids: [2, 7, 9] });
	expect(approvalChoice('Override and approve', 4, undefined, [])).toEqual({ label: 'Override and approve #4', reject_ids: [] });
	expect(approvalChoice('Approve', 1, undefined, [8])).toEqual({ label: 'Approve #1 and reject #8', reject_ids: [8] });
});

it('retains the undecided ticks when a later confirmation is cancelled', async () => {
	const batch = [2, 4, 5].map(id => ({ id }) as Request);
	let ticks = [2, 3, 4, 5, 6];
	await runBatch(batch, async (row) => {
		if (row.id === 4) return false;
		ticks = remainingSelection(ticks, row.id, [3, 6]);
		return true;
	});
	expect(ticks).toEqual([4, 5]);
	expect(remainingSelection(ticks, 5, [])).toEqual([4]);
});
