// What moving an object would disturb (SPEC §9-11), said before it moves: its reservation
// window, the approved request behind it, and its project's milestone windows not over yet.
// Nothing here refuses a move: the server holds who may move what; this names what is at
// stake so the confirmation is an informed one.
import { formatDate } from './dates';
import type { Milestone } from './milestones';
import type { Request } from './requests';
import { plural } from './text';

interface Movable {
	id: number;
	project_id?: number | null;
	reservation_from?: string | null;
	reservation_to?: string | null;
}

/** The lines a move confirmation lists for `item` of `kind`, none when nothing is at stake. */
export function moveStakes(kind: string, item: Movable, requests: Request[], events: Milestone[], projectName: string, today: string): string[] {
	const lines: string[] = [];
	// A timestamp sorts after its own date, so one ending today still counts; it never equals
	// the bare date, so >= and > (below, < and <=) are the same test.
	// Stryker disable next-line EqualityOperator: equivalent, a timestamp never equals a date
	if (item.reservation_to && item.reservation_to >= today) lines.push(reservedLine(kind, item, requests));
	for (const ev of events) {
		// Stryker disable next-line EqualityOperator: equivalent, a timestamp never equals a date
		if (ev.project_id !== item.project_id || ev.to < today) continue;
		const when = ev.from.slice(0, 10) <= today ? `now, until ${formatDate(ev.to)}` : `from ${formatDate(ev.from)} to ${formatDate(ev.to)}`;
		lines.push(`${projectName}'s milestone “${ev.name}” says not to touch it ${when}.`);
	}
	return lines;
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
export function deleteStakes(kind: string, item: Movable, requests: Request[], today: string, cables: number, fed: number, hosts: string[]): string[] {
	const lines: string[] = [];
	// Stryker disable next-line EqualityOperator: equivalent, a timestamp never equals a date
	if (item.reservation_to && item.reservation_to >= today) lines.push(reservedLine(kind, item, requests));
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
