import { describe, expect, it } from 'vitest';
import { canWriteTemplates, canMove, canPlan, leadsAny, type Membership } from './roles';

const ms: Membership[] = [
	{ id: 1, account_id: 7, project_id: 1, role: 'system-engineer' },
	{ id: 2, account_id: 7, project_id: 2, role: 'project-manager' },
	{ id: 3, account_id: 7, project_id: 3, role: 'engineer' },
	{ id: 4, account_id: 8, project_id: 4, role: 'project-manager' }
];
const tech = { id: 7, global_role: 'tech' };

describe('leadsAny', () => {
	it('a system engineer or project manager of some project', () => {
		expect(leadsAny(tech, ms)).toBe(true);
		expect(leadsAny(tech, [ms[2], ms[3]])).toBe(false); // an engineer on 3; 4 is account 8's
		expect(leadsAny({ id: 8, global_role: 'viewer' }, ms)).toBe(true);
		expect(leadsAny(tech, [])).toBe(false);
	});
});

describe('canPlan', () => {
	it.each([
		[1, true],
		[2, true],
		[3, false],
		[4, false],
		[5, false]
	])('a tech on project %i: %j', (p, want) => expect(canPlan(tech, ms, p)).toBe(want));
	it('an admin plans any project', () => expect(canPlan({ id: 9, global_role: 'admin' }, [], 5)).toBe(true));
});

describe('canMove', () => {
	it.each([
		[1, true],
		[2, true],
		[3, false],
		[4, false],
		[null, true],
		[undefined, true]
	])('a tech, item of project %j: %j', (p, want) => expect(canMove(tech, ms, p)).toBe(want));
	it('a viewer never, an admin always', () => {
		expect(canMove({ id: 7, global_role: 'viewer' }, ms, null)).toBe(false);
		expect(canMove({ id: 7, global_role: 'viewer' }, ms, 1)).toBe(false);
		expect(canMove({ id: 9, global_role: 'admin' }, [], 4)).toBe(true);
	});
});

it.each([
	['admin', true], ['tech', true], ['viewer', false], ['unknown', false]
])('template write policy for %s', (role, allowed) => {
	expect(canWriteTemplates(role)).toBe(allowed);
});
