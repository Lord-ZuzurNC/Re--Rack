import { describe, expect, it } from 'vitest';
import { prefsBody, prefsOf, type Account } from './settings';

const acc: Account = { id: 1, email: 'a@x.io', global_role: 'tech', webhook_url: 'https://h/x', mute_mail: true, mute_webhook: false, mute_in_app: true, last_login_at: null };

describe('alert preferences', () => {
	it('shows each channel on unless muted', () => {
		expect(prefsOf(acc)).toEqual({ inApp: false, mail: false, webhook: true, webhookUrl: 'https://h/x' });
		expect(prefsOf({ ...acc, mute_mail: false, mute_webhook: true, mute_in_app: false })).toEqual({ inApp: true, mail: true, webhook: false, webhookUrl: 'https://h/x' });
	});
	it('stores an unchecked channel as muted, the URL trimmed', () => {
		expect(prefsBody({ inApp: false, mail: true, webhook: false, webhookUrl: '  https://h/y ' })).toEqual({ webhook_url: 'https://h/y', mute_mail: false, mute_webhook: true, mute_in_app: true });
		expect(prefsBody({ inApp: true, mail: false, webhook: true, webhookUrl: '' })).toEqual({ webhook_url: '', mute_mail: true, mute_webhook: false, mute_in_app: false });
	});
	it('round-trips', () => {
		const back = prefsBody(prefsOf(acc));
		expect(back).toEqual({ webhook_url: acc.webhook_url, mute_mail: acc.mute_mail, mute_webhook: acc.mute_webhook, mute_in_app: acc.mute_in_app });
	});
});
