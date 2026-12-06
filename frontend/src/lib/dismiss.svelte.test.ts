import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync } from 'svelte';
import { autoDismiss } from './dismiss.svelte';

describe('autoDismiss', () => {
	let msg = $state('');
	let stop = () => {};
	beforeEach(() => {
		vi.useFakeTimers();
		msg = '';
		stop = $effect.root(() => autoDismiss(() => msg, () => (msg = '')));
		flushSync();
	});
	afterEach(() => {
		stop();
		vi.useRealTimers();
	});
	const set = (value: string) => {
		msg = value;
		flushSync();
	};

	it('clears a message 5 s after it appears, not before', () => {
		set('U5-U6 overlaps server db-1');
		vi.advanceTimersByTime(4999);
		expect(msg).toBe('U5-U6 overlaps server db-1');
		vi.advanceTimersByTime(1);
		expect(msg).toBe('');
	});
	it('starts no timer while nothing is shown', () => {
		expect(vi.getTimerCount()).toBe(0);
	});
	it('restarts the 5 s on a newer message', () => {
		set('first');
		vi.advanceTimersByTime(4000);
		set('second');
		vi.advanceTimersByTime(4000);
		expect(msg).toBe('second');
		expect(vi.getTimerCount()).toBe(1);
		vi.advanceTimersByTime(1000);
		expect(msg).toBe('');
	});
	it('takes another delay', () => {
		stop();
		stop = $effect.root(() => autoDismiss(() => msg, () => (msg = ''), 100));
		set('saved');
		vi.advanceTimersByTime(100);
		expect(msg).toBe('');
	});
});
