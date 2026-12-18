import { api } from './api';

/** Apply an edit to the current resource before sending its full replacement. */
export async function putFresh<T extends object>(path: string, change: Partial<T> | ((fresh: T) => Partial<T>)): Promise<T> {
	const fresh = await api<T>('GET', path);
	return api<T>('PUT', path, { ...fresh, ...(typeof change === 'function' ? change(fresh) : change) });
}
