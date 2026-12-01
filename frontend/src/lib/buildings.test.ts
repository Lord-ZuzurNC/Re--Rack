import { afterEach, describe, expect, it, vi } from 'vitest';
import { loadBuildings, sidebar } from './buildings.svelte';

afterEach(() => vi.unstubAllGlobals());

describe('sidebar buildings', () => {
	it('starts empty', () => {
		expect(sidebar.buildings).toEqual([]);
	});
	it('loads the building list from the API', async () => {
		const list = [{ id: 3, name: 'HQ' }];
		const fetchMock = vi.fn().mockResolvedValue(new Response(JSON.stringify(list), { status: 200 }));
		vi.stubGlobal('fetch', fetchMock);
		vi.stubGlobal('localStorage', { getItem: () => null });
		await loadBuildings();
		expect(fetchMock).toHaveBeenCalledWith('/api/v1/buildings', expect.objectContaining({ method: 'GET' }));
		expect(sidebar.buildings).toEqual(list);
	});
});
