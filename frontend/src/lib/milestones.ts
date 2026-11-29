// Milestone-events (DESIGN §10-11): the calendar's month grid, and which projects
// "breathe" in the visual views because one of their milestone windows is on today.
// Dates are UTC days (YYYY-MM-DD), both ends of a window counted whole.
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
export const covers = (ev: Milestone, day: string): boolean => ev.from.slice(0, 10) <= day && day <= ev.to;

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
