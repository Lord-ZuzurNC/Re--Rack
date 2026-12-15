// Home's Today strip derives its work from the same lists as the calendar.
import { formatDate } from './dates';
import { calendarEvents, covers, due, frozenMilestones, SOON_DAYS, type CalEvent, type Milestone } from './milestones';
import type { Request } from './requests';
import type { Entry } from './scope';

export const endingSoon = (event: CalEvent, today: string): boolean =>
	event.kind === 'reservation' && covers(event, today) &&
	Date.parse(event.to.slice(0, 10)) - Date.parse(today) <= SOON_DAYS * 86_400_000;

export function todayCounts(requests: Request[], entries: Entry[], today: string, accountId: number) {
	return {
		approve: requests.filter((r) => r.can_approve && r.status === 'pending').length,
		// Own requests someone else decides: a lead's self-approvable ones already count under `approve`.
		mine: requests.filter((r) => r.account_id === accountId && r.status === 'pending' && !r.can_approve).length,
		// Stryker disable next-line ArrayDeclaration: milestones never count, endingSoon keeps reservations only
		expiring: calendarEvents([], entries, requests, today).filter((event) => endingSoon(event, today)).length,
		power: entries.filter((e) => e.kind === 'power-supply' && e.item.power_alert).length
	};
}

/** A freeze line's dates: a window not yet begun is announced, not claimed as frozen. */
export const freezeText = (line: { from: string; until: string }, today: string): string =>
	line.from.slice(0, 10) > today ? `Freeze from ${formatDate(line.from)} to ${formatDate(line.until)}` : `Frozen until ${formatDate(line.until)}`;

export function todayMilestones(events: Milestone[], entries: Entry[], today: string) {
	const freezes = frozenMilestones(events, entries, today).filter((line) => line.count > 0);
	// A milestone already listed as a freeze is not repeated as the next one.
	const listed = (ev: Milestone) => due(ev, today) === 'soon' && freezes.some((line) => line.projectId === ev.project_id);
	const next = events.filter((event) => event.from.slice(0, 10) > today && !listed(event))
		.sort((a, b) => a.from.localeCompare(b.from))[0];
	return { freezes, next };
}
