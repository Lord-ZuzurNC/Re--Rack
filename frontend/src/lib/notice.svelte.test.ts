import { describe, expect, it } from 'vitest';
import { ask, asking, notice, say } from './notice.svelte';

// First, before any call changes them.
describe('at start', () => {
	it('nothing is said or asked', () => {
		expect(notice).toEqual({ text: '', n: 0 });
		expect(asking.q).toBeNull();
	});
});

describe('say', () => {
	it('sets the text and counts each call, the same text included', () => {
		const n = notice.n;
		say('Saved.');
		say('Saved.');
		expect(notice).toEqual({ text: 'Saved.', n: n + 2 });
	});
});

describe('ask', () => {
	it('holds the question until answered, with Delete by default', async () => {
		const p = ask('Delete rack R1?', 'Its 3 items go to stock.');
		expect(asking.q).toMatchObject({ title: 'Delete rack R1?', body: 'Its 3 items go to stock.', action: 'Delete' });
		asking.q!.answer(true);
		expect(await p).toBe(true);
	});
	it('defaults to no body', () => {
		void ask('Delete it?');
		expect(asking.q!.body).toBe('');
		asking.q!.answer(false);
	});
	it('a newer question answers the older one no', async () => {
		const first = ask('One?', '', 'Remove');
		expect(asking.q!.action).toBe('Remove');
		const second = ask('Two?');
		expect(await first).toBe(false);
		asking.q!.answer(true);
		expect(await second).toBe(true);
	});
});
