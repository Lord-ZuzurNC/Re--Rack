import { describe, expect, it } from 'vitest';
import { prefsBody, prefsOf, tabOf, tabsFor, type Account } from './settings';

const acc: Account = { id: 1, email: 'a@x.io', global_role: 'tech', display_name: '', mute_mail: true, mute_in_app: false, last_login_at: null };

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
	it('an admin sees the three tabs, in order', () => {
		expect(tabsFor(admin).map((t) => t.label)).toEqual(['You', 'Accounts', 'Permissions']);
	});
	it('anyone else, or nobody yet, sees only "You"', () => {
		for (const a of [acc, { ...acc, global_role: 'viewer' as const }, null]) expect(tabsFor(a).map((t) => t.id)).toEqual(['you']);
	});
	it('opens the asked tab only if the account sees it', () => {
		for (const t of ['you', 'accounts', 'permissions']) expect(tabOf(t, admin)).toBe(t);
		for (const t of ['accounts', 'permissions']) expect(tabOf(t, acc)).toBe('you');
		expect(tabOf(null, admin)).toBe('you');
		expect(tabOf('nope', admin)).toBe('you');
	});
});
