// The Settings page's alert preferences (SPEC §11, §13): one checkbox per channel, the
// API storing opt-outs.
export interface Account {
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

/** The Settings page's tabs, in order: an admin's last two manage the other accounts. */
export const TABS = [
	{ id: 'you', label: 'You' },
	{ id: 'accounts', label: 'Accounts' },
	{ id: 'permissions', label: 'Permissions' }
] as const;
export type Tab = (typeof TABS)[number]['id'];

/** The tabs `a` sees: only "You" unless it is an admin (SPEC §5, §11). */
export const tabsFor = (a: Account | null) => (a?.global_role === 'admin' ? [...TABS] : TABS.slice(0, 1));

/** The tab a `?tab=` value opens for `a`: one it sees, else "You". */
export const tabOf = (param: string | null, a: Account | null): Tab => tabsFor(a).find((t) => t.id === param)?.id ?? 'you';
