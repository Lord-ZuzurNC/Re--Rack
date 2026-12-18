import { api } from './api';
import type { Cable, PowerItem } from './power';
import { OBJ_PATHS, type Entry, type Obj, type ObjKind } from './scope';

export async function itemsAt<K extends ObjKind>(kinds: readonly K[], parent: Pick<Obj, 'parent_type' | 'parent_id'>): Promise<{ kind: K; item: Obj }[]> {
	const query = new URLSearchParams({ parent_type: parent.parent_type, parent_id: String(parent.parent_id) });
	return (await Promise.all(kinds.map(async (kind) =>
		(await api<Obj[]>('GET', `${OBJ_PATHS[kind]}?${query}`)).map((item) => ({ kind, item }))
	))).flat();
}

export async function fedItems(cables: Cable[], supplyIDs: Set<number>, known: Set<string>): Promise<Entry[]> {
	const targets = new Map<string, { kind: ObjKind; id: number }>();
	for (const c of cables) {
		const key = `${c.consumer_kind}:${c.consumer_id}`;
		if (c.provider_kind === 'power-supply' && supplyIDs.has(c.provider_id) && !known.has(key)) {
			targets.set(key, { kind: c.consumer_kind as ObjKind, id: c.consumer_id });
		}
	}
	return Promise.all([...targets.values()].map(async ({ kind, id }) =>
		({ kind, item: await api<Obj>('GET', `${OBJ_PATHS[kind]}/${id}`) })
	));
}

export async function connectedSupplies(cables: Cable[], consumers: Set<string>, known: Set<number>): Promise<PowerItem[]> {
	const ids = new Set<number>();
	for (const c of cables) {
		if (c.provider_kind === 'power-supply' && consumers.has(`${c.consumer_kind}:${c.consumer_id}`) && !known.has(c.provider_id)) {
			ids.add(c.provider_id);
		}
	}
	return Promise.all([...ids].map((id) => api<PowerItem>('GET', `power-supplies/${id}`)));
}

export async function projectRows<T extends { id: number }>(path: string, projects: Iterable<number | null | undefined>): Promise<T[]> {
	const ids = [...new Set(projects)].filter((id) => id != null);
	const lists = await Promise.all(ids.map((id) => api<T[]>('GET', `${path}?project_id=${id}`)));
	return lists.flat().sort((a, b) => a.id - b.id);
}
