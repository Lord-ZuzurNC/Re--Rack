// The Settings page's alert preferences (DESIGN §11, §13): one checkbox per channel, the
// API storing opt-outs.
export interface Account {
	id: number;
	email: string;
	global_role: 'viewer' | 'tech' | 'admin';
	webhook_url: string;
	mute_mail: boolean;
	mute_webhook: boolean;
	mute_in_app: boolean;
	last_login_at: string | null;
}

export interface Prefs {
	inApp: boolean;
	mail: boolean;
	webhook: boolean;
	webhookUrl: string;
}

/** The form of `a`'s preferences: a channel is on unless muted. */
export const prefsOf = (a: Account): Prefs => ({ inApp: !a.mute_in_app, mail: !a.mute_mail, webhook: !a.mute_webhook, webhookUrl: a.webhook_url });

/** The PUT /me body of a preferences form. */
export const prefsBody = (p: Prefs) => ({ webhook_url: p.webhookUrl.trim(), mute_mail: !p.mail, mute_webhook: !p.webhook, mute_in_app: !p.inApp });
