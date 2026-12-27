// Reservation requests (SPEC §5, §9) as the API takes and returns them. Who may file or
// decide is the server's call; `can_approve` carries it for the reader, a project-manager's
// override of a system-engineer's decision included.
import { mountFields, type Kind, type MountForm, type RackSlot } from './rack';
import { OBJ_PATHS, type ObjKind } from './scope';
import { formatDate, utcDay } from './dates';
import { named } from './text';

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
	// What a rack-space or rack-position request will create: its name and place (mountFields, rackSpaceRequest).
	item: { name?: string; size?: number; size_u?: number; depth?: string; rail?: string | null; u_position?: number | null; height?: number; shape?: string } | null;
	item_id: number | null; // the item created on approval, or the one an item-reservation request reserves
	decided_by: number | null;
	decided_at: string | null;
	decided_by_role: '' | 'system-engineer' | 'project-manager';
	previous_decision: { status: 'approved' | 'rejected'; decided_by: number | null; decided_at: string | null; approver: string } | null;
	created_at: string;
	reservation_from: string | null;
	reservation_to: string | null;
	can_approve: boolean;
	rejection_reason?: string;
	blocked_by?: number | null;
	decision_reason: string; // why the reader cannot decide, empty when they can
	can_delete: boolean;
	requester: string; // who filed it, by display name (else email)
	approver: string; // who approved or rejected it, the same way; '' while pending
	target_name: string; // its target's name (targetOf), '' once gone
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

/** Keep an eligible choice, preselect the only option, or leave the required field empty. */
export const filingProject = (selected: number | '', projects: { id: number }[]): number | '' =>
	projects.some((p) => p.id === selected) ? selected : projects.length === 1 ? projects[0].id : '';

/** Display a reservation window with whichever bounds apply, using the shared UTC format. */
export function requestWindow(r: Pick<Request, 'reservation_from' | 'reservation_to'>): string {
	const from = formatDate(r.reservation_from);
	const to = formatDate(r.reservation_to);
	if (from && to) return `${from} – ${to}`;
	if (from) return `From ${from}`;
	if (to) return `Until ${to}`;
	return 'No window';
}

/**
 * The project a server-position request into `rack` is for, when the rack tells: its owner,
 * if the filer may file for it. 0 (leave it to the filer) for an internal rack or one of no
 * project (SPEC §6).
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
 * approving it marks the server `<project tag>::vm` (SPEC §6). Its window is the time that
 * hosting is meant for, alerted on like an item's reservation (SPEC §9).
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

type ReservationItem = { id: number; project_id?: number | null; reservation_from?: string | null; reservation_to?: string | null };

/** Matches the server's item-reservation ownership and window checks. */
export function itemReserveHref(kind: string, item: ReservationItem, fileable: { id: number }[]): string | null {
	const available = item.reservation_to == null ? item.reservation_from == null : utcDay(new Date(item.reservation_to)) < utcDay();
	return available && fileable.some((p) => p.id === item.project_id) ? reserveHref(kind, item.id) : null;
}

/** Internal racks take every fileable project. Other racks take only their own. */
export function rackFilingProjects<T extends { id: number }>(rack: ReservationItem & { tags: string[] }, fileable: T[]): T[] {
	return rack.tags.includes('internal') ? fileable : fileable.filter((p) => p.id === rack.project_id);
}

/** A slot reservation on a rack or internal server, for a project the reader may file against. */
export function slotReserveHref(kind: string, item: ReservationItem & { tags: string[] }, fileable: { id: number }[], slot?: RackSlot): string | null {
	if (kind === 'rack') {
		if (!rackFilingProjects(item, fileable).length) return null;
		return `/requests/?type=rack-position&rack=${item.id}${slot ? `&u=${slot.u}&rail=${slot.rail}` : ''}`;
	}
	return kind === 'server' && item.tags.includes('internal') && fileable.length ? `/requests/?type=vm&server=${item.id}` : null;
}

