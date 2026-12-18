import { beforeEach, expect, it, vi } from 'vitest';
import { api } from './api';
import { putFresh } from './put-fresh';

vi.mock('./api', () => ({ api: vi.fn() }));
const request = vi.mocked(api);
const path = 'servers/42';
const fresh = {
	id: 42, name: 'Server', parent_type: 'rack', parent_id: 3, u_position: 20,
	reservation_from: '2099-01-10', reservation_to: '2099-01-20', tags: ['internal', 'a::vm', 'b::vm']
};

beforeEach(() => request.mockReset());

it('waits for the live position and reservation before applying a name edit', async () => {
	const get = Promise.withResolvers<typeof fresh>();
	const saved = { ...fresh, name: 'Renamed' };
	request.mockReturnValueOnce(get.promise).mockResolvedValueOnce(saved);

	const result = putFresh(path, { name: 'Renamed' });
	expect(request.mock.calls).toEqual([['GET', path]]);
	get.resolve(fresh);
	await expect(result).resolves.toEqual(saved);
	expect(request.mock.calls).toEqual([['GET', path], ['PUT', path, saved]]);
});

it('restores a position while preserving the newest name and reservation', async () => {
	const live = { ...fresh, name: 'Renamed' };
	const restored = { ...live, parent_id: 2, u_position: 10 };
	request.mockResolvedValueOnce(live).mockResolvedValueOnce(restored);

	await expect(putFresh(path, { parent_id: 2, u_position: 10 })).resolves.toEqual(restored);
	expect(request.mock.calls).toEqual([['GET', path], ['PUT', path, restored]]);
});

it('calculates the edit from the live resource and skips writing when reading fails', async () => {
	const saved = { ...fresh, tags: ['internal', 'b::vm'] };
	request.mockResolvedValueOnce(fresh).mockResolvedValueOnce(saved);
	const change = vi.fn((item: typeof fresh) => ({ tags: item.tags.filter((tag) => tag !== 'a::vm') }));
	await expect(putFresh(path, change)).resolves.toEqual(saved);
	expect(change).toHaveBeenCalledExactlyOnceWith(fresh);
	expect(request.mock.calls).toEqual([['GET', path], ['PUT', path, saved]]);

	request.mockClear();
	change.mockClear();
	const error = new Error('Server disappeared');
	request.mockRejectedValueOnce(error);
	await expect(putFresh(path, change)).rejects.toBe(error);
	expect(change).not.toHaveBeenCalled();
	expect(request.mock.calls).toEqual([['GET', path]]);
});
