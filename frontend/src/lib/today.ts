// Home's "Today" strip (SPEC §13): what needs a look now, counted from the plain lists.
import { SOON_DAYS } from './milestones';
import type { Request } from './requests';
import { reservationStatus, type Entry } from './scope';

export interface Today {
	approve: number; // pending requests the reader may decide
	frozen: number; // objects whose reservation window is under way
	expiring: number; // of those, the ones released within SOON_DAYS days
	power: number; // power-supplies over their limit
}

/** The strip's counts on `today` (YYYY-MM-DD). */
export function todayCounts(requests: Request[], entries: Entry[], today: string): Today {
	const active = entries.filter((e) => reservationStatus(e.item, today) === 'active');
	return {
		approve: requests.filter((r) => r.can_approve && r.status === 'pending').length,
		frozen: active.length,
		expiring: active.filter((e) => Date.parse(e.item.reservation_to!.slice(0, 10)) - Date.parse(today) <= SOON_DAYS * 86_400_000).length,
		power: entries.filter((e) => e.kind === 'power-supply' && e.item.power_alert).length
	};
}
