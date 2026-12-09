import { afterEach, describe, expect, it, vi } from 'vitest';
import { formatDate, formatDay, formatUTC, formatMonth, localDay } from './dates';

describe('formatDate', () => {
	it.each([
		['2099-01-31', false, '31 Jan 2099'],
		['2099-01-31T00:00:00Z', false, '31 Jan 2099'],
		['2026-12-05T09:07:30.123Z', true, '5 Dec 2026 09:07'],
		[null, false, ''],
		[undefined, true, ''],
		['', true, ''],
		['2026-06-09', false, '9 Jun 2026'],
		['2026-02-10', false, '10 Feb 2026'],
		['2026-03-01', false, '1 Mar 2026'],
		['2026-04-01', false, '1 Apr 2026'],
		['2026-05-01', false, '1 May 2026'],
		['2026-07-01', false, '1 Jul 2026'],
		['2026-08-01', false, '1 Aug 2026'],
		['2026-09-01', false, '1 Sep 2026'],
		['2026-10-01', false, '1 Oct 2026'],
		['2026-11-30', false, '30 Nov 2026']
	])('%j (time %j) -> %j', (iso, time, want) => {
		expect(formatDate(iso, time)).toBe(want);
	});
	it('shows no time unless asked', () => {
		expect(formatDate('2026-12-05T09:07:30Z')).toBe('5 Dec 2026');
	});
});

describe('formatMonth', () => {
	it.each([
		['2026-12', 'December 2026'],
		['2027-01-31', 'January 2027'],
		['2026-02-01T00:00:00Z', 'February 2026']
	])('%j -> %j', (iso, want) => expect(formatMonth(iso)).toBe(want));
});

describe('formatUTC', () => {
	it('is the UTC day and time, labelled, whatever the offset', () => {
		expect(formatUTC('2026-12-06T14:05:09Z')).toBe('6 Dec 2026 14:05 UTC');
		expect(formatUTC('2026-12-07T01:05:00+02:00')).toBe('6 Dec 2026 23:05 UTC');
	});
	it('is empty for none', () => {
		expect(formatUTC(null)).toBe('');
		expect(formatUTC(undefined)).toBe('');
		expect(formatUTC('')).toBe('');
	});
});

describe('formatDay', () => {
	it.each([
		['2027-06-14', 'Monday 14 June 2027'],
		['2027-01-03T23:59:00Z', 'Sunday 3 January 2027']
	])('%s -> %s', (iso, want) => expect(formatDay(iso)).toBe(want));
});

describe('localDay', () => {
	afterEach(() => vi.useRealTimers());
	it.each([
		[new Date(2027, 0, 5, 23, 30), '2027-01-05'],
		[new Date(2027, 8, 30, 0, 10), '2027-09-30'],
		[new Date(2027, 11, 1), '2027-12-01']
	])('the local day of %s is %s', (d, want) => expect(localDay(d)).toBe(want));
	it('is now when given nothing', () => {
		vi.useFakeTimers();
		vi.setSystemTime(new Date(2031, 3, 9, 12));
		expect(localDay()).toBe('2031-04-09');
	});
});
