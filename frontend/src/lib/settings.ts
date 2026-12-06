// The Settings page's alert preferences (DESIGN §11, §13): one checkbox per channel, the
// API storing opt-outs.
export interface Account {
	id: number;
	email: string;
	global_role: 'viewer' | 'tech' | 'admin';
	display_name: string; // '' when unset: the app names the account by its email
	webhook_set: boolean; // the URL itself is write-only: no reply carries it (DESIGN §11)
	mute_mail: boolean;
	mute_webhook: boolean;
	mute_in_app: boolean;
	last_login_at: string | null;
}

export interface Prefs {
	inApp: boolean;
	mail: boolean;
	webhook: boolean;
}

/** The form of `a`'s preferences: a channel is on unless muted. */
export const prefsOf = (a: Account): Prefs => ({ inApp: !a.mute_in_app, mail: !a.mute_mail, webhook: !a.mute_webhook });

/** The PUT /me body of a preferences form. No webhook_url: /me refuses it (DESIGN §11, SSRF). */
export const prefsBody = (p: Prefs) => ({ mute_mail: !p.mail, mute_webhook: !p.webhook, mute_in_app: !p.inApp });

/** The Settings page's tabs, in order: an admin's last three manage the other accounts. */
export const TABS = [
	{ id: 'you', label: 'You' },
	{ id: 'accounts', label: 'Accounts' },
	{ id: 'permissions', label: 'Permissions' },
	{ id: 'webhook', label: 'Webhook' }
] as const;
export type Tab = (typeof TABS)[number]['id'];

/** The tabs `a` sees: only "You" unless it is an admin (DESIGN §5, §11). */
export const tabsFor = (a: Account | null) => (a?.global_role === 'admin' ? [...TABS] : TABS.slice(0, 1));

/** The tab a `?tab=` value opens for `a`: one it sees, else "You". */
export const tabOf = (param: string | null, a: Account | null): Tab => tabsFor(a).find((t) => t.id === param)?.id ?? 'you';

/** The admin's PUT /accounts/{id} body setting `a`'s webhook URL, trimmed ('' clears it). */
export const withWebhook = (a: Account, url: string) => ({ ...a, webhook_url: url.trim() });
