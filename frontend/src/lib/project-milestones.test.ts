import { describe, expect, it } from 'vitest';
import { projectMilestoneState } from './project-milestones';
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
