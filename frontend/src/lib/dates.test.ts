import { afterEach, describe, expect, it, vi } from 'vitest';
import { daysUntil, formatDate, formatDay, formatRange, formatUTC, formatMonth, utcDay } from './dates';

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

describe('utcDay', () => {
	afterEach(() => vi.useRealTimers());
	it.each([
		['2027-01-05T23:30:00-05:00', '2027-01-06'], // still the 5th in New York, already the 6th in UTC
		['2027-09-30T00:10:00+02:00', '2027-09-29'],
		['2027-12-01T00:00:00Z', '2027-12-01'],
		['2027-12-31T23:59:59Z', '2027-12-31']
	])('the UTC day of %s is %s', (iso, want) => expect(utcDay(new Date(iso))).toBe(want));
	it('is now when given nothing', () => {
		vi.useFakeTimers();
		vi.setSystemTime(new Date('2031-04-09T23:30:00Z'));
		expect(utcDay()).toBe('2031-04-09');
	});
});

describe('formatRange', () => {
	it.each([
		['2026-12-13T00:00:00Z', '2026-12-17T00:00:00Z', '13–17 Dec 2026'],
		['2026-11-28', '2026-12-03', '28 Nov – 3 Dec 2026'],
		['2026-12-30', '2027-01-02', '30 Dec 2026 – 2 Jan 2027'],
		['2026-12-13', '2027-12-17', '13 Dec 2026 – 17 Dec 2027'], // the same month, another year
		['2026-12-13T08:00:00Z', '2026-12-13T18:00:00Z', '13 Dec 2026']
	])('%s to %s is %s', (from, to, want) => expect(formatRange(from, to)).toBe(want));
});

describe('daysUntil', () => {
	it('counts whole days from today to a day or timestamp', () => {
		expect(daysUntil('2026-12-22T13:00:00Z', '2026-12-14')).toBe(8); // its day, whatever the hour
		expect(daysUntil('2026-12-14', '2026-12-14')).toBe(0);
		expect(daysUntil('2026-12-13', '2026-12-14')).toBe(-1);
	});
});