/** The id a `/requests/?` query's `param` pre-picks, when it is one of `list`'s; else 0 (none picked). */
export const pickedId = (q: URLSearchParams, param: string, list: { id: number }[]): number => {
	const id = Number(q.get(param));
	return list.some((o) => o.id === id) ? id : 0;
};

/** What `r` targets, for a list: by name, by id once it is gone. */
export function requestTarget(r: Request): { kind: string; name: string } {
	const [kind, id] =
		r.type === 'rack-space' ? ['rack-space', r.rack_space_id] : r.type === 'vm' ? ['server', r.server_id] : r.type === 'item-reservation' ? [r.item_kind, r.item_id] : ['rack', r.rack_id];
	return { kind, name: r.target_name || `#${id}` };
}

export function targetOf(r: Request): string {
	const { kind, name } = requestTarget(r);
	return named(kind, name);
}

/** Where a rack-position request's item goes ("U30, 2U, front rail"), or the rack a rack-space one makes ("42U, 4-posts"); '' otherwise. */
export function slotOf({ type, item_kind, item }: Pick<Request, 'type' | 'item_kind' | 'item'>): string {
	if (type === 'rack-space') return `${item!.height}U, ${item!.shape}`;
	if (type !== 'rack-position' || !item) return '';
	if (item.u_position == null) return '0U, on the frame';
	const rails = railsOfItem(item_kind, item);
	return `U${item.u_position}, ${item.size ?? item.size_u}U, ${rails.length === 2 ? 'both rails' : `${rails[0]} rail`}`;
}

/** The rails a request's item would take: a power-supply the rear, a full-depth one both, else its rail; none at 0U. */
export const railsOfItem = (kind: string, item: NonNullable<Request['item']>): string[] =>
	item.u_position == null ? [] : kind === 'power-supply' ? ['rear'] : item.depth === 'full' ? ['front', 'rear'] : [item.rail as string];

/** A slot RackFaces outlines: where an item is asked for, on which rails, and its label. */
export type Proposal = { u: number; size: number; rails: string[]; label: string };

/** `rackId`'s pending rack-position requests on the U grid, as RackFaces outlines them: "#12 orion-cache". */
export const pendingSlots = (list: Request[], rackId: number): Proposal[] =>
	list
		.filter((r) => r.status === 'pending' && r.type === 'rack-position' && r.rack_id === rackId && r.item?.u_position != null)
		.map((r) => ({ u: r.item!.u_position!, size: (r.item!.size ?? r.item!.size_u)!, rails: railsOfItem(r.item_kind, r.item!), label: `#${r.id} ${r.item!.name}` }));

type Clashing = Pick<Request, 'type' | 'rack_space_id' | 'rack_id' | 'item_kind' | 'item_id' | 'item' | 'reservation_from' | 'reservation_to'>;

/**
 * Whether two requests want the same thing at the same time (SPEC §5): the same rack-space,
 * the same object reserved, or rack positions sharing a half-U on a rail, with windows that
 * meet (no start: from now; no end: for good). VM hosting never clashes: a server hosts many.
 */
export function clash(a: Clashing, b: Clashing): boolean {
	const meet = (a.reservation_from ?? '') <= (b.reservation_to ?? '~') && (b.reservation_from ?? '') <= (a.reservation_to ?? '~');
	if (a.type !== b.type || !meet) return false;
	if (a.type === 'rack-space') return a.rack_space_id === b.rack_space_id;
	if (a.type === 'item-reservation') return a.item_kind === b.item_kind && a.item_id === b.item_id;
	if (a.type !== 'rack-position' || a.rack_id !== b.rack_id || !a.item || !b.item) return false;
	const span = (i: NonNullable<Request['item']>) => [i.u_position as number, (i.u_position as number) + ((i.size ?? i.size_u) as number)];
	const [a0, a1] = span(a.item);
	const [b0, b1] = span(b.item);
	return a0 < b1 && b0 < a1 && railsOfItem(a.item_kind, a.item).some((x) => railsOfItem(b.item_kind, b.item!).includes(x));
}

