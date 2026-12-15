import { expect, it, vi } from 'vitest';
import { loadSection, loadTask } from './load.svelte';
import { unknownStakes } from './move';
import { ask, asking } from './notice.svelte';

it.each(['requests', 'events', 'cables'])('dismisses the warning and retries only failed %s', async (failed) => {
	const feeds = ['requests', 'events', 'cables'].map((name) => {
		const fetch = vi.fn(async () => []);
		if (name === failed) fetch.mockRejectedValueOnce(new Error('Unavailable'));
		return { name, fetch, task: loadTask(fetch, vi.fn(), vi.fn()) };
	});
	await Promise.all(feeds.map(({ task }) => task.run()));
	const warnings = () => {
		const [requests, events, cables] = feeds.map(({ task }) => !!task.error);
		return unknownStakes(requests, events, cables);
	};
	expect(warnings()).toHaveLength(1);
	const retry = loadSection(Object.fromEntries(feeds.map(({ name, task }) => [name, task]))).run;
	const result = ask('Delete Node?', '', 'Delete', 'danger', {
		stakes: { holds: [], lines: warnings(), contacts: 'the project manager', retry }
	});
	const question = asking.q!;
	expect(question.fields?.stakes?.lines[0]).toContain(failed);
	asking.q = null;
	question.answer(false);
	expect(await result).toBe(false);
	expect(warnings()).toHaveLength(1);
	await question.fields?.stakes?.retry?.();
	expect(warnings()).toEqual([]);
	for (const { name, fetch } of feeds) expect(fetch).toHaveBeenCalledTimes(name === failed ? 2 : 1);
});
