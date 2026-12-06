// Power model of DESIGN §8 as the rack and building pages need it: the server computes
// every stored warning; this converts units the same way to preview a cable before it is
// plugged, and says up front which providers a consumer may still be plugged into.

/** Units of a power_usage or maximum_draw, as models.PowerUnits. */
export const POWER_UNITS = ['W', 'kW', 'VA', 'kVA', 'A', 'V'] as const;
export type Unit = (typeof POWER_UNITS)[number];
export interface Power {
	value: number;
	unit: Unit;
}

/**
 * Fixed mains voltage of every A -> W conversion, as models.Mains: 230 V single-phase,
 * never a setting. VA/kVA count as W/kW; V alone does not convert (no current).
 */
export const MAINS = 230;
const TO_WATTS: Partial<Record<Unit, number>> = { W: 1, kW: 1000, VA: 1, kVA: 1000, A: MAINS };

/** Whole milliwatts, so decimal inputs sum and compare exactly, as on the server. */
const mw = (watts: number): number => Math.round(watts * 1000);

/** `p` in watts, rounded to the milliwatt; null for a unit that does not convert (V). */
export function watts(p: Power): number | null {
	const f = TO_WATTS[p.unit];
	return f === undefined ? null : mw(p.value * f) / 1000;
}

/** The read-only load the API returns on a power-supply. */
export interface Load {
	power_alert: boolean;
	load_watts: number;
	maximum_watts: number | null;
	load_uncomputed: string;
	incomparable_loads: { kind: string; id: number; name: string }[];
}

/** Anything with a power input: an object (server, equipment, non-rack-equipment) or a power-supply. */
export interface PowerItem extends Partial<Load> {
	id: number;
	name: string;
	power_mode?: string;
	power_usage?: Power | null; // objects
	maximum_draw?: Power | null; // power-supply; the Load fields are its read-only load
	outlet_count?: number; // power-supply
}

export type ProviderKind = 'power-supply' | 'power-socket';
export interface Cable {
	id: number;
	consumer_kind: string;
	consumer_id: number;
	provider_kind: ProviderKind;
	provider_id: number;
}

/** What a consumer of `kind` may draw from: a power-supply only from a socket, an object from either. */
export const providers = (kind: string): ProviderKind[] => (kind === 'power-supply' ? ['power-socket'] : ['power-supply', 'power-socket']);

/** Cables landing on provider (`kind`, `id`): a power-supply's used outlets, a socket's shared count. */
export const pluggedInto = (cables: Cable[], kind: ProviderKind, id: number): number =>
	cables.filter((c) => c.provider_kind === kind && c.provider_id === id).length;

/** A power-supply's outlets are all taken by object cables (its own upstream cable is no outlet). */
export const outletsFull = (cables: Cable[], s: PowerItem): boolean => pluggedInto(cables, 'power-supply', s.id) >= (s.outlet_count ?? 0);

interface Held {
	id: number;
	parent_type?: string;
	parent_id?: number;
}
/** A rack-space whose rack holds a power-supply cabled to a socket: one yellow line on the plan. */
export interface PowerLink {
	rackSpace: number;
	socket: number;
}
/**
 * Every complete rack-space -> rack -> power-supply -> power-socket chain, once per pair:
 * the power-supply sits in the rack (0U or rack-u), the rack in the rack-space, and the
 * power-supply's own cable lands on the socket. A link missing anywhere gives nothing.
 */
export function powerLinks(racks: readonly Held[], supplies: readonly Held[], cables: readonly Cable[]): PowerLink[] {
	const seen = new Map<string, PowerLink>();
	for (const c of cables) {
		if (c.consumer_kind !== 'power-supply' || c.provider_kind !== 'power-socket') continue;
		const s = supplies.find((x) => x.id === c.consumer_id && x.parent_type === 'rack');
		const r = s && racks.find((x) => x.id === s.parent_id && x.parent_type === 'rack-space');
		if (r) seen.set(`${r.parent_id}:${c.provider_id}`, { rackSpace: r.parent_id!, socket: c.provider_id });
	}
	return [...seen.values()];
}

/** What a power-supply's load becomes once a load declaring `usage` is cabled to it. */
export interface Preview {
	watts: number;
	/** Strictly over maximum_watts; false when none is computed. */
	alert: boolean;
	/** Why the new load adds nothing, '' when it is counted. */
	skipped: '' | 'no power_usage' | 'in V';
}

export function preview(l: Load, usage: Power | null | undefined): Preview {
	const add = usage ? watts(usage) : null;
	const total = (mw(l.load_watts) + mw(add ?? 0)) / 1000;
	return {
		watts: total,
		alert: l.maximum_watts !== null && total > l.maximum_watts,
		skipped: !usage ? 'no power_usage' : add === null ? 'in V' : ''
	};
}

/** Cables a consumer takes as `mode` allows: 2 when redundant, else 1. */
export const maxCables = (mode: string | undefined): number => (mode === 'redundant' ? 2 : 1);

/** `p` as "2 A (460 W)", or as is when it does not convert. */
export function label(p: Power): string {
	const w = watts(p);
	return p.unit === 'W' || w === null ? `${p.value} ${p.unit}` : `${p.value} ${p.unit} (${w} W)`;
}

/**
 * The power fields of a new item: its power_mode, and its declared power (maximum_draw on
 * a power-supply, power_usage otherwise), null when no positive value is given.
 */
export function powerFields(kind: string, mode: string, value: number | null | undefined, unit: Unit): Record<string, unknown> {
	return { power_mode: mode, [kind === 'power-supply' ? 'maximum_draw' : 'power_usage']: value ? { value, unit } : null };
}
