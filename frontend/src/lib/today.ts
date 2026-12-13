// Home's Today strip derives its work from the same lists as the calendar.
import { calendarEvents, covers, frozenMilestones, SOON_DAYS, type CalEvent, type Milestone } from './milestones';
import type { Request } from './requests';
import type { Entry } from './scope';

export const endingSoon = (event: CalEvent, today: string): boolean =>
	event.kind === 'reservation' && covers(event, today) &&
	Date.parse(event.to.slice(0, 10)) - Date.parse(today) <= SOON_DAYS * 86_400_000;

export function todayCounts(requests: Request[], entries: Entry[], today: string, accountId: number) {
	return {
		approve: requests.filter((r) => r.can_approve && r.status === 'pending').length,
		mine: requests.filter((r) => r.account_id === accountId && r.status === 'pending').length,
		// Stryker disable next-line ArrayDeclaration: milestones never count, endingSoon keeps reservations only
		expiring: calendarEvents([], entries, requests, today).filter((event) => endingSoon(event, today)).length,
		power: entries.filter((e) => e.kind === 'power-supply' && e.item.power_alert).length
	};
}

export function todayMilestones(events: Milestone[], entries: Entry[], today: string) {
	const freezes = frozenMilestones(events, entries, today).filter((line) => line.count > 0);
	const next = events.filter((event) => event.from.slice(0, 10) > today)
		.sort((a, b) => a.from.localeCompare(b.from))[0];
	return { freezes, next };
}
