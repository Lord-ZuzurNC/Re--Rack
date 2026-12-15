import type { RackSpace } from '#lib/plan';
import { contentsOf, freeU, inScope, type Entry, type Inventory, type Scope } from '#lib/scope';
import { plural } from '#lib/text';

export interface FloorSpaceRow {
	space: RackSpace;
	rack: Entry | undefined;
	scope: 'In scope' | 'Out of scope' | 'Empty';
	freeU: number;
}

export function floorSpaceRows(spaces: RackSpace[], index: Inventory['index'], scope: Scope): FloorSpaceRow[] {
	return spaces.map((space) => {
		const rack = index.byParent.get(`rack-space:${space.id}`)?.find((entry) => entry.kind === 'rack');
		return {
			space,
			rack,
			scope: rack ? (inScope(rack, scope) ? 'In scope' : 'Out of scope') : 'Empty',
			freeU: rack ? freeU(rack.item.height as number, contentsOf(index, rack.item.id)) : 0
		};
	});
}

/** Physical capacity is independent of the current filter. */
export function floorFigures(rows: FloorSpaceRow[]): string {
	const racks = rows.filter((row) => row.rack).length;
	const free = rows.reduce((total, row) => total + row.freeU, 0);
	const empty = rows.length - racks;
	return `${plural(racks, 'rack')} · ${free}U free${empty ? ` · ${plural(empty, 'empty space')}` : ''}`;
}

/** Faces read downwards, with U1 at the bottom. */
export function previewUnit(contents: { item: { u_position?: number | null } }[], fallback: number): number {
	return Math.ceil(Math.max(0, ...contents.map(({ item }) => item.u_position ?? 0)) || fallback);
}

export const spaceLabel = (name: string) => name.replace(/^RS ?([0-9]+)$/, 'Rack-space $1');
