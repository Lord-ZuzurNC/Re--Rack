// Capacity planning (SPEC §9 "Delay and alternatives", §10 "Capacity search"): read-only
// advice computed from what the API already returned. Nothing here writes, and approval
// still checks live occupancy on the server. The rule throughout: an unknown is never free.
import { formatDate, utcDay } from './dates';
import { rackPower, watts } from './power';
import { heightU, type Placed, type Rail } from './rack';
import { clash, railsOfItem, type Request } from './requests';
import { freeRuns, SHAPES, type Run, type Scope, type Slot } from './scope';

const DAY = 86_400_000;
const RAILS: readonly unknown[] = ['front', 'rear'];
const positive = (n: unknown): n is number => Number.isFinite(n) && (n as number) > 0;

/** Whole UTC days, both inclusive; '' is open: no start is from now, no end is for good (SPEC §9). */
export interface Period {
	from: string;
	to: string;
}
type Window = Pick<Request, 'reservation_from' | 'reservation_to'>;

/** A request's or item's window as its days. */
export const periodOf = (w: Window): Period => ({ from: (w.reservation_from ?? '').slice(0, 10), to: (w.reservation_to ?? '').slice(0, 10) });

/** Whether a window and a period share at least one day: the same day meets, the day after does not. An empty period start is today (UTC). */
export function meets(w: Window, p: Period): boolean {
	const own = periodOf(w);
	return own.from <= (p.to || '~') && (p.from || utcDay()) <= (own.to || '~');
}

/**
 * Why a rack's free space cannot be trusted, '' reasons when it can: no height, or a mounted
 * item with no U position (a 0U power-supply is on the frame and takes none), no height or,
 * at half depth, no known rail.
 */
export function unknownSpace(height: unknown, contents: Placed[]): string[] {
	const out = positive(height) ? [] : ['rack height'];
	for (const p of contents) {
		const { item } = p;
		if (p.kind === 'power-supply' && item.mount_mode === '0u' && item.u_position == null) continue;
		if (!Number.isFinite(item.u_position)) out.push(`${item.name}: no position`);
		else if (!positive(heightU(p))) out.push(`${item.name}: no height`);
		else if (p.kind !== 'power-supply' && item.depth !== 'full' && !RAILS.includes(item.rail)) out.push(`${item.name}: unknown rail`);
	}
	return out;
}

/**
 * The slots pending and approved rack-position requests hold in `rackId` during `period`
 * (a rejected one holds nothing). A slot whose rail is unknown holds both. A request whose
 * position or height is missing is an unknown; a 0U power-supply holds no U. No period, no hold.
 */
export function holds(requests: Request[], rackId: number, period: Period | null): { slots: Slot[]; unknown: string[] } {
	const slots: Slot[] = [];
	const unknown: string[] = [];
	for (const r of requests) {
		if (!period || r.status === 'rejected' || r.type !== 'rack-position' || r.rack_id !== rackId || !meets(r, period)) continue;
		const item = r.item;
		if (r.item_kind === 'power-supply' && item && item.u_position == null) continue;
		const size = item?.size ?? item?.size_u;
		if (!item || !Number.isFinite(item.u_position) || !positive(size)) {
			unknown.push(`request #${r.id}: no position`);
			continue;
		}
		const rails = railsOfItem(r.item_kind, item);
		slots.push({ u: item.u_position as number, size, ...(RAILS.includes(rails[0]) && { rails }) });
	}
	return { slots, unknown };
}

/**
 * A rack's free runs: no mounted item, whatever its own window (an expired reservation
 * still sits there), and with a `period`, no request holding it then. Without a rail a
 * half-U is free only on both. Any unknown leaves no run at all.
 */
export function freeIn(rack: { id: number; height?: number }, contents: Placed[], requests: Request[], period: Period | null, rail?: Rail): { runs: Run[]; unknown: string[] } {
	const held = holds(requests, rack.id, period);
	const unknown = [...unknownSpace(rack.height, contents), ...held.unknown];
	return { unknown, runs: unknown.length ? [] : freeRuns(rack.height as number, contents, held.slots, rail, true) };
}

