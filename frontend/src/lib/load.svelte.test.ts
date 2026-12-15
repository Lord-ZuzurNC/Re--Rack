import { expect, it, vi } from 'vitest';
import { ApiError } from './api';
import { loadSection, loadTask } from './load.svelte';

it('keeps successful sections and retries only the failed request', async () => {
	const request = vi.fn<() => Promise<string>>()
		.mockRejectedValueOnce(new Error('Unavailable'))
		.mockResolvedValueOnce('retried');
	const apply = vi.fn();
	const unauthorized = vi.fn();
	const failed = loadTask(request, apply, unauthorized);
	const other = vi.fn(async () => 'available');
	const successful = loadTask(other, apply, unauthorized);

	expect(failed.loading).toBe(true);
	await Promise.allSettled([failed.run(), successful.run()]);
	expect(failed.loading).toBe(false);
	expect(failed.error).toBe('Unavailable.');
	expect(successful.error).toBe('');
	expect(apply).toHaveBeenCalledWith('available');

	await failed.run();
	expect(failed.error).toBe('');
	expect(apply).toHaveBeenCalledWith('retried');
	expect(other).toHaveBeenCalledOnce();
	expect(unauthorized).not.toHaveBeenCalled();
});

it('sends an expired session to the authentication handler', async () => {
	const apply = vi.fn();
	const unauthorized = vi.fn();
	const task = loadTask(async () => { throw new ApiError(401, 'expired'); }, apply, unauthorized);
	await task.run();
	expect(unauthorized).toHaveBeenCalledOnce();
	expect(apply).not.toHaveBeenCalled();
	expect(task.error).toBe('');
});

it('ignores a stale response or error when the same resource is reloaded', async () => {
	let resolveFirst!: (value: string) => void;
	let rejectSecond!: (error: Error) => void;
	const request = vi.fn<() => Promise<string>>()
		.mockImplementationOnce(() => new Promise((resolve) => { resolveFirst = resolve; }))
		.mockImplementationOnce(() => new Promise((_, reject) => { rejectSecond = reject; }))
		.mockResolvedValueOnce('current');
	const apply = vi.fn();
	const task = loadTask(request, apply, vi.fn());
	const first = task.run();
	const second = task.run();
	resolveFirst('stale');
	await first;
	expect(task.loading).toBe(true);
	await task.run();
	rejectSecond(new Error('stale failure'));
	await second;
	expect(apply).toHaveBeenCalledExactlyOnceWith('current');
	expect(task.error).toBe('');
	expect(task.loading).toBe(false);
});

it('starts with no error and reports any other API failure on the page', async () => {
	const unauthorized = vi.fn();
	const task = loadTask(async () => { throw new ApiError(500, 'boom'); }, vi.fn(), unauthorized);
	expect(task.error).toBe('');
	await task.run();
	expect(unauthorized).not.toHaveBeenCalled();
	expect(task.error).not.toBe('');
});

it('waits for the section, names all failures once and retries only those requests', async () => {
	const request = () => vi.fn<() => Promise<string>>().mockRejectedValueOnce(new Error('offline')).mockResolvedValue('ok');
	const racks = request(), power = request(), people = vi.fn(async () => 'ok');
	const task = (get: () => Promise<string>) => loadTask(get, vi.fn(), vi.fn());
	const tasks = { Racks: task(racks), 'Power supplies': task(power), People: task(people) };
	const section = loadSection(tasks);
	await tasks.Racks.run();
	expect(section.loading).toBe(true);
	expect(section.error).toBe('');
	await Promise.all([tasks.People.run(), tasks['Power supplies'].run()]);
	expect(section.loading).toBe(false);
	expect(section.error).toBe('Could not load racks, power supplies.');
	await section.run();
	expect(section.loading).toBe(false);
	expect(section.error).toBe('');
	expect(racks).toHaveBeenCalledTimes(2);
	expect(power).toHaveBeenCalledTimes(2);
	expect(people).toHaveBeenCalledOnce();
});
