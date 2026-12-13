import type { Membership } from './roles';

// The Settings page's alert preferences (SPEC §11, §13): one checkbox per channel, the
// API storing opt-outs.
export interface Account {
	last_seen_version?: string;
	id: number;
	email: string;
	global_role: 'viewer' | 'tech' | 'admin';
	display_name: string; // '' when unset: the app names the account by its email
	mute_mail: boolean;
	mute_in_app: boolean;
	last_login_at: string | null;
	deactivated: boolean; // kept with its history, but no login (SPEC §5)
}

export interface Prefs {
	inApp: boolean;
	mail: boolean;
}

/** The form of `a`'s preferences: a channel is on unless muted. */
export const prefsOf = (a: Account): Prefs => ({ inApp: !a.mute_in_app, mail: !a.mute_mail });

/** The PUT /me body of a preferences form. */
export const prefsBody = (p: Prefs) => ({ mute_mail: !p.mail, mute_in_app: !p.inApp });

/** Whether the form holds something PUT /me has not stored yet. */
export const dirty = (a: Account, displayName: string, p: Prefs): boolean =>
	displayName !== a.display_name || p.inApp === a.mute_in_app || p.mail === a.mute_mail;

/** What a save stored, named: the display name, the alert preferences, or both. */
export const savedText = (name: boolean, alerts: boolean): string =>
	name && alerts ? 'Display name and alert preferences saved.' : name ? 'Display name saved.' : alerts ? 'Alert preferences saved.' : 'Nothing to save.';

/** What each global role may do (SPEC §5), in one sentence. */
export const GLOBAL_ROLE_HELP: Record<Account['global_role'], string> = {
	viewer: 'Reads inventory, can change their display name, and holds no project role.',
	tech: "Adds and edits objects; moving a project's items or deciding its requests takes a project role.",
	admin: 'Does what a tech does, manages accounts, deletes spaces (buildings, floors, rooms) and may move any item; approves a request only with a project role.'
};

/** What each project role may do on its own project (SPEC §5): its chip's abbreviation, then one sentence. */
export const PROJECT_ROLES = [
	{ id: 'engineer', abbr: 'ENG', help: 'Files requests for the project.' },
	{ id: 'system-engineer', abbr: 'SE', help: "Files requests, approves those of others, and moves the project's items." },
	{ id: 'project-manager', abbr: 'PM', help: "Files and approves requests, their own included, moves the project's items, and may redo a system engineer's decision." }
] as const;

/** The Settings page's tabs, in order, each labelled as its panel's heading: an admin’s People tab manages other accounts. */
export const TABS = [
	{ id: 'you', label: 'Your account' },
	{ id: 'people', label: 'People' }
] as const;
export type Tab = (typeof TABS)[number]['id'];

/** The tabs `a` sees: only its own unless it is an admin (SPEC §5, §11). */
export const tabsFor = (a: Account | null) => (a?.global_role === 'admin' ? [...TABS] : TABS.slice(0, 1));

/** The tab a `?tab=` value opens for `a`: one it sees, else its own. */
export const tabOf = (param: string | null, a: Account | null): Tab => tabsFor(a).find((t) => t.id === (param === 'accounts' || param === 'permissions' ? 'people' : param))?.id ?? 'you';

/** The link to a tab, relative to the page: the first one is the page itself. */
export const tabHref = (t: Tab): string => (t === 'you' ? './' : `?tab=${t}`);

export interface PendingAccount {
	id: number;
	email: string;
	global_role: Account['global_role'];
	expires_at: string;
}

export const pendingAccountLine = (expires: string): string =>
	`Awaiting code, until ${new Date(expires).toISOString().slice(11, 16)} UTC`;

export function peopleRows<T extends { email: string; display_name?: string }>(
	people: T[], search: string, descending: boolean, project: number | null,
	belongs: (person: T, projectId: number) => boolean
): T[] {
	const term = search.trim().toLowerCase();
	const name = (person: T) => person.display_name || person.email;
	const rows = people.filter((person) =>
		(project === null || belongs(person, project)) &&
		(name(person).toLowerCase().includes(term) || person.email.toLowerCase().includes(term))
	);
	rows.sort((a, b) => name(a).localeCompare(name(b)));
	return descending ? rows.reverse() : rows;
}

export const projectRolesOf = (memberships: Membership[], accountId: number) =>
	memberships.filter((membership) => membership.account_id === accountId);
