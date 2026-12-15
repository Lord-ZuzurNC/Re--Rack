// Milestone-events (SPEC §10-11): the calendar's month grid, and which projects
// "breathe" in the visual views because one of their milestone windows is on today.
// Dates are UTC days (YYYY-MM-DD), both ends of a window counted whole.
import { formatDate, formatDay } from './dates';
import { requestTarget, targetOf, type Request } from './requests';
import { objectHref, type Entry } from './scope';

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

/** `s` when it names a real month (YYYY-MM, 01 to 12), else `fallback`. */
export const validMonth = (s: string, fallback: string): string => (/^\d{4}-(0[1-9]|1[0-2])$/.test(s) ? s : fallback);

const addDays = (day: string, n: number): string => new Date(Date.parse(day) + n * 86_400_000).toISOString().slice(0, 10);

/**
 * The day a grid key leads to from `day`: arrows a day or a week away, Home and End that
 * week's Monday and Sunday, PageUp and PageDown the same day a month away (its last day
 * when shorter); null for any other key.
 */
export function moveDay(day: string, key: string): string | null {
	const dow = (new Date(day).getUTCDay() + 6) % 7;
	const steps: Record<string, number> = { ArrowLeft: -1, ArrowRight: 1, ArrowUp: -7, ArrowDown: 7, Home: -dow, End: 6 - dow };
	if (Object.hasOwn(steps, key)) return addDays(day, steps[key]);
	if (key !== 'PageUp' && key !== 'PageDown') return null;
	const ym = addMonths(day, key === 'PageUp' ? -1 : 1);
	return [`${ym}-${day.slice(8)}`, addDays(`${addMonths(ym, 1)}-01`, -1)].sort()[0];
}

/**
 * What the calendar draws on a day, in its project's color: a milestone (filled), a
 * reservation (outlined), or a pending request's window (dashed, SPEC §9). `where` is its
 * rack and U, or its request's target; `href` its object's page, or the requests page.
 */
export interface CalEvent {
	key: string;
	kind: 'milestone' | 'reservation' | 'pending';
	project_id: number | null;
	label: string;
	from: string;
	to: string;
	where: string;
	href: string;
	rackId?: number;
	rackName?: string;
	requestIds?: number[];
}

/**
 * Every milestone, every object's reservation window, every approved vm request's (it
 * creates no item to carry one), then every pending request's window. A window with no
 * reservation date is drawn from `today` (YYYY-MM-DD) to its release, or on its release day
 * alone once that has passed.
 */
export function calendarEvents(events: Milestone[], entries: Entry[], requests: Request[], today: string): CalEvent[] {
	const since = (from: string | null | undefined, to: string) => from ?? [today, to].sort()[0]; // a bare day sorts before its own timestamps
	const rackName = (id: number) => entries.find((e) => e.kind === 'rack' && e.item.id === id)?.item.name ?? `rack #${id}`;
	return [
		...events.map((ev): CalEvent => ({ key: `milestone:${ev.id}`, kind: 'milestone', project_id: ev.project_id, label: ev.name, from: ev.from, to: ev.to, where: '', href: milestoneItemsHref(ev.project_id, ev.id) })),
		...entries
			.filter((e) => e.item.reservation_to)
			.map((e): CalEvent => {
				const { kind, item } = e;
				const inRack = item.parent_type === 'rack' ? `${rackName(item.parent_id as number)}${item.u_position == null ? '' : ` U${item.u_position}`}` : '';
				return { key: `${kind}:${item.id}`, kind: 'reservation', project_id: item.project_id ?? null, label: item.name, from: since(item.reservation_from, item.reservation_to!), to: item.reservation_to!, where: inRack, href: objectHref(e) };
			}),
		...requests
			.filter((r) => r.reservation_to && (r.status === 'pending' || (r.type === 'vm' && r.status === 'approved')))
			.map((r): CalEvent => ({
				key: `request:${r.id}`,
				kind: r.status === 'pending' ? 'pending' : 'reservation',
				project_id: r.project_id,
				label: r.item?.name || (r.type === 'vm' ? `VMs on server ${r.target_name || r.server_id}` : r.type === 'rack-position' ? requestTarget(r).name : targetOf(r)),
				from: since(r.reservation_from, r.reservation_to!),
				to: r.reservation_to!,
				where: (r.type === 'rack-position' ? requestTarget(r).name : targetOf(r)) + (r.type === 'rack-position' && r.item?.u_position != null ? ` U${r.item.u_position}` : ''),
				href: '/requests/',
				...(r.status === 'pending' && {
					requestIds: [r.id],
					...(r.type === 'rack-position' && r.rack_id != null && { rackId: r.rack_id, rackName: requestTarget(r).name })
				})
			}))
	];
}

export const milestoneItemsHref = (project: number, milestone: number) =>
	`/device-list/?project=${project}&milestone=${milestone}`;

export function groupPending(events: CalEvent[]): CalEvent[] {
	const groups = new Map<string, CalEvent>();
	return events.flatMap((ev) => {
		if (ev.kind !== 'pending' || ev.rackId == null) return [ev];
		const key = `pending:${ev.rackId}:${ev.from.slice(0, 10)}:${ev.to.slice(0, 10)}`;
		const existing = groups.get(key);
		if (existing) {
			existing.requestIds!.push(...ev.requestIds!);
			if (existing.project_id !== ev.project_id) existing.project_id = null;
			existing.label = `${existing.requestIds!.length} pending · ${ev.rackName}`;
			return [];
		}
		const group = { ...ev, key, label: `1 pending · ${ev.rackName}`, where: '', href: `/requests/?for_rack=${ev.rackId}&status=pending`, requestIds: [...ev.requestIds!] };
		groups.set(key, group);
		return [group];
	});
}

