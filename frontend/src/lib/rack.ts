// Rack contents as the rack page lists them (DESIGN §7). The placement rules themselves
// are the server's; this only sorts what is already there.
import type { Load, Power } from './power';

export type Kind = 'server' | 'equipment' | 'power-supply';
export type Rail = 'front' | 'rear';

/** A server, equipment or power-supply as the API returns it. */
export interface Item extends Partial<Load> {
	id: number;
	name: string;
	parent_type: string;
	parent_id: number;
	u_position: number | null;
	size?: number; // server
	size_u?: number; // equipment, power-supply
	depth?: string; // server, equipment
	rail?: Rail | null; // server, equipment
	mount_mode?: string | null; // power-supply
	power_mode?: string;
	power_usage?: Power | null; // server, equipment
	maximum_draw?: Power | null; // power-supply; the Load fields are its read-only load
}

export interface Placed {
	kind: Kind;
	item: Item;
}

/** The power-socket and power-supply socket types (DESIGN §2). */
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
 * The rails a placed item takes: a front-to-rear item both, a U-mounted power-supply the
 * rear one, anything else its own rail. None when it has no U position (a 0U
 * power-supply, or an item never placed).
 */
export function railsOf({ kind, item }: Placed): Rail[] {
	if (item.u_position === null) return [];
	if (kind === 'power-supply') return ['rear'];
	if (item.depth === 'front-to-rear') return ['front', 'rear'];
	return [item.rail as Rail];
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

/** The stock-area to pre-select for a room: its only one, or none when it has 0 or 2+. */
export function defaultStockArea(areas: { id: number; room_id: number }[], roomId: number | undefined): number | null {
	const here = areas.filter((a) => a.room_id === roomId);
	return here.length === 1 ? here[0].id : null;
}

/** What the "place an item" form holds besides the name. */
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
 * The API fields of a new `kind` mounted in a rack, name and parent aside. The server
 * clears what the mount makes meaningless; this only leaves out what it would refuse as
 * unknown, or as unset (a front-to-rear rail, a 0U position).
 */
export function mountFields(kind: Kind, f: MountForm): Record<string, unknown> {
	if (kind === 'power-supply')
		return { size_u: f.size, outlet_count: f.outlets, socket_type: f.socketType, mount_mode: f.mountMode, u_position: f.mountMode === '0u' ? null : f.uPosition };
	return { [kind === 'server' ? 'size' : 'size_u']: f.size, depth: f.depth, u_position: f.uPosition, rail: f.depth === 'front-to-rear' ? null : f.rail };
}
