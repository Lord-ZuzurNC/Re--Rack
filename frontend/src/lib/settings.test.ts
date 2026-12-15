import { describe, expect, it } from 'vitest';
import { dirty, GLOBAL_ROLE_HELP, prefsBody, prefsOf, PROJECT_ROLES, savedText, tabHref, tabOf, tabsFor, pendingAccountLine, peopleRows, projectRolesOf, inStatus, peopleCount, roleQuestion, PEOPLE_STATUSES, type Account } from './settings';

const acc: Account = { id: 1, email: 'a@x.io', global_role: 'tech', display_name: '', mute_mail: true, mute_in_app: false, last_login_at: null, deactivated: false };

describe('alert preferences', () => {
	it('shows each channel on unless muted', () => {
		expect(prefsOf(acc)).toEqual({ inApp: true, mail: false });
		expect(prefsOf({ ...acc, mute_mail: false, mute_in_app: true })).toEqual({ inApp: false, mail: true });
	});
	it('stores an unchecked channel as muted', () => {
		expect(prefsBody({ inApp: false, mail: true })).toEqual({ mute_mail: false, mute_in_app: true });
		expect(prefsBody({ inApp: true, mail: false })).toEqual({ mute_mail: true, mute_in_app: false });
	});
	it('round-trips', () => {
		const back = prefsBody(prefsOf(acc));
		expect(back).toEqual({ mute_mail: acc.mute_mail, mute_in_app: acc.mute_in_app });
	});
});

describe('tabs', () => {
	const admin: Account = { ...acc, global_role: 'admin' };
	it('an admin sees the two tabs, in order', () => {
		expect(tabsFor(admin).map((t) => t.label)).toEqual(['Your account', 'People']);
	});
	it('anyone else, or nobody yet, sees only "You"', () => {
		for (const a of [acc, { ...acc, global_role: 'viewer' as const }, null]) expect(tabsFor(a).map((t) => t.id)).toEqual(['you']);
	});
	it('opens the asked tab only if the account sees it', () => {
		for (const t of ['you', 'people']) expect(tabOf(t, admin)).toBe(t);
		for (const t of ['accounts', 'permissions']) expect(tabOf(t, admin)).toBe('people');
		for (const t of ['people', 'accounts', 'permissions']) expect(tabOf(t, acc)).toBe('you');
		expect(tabOf(null, admin)).toBe('you');
		expect(tabOf('nope', admin)).toBe('you');
	});
	it('links each tab relative to the page', () => {
		expect((['you', 'people'] as const).map(tabHref)).toEqual(['./', '?tab=people']);
	});
});

describe('unsaved changes', () => {
	const named: Account = { ...acc, display_name: 'Ada' };
	it('is clean when the form shows what is stored', () => {
		expect(dirty(named, 'Ada', prefsOf(named))).toBe(false);
		expect(dirty({ ...named, mute_mail: false, mute_in_app: true }, 'Ada', { inApp: false, mail: true })).toBe(false);
	});
	it('is dirty on a changed name or either channel alone', () => {
		expect(dirty(named, 'Ada L', prefsOf(named))).toBe(true);
		expect(dirty(named, 'Ada', { inApp: false, mail: false })).toBe(true);
		expect(dirty(named, 'Ada', { inApp: true, mail: true })).toBe(true);
	});
	it('names what a save stored', () => {
		expect(savedText(true, true)).toBe('Display name and alert preferences saved.');
		expect(savedText(true, false)).toBe('Display name saved.');
		expect(savedText(false, true)).toBe('Alert preferences saved.');
		expect(savedText(false, false)).toBe('Nothing to save.');
	});
});

describe('role help', () => {
	it('defines every global role', () => {
		expect(GLOBAL_ROLE_HELP).toEqual({
			viewer: 'Reads inventory, can change their display name, and holds no project role.',
			tech: "Adds and edits objects; moving a project's items or deciding its requests takes a project role.",
			admin: 'Does what a tech does, manages accounts, deletes spaces (buildings, floors, rooms) and may move any item; approves a request only with a project role.'
		});
	});
	it('defines every project role, with the abbreviation its chip shows', () => {
		expect(PROJECT_ROLES).toEqual([
			{ id: 'engineer', abbr: 'ENG', help: 'Files requests for the project.' },
			{ id: 'system-engineer', abbr: 'SE', help: "Files requests, approves those of others, and moves the project's items." },
			{ id: 'project-manager', abbr: 'PM', help: "Files and approves requests, their own included, moves the project's items, and may redo a system engineer's decision." }
		]);
	});
});

