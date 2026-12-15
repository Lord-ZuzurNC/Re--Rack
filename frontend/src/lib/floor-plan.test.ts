import { describe, expect, it } from 'vitest';
import { previewUnit, spaceLabel, floorFigures, floorSpaceRows } from './floor-plan';
import type { RackSpace } from './plan';
import { indexInventory, type Entry, type Scope } from './scope';

const spaces = [1, 2, 3].map((id) => ({ id, name: `RS${id}` }) as RackSpace);
const first = { kind: 'rack', item: { id: 21, height: 42, parent_type: 'rack-space', parent_id: 1 } } as Entry;
const second = { kind: 'rack', item: { id: 22, height: 18, parent_type: 'rack-space', parent_id: 2 } } as Entry;
const item = { kind: 'server', item: { id: 23, parent_type: 'rack', parent_id: 21, u_position: 1, size: 2.5, depth: 'full' } } as Entry;
const legacy = { kind: 'equipment', item: { id: 24, parent_type: 'rack-space', parent_id: 1 } } as Entry;
const index = indexInventory([legacy, first, second, item], {});
const scope: Scope = { racks: new Set([21]), items: new Set(['server:23']), free: new Map() };

describe('floor rack-spaces', () => {
	it('labels scope and exposes the total free capacity of each rack', () => {
		expect(floorSpaceRows(spaces, index, scope)).toEqual([
			{ space: spaces[0], rack: first, scope: 'In scope', freeU: 39.5 },
			{ space: spaces[1], rack: second, scope: 'Out of scope', freeU: 18 },
			{ space: spaces[2], rack: undefined, scope: 'Empty', freeU: 0 }
		]);
	});
	it('counts only the supplied floor, regardless of filter scope', () => {
		expect(floorFigures(floorSpaceRows(spaces.slice(0, 2), index, scope))).toBe('2 racks · 57.5U free');
		expect(floorFigures(floorSpaceRows([spaces[0], spaces[2]], index, scope))).toBe('1 rack · 39.5U free · 1 empty space');
		expect(floorFigures([])).toBe('0 racks · 0U free');
		expect(floorFigures([{ rack: null, freeU: 0 }, { rack: null, freeU: 0 }] as never)).toBe('0 racks · 0U free · 2 empty spaces');
	});
});

it('targets the highest occupied unit, including a rack occupied only at U1', () => {
	expect(previewUnit([item], 20)).toBe(1);
	expect(previewUnit([item, { ...item, item: { ...item.item, u_position: 17 } }], 20)).toBe(17);
	expect(previewUnit([first, item], 20)).toBe(1);
	expect(previewUnit([{ item: { u_position: 3.5 } }], 20)).toBe(4);
	expect(previewUnit([first], 20)).toBe(20);
	expect(previewUnit([], 7)).toBe(7);
});

it('expands only numbered RS labels', () => {
	expect(spaceLabel('RS 1')).toBe('Rack-space 1');
	expect(spaceLabel('RS12')).toBe('Rack-space 12');
	expect(spaceLabel('A RS 1')).toBe('A RS 1');
	expect(spaceLabel('RS 1a')).toBe('RS 1a');
	expect(spaceLabel('RS  1')).toBe('RS  1');
	expect(spaceLabel('RS 0')).toBe('Rack-space 0');
	expect(spaceLabel('RS 9')).toBe('Rack-space 9');
	expect(spaceLabel('RS A')).toBe('RS A');
	expect(spaceLabel('RS')).toBe('RS');
});