export function frozenMilestones(events: Milestone[], entries: Entry[], today: string) {
	const byProject = new Map<number, Milestone>();
	const starts = new Map<number, string>(); // the earliest start among a project's windows
	for (const ev of events) {
		if (due(ev, today) !== 'soon') continue;
		const prior = byProject.get(ev.project_id);
		if (!prior || ev.to > prior.to) byProject.set(ev.project_id, ev);
		starts.set(ev.project_id, [ev.from, starts.get(ev.project_id) ?? ev.from].sort()[0]);
	}
	return [...byProject.values()].map((ev) => ({
		projectId: ev.project_id,
		count: milestoneItemCount(entries, ev.project_id),
		from: starts.get(ev.project_id)!,
		until: ev.to,
		href: milestoneItemsHref(ev.project_id, ev.id)
	}));
}

export const milestoneItemCount = (entries: Entry[], project: number) =>
	entries.filter(({ item }) => item.project_id === project).length;

/**
 * What is frozen in place now or within SOON_DAYS of `today`: the reservation windows
 * (not milestones, not pending ones) under way or starting by then, soonest first, each
 * marked `now` when under way.
 */
export const frozen = (all: CalEvent[], today: string): (CalEvent & { now: boolean })[] => {
	return all
		.filter((ev) => ev.kind === 'reservation' && ev.to >= today && Date.parse(ev.from.slice(0, 10)) - Date.parse(today) <= SOON_DAYS * 86_400_000)
		.map((ev) => ({ ...ev, now: covers(ev, today) }))
		.sort((a, b) => a.from.localeCompare(b.from));
};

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

/** An event on one day of a week: `lead` on its first day of that week (which carries the label), `end` on its last, `span` its days in that week. */
export interface Slot {
	ev: CalEvent;
	lead: boolean;
	end: boolean;
	span: number;
}

const RANK = { reservation: 0, milestone: 1, pending: 2 };

export const agendaDays = (dates: Map<string, CalEvent[]>) =>
	[...dates].filter(([, list]) => list.length > 0);

export const projectReturn = (url: string | null) =>
	url && /^\/projects\/(?:[?#]|$)/.test(url) ? url : null;

export const windowDates = (from: string, to: string) =>
	from.slice(0, 10) === to.slice(0, 10) ? formatDate(from) : `${formatDate(from)} – ${formatDate(to)}`;

/** Reserve whole weekly spans, then allow one pending group below them per day. */
export function layoutWeek(week: string[], events: CalEvent[], max: number) {
	const days = week.map(() => ({ rows: [] as (Slot | null)[], more: 0, pendingMore: 0 }));
	const sorted = [...events].sort((a, b) => RANK[a.kind] - RANK[b.kind] || a.from.localeCompare(b.from) || a.key.localeCompare(b.key, 'en', { numeric: true }));
	for (const ev of sorted) {
		const on = week.flatMap((day, i) => covers(ev, day) ? [i] : []);
		let lane = 0;
		while (on.some((i) => days[i].rows[lane])) lane++;
		for (const i of on) {
			const day = days[i];
			if (ev.kind === 'pending') {
				lane = day.rows.length;
				if (lane >= max || day.rows.at(-1)?.ev.kind === 'pending') {
					day.pendingMore += ev.requestIds?.length ?? 1;
					continue;
				}
			} else if (ev.kind === 'milestone' && lane >= max) {
				day.more++;
				continue;
			}
			// Stryker disable next-line BooleanLiteral: the second pass recomputes lead and end for every slot
			day.rows[lane] = { ev, lead: true, end: true, span: 1 };
		}
	}
	for (let i = days.length - 1; i >= 0; i--) {
		for (const [lane, slot] of days[i].rows.entries()) {
			if (!slot) continue;
			const next = days[i + 1]?.rows[lane];
			slot.lead = days[i - 1]?.rows[lane]?.ev !== slot.ev;
			slot.end = next?.ev !== slot.ev;
			slot.span = slot.end ? 1 : next!.span + 1;
		}
	}
	return days.map((d) => ({ ...d, rows: Array.from(d.rows, (s) => s ?? null) }));
}

/** A day cell's date, contents and hand-offs, for screen readers. */
export function dayLabel(day: string, list: CalEvent[], today: string): string {
	const labels = list.map((ev) => {
		const starts = day === ev.from.slice(0, 10);
		const ends = day === ev.to.slice(0, 10);
		const edge = starts && ends ? ' starts and ends' : starts ? ' starts' : ends ? ' ends' : '';
		return `${ev.kind} ${ev.label}${edge}`;
	});
	return [formatDay(day), ...(day === today ? ['today'] : []), ...(labels.length ? labels : ['nothing scheduled'])].join(', ');
}

/**
 * The milestones the table lists under month `month` (YYYY-MM): `shown`, those whose window
 * touches that month or has not ended on `today`; `past`, the rest. Both by start.
 */
export function milestoneScope(events: Milestone[], month: string, today: string): { shown: Milestone[]; past: Milestone[] } {
	const sorted = [...events].sort((a, b) => a.from.localeCompare(b.from));
	const live = (ev: Milestone) => {
		const [from, to] = [ev.from, ev.to].map((d) => d.slice(0, 7));
		return ev.to >= today || (from <= month && month <= to);
	};
	return { shown: sorted.filter(live), past: sorted.filter((ev) => !live(ev)) };
}
