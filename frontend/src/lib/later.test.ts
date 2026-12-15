import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { later } from './later';

beforeEach(() => vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

it('commits once after the delay', () => {
	const commit = vi.fn();
	const job = later(commit, 1000);
	vi.advanceTimersByTime(999);
	expect(commit).not.toHaveBeenCalled();
	vi.advanceTimersByTime(1);
	expect(commit).toHaveBeenCalledTimes(1);
	job.flush();
	expect(commit).toHaveBeenCalledTimes(1);
});

it('never commits once cancelled', () => {
	const commit = vi.fn();
	const job = later(commit, 1000);
	job.cancel();
	vi.advanceTimersByTime(5000);
	job.flush();
	expect(commit).not.toHaveBeenCalled();
});

it('flush commits now and stops the timer', () => {
	const commit = vi.fn();
	const job = later(commit, 1000);
	job.flush();
	expect(commit).toHaveBeenCalledTimes(1);
	expect(vi.getTimerCount()).toBe(0);
	vi.advanceTimersByTime(5000);
	expect(commit).toHaveBeenCalledTimes(1);
});
