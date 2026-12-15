// What moving an object would disturb (SPEC §9-11), said before it moves: its reservation
// window, the approved request behind it, and its project's milestone windows not over yet.
// Nothing here refuses a move: the server holds who may move what; this names what is at
// stake so the confirmation is an informed one.
import { daysUntil, formatDate, formatRange } from './dates';
import { covers, type Milestone } from './milestones';
import { requestWindow, type Request } from './requests';
import { indexInventory, locate, placeLabel, type Entry, type Obj, type Places } from './scope';
import { named, plural } from './text';

interface Movable {
	id: number;
	project_id?: number | null;
	reservation_from?: string | null;
	reservation_to?: string | null;
}

interface MoveContext {
	cables?: number;
	fed?: number;
	hosts?: string[];
}

function milestoneStakes(item: Movable, events: Milestone[], projectName: string, today: string): string[] {
	return projectMilestones(item, events, today).map((ev) => {
		const when = covers(ev, today) ? `now, until ${formatDate(ev.to)}` : `from ${formatDate(ev.from)} to ${formatDate(ev.to)}`;
		return `${projectName}'s milestone “${ev.name}” says not to touch it ${when}.`;
	});
}

/** The lines a move confirmation lists for the object's holds and connections. */
export function moveStakes(kind: string, item: Movable, requests: Request[], events: Milestone[], projectName: string, today: string, context?: MoveContext): string[] {
	return [
		...reservationStakes(kind, item, requests, today),
		...milestoneStakes(item, events, projectName, today),
		...(context?.hosts?.length ? [`It hosts VMs for ${context.hosts.join(', ')}.`] : []),
		...(context?.cables ? [`Check ${plural(context.cables, 'connected power cable')} before moving.`] : []),
		...(context?.fed ? [`Check ${plural(context.fed, 'item')} plugged into it before moving.`] : [])
	];
}

function reservationStakes(kind: string, item: Movable, requests: Request[], today: string): string[] {
	// Stryker disable next-line EqualityOperator: equivalent, a timestamp never equals a date
	return item.reservation_to && item.reservation_to >= today ? [reservedLine(kind, item, requests)] : [];
}

/** "It is reserved from … to …", with the approved request behind it, if any. */
function reservedLine(kind: string, item: Movable, requests: Request[]): string {
	const req = approvedFor(kind, item, requests);
	const from = item.reservation_from ? formatDate(item.reservation_from) : 'now';
	return `It is reserved from ${from} to ${formatDate(item.reservation_to!)}${req ? `, by request #${req.id} filed by ${req.requester}` : ''}.`;
}

/**
 * The lines a delete confirmation lists: its reservation, its own power `cables`, the `fed`
 * cables landing on it (a power-supply) and the projects it `hosts` VMs for. None when nothing goes with it.
 */
export function deleteStakes(kind: string, item: Movable, requests: Request[], today: string, cables: number, fed: number, hosts: string[], events: Milestone[], projectName: string): string[] {
	const lines = [...reservationStakes(kind, item, requests, today), ...milestoneStakes(item, events, projectName, today)];
	if (cables) lines.push(`Its ${plural(cables, 'power cable')} ${cables === 1 ? 'goes' : 'go'} with it.`);
	if (fed) lines.push(`${plural(fed, 'item')} plugged into it ${fed === 1 ? 'loses its cable' : 'lose their cables'}.`);
	if (hosts.length) lines.push(`It stops hosting VMs for ${hosts.join(', ')}.`);
	return lines;
}

/** The approved request that reserved `item` of `kind`, if any. */
const approvedFor = (kind: string, item: Movable, requests: Request[]): Request | undefined =>
	requests.find((r) => r.status === 'approved' && r.item_kind === kind && r.item_id === item.id);

/**
 * The strip under an object's title while its reservation is on or ahead (SPEC §10): its
 * window ("Reserved until 20 Dec 2026", or "from … to …" when it starts later) and the
 * approved request behind it, if any; null when it is not reserved.
 */
export function reservationOf(kind: string, item: Movable, requests: Request[], today: string): { window: string; request: Request | null } | null {
	// Stryker disable next-line EqualityOperator: equivalent, a timestamp never equals a date
	if (!item.reservation_to || item.reservation_to < today) return null;
	const to = formatDate(item.reservation_to);
	const window = item.reservation_from && item.reservation_from.slice(0, 10) > today ? `Reserved from ${formatDate(item.reservation_from)} to ${to}` : `Reserved until ${to}`;
	return { window, request: approvedFor(kind, item, requests) ?? null };
}


