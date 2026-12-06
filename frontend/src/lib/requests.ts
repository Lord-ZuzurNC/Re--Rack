// Reservation requests (DESIGN §5, §9) as the API takes and returns them. Who may file or
// decide is the server's call; `can_approve` carries it for the reader, a project-manager's
// override of a system-engineer's decision included.
import { mountFields, mountFormOf, PATHS, type Kind, type MountForm, type Placed } from './rack';

export interface Request {
	id: number;
	account_id: number;
	project_id: number;
	type: 'rack-position' | 'rack-space' | 'vm';
	status: 'pending' | 'approved' | 'rejected';
	rack_space_id: number | null;
	rack_id: number | null;
	server_id: number | null;
	item_kind: string; // '' for a vm request, which creates no item
	item: { name?: string } | null;
	item_id: number | null;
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

/** A timestamp back to its yyyy-mm-dd day, '' for none. */
export const toDate = (ts: string | null): string => ts?.slice(0, 10) ?? '';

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
 * A request to run the project's workload as VMs on an internal server: it creates no item;
 * approving it marks the server `<project tag>::vm` (DESIGN §6). Its window is the time that
 * hosting is meant for, alerted on like an item's reservation (DESIGN §9).
 */
export const vmRequest = (f: Filing, serverId: number) => ({ type: 'vm', ...common(f), server_id: serverId });

/** The request types, as the request modal's picker lays them out left to right. */
export const TYPES: Request['type'][] = ['rack-space', 'rack-position', 'vm'];

/** The type a `/requests/?type=` query pre-selects, '' (none, the picker shown blank) for anything else. */
export const typeOf = (q: URLSearchParams): Request['type'] | '' => TYPES.find((t) => t === q.get('type')) ?? '';

/**
 * Where "Make a reservation" on an object leads: the rack-position request modal, pre-filled
 * from that object (slotOf). Null for a kind no rack-position request creates (a rack,
 * non-rack-equipment). Approving the request creates a new item: it does not put a window
 * on this one.
 */
export const reserveHref = (kind: string, id: number): string | null =>
	Object.hasOwn(PATHS, kind) ? `/requests/?type=rack-position&kind=${kind}&id=${id}` : null;

/** A rack-position request describing `p`'s own slot: its rack (0, none picked, off a rack), kind and mount. Name and window stay the requester's. */
export const slotOf = (p: Placed) => ({ rackId: p.item.parent_type === 'rack' ? p.item.parent_id : 0, kind: p.kind, m: mountFormOf(p) });

/** What `r` targets, for a list. */
export const targetOf = (r: Request): string =>
	r.type === 'rack-space' ? `rack-space ${r.rack_space_id}` : r.type === 'vm' ? `server ${r.server_id}` : `rack ${r.rack_id}`;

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
