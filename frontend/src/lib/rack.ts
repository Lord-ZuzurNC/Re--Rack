// Rack contents as the rack page lists them (SPEC §7). The placement rules themselves
// are the server's; this only sorts what is already there.
import type { ReadonlyURLSearchParams } from '$app/state';
import type { Owned } from './ownership';
import type { PowerItem } from './power';
import { named } from './text';

export type Kind = 'server' | 'equipment' | 'power-supply';
export type Rail = 'front' | 'rear';
export type RackSlot = { u: number; rail: Rail };

/** A rack-face shortcut's selection, with the same defaults as a blank mount form. */
export function slotFromQuery(q: ReadonlyURLSearchParams): RackSlot {
	const u = Number(q.get('u'));
	return { u: u > 0.5 && u % 0.5 === 0 ? u : 1, rail: q.get('rail') === 'rear' ? 'rear' : 'front' };
}

/** A server, equipment or power-supply as the API returns it, with its project and tags. */
export interface Item extends PowerItem, Owned {
	parent_type: string;
	parent_id: number;
	u_position: number | null;
	size?: number; // server
	size_u?: number; // equipment, power-supply
	depth?: string; // server, equipment
	rail?: Rail | null; // server, equipment
	mount_mode?: string | null; // power-supply
	socket_type?: string; // power-supply
}

export interface Placed {
	kind: Kind;
	item: Item;
}

/** The power-socket and power-supply socket types (SPEC §2). */
export const SOCKET_TYPES = ['IEC 60320 C13', 'IEC 60320 C19', 'CEE 7/5 Type E+F', 'IEC 60309 32/30 3+E', 'IEC 60309 32/30 4+E'];

export const PATHS: Record<Kind, string> = {
	server: 'servers',
	equipment: 'equipment',
	'power-supply': 'power-supplies'
};

/** Height in U: a server's `size`, anything else's `size_u`. */
export const heightU = ({ kind, item }: Placed): number =>
	(kind === 'server' ? item.size : item.size_u) as number;

/**
 * The rails a placed item takes: a full-depth item both, a U-mounted power-supply the
 * rear one, anything else its own rail. None when it has no U position (a 0U
 * power-supply, or an item never placed).
 */
export function railsOf({ kind, item }: Placed): Rail[] {
	if (item.u_position === null) return [];
	if (kind === 'power-supply') return ['rear'];
	if (item.depth === 'full') return ['front', 'rear'];
	return [item.rail as Rail];
}

/**
 * A rack item's link, named for a screen reader: its whole name (the drawn one may be
 * clipped), its U, height and rails (`0U` off the grid), and its rack.
 */
export function itemLabel(p: Placed, rack: string): string {
	const rails = railsOf(p);
	const at = rails.length ? `U${p.item.u_position}, ${heightU(p)}U, ${rails.join(' and ')} rail${rails.length > 1 ? 's' : ''}` : '0U';
	return `${p.item.name}, ${at}, ${named('rack', rack)}`;
}

/** The rack's contents per rail, top position first, and those off the U grid. */
export function columns(contents: Placed[]): Record<Rail | 'off', Placed[]> {
	const top = [...contents].sort((a, b) => (b.item.u_position as number) - (a.item.u_position as number));
	return {
		front: top.filter((p) => railsOf(p).includes('front')),
		rear: top.filter((p) => railsOf(p).includes('rear')),
		off: contents.filter((p) => railsOf(p).length === 0)
	};
}

/**
 * The entries before and after `key` ("<kind>:<id>") once `list` reads top U first, those
 * with no U position last, by name: an object page's previous and next.
 */
export function neighbours<T extends { kind: string; item: { id: number; name: string; u_position?: number | null } }>(list: T[], key: string): { prev?: T; next?: T } {
	const u = (e: T) => e.item.u_position ?? -Infinity;
	const order = [...list].sort((a, b) => (u(a) === u(b) ? a.item.name.localeCompare(b.item.name, undefined, { numeric: true }) : u(b) - u(a)));
	const i = order.findIndex((e) => `${e.kind}:${e.item.id}` === key);
	return i < 0 ? {} : { prev: order[i - 1], next: order[i + 1] };
}

