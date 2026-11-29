// Rack contents as the rack page lists them (DESIGN §7). The placement rules themselves
// are the server's; this only sorts what is already there.

export type Kind = 'server' | 'equipment' | 'power-supply';
export type Rail = 'front' | 'rear';

/** A server, equipment or power-supply as the API returns it. */
export interface Item {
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
}

export interface Placed {
	kind: Kind;
	item: Item;
}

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
