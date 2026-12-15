import { describe, expect, it } from 'vitest';
import { projectMilestoneState, projectsQuery, rankProjects, upcomingMilestones } from './project-milestones';
import type { Milestone } from './milestones';

const today = '2026-12-13';
const event = (id: number, from: string, to: string): Milestone => ({
	id, project_id: 1, name: String(id), from: from + 'T12:00:00Z', to, advance_days: 0
});

describe('project milestone state', () => {
	it('uses the last release across intersecting freezes, including both boundaries', () => {
		const endedToday = event(1, '2026-12-10', today);
		const startsToday = event(2, today, '2026-12-16');
		expect(projectMilestoneState([endedToday, startsToday], today)).toEqual({ kind: 'frozen', milestone: startsToday });
		expect(projectMilestoneState([startsToday, endedToday], today)).toEqual({ kind: 'frozen', milestone: startsToday });
		expect(projectMilestoneState([endedToday], today)).toEqual({ kind: 'frozen', milestone: endedToday });
	});
	it('uses the closest future milestone across a month boundary', () => {
		const early = event(1, '2027-01-01', '2027-01-03');
		const late = event(2, '2027-01-08', '2027-01-08');
		const ended = event(3, '2026-12-10', '2026-12-12');
		expect(projectMilestoneState([late, ended, early], today)).toEqual({ kind: 'next', milestone: early, days: 19 });
	});
	it('has no state with only past milestones or an empty list', () => {
		expect(projectMilestoneState([event(1, '2026-12-10', '2026-12-12')], today)).toBeNull();
		expect(projectMilestoneState([], today)).toBeNull();
	});
});

describe('upcomingMilestones', () => {
	it('lists the milestones not over, soonest first, and counts the rest', () => {
		const events = [event(5, '2027-03-01', '2027-03-02'), event(1, '2026-12-10', '2026-12-12'), event(2, '2026-12-10', today), event(4, '2027-02-01', '2027-02-02'), event(3, '2027-01-01', '2027-01-03')];
		expect(upcomingMilestones(events, today)).toEqual({ shown: [events[2], events[4], events[3]], more: 1 });
		expect(upcomingMilestones(events, today, 4)).toEqual({ shown: [events[2], events[4], events[3], events[0]], more: 0 });
		expect(upcomingMilestones(events, today, 9).more).toBe(0);
		expect(upcomingMilestones([], today)).toEqual({ shown: [], more: 0 });
	});
});

describe('rankProjects', () => {
	const project = (id: number, project_name: string) => ({ id, project_name });
	const on = (id: number, project_id: number, from: string, to: string) => ({ ...event(id, from, to), project_id });
	it('puts frozen projects first, then the soonest next milestone, then names', () => {
		const projects = [project(1, 'Zeta'), project(2, 'Alpha'), project(3, 'Vega'), project(4, 'Orion'), project(5, 'Beta'), project(6, 'Lyra')];
		const events = [
			on(1, 3, '2026-12-20', '2026-12-21'), // Vega: next in 7 days
			on(2, 4, '2026-12-16', '2026-12-17'), // Orion: next in 3 days
			on(3, 1, '2026-12-12', '2026-12-14'), // Zeta: frozen
			on(4, 6, '2026-12-01', '2026-12-31'), // Lyra: frozen
			on(5, 5, '2026-12-01', '2026-12-02') // Beta: only a past one
		];
		expect(rankProjects(projects, events, today).map((p) => p.project_name)).toEqual(['Lyra', 'Zeta', 'Orion', 'Vega', 'Alpha', 'Beta']);
		expect(projects[0].project_name).toBe('Zeta'); // the given list is left as it was
	});
});

describe('projectsQuery', () => {
	it('keeps only what differs from the default view', () => {
		expect(projectsQuery({ q: '', sort: 'rank', closed: false })).toBe('');
		expect(projectsQuery({ q: '  ', sort: 'rank', closed: false, id: 0 })).toBe('');
		expect(projectsQuery({ q: ' net ops ', sort: 'code', closed: true })).toBe('?q=net+ops&sort=code&closed=1');
		expect(projectsQuery({ q: '', sort: 'name', closed: false, id: 7 })).toBe('?id=7&sort=name');
	});
});