/** Pending competitors that must be surfaced before approving a request or override. */
export const approvalConflicts = (r: Request, list: Request[]): Request[] =>
	list.filter((other) => other.id !== r.id && other.status === 'pending' && clash(r, other));

/** Each pending request's clashing pending requests' ids (clash), only for those with any. */
export function conflicts(list: Request[]): Map<number, number[]> {
	const pending = list.filter((r) => r.status === 'pending');
	const out = new Map<number, number[]>();
	for (const r of pending) {
		const with_ = approvalConflicts(r, pending).map((o) => o.id);
		if (with_.length) out.set(r.id, with_);
	}
	return out;
}

/** The requests `me` filed, and those it may decide now. */
export const splitRequests = (list: Request[], me: number) => ({
	mine: list.filter((r) => r.account_id === me),
	toDecide: list.filter((r) => r.can_approve)
});

export type RequestSort = 'pending-first' | 'newest' | 'oldest';

/** Filter one scope, then sort by filing time, with an optional pending group at the top. */
export function filterRequests(list: Request[], status: Request['status'] | '', project: number | '', sort: RequestSort): Request[] {
	return list.filter((r) => (status === '' || r.status === status) && (project === '' || r.project_id === project)).sort((a, b) => {
		if (sort === 'pending-first' && (a.status === 'pending') !== (b.status === 'pending')) return a.status === 'pending' ? -1 : 1;
		const newest = Date.parse(b.created_at) - Date.parse(a.created_at) || b.id - a.id;
		return sort === 'oldest' ? -newest : newest;
	});
}

/** Use the nearest available page when requests leave the scope or filter. */
export function requestPage<T>(list: T[], wantedPage: number) {
	const size = 15;
	const pages = Math.max(1, Math.ceil(list.length / size));
	const page = Math.min(pages, Math.max(wantedPage, 1));
	return { page, pages, rows: list.slice((page - 1) * size, page * size) };
}

/** The verbs the reader may use on `r` now: both while pending, the other outcome when overriding. */
export const decisions = (r: Request): ('approve' | 'reject')[] => {
	if (!r.can_approve) return [];
	if (r.status === 'pending') return r.blocked_by ? ['reject'] : ['approve', 'reject'];
	return r.status === 'approved' ? ['reject'] : ['approve'];
};

/** Pair before pagination. Each request appears once, with its first unpaired competitor. */
export function decisionCards(list: Request[]): Request[][] {
	const peers = conflicts(list);
	const used = new Set<number>();
	const cards: Request[][] = [];
	for (const r of list) {
		if (used.has(r.id)) continue;
		used.add(r.id);
		const peer = list.find((p) => !used.has(p.id) && peers.get(r.id)?.includes(p.id));
		if (peer) used.add(peer.id);
		cards.push(peer ? [r, peer] : [r]);
	}
	return cards;
}

export function batchConflict(list: Request[]): string {
	for (const [id, [peer]] of conflicts(list)) {
		return `#${Math.min(id, peer)} and #${Math.max(id, peer)} conflict; approve one`;
	}
	return '';
}

/** A cancelled confirmation or failed write ends the batch immediately. */
export async function runBatch(batch: Request[], decide: (row: Request) => Promise<boolean>) {
	for (const row of batch) {
		if (!(await decide(row))) break;
	}
}

/** Keep the confirmation label and the atomic decision's reject_ids in sync. */
export function approvalChoice(action: string, id: number, peer: number | undefined, selected: number[]) {
	const reject_ids = peer === undefined ? selected : [peer, ...selected];
	const suffix = reject_ids.length ? ' and reject ' + reject_ids.map((n) => `#${n}`).join(', ') : '';
	return { label: `${action} #${id}${suffix}`, reject_ids };
}

export const remainingSelection = (ticks: number[], decided: number, rejected: number[]) =>
	ticks.filter((id) => id !== decided && !rejected.includes(id));
