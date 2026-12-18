import { beforeEach, expect, it, vi } from 'vitest';
import { api } from './api';
import { connectedSupplies, fedItems, itemsAt, projectRows } from './detail-inventory';
import type { Cable } from './power';

vi.mock('./api', () => ({ api: vi.fn() }));
const request = vi.mocked(api);
beforeEach(() => request.mockReset());

it('requests only the selected container and keeps the kind of each object', async () => {
	const server = { id: 4, name: 'S4' };
	const equipment = { id: 4, name: 'E4' };
	request.mockResolvedValueOnce([server]).mockResolvedValueOnce([equipment]);
	await expect(itemsAt(['server', 'equipment'], { parent_type: 'rack', parent_id: 7 })).resolves.toEqual([
		{ kind: 'server', item: server }, { kind: 'equipment', item: equipment }
	]);
	expect(request.mock.calls).toEqual([
		['GET', 'servers?parent_type=rack&parent_id=7'], ['GET', 'equipment?parent_type=rack&parent_id=7']
	]);
});

it('loads each remote consumer of the selected supplies once', async () => {
	const cable = (id: number, consumer_kind: string, consumer_id: number, provider_id: number, provider_kind: Cable['provider_kind'] = 'power-supply'): Cable =>
		({ id, consumer_kind, consumer_id, provider_id, provider_kind });
	const server = { id: 4, name: 'Remote server' };
	const loose = { id: 4, name: 'Remote loose equipment' };
	request.mockResolvedValueOnce(server).mockResolvedValueOnce(loose);
	await expect(fedItems([
		cable(1, 'server', 4, 99), cable(2, 'server', 4, 100),
		cable(3, 'equipment', 4, 99), cable(4, 'server', 5, 800),
		cable(5, 'server', 7, 99, 'power-socket'), cable(6, 'non-rack-equipment', 4, 100)
	], new Set([99, 100]), new Set(['equipment:4']))).resolves.toEqual([
		{ kind: 'server', item: server }, { kind: 'non-rack-equipment', item: loose }
	]);
	expect(request.mock.calls).toEqual([['GET', 'servers/4'], ['GET', 'non-rack-equipment/4']]);
});

it('deduplicates assigned projects and restores the list order of their milestones', async () => {
	const a = { id: 9, project_id: 10 };
	const b = { id: 5, project_id: 20 };
	const c = { id: 12, project_id: 20 };
	request.mockResolvedValueOnce([a]).mockResolvedValueOnce([b, c]);
	await expect(projectRows('milestone-events', [10, undefined, 20, null, 10])).resolves.toEqual([b, a, c]);
	expect(request.mock.calls).toEqual([['GET', 'milestone-events?project_id=10'], ['GET', 'milestone-events?project_id=20']]);
});

it('loads only distinct connected supplies absent from the current container', async () => {
	const cable = (id: number, consumer_kind: string, consumer_id: number, provider_id: number, provider_kind: Cable['provider_kind'] = 'power-supply'): Cable =>
		({ id, consumer_kind, consumer_id, provider_id, provider_kind });
	const supply = { id: 8, name: 'Supply with the load warning' };
	request.mockResolvedValueOnce(supply);
	await expect(connectedSupplies([
		cable(1, 'server', 1, 8), cable(2, 'equipment', 1, 8),
		cable(3, 'server', 1, 9), cable(4, 'server', 2, 10), cable(5, 'equipment', 1, 11, 'power-socket')
	], new Set(['server:1', 'equipment:1']), new Set([9]))).resolves.toEqual([supply]);
	expect(request.mock.calls).toEqual([['GET', 'power-supplies/8']]);
});
