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
