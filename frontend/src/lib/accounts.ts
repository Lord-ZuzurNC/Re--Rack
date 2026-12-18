import { putFresh as putResource } from './put-fresh';
import type { Account } from '#lib/settings';

// Account lists can be stale. Merge the edit into the current server copy.
export function putFresh(id: number, change: Partial<Account>) {
	return putResource<Account>(`accounts/${id}`, change);
}