export const projectMilestones = (item: Movable, events: Milestone[], today: string): Milestone[] =>
	// Stryker disable next-line EqualityOperator: equivalent, a timestamp never equals a date
	events.filter((event) => event.project_id === item.project_id && event.to >= today);

export const requestHref = (id: number) => `/requests/?request=${id}`;

export const holdCalendarHref = (date: string, projectId?: number | null): string =>
	`/calendar/?month=${date.slice(0, 7)}&date=${date.slice(0, 10)}${projectId == null ? '' : `&project=${projectId}`}#day-${date.slice(0, 10)}`;

export interface ObjectHold {
	label: string;
	window: string;
	href: string;
	/** Not begun yet: shown quieter than a hold under way. */
	upcoming: boolean;
}

export function objectHolds(kind: string, item: Movable, requests: Request[], events: Milestone[], today: string, hosts: { id: number; project_name: string }[]): ObjectHold[] {
	const lines: ObjectHold[] = [];
	const reservation = reservationOf(kind, item, requests, today);
	if (reservation) lines.push({
		label: reservation.request ? `Approved: request #${reservation.request.id}` : 'Reservation',
		window: reservation.window,
		upcoming: !!item.reservation_from && item.reservation_from.slice(0, 10) > today,
		href: reservation.request ? requestHref(reservation.request.id) : holdCalendarHref(item.reservation_from ?? today, item.project_id)
	});
	for (const request of requests) {
		const forItem = request.item_kind === kind && request.item_id === item.id;
		const forVM = kind === 'server' && request.type === 'vm' && request.server_id === item.id;
		if (request.status === 'pending' && (forItem || forVM)) {
			lines.push({ label: `Pending: request #${request.id}`, window: requestWindow(request), href: requestHref(request.id), upcoming: false });
		}
		// Stryker disable next-line EqualityOperator: equivalent, a timestamp never equals a date
		if (request.status !== 'approved' || !forVM || (request.reservation_to && request.reservation_to < today)) continue;
		const host = hosts.find((project) => project.id === request.project_id);
		if (host) lines.push({ label: `VM hosting for ${host.project_name} · request #${request.id}`, window: requestWindow(request), href: requestHref(request.id), upcoming: false });
	}
	for (const event of projectMilestones(item, events, today)) {
		const now = covers(event, today);
		lines.push({
			label: `Milestone: ${event.name}`,
			window: now ? `Now, until ${formatDate(event.to)}` : `${formatRange(event.from, event.to)} (in ${plural(daysUntil(event.from, today), 'day')})`,
			href: holdCalendarHref(now ? today : event.from, event.project_id),
			upcoming: !now
		});
	}
	return lines;
}

export interface StakesData {
	holds: ObjectHold[];
	lines: string[];
	contacts: string;
	retry?: () => void;
}

/** Missing context must never look like an empty set of holds. */
export function unknownStakes(requestsFailed: boolean, eventsFailed: boolean, cablesFailed: boolean): string[] {
	const lines: string[] = [];
	if (requestsFailed) lines.push('Holds unknown: requests could not load.');
	if (eventsFailed) lines.push('Holds unknown: events could not load.');
	if (cablesFailed) lines.push('Power connections unknown: cables could not load.');
	return lines;
}

/**
 * Where an object may move, grouped by place ("HQ › Room 1") so two racks of the same name
 * are told apart: each `holders` kind's containers, a rack with its height and shape, the
 * one it is in marked current. `query` keeps the targets whose place or name contains it.
 */
export function moveTargets(holders: string[], racks: Obj[], places: Places, current: { parent_type: string; parent_id: number }, query = ''): { label: string; options: { value: string; label: string }[] }[] {
	const entries = racks.map((item): Entry => ({ kind: 'rack', item }));
	const index = indexInventory(entries, places);
	const q = query.trim().toLowerCase();
	const groups = new Map<string, { value: string; label: string }[]>();
	for (const h of holders) {
		for (const c of h === 'rack' ? racks : places[h] ?? []) {
			// Located as something held by it would be: through the rack, or the place itself.
			const where = placeLabel(locate({ kind: 'equipment', item: { parent_type: h, parent_id: c.id } } as Entry, entries, places, index)) || 'Not on a plan';
			const label = named(h, c.name) + (h === 'rack' ? ` (${(c as Obj).height}U, ${(c as Obj).shape})` : '') + (current.parent_type === h && current.parent_id === c.id ? ' (current)' : '');
			if (!`${where} ${label}`.toLowerCase().includes(q)) continue;
			groups.set(where, [...(groups.get(where) ?? []), { value: `${h}:${c.id}`, label }]);
		}
	}
	return [...groups].map(([label, options]) => ({ label, options })).sort((a, b) => a.label.localeCompare(b.label, undefined, { numeric: true }));
}
