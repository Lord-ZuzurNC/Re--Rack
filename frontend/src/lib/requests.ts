// Reservation requests (DESIGN §5, §9) as the API takes and returns them. Who may file or
// decide is the server's call; `can_approve` carries it for the reader, a project-manager's
// override of a system-engineer's decision included.
import { mountFields, type Kind, type MountForm } from './rack';
import { OBJ_PATHS, type ObjKind } from './scope';

export interface Request {
	id: number;
	account_id: number;
	project_id: number;
	type: 'rack-position' | 'rack-space' | 'vm' | 'item-reservation';
	status: 'pending' | 'approved' | 'rejected';
	rack_space_id: number | null;
	rack_id: number | null;
	server_id: number | null;
	item_kind: string; // '' for a vm request, which creates no item; the reserved item's for item-reservation
	item: { name?: string } | null;
	item_id: number | null; // the item created on approval, or the one an item-reservation request reserves
	decided_by: number | null;
	decided_by_role: '' | 'system-engineer' | 'project-manager';
	reservation_from: string | null;
	reservation_to: string | null;
	can_approve: boolean;
	can_delete: boolean;
	requester: string; // who filed it, by display name (else email)
	approver: string; // who approved or rejected it, the same way; '' while pending
}

/** What the filing forms hold: the project it is for, the item's name (none for vm), the window. */
export interface Filing {
	projectId: number;
	name: string;
	from: string; // a date input's yyyy-mm-dd, '' when unset
	to: string;
}

/** A date input's value as the API's timestamp (midnight UTC), null when empty. */
export const toTimestamp = (date: string): string | null => (date ? `${date}T00:00:00Z` : null);

/** "Released on" kept only while not before "Reserved from" (yyyy-mm-dd compares as text), else cleared. */
export const releaseOn = (from: string, to: string): string => (to < from ? '' : to);

/**
 * The project a server-position request into `rack` is for, when the rack tells: its owner,
 * if the filer may file for it. 0 (leave it to the filer) for an internal rack or one of no
 * project (DESIGN §6).
 */
export const rackProject = (rack: { project_id?: number | null; tags: string[] }, fileable: { id: number }[]): number =>
	!rack.tags.includes('internal') && fileable.some((p) => p.id === rack.project_id) ? (rack.project_id as number) : 0;

const common = (f: Filing) => ({
	project_id: f.projectId,
	reservation_from: toTimestamp(f.from),
	reservation_to: toTimestamp(f.to)
});

/** A request for a new rack of the given height and shape in an empty rack-space. */
export const rackSpaceRequest = (f: Filing, rackSpaceId: number, height: number, shape: string) => ({
	type: 'rack-space',
	...common(f),
	rack_space_id: rackSpaceId,
	item_kind: 'rack',
	item: { name: f.name, height, shape }
});

/** A request for a new `kind` at a position in an existing rack. */
export const rackPositionRequest = (f: Filing, rackId: number, kind: Kind, m: MountForm) => ({
	type: 'rack-position',
	...common(f),
	rack_id: rackId,
	item_kind: kind,
	item: { name: f.name, ...mountFields(kind, m) }
});

/**
 * A request to run the project's workload as VMs on an internal server, `f.name` what the filer
 * calls them (kept on the request as its only item field): it creates no item;
 * approving it marks the server `<project tag>::vm` (DESIGN §6). Its window is the time that
 * hosting is meant for, alerted on like an item's reservation (DESIGN §9).
 */
export const vmRequest = (f: Filing, serverId: number) => ({ type: 'vm', ...common(f), server_id: serverId, item: { name: f.name } });

/**
 * A request to put the window on an existing object of the project: approving it sets that
 * object's own reservation window, creating nothing. Its name is the object's, `f.name` unused.
 */
export const itemReservationRequest = (f: Filing, kind: ObjKind, id: number) => ({
	type: 'item-reservation',
	...common(f),
	item_kind: kind,
	item_id: id
});

/**
 * The request types, as the request modal's picker lays them out left to right. Not
 * item-reservation: it is filed from the object's own page (reserveHref), which names the object.
 */
export const TYPES: Exclude<Request['type'], 'item-reservation'>[] = ['rack-space', 'rack-position', 'vm'];

/** The type a `/requests/?type=` query pre-selects, '' (none, the picker shown blank) for anything else. */
export const typeOf = (q: URLSearchParams): Request['type'] | '' =>
	[...TYPES, 'item-reservation' as const].find((t) => t === q.get('type')) ?? '';

/**
 * Where "Make a reservation" on an object leads: the request modal on an item-reservation
 * request for that very object, its window left to fill. Null for anything not an object.
 */
export const reserveHref = (kind: string, id: number): string | null =>
	Object.hasOwn(OBJ_PATHS, kind) ? `/requests/?type=item-reservation&kind=${kind}&id=${id}` : null;

/**
 * "Make a reservation" on an internal rack or server, reserving a slot on it rather than the
 * object itself: a server position in that rack, VM hosting on that server. Null for anything
 * else (a project's own keeps reserveHref).
 */
export const slotReserveHref = (kind: string, item: { id: number; tags: string[] }): string | null =>
	!item.tags.includes('internal')
		? null
		: kind === 'rack'
			? `/requests/?type=rack-position&rack=${item.id}`
			: kind === 'server'
				? `/requests/?type=vm&server=${item.id}`
				: null;

/** The id a `/requests/?` query's `param` pre-picks, when it is one of `list`'s; else 0 (none picked). */
export const pickedId = (q: URLSearchParams, param: string, list: { id: number }[]): number => {
	const id = Number(q.get(param));
	return list.some((o) => o.id === id) ? id : 0;
};

/** What `r` targets, for a list. */
export const targetOf = (r: Request): string =>
	r.type === 'rack-space'
		? `rack-space ${r.rack_space_id}`
		: r.type === 'vm'
			? `server ${r.server_id}`
			: r.type === 'item-reservation'
				? `${r.item_kind} ${r.item_id}`
				: `rack ${r.rack_id}`;

/** The requests `me` filed, and those it may decide now. */
export const splitRequests = (list: Request[], me: number) => ({
	mine: list.filter((r) => r.account_id === me),
	toDecide: list.filter((r) => r.can_approve)
});

/** The verbs the reader may use on `r` now: both while pending, the other outcome when overriding. */
export const decisions = (r: Request): ('approve' | 'reject')[] => {
	if (!r.can_approve) return [];
	if (r.status === 'pending') return ['approve', 'reject'];
	return r.status === 'approved' ? ['reject'] : ['approve'];
};
