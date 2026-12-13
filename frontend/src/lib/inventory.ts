// The home page's buildings table: what each building holds, counted from the plain lists
// (no endpoint of its own). Only a floor names its building; the rest reach it through
// their containers: room → floor, rack-space → room, stock-area → room or floor, and a
// placed rack → rack-space (a rack in a stock-area is not placed).

export interface Placed {
	parent_type: string;
	parent_id: number;
}
export interface Lists {
	floors: { id: number; building_id: number }[];
	rooms: { id: number; floor_id: number }[];
	stockAreas: Placed[];
	rackSpaces: { id: number; room_id: number }[];
	racks: (Placed & { free?: number; largest?: number })[]; // free: its free U, when known
}
export interface Counts {
	floors: number;
	rooms: number;
	stock: number;
	/** Racks placed in a rack-space, out of `spaces` rack-spaces. */
	racks: number;
	spaces: number;
	/** The free U of its placed racks, summed. */
	free: number;
	/** Racks contributing free U and the largest contiguous run among them. */
	freeRacks: number;
	largest: number;
}

/** The counts of one building, by id, over `d`. */
export function buildingCounts(d: Lists): (id: number) => Counts {
	const floor = new Map(d.floors.map((f) => [f.id, f.building_id]));
	const room = new Map(d.rooms.map((r) => [r.id, floor.get(r.floor_id)]));
	const space = new Map(d.rackSpaces.map((s) => [s.id, room.get(s.room_id)]));
	const via = new Map([
		['floor', floor],
		['room', room],
		['rack-space', space]
	]);
	const at = (p: Placed) => via.get(p.parent_type)?.get(p.parent_id);
	const owners = {
		floors: d.floors.map((f) => f.building_id),
		rooms: d.rooms.map((r) => room.get(r.id)),
		stock: d.stockAreas.map(at),
		racks: d.racks.map(at), // a stock-area is not in `via`: such a rack counts nowhere
		spaces: d.rackSpaces.map((s) => space.get(s.id))
	};
	return (id) => {
		const n = (list: (number | undefined)[]) => list.filter((b) => b === id).length;
		const available = d.racks.filter((r, i) => owners.racks[i] === id && (r.free ?? 0) > 0);
		const free = available.reduce((sum, r) => sum + (r.free ?? 0), 0);
		const largest = Math.max(0, ...available.map((r) => r.largest ?? 0));
		return { floors: n(owners.floors), rooms: n(owners.rooms), stock: n(owners.stock), racks: n(owners.racks), spaces: n(owners.spaces), free, freeRacks: available.length, largest };
	};
}

/** A sorted copy of `rows` on `key`: a count by its value, a name with its numbers in order (B2 before B10); `desc` the other way. */
export function sortBy<T>(rows: T[], key: keyof T, desc: boolean): T[] {
	const up = [...rows].sort((a, b) => {
		const [x, y] = [a[key], b[key]];
		return typeof x === 'number' ? x - (y as number) : String(x).localeCompare(String(y), undefined, { numeric: true });
	});
	return desc ? up.reverse() : up;
}
