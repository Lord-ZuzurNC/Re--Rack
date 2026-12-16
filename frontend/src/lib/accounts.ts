import { api } from '#lib/api';
import type { Account } from '#lib/settings';

// Account lists can be stale. Merge the edit into the current server copy.
export async function putFresh(id: number, change: Partial<Account>) {
	const path = `accounts/${id}`;
	const fresh = await api<Account>('GET', path);
	return api('PUT', path, { ...fresh, ...change });
}
