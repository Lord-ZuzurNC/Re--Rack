import { describe, expect, it } from 'vitest';
import { ApiError } from './api';
import type { PowerItem } from './power';
import { isStale, parseReading, planned, readingError, STALE_AFTER_MS } from './telemetry';

const ok = { watts: 1234.5, source: 'pdu-a', measured_at: '2026-12-27T10:00:00Z' };
const bad = (body: unknown) => expect(() => parseReading(body), JSON.stringify(body) ?? String(body)).toThrow('malformed reading');

describe('parseReading', () => {
	it('keeps a valid reading, only its three fields', () => {
		expect(parseReading(ok)).toEqual(ok);
		expect(parseReading({ ...ok, extra: 'x', id: 7 })).toEqual(ok);
	});

	it('is null when no reading was received yet', () => {
		expect(parseReading(null)).toBeNull();
	});

	it('accepts zero watts, fractions of seconds and offsets', () => {
		expect(parseReading({ ...ok, watts: 0 })?.watts).toBe(0);
		for (const measured_at of ['2026-12-27T10:00:00.123Z', '2026-12-27T10:00:00.5Z', '2026-12-27T11:00:00+01:00', '2026-12-27T05:00:00-05:00', '2026-12-27T10:00Z'])
			expect(parseReading({ ...ok, measured_at })?.measured_at).toBe(measured_at);
	});

	it('rejects bodies that are not a reading object', () => {
		for (const body of [undefined, 0, 5, 'reading', true, [], [ok]]) bad(body);
		bad(Object.assign([], ok));
		bad(Object.assign(() => {}, ok));
	});

	it('rejects watts that are missing, of another type, negative or not finite', () => {
		bad({ source: ok.source, measured_at: ok.measured_at });
		for (const watts of ['12', null, NaN, Infinity, -Infinity, -1, -0.001, [1]]) bad({ ...ok, watts });
	});

	it('rejects a missing, empty or non-string source', () => {
		bad({ watts: ok.watts, measured_at: ok.measured_at });
		for (const source of ['', '   ', 12, null, ['pdu']]) bad({ ...ok, source });
	});

	it('rejects a measured_at that is missing or not an ISO timestamp with an offset', () => {
		bad({ watts: ok.watts, source: ok.source });
		bad({ ...ok, measured_at: { toString: () => ok.measured_at } });
		for (const measured_at of [
			'',
			1766829600000,
			null,
			'2026-12-27',
			'2026-12-27T10:00:00',
			'2026-12-27 10:00:00Z',
			'2026-12-27T10:00:00.Z',
			'2026-12-27T10:00:00+0100',
			'x2026-12-27T10:00:00Z',
			'2026-12-27T10:00:00Zx',
			// Date.parse accepts the expanded year; the rest pin that trailing text is rejected.
			'+012026-12-27T10:00:00Z',
			' 2026-12-27T10:00:00Z',
			'2026-12-27T10:00:00Z ',
			'2026-12-27T10:00:00Z (UTC)',
			'2026-12-27T10:00:00+01:00 GMT',
			'26-12-27T10:00:00Z',
			'2026-1-27T10:00:00Z',
			'2026-12-7T10:00:00Z',
			'2026-12-27T1:00:00Z',
			'2026-12-27T10:0:00Z',
			'2026-12-27T10:00:0Z',
			'2026-12-27T10:00:00+1:00',
			'2026-12-27T10:00:00+01:0',
			'aaaa-bb-ccTdd:ee:ffZ',
			'Dec 27 2026 10:00:00Z',
			'2026-13-01T00:00:00Z',
			'2026-12-27T25:00:00Z'
		])
			bad({ ...ok, measured_at });
	});
});

describe('isStale', () => {
	const t = '2026-12-27T10:00:00Z';
	const at = Date.parse(t);

	it('is fresh up to exactly 15 minutes and stale 1 ms later', () => {
		expect(STALE_AFTER_MS).toBe(900_000);
		expect(isStale(t, at)).toBe(false);
		expect(isStale(t, at + STALE_AFTER_MS - 1)).toBe(false);
		expect(isStale(t, at + STALE_AFTER_MS)).toBe(false);
		expect(isStale(t, at + STALE_AFTER_MS + 1)).toBe(true);
		expect(isStale(t, at + 86_400_000)).toBe(true);
	});

	it('counts a timestamp ahead of now as fresh', () => {
		expect(isStale(t, at - 60_000)).toBe(false);
	});

	it('counts a timestamp that does not parse, or a NaN now, as stale', () => {
		expect(isStale('not a date', at)).toBe(true);
		expect(isStale(t, NaN)).toBe(true);
	});
});

describe('planned', () => {
	const s = (id: number, extra: Partial<PowerItem> = {}): PowerItem => ({ id, name: `ps${id}`, load_watts: 100.1, load_uncomputed: '', incomparable_loads: [], ...extra });

	it('is unavailable without a power supply', () => {
		expect(planned([])).toEqual({ state: 'unavailable' });
	});

	it('is complete with the summed load of rackPower when every load is known', () => {
		expect(planned([s(1), s(2, { load_watts: 0.2 })])).toEqual({ state: 'complete', load: 100.3 });
		expect(planned([{ id: 3, name: 'bare' }])).toEqual({ state: 'complete', load: 0 });
	});

	it('stays complete when a supply only lacks a comparable maximum', () => {
		expect(planned([s(1), s(2, { load_uncomputed: 'no maximum draw' })])).toEqual({ state: 'complete', load: 200.2 });
	});

	it('is partial when any supply has incomparable loads', () => {
		expect(planned([s(1, { incomparable_loads: [{ kind: 'server', id: 9, name: 'web9' }] }), s(2)])).toEqual({ state: 'partial', load: 200.2 });
	});
});

describe('readingError', () => {
	it('names not found, forbidden and other HTTP refusals', () => {
		expect(readingError(new ApiError(404, 'not found'))).toBe('This rack was not found.');
		expect(readingError(new ApiError(403, 'forbidden'))).toBe('You cannot see readings for this rack.');
		expect(readingError(new ApiError(500, 'boom'))).toBe('The server refused the reading (500).');
		expect(readingError(new ApiError(401, 'unauthorized'))).toBe('The server refused the reading (401).');
	});

	it('names a network failure', () => {
		expect(readingError(new TypeError('Failed to fetch'))).toBe("Can't reach the Re::Rack server.");
	});

	it('names a malformed body: a non-JSON reply or a rejected payload', () => {
		const malformed = 'The server sent a reading that could not be read.';
		expect(readingError(new SyntaxError('Unexpected token'))).toBe(malformed);
		expect(() => parseReading({})).toThrow();
		try {
			parseReading({});
		} catch (err) {
			expect(readingError(err)).toBe(malformed);
		}
	});
});
