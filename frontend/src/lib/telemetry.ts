// Owner telemetry on the rack page: the planned (wired) load beside the last measurement
// the server received for the rack (GET racks/{id}/power), checked here at the trust boundary.
import { ApiError } from './api';
import { rackPower, type PowerItem } from './power';

/** A measurement older than this is stale. */
export const STALE_AFTER_MS = 15 * 60 * 1000;

export interface Reading {
	watts: number;
	source: string;
	measured_at: string;
}

// Only what Date.parse lets through: an ISO date-time ("T") with an explicit Z or ±hh: offset.
// Date.parse rejects malformed digits and trailing text itself (see the tests).
const ISO = /^\d{4}-.*T.*(Z|[+-]\d\d:)/;

/**
 * The 200 body as a Reading (its three fields only), null for no reading yet. Anything else
 * throws: watts must be finite and non-negative, source a non-empty string, measured_at an
 * ISO timestamp with its offset that parses.
 */
export function parseReading(body: unknown): Reading | null {
	if (body === null) return null;
	const r = body as Partial<Record<keyof Reading, unknown>>;
	if (
		typeof body !== 'object' ||
		Array.isArray(body) ||
		typeof r.watts !== 'number' ||
		!(r.watts >= 0 && r.watts < Infinity) || // also false for NaN

		typeof r.source !== 'string' ||
		!r.source.trim() ||
		typeof r.measured_at !== 'string' ||
		!ISO.test(r.measured_at) ||
		Number.isNaN(Date.parse(r.measured_at))
	)
		throw new Error('malformed reading');
	return { watts: r.watts, source: r.source, measured_at: r.measured_at };
}

/** Older than STALE_AFTER_MS at `now` (ms); a timestamp that does not parse counts as stale. */
export const isStale = (measuredAt: string, now: number): boolean => !(now - Date.parse(measuredAt) <= STALE_AFTER_MS);

/**
 * The rack's planned load over its power-supplies: unavailable with none, partial when any
 * has loads it could not count (incomparable_loads), else complete. load_uncomputed only
 * means the supply's maximum is unknown; its load is still fully summed.
 */
export function planned(supplies: PowerItem[]): { state: 'unavailable' } | { state: 'partial' | 'complete'; load: number } {
	if (!supplies.length) return { state: 'unavailable' };
	const unknown = supplies.some((s) => !!s.incomparable_loads?.length);
	return { state: unknown ? 'partial' : 'complete', load: rackPower(supplies).load };
}

/** Why a reading could not be shown, in words: by HTTP status, network failure, or a malformed body. */
export function readingError(err: unknown): string {
	if (err instanceof ApiError) {
		if (err.status === 404) return 'This rack was not found.';
		if (err.status === 403) return 'You cannot see readings for this rack.';
		return `The server refused the reading (${err.status}).`;
	}
	if (err instanceof TypeError) return "Can't reach the Re::Rack server.";
	return 'The server sent a reading that could not be read.';
}
