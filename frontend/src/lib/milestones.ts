// Milestone-events (DESIGN §10-11): the calendar's month grid, and which projects
// "breathe" in the visual views because one of their milestone windows is on today.
// Dates are UTC days (YYYY-MM-DD), both ends of a window counted whole.
import type { Request } from './requests';
import type { Entry } from './scope';

export interface Milestone {
	id: number;
	project_id: number;
	name: string;
	from: string; // RFC 3339 from the API
	to: string;
	advance_days: number;
}

/**
 * Whether `day` (YYYY-MM-DD) falls in ev's window. A bare day sorts before any timestamp
 * of that day, so only `from` needs cutting to its day.
 */
export const covers = (ev: { from: string; to: string }, day: string): boolean => ev.from.slice(0, 10) <= day && day <= ev.to;

/** The projects with a milestone window on `today`: their objects breathe. */
export const breathing = (events: Milestone[], today: string): Set<number> =>
	new Set(events.filter((ev) => covers(ev, today)).map((ev) => ev.project_id));

/** Whether entry e belongs to a breathing project (owned by it: a relation tag is no ownership). */
export const breathes = (e: Entry, on: Set<number>): boolean => on.has(e.item.project_id as number);

/**
 * "<parent_type>:<parent_id>" of every place holding a breathing object, to the color
 * `color` gives that object: what pulses on a plan.
 */
export const breathingPlaces = (entries: Entry[], on: Set<number>, color: (e: Entry) => string): Map<string, string> =>
	new Map(entries.filter((e) => breathes(e, on)).map((e) => [`${e.item.parent_type}:${e.item.parent_id}`, color(e)]));

/**
 * Month `month` (1-12) of `year` as Monday-first weeks of YYYY-MM-DD, '' for the days
 * of the first and last week outside the month.
 */
export function monthGrid(year: number, month: number): string[][] {
	const first = new Date(Date.UTC(year, month - 1, 1));
	const days = new Date(Date.UTC(year, month, 0)).getUTCDate();
	const cells: string[] = Array((first.getUTCDay() + 6) % 7).fill('');
	for (let d = 1; d <= days; d++) cells.push(new Date(Date.UTC(year, month - 1, d)).toISOString().slice(0, 10));
	while (cells.length % 7) cells.push('');
	return Array.from({ length: cells.length / 7 }, (_, w) => cells.slice(w * 7, w * 7 + 7));
}

/** "YYYY-MM" `n` months after `ym`. */
export function addMonths(ym: string, n: number): string {
	const [y, m] = ym.split('-').map(Number);
	return new Date(Date.UTC(y, m - 1 + n, 1)).toISOString().slice(0, 7);
}

/**
 * What the calendar draws on a day, in its project's color: a milestone (filled) or a
 * reservation (outlined), the window of an object or of an approved vm request (DESIGN §9).
 */
export interface CalEvent {
	key: string;
	kind: 'milestone' | 'reservation';
	project_id: number | null;
	label: string;
	from: string;
	to: string;
}

/**
 * Every milestone, then every reservation: each object's window, and each approved vm
 * request's (it creates no item to carry one). A window without a reservation date is
 * drawn on its release day alone.
 */
export const calendarEvents = (events: Milestone[], entries: Entry[], requests: Request[]): CalEvent[] => [
	...events.map((ev): CalEvent => ({ key: `milestone:${ev.id}`, kind: 'milestone', project_id: ev.project_id, label: ev.name, from: ev.from, to: ev.to })),
	...entries
		.filter((e) => e.item.reservation_to)
		.map(({ kind, item }): CalEvent => ({
			key: `${kind}:${item.id}`,
			kind: 'reservation',
			project_id: item.project_id ?? null,
			label: item.name,
			from: item.reservation_from ?? item.reservation_to!,
			to: item.reservation_to!
		})),
	...requests
		.filter((r) => r.type === 'vm' && r.status === 'approved' && r.reservation_to)
		.map((r): CalEvent => ({
			key: `vm:${r.id}`,
			kind: 'reservation',
			project_id: r.project_id,
			label: r.item?.name || `VMs on server ${r.server_id}`,
			from: r.reservation_from ?? r.reservation_to!,
			to: r.reservation_to!
		}))
];

/** How many days ahead a milestone counts as approaching. */
export const SOON_DAYS = 7;

/**
 * A milestone's date against `today` (YYYY-MM-DD): `past` once its window has ended,
 * `soon` from SOON_DAYS days before it starts until it ends, '' otherwise.
 */
export function due(ev: { from: string; to: string }, today: string): 'past' | 'soon' | '' {
	if (ev.to < today) return 'past';
	return Date.parse(ev.from.slice(0, 10)) - Date.parse(today) <= SOON_DAYS * 86_400_000 ? 'soon' : '';
}