/**
 * A rack's remaining power in W (SPEC §8 conversion, summed in milliwatts): the maximum draw
 * of its power-supplies minus the larger of the declared usage of everything else mounted in
 * it and the load the server measured on those power-supplies through their cables (power.ts
 * `rackPower`, which also counts other racks' and redundant feeds). The larger, not the sum:
 * a mounted item cabled to them is in both. Null, unknown, when no power-supply declares a
 * maximum or any declared value does not convert (V), or when a power-supply's wired load left
 * out a consumer in V (`incomparable_loads`, wherever that consumer sits). An item declaring
 * nothing adds nothing, as in §8.
 */
export function headroom(contents: Placed[]): number | null {
	let budget: number | null = null;
	let load = 0;
	for (const { kind, item } of contents) {
		if (item.incomparable_loads?.length) return null;
		const declared = kind === 'power-supply' ? item.maximum_draw : item.power_usage;
		if (!declared) continue;
		const w = watts(declared);
		if (!Number.isFinite(w)) return null;
		if (kind === 'power-supply') budget = (budget ?? 0) + Math.round((w as number) * 1000);
		else load += Math.round((w as number) * 1000);
	}
	const wired = Math.round(rackPower(contents.filter((p) => p.kind === 'power-supply').map((p) => p.item)).load * 1000);
	return budget === null ? null : (budget - Math.max(load, wired)) / 1000;
}

/** The capacity search of the shared filter: a period and a power headroom in W. */
export interface Capacity extends Period {
	budget: number | null;
}
const KEYS = { from: 'period_from', to: 'period_to', budget: 'budget' } as const;

/** Read from the URL or the filter form. A malformed or impossible day (2027-02-30) is none; an end before its start is dropped (open, the careful side). */
export function readCapacity(q: { get(key: string): unknown }): Capacity {
	const day = (key: string) => {
		const v = String(q.get(key));
		const t = Date.parse(v);
		// Only a YYYY-MM-DD day survives the round trip: a rolled-over date, a time or another format does not.
		return Number.isFinite(t) && utcDay(new Date(t)) === v ? v : '';
	};
	const from = day(KEYS.from);
	const to = day(KEYS.to);
	const budget = Number(q.get(KEYS.budget) || NaN);
	return { from, to: to < from ? '' : to, budget: positive(budget) ? budget : null };
}

/** `q` with `c` written in, empty fields dropped. */
export function withCapacity(q: URLSearchParams, c: Capacity): URLSearchParams {
	for (const field of ['from', 'to', 'budget'] as const) {
		const v = c[field];
		if (v === '' || v === null) q.delete(KEYS[field]);
		else q.set(KEYS[field], String(v));
	}
	return q;
}

/**
 * The form's fields with a settled end before its start swapped (SPEC §10), so neither bound
 * is lost. While typing, `kept` (the URL) gives the period instead: an inverted pair is not
 * applied, nor swapped under the reader's cursor, until the change is settled.
 */
export function orderPeriod(fields: URLSearchParams, kept?: { get(key: string): string | null }): URLSearchParams {
	const [from, to] = [fields.get(KEYS.from), fields.get(KEYS.to)];
	if (!from || !to || to >= from) return fields;
	const [a, b] = kept ? [kept.get(KEYS.from) ?? '', kept.get(KEYS.to) ?? ''] : [to, from];
	fields.set(KEYS.from, a);
	fields.set(KEYS.to, b);
	return fields;
}

export const capacityActive = (c: Capacity): boolean => !!(c.from || c.to) || c.budget !== null;

/** The search's chips, as scope.ts `chips`. */
export function capacityChips(c: Capacity): { key: string; label: string }[] {
	return [
		{ key: KEYS.from, label: `Free from ${formatDate(c.from)}`, on: !!c.from },
		{ key: KEYS.to, label: `Free until ${formatDate(c.to)}`, on: !!c.to },
		{ key: KEYS.budget, label: `Power headroom ≥ ${c.budget} W`, on: c.budget !== null }
	].filter((chip) => chip.on).map(({ key, label }) => ({ key, label }));
}

export interface Fit {
	run: number; // the largest run free in the period, in U
	headroom: number | null;
	unknown: string[];
}

/**
 * One rack against the search: unknown power only counts when a headroom is asked for. With no
 * day set the period is still from now for good (SPEC §10), so a headroom alone keeps the holds.
 */
export function rackFit(rack: { id: number; height?: number }, contents: Placed[], requests: Request[], c: Capacity): Fit {
	const space = freeIn(rack, contents, requests, c);
	const room = headroom(contents);
	return {
		run: Math.max(0, ...space.runs.map((run) => run.size)),
		headroom: room,
		unknown: [...space.unknown, ...(c.budget !== null && room === null ? ['power budget'] : [])]
	};
}