it('writes the pending deadline in 24-hour UTC', () => {
	expect(pendingAccountLine('2026-12-13T23:45:00+02:00')).toBe('Awaiting code, until 21:45 UTC');
});

it('combines name, email and project filters and sorts displayed names', () => {
	const first = { ...acc, email: 'b@example.com', display_name: 'Alpha' };
	const second = { ...acc, id: 2, email: 'a@example.com', display_name: 'Beta' };
	const third = { ...acc, id: 3, email: 'c@example.com' };
	const people = [second, third, first];
	const roles = [
		{ id: 1, account_id: 1, project_id: 4, role: 'engineer' },
		{ id: 2, account_id: 1, project_id: 5, role: 'project-manager' },
		{ id: 3, account_id: 2, project_id: 4, role: 'system-engineer' }
	];
	const belongs = (person: Account, id: number) => projectRolesOf(roles, person.id).some((r) => r.project_id === id);
	expect(projectRolesOf(roles, first.id)).toEqual(roles.slice(0, 2));
	expect(projectRolesOf(roles, third.id)).toEqual([]);
	expect(peopleRows(people, '', false, null, belongs)).toEqual([first, second, third]);
	expect(peopleRows(people, '', true, null, belongs)).toEqual([third, second, first]);
	expect(peopleRows(people, ' ALPH ', false, 4, belongs)).toEqual([first]);
	expect(peopleRows(people, 'A@EXAMPLE', false, null, belongs)).toEqual([second]);
	expect(peopleRows(people, '@example', false, 4, belongs)).toEqual([first, second]);
	expect(peopleRows(people, ' ', false, 5, belongs)).toEqual([first]);
	expect(peopleRows(people, 'Beta', false, 5, belongs)).toEqual([]);
	expect(peopleRows([{ email: 'invite@example.com' }], 'invite', false, null, () => false)).toEqual([{ email: 'invite@example.com' }]);
});

it('sorts names by number and without case', () => {
	const named = (id: number, display_name: string) => ({ ...acc, id, email: `${id}@example.com`, display_name });
	const people = [named(1, 'User 10'), named(2, 'User 2'), named(3, 'Zed'), named(4, 'zed'), named(5, 'alpha')];
	expect(peopleRows(people, '', false, null, () => true).map((p) => p.id)).toEqual([5, 2, 1, 3, 4]);
});

it('filters people by status, an invitation being pending', () => {
	expect(PEOPLE_STATUSES.map((s) => s.label)).toEqual(['Everyone', 'Active', 'Deactivated', 'Pending invitation']);
	const active = { deactivated: false };
	const off = { deactivated: true };
	expect(PEOPLE_STATUSES.map((s) => inStatus(s.id, active))).toEqual([true, true, false, false]);
	expect(PEOPLE_STATUSES.map((s) => inStatus(s.id, off))).toEqual([true, false, true, false]);
	expect(PEOPLE_STATUSES.map((s) => inStatus(s.id, null))).toEqual([true, false, false, true]);
});

it('counts people, and matches only when narrowed', () => {
	expect(peopleCount(50, 50)).toBe('50 people');
	expect(peopleCount(1, 1)).toBe('1 person');
	expect(peopleCount(12, 50)).toBe('12 of 50 people');
	expect(peopleCount(0, 1)).toBe('0 of 1 person');
});

it('asks before giving or taking admin, never between viewer and tech', () => {
	expect(roleQuestion('Ada', 'viewer', 'tech')).toBeNull();
	expect(roleQuestion('Ada', 'tech', 'viewer')).toBeNull();
	expect(roleQuestion('Ada', 'tech', 'admin')).toEqual({
		title: 'Make Ada an admin?',
		body: `Ada changes from tech to admin.\nAn admin: ${GLOBAL_ROLE_HELP.admin}`,
		action: 'Make admin'
	});
	expect(roleQuestion('Ada', 'admin', 'viewer')).toEqual({
		title: 'Remove admin from Ada?',
		body: `Ada changes from admin to viewer and no longer manages accounts.\nA viewer: ${GLOBAL_ROLE_HELP.viewer}`,
		action: 'Change to viewer'
	});
});
