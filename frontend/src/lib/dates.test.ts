import { describe, expect, it } from 'vitest';
import { formatDate, formatMonth } from './dates';

describe('formatDate', () => {
	it.each([
		['2099-01-31', false, '31/01/2099'],
		['2099-01-31T00:00:00Z', false, '31/01/2099'],
		['2026-12-05T09:07:30.123Z', true, '05/12/2026 09:07'],
		[null, false, ''],
		[undefined, true, ''],
		['', true, '']
	])('%j (time %j) -> %j', (iso, time, want) => {
		expect(formatDate(iso, time)).toBe(want);
	});
	it('shows no time unless asked', () => {
		expect(formatDate('2026-12-05T09:07:30Z')).toBe('05/12/2026');
	});
});

describe('formatMonth', () => {
	it.each([
		['2026-12', 'December 2026'],
		['2027-01-31', 'January 2027'],
		['2026-02-01T00:00:00Z', 'February 2026']
	])('%j -> %j', (iso, want) => expect(formatMonth(iso)).toBe(want));
});
