import { beforeEach, expect, it, vi } from 'vitest';
import { putFresh } from '#lib/accounts';
import { api } from '#lib/api';
import type { Account } from '#lib/settings';

vi.mock('#lib/api', () => ({ api: vi.fn() }));
const request = vi.mocked(api);

beforeEach(() => {
	request.mockReset();
});

it('gets the current account and writes only the role change onto that copy', async () => {
	const listed: Account = {
		id: 42, email: 'person@example.com', display_name: 'Old name', global_role: 'viewer',
		mute_mail: false, mute_in_app: false, last_login_at: null, deactivated: false
	};
	const fresh: Account = { ...listed, display_name: 'New name', mute_mail: true };
	const saved: Account = { ...fresh, global_role: 'tech' };
	const get = Promise.withResolvers<Account>();
	request.mockReturnValueOnce(get.promise).mockResolvedValueOnce(saved);

	const result = putFresh(listed.id, { global_role: 'tech' });
	expect(request.mock.calls).toEqual([['GET', 'accounts/42']]);
	get.resolve(fresh);

	await expect(result).resolves.toEqual(saved);
	expect(request.mock.calls).toEqual([
		['GET', 'accounts/42'],
		['PUT', 'accounts/42', saved]
	]);
});

it('propagates a failed read without writing the account', async () => {
	const error = new Error('Account could not be loaded');
	request.mockRejectedValueOnce(error);

	await expect(putFresh(42, { deactivated: true })).rejects.toBe(error);
	expect(request.mock.calls).toEqual([['GET', 'accounts/42']]);
});