/** The stock-area to pre-select for a room: its only one, or none when it has 0 or 2+. */
export function defaultStockArea(areas: { id: number; parent_type: string; parent_id: number }[], roomId: number | undefined): number | null {
	const here = areas.filter((a) => a.parent_type === 'room' && a.parent_id === roomId);
	return here.length === 1 ? here[0].id : null;
}

/** What a form placing an item holds besides the name; `depth` is `full` or `half` (SPEC §7). */
export interface MountForm {
	size: number;
	depth: string;
	rail: string;
	outlets: number;
	socketType: string;
	mountMode: string;
	uPosition: number;
}

/**
 * Where a `kind` sits in a rack, as the API takes it: `f`'s U position and rail (none for
 * full depth) or a power-supply's mount mode (no U position at 0U). `null` is outside any
 * rack: every mount field unset.
 */
export function placeFields(kind: Kind, f: MountForm | null): Record<string, unknown> {
	if (kind === 'power-supply') return { mount_mode: f?.mountMode ?? null, u_position: !f || f.mountMode === '0u' ? null : f.uPosition };
	return { u_position: f?.uPosition ?? null, rail: !f || f.depth === 'full' ? null : f.rail };
}

/**
 * Editable hardware attributes. A mounted item's depth changes in place, with the rail that
 * goes with it (none at full depth); the page checks the clearance first, the server holds it.
 */
export function editMountFields(kind: Kind, f: MountForm, mounted: boolean): Record<string, unknown> {
	if (kind === 'power-supply') return { size_u: f.size, outlet_count: f.outlets, socket_type: f.socketType };
	return { [kind === 'server' ? 'size' : 'size_u']: f.size, depth: f.depth, ...(mounted && { rail: f.depth === 'full' ? null : f.rail }) };
}

/** A new object's hardware and placement fields. */
export function mountFields(kind: Kind, f: MountForm, mounted = true): Record<string, unknown> {
	// Stryker disable next-line BooleanLiteral: equivalent, placeFields sets the rail either way
	return { ...editMountFields(kind, f, false), ...placeFields(kind, mounted ? f : null) };
}

interface MountSlot {
	u: number;
	size: number;
	rails: readonly Rail[];
}

/** The first item that shares the proposed U interval and rail. */
export function slotBlocker({ u, size, rails }: MountSlot, contents: Placed[]): Placed | undefined {
	const end = u + size;
	return contents.find((p) => {
		const start = Number(p.item.u_position);
		return start < end && u < start + heightU(p) && railsOf(p).some((rail) => rails.includes(rail));
	});
}

/** Whether a candidate fits inside the grid without sharing a U interval on an occupied rail. */
export function fitsSlot(slot: MountSlot, height: number, contents: Placed[]): boolean {
	return slot.u >= 1 && slot.u + slot.size <= height + 1 && !slotBlocker(slot, contents);
}

/** Closest free half-U position on the given rails. Ties use the lower position. */
export function nearestSlot(slot: MountSlot, height: number, contents: Placed[]): number | undefined {
	let nearest: number | undefined;
	let distance = Infinity;
	for (let u = 1; u <= height + 1 - slot.size; u += 0.5) {
		const d = Math.abs(u - slot.u);
		if (d < distance && !slotBlocker({ ...slot, u }, contents)) {
			nearest = u;
			distance = d;
		}
	}
	return nearest;
}

/** A blank MountForm: 1U, half depth on the front rail, at U1. */
export const newMountForm = (): MountForm => ({ size: 1, depth: 'half', rail: 'front', outlets: 8, socketType: SOCKET_TYPES[0], mountMode: 'rack-u', uPosition: 1 });


/** The MountForm of an existing `p`, for editing it in place: its own values, a blank form's where it has none. */
export function mountFormOf(p: Placed): MountForm {
	const { item } = p;
	const blank = newMountForm();
	return {
		size: heightU(p),
		depth: item.depth ?? blank.depth,
		rail: item.rail ?? blank.rail,
		outlets: item.outlet_count ?? blank.outlets,
		socketType: item.socket_type ?? blank.socketType,
		mountMode: item.mount_mode ?? blank.mountMode,
		uPosition: item.u_position ?? blank.uPosition
	};
}