/**
 * `s` narrowed to the racks that pass the filter themselves and fit: a run of `minimum` U
 * (half a U when none is asked) and the headroom. Racks with an unknown are named apart,
 * never among the fits.
 */
export function capacityScope(s: Scope, fits: Map<number, Fit>, c: Capacity, minimum: number | null): { scope: Scope; unknown: number[] } {
	const racks: number[] = [];
	const unknown: number[] = [];
	for (const [id, fit] of fits) {
		if (!s.items.has(`rack:${id}`)) continue;
		if (fit.unknown.length) unknown.push(id);
		else if (fit.run >= (minimum ?? 0.5) && (c.budget === null || (fit.headroom as number) >= c.budget)) racks.push(id);
	}
	return {
		scope: { items: new Set(racks.map((id) => `rack:${id}`)), racks: new Set(racks), free: new Map([...fits].map(([id, fit]) => [id, fit.run])) },
		unknown
	};
}

/** An ISO day or timestamp `days` later, its time part kept as written so it still compares as text. */
export const shiftDay = (iso: string | null, days: number): string | null =>
	iso ? utcDay(new Date(Date.parse(iso.slice(0, 10)) + days * DAY)) + iso.slice(10) : null;

/** `r` with its window moved `days` later; an open end stays open. */
export const delayed = <T extends Window>(r: T, days = 7): T => ({ ...r, reservation_from: shiftDay(r.reservation_from, days), reservation_to: shiftDay(r.reservation_to, days) });

/**
 * The conflicts a delay adds: pending or approved requests that clash (requests.ts `clash`,
 * the server's ConflictsWith) with the delayed window and did not with the filed one.
 */
export function newConflicts(r: Request, list: Request[], days = 7): Request[] {
	const later = delayed(r, days);
	return list.filter((o) => o.id !== r.id && o.status !== 'rejected' && clash(later, o) && !clash(r, o));
}

export interface Alternatives {
	fits: { rack: number; name: string; from: number; to: number; free: number }[]; // the lowest fit of each run, as formatURange takes it
	unknown: { rack: number; name: string; why: string[] }[];
}

/**
 * Where else a rack-position request would fit during `period`: per rack of `racks`, each
 * free run on its rails at least its height, with `needW` of headroom when asked. Its own
 * filed slot always counts as held, so every answer is another place. A 2-posts rack takes
 * the front rail only. Racks with an unknown are listed apart.
 */
export function alternatives(r: Request, racks: { id: number; name: string; height?: number; shape?: string }[], contents: Placed[], requests: Request[], period: Period, needW: number | null): Alternatives {
	const out: Alternatives = { fits: [], unknown: [] };
	const item = r.item;
	const size = item?.size ?? item?.size_u;
	if (r.type !== 'rack-position' || !item || !Number.isFinite(item.u_position) || !positive(size)) return out;
	const rails = railsOfItem(r.item_kind, item);
	const rail = rails.length === 1 && RAILS.includes(rails[0]) ? (rails[0] as Rail) : undefined;
	// Stryker disable next-line StringLiteral: equivalent, holds() only tells 'rejected' apart from any other status
	const held: Request[] = [...requests.filter((o) => o.id !== r.id), { ...r, status: 'pending', reservation_from: null, reservation_to: null }];
	for (const rack of racks) {
		if (rack.shape === '2-posts' && rail !== 'front') continue;
		const inside = contents.filter((p) => p.item.parent_type === 'rack' && p.item.parent_id === rack.id);
		const space = freeIn(rack, inside, held, period, rail);
		const room = headroom(inside);
		const why = [...(SHAPES.includes(rack.shape as string) ? [] : ['rack shape']), ...space.unknown, ...(needW !== null && room === null ? ['power budget'] : [])];
		if (why.length) {
			out.unknown.push({ rack: rack.id, name: rack.name, why });
			continue;
		}
		if (needW !== null && (room as number) < needW) continue;
		for (const run of space.runs) {
			if (run.size >= size) out.fits.push({ rack: rack.id, name: rack.name, from: run.from, to: Math.max(run.from, Math.floor(run.from + size - 0.5)), free: run.size });
		}
	}
	return out;
}
