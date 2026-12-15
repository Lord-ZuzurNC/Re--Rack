import { covers, type Milestone } from './milestones';

type MilestoneState = { kind: 'frozen'; milestone: Milestone } | { kind: 'next'; milestone: Milestone; days: number };

/** The latest active release takes precedence over the nearest future milestone. */
export function projectMilestoneState(events: Milestone[], today: string): MilestoneState | null {
	const frozen = events.filter((ev) => covers(ev, today)).sort((a, b) => b.to.localeCompare(a.to))[0];
	if (frozen) return { kind: 'frozen', milestone: frozen };
	// Stryker disable next-line EqualityOperator,MethodExpression: a milestone starting today covers today, so it was returned as frozen above
	const next = events.filter((ev) => ev.from.slice(0, 10) > today).sort((a, b) => a.from.localeCompare(b.from))[0];
	return next ? { kind: 'next', milestone: next, days: (Date.parse(next.from.slice(0, 10)) - Date.parse(today)) / 86_400_000 } : null;
}

/** The milestones a card lists: those not over, soonest first, `limit` of them, and how many more wait in the calendar. */
export function upcomingMilestones(events: Milestone[], today: string, limit = 3): { shown: Milestone[]; more: number } {
	const live = events.filter((ev) => ev.to >= today).sort((a, b) => a.from.localeCompare(b.from));
	return { shown: live.slice(0, limit), more: Math.max(0, live.length - limit) };
}

/** Cards in the order that needs attention: frozen now, then the soonest next milestone, then by name. */
export function rankProjects<T extends { id: number; project_name: string }>(projects: T[], events: Milestone[], today: string): T[] {
	const rank = (p: T): [number, number] => {
		const state = projectMilestoneState(events.filter((ev) => ev.project_id === p.id), today);
		return !state ? [2, 0] : state.kind === 'frozen' ? [0, 0] : [1, state.days];
	};
	return projects
		.map((p) => ({ p, rank: rank(p) }))
		.sort((a, b) => a.rank[0] - b.rank[0] || a.rank[1] - b.rank[1] || a.p.project_name.localeCompare(b.p.project_name))
		.map(({ p }) => p);
}

/** The Projects page's own query (its search, sort and Show closed, a single card's id first): what a reload or a return keeps. */
export function projectsQuery(f: { q: string; sort: string; closed: boolean; id?: number }): string {
	const q = new URLSearchParams();
	if (f.id) q.set('id', String(f.id));
	if (f.q.trim()) q.set('q', f.q.trim());
	if (f.sort !== 'rank') q.set('sort', f.sort);
	if (f.closed) q.set('closed', '1');
	const text = q.toString();
	return text ? `?${text}` : '';
}
