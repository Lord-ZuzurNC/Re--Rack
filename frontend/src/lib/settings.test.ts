import { describe, expect, it } from 'vitest';
import { prefsBody, prefsOf, tabOf, tabsFor, withWebhook, type Account } from './settings';

const acc: Account = { id: 1, email: 'a@x.io', global_role: 'tech', display_name: '', webhook_url: 'https://h/x', mute_mail: true, mute_webhook: false, mute_in_app: true, last_login_at: null };

describe('alert preferences', () => {
	it('shows each channel on unless muted', () => {
		expect(prefsOf(acc)).toEqual({ inApp: false, mail: false, webhook: true });
		expect(prefsOf({ ...acc, mute_mail: false, mute_webhook: true, mute_in_app: false })).toEqual({ inApp: true, mail: true, webhook: false });
	});
	it('stores an unchecked channel as muted, never a webhook URL', () => {
		expect(prefsBody({ inApp: false, mail: true, webhook: false })).toEqual({ mute_mail: false, mute_webhook: true, mute_in_app: true });
		expect(prefsBody({ inApp: true, mail: false, webhook: true })).toEqual({ mute_mail: true, mute_webhook: false, mute_in_app: false });
	});
	it('round-trips', () => {
		const back = prefsBody(prefsOf(acc));
		expect(back).toEqual({ mute_mail: acc.mute_mail, mute_webhook: acc.mute_webhook, mute_in_app: acc.mute_in_app });
	});
});

describe('tabs', () => {
	const admin: Account = { ...acc, global_role: 'admin' };
	it('an admin sees the four tabs, in order', () => {
		expect(tabsFor(admin).map((t) => t.label)).toEqual(['You', 'Accounts', 'Permissions', 'Webhook']);
	});
	it('anyone else, or nobody yet, sees only "You"', () => {
		for (const a of [acc, { ...acc, global_role: 'viewer' as const }, null]) expect(tabsFor(a).map((t) => t.id)).toEqual(['you']);
	});
	it('opens the asked tab only if the account sees it', () => {
		for (const t of ['you', 'accounts', 'permissions', 'webhook']) expect(tabOf(t, admin)).toBe(t);
		for (const t of ['accounts', 'permissions', 'webhook']) expect(tabOf(t, acc)).toBe('you');
		expect(tabOf(null, admin)).toBe('you');
		expect(tabOf('nope', admin)).toBe('you');
	});
});

describe('admin webhook', () => {
	it('replaces only the URL, trimmed', () => {
		expect(withWebhook(acc, '  https://h/y ')).toEqual({ ...acc, webhook_url: 'https://h/y' });
		expect(withWebhook(acc, '')).toEqual({ ...acc, webhook_url: '' });
	});
});
