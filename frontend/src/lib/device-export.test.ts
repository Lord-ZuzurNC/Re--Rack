import { expect, test } from 'vitest';
import { selectionRange, exportColumns, inDeviceList, selectRows } from './device-export';
import { toCsv, type Column, type Entry, type Scope, type Row } from './scope';

test('exports all visible rows when no visible ticks exist and counts hidden ticks separately', () => {
	const rows = [{ key: 'rack:1' }, { key: 'server:2' }];
	expect(selectRows(rows, new Set())).toEqual({ picked: [], rows, hidden: 0 });
	expect(selectRows(rows, new Set(['rack:3']))).toEqual({ picked: [], rows, hidden: 1 });
	expect(selectRows(rows, new Set(['server:2', 'rack:3']))).toEqual({ picked: [rows[1]], rows: [rows[1]], hidden: 1 });
});

test('keeps location columns in an export even when blank', () => {
	expect(exportColumns(['name', 'room', 'building', 'rack'], [{ name: 'R', room: '', building: '', rack: '' }])).toEqual(['name', 'room', 'building']);
	expect(exportColumns(['name', 'rack'], [{ name: 'D', rack: 'R' }])).toEqual(['name', 'rack']);
	expect(exportColumns(['name', 'rack'], [{ name: 'D' }])).toEqual(['name']);
	expect(exportColumns(['name', 'rack'], [{ name: 'D', rack: 'R' }, { name: 'E', rack: '' }])).toEqual(['name', 'rack']);
});

test('a name search on All never inherits the match from rack contents', () => {
	const rack = { kind: 'rack', item: { id: 1 } } as Entry;
	const item = { kind: 'server', item: { id: 2 } } as Entry;
	const scope: Scope = { items: new Set(['server:2']), racks: new Set([1]), free: new Map() };
	expect(inDeviceList(rack, scope, true)).toBe(false);
	expect(inDeviceList(item, scope, true)).toBe(true);
	expect(inDeviceList(rack, scope, false)).toBe(true);
});

test('empty scope has no exportable rows and keeps the full header', () => {
	expect(selectRows([], new Set(['rack:2']))).toEqual({ picked: [], rows: [], hidden: 1 });
	expect(exportColumns(['name', 'rack'], [])).toEqual(['name', 'rack']);
	expect(exportColumns(['name', 'rack'], [{ name: '' }])).toEqual(['name']);
});

test('selection follows displayed order in either direction and ignores a hidden anchor', () => {
	const rows = ['z', 'a', 'c', 'b'].map(key => ({ key }));
	expect(selectionRange(rows, 'a', 'b')).toEqual(rows.slice(1));
	expect(selectionRange(rows, 'c', 'z')).toEqual(rows.slice(0, 3));
	expect(selectionRange(rows, 'hidden', 'c')).toEqual([rows[2]]);
	expect(selectionRange(rows, 'z', 'c')).toEqual(rows.slice(0, 3));
	expect(selectionRange(rows, 'z', 'z')).toEqual([rows[0]]);
});

test('CSV uses the visible fallback and keeps the header without matches', () => {
	const ticks = new Set(['rack:8']);
	const csv = (visible: Row[]) => {
		const { rows } = selectRows(visible, ticks);
		return toCsv(rows, exportColumns(['name', 'room'], rows), { name: 'Name', room: 'Room' } as Record<Column, string>);
	};
	expect(csv([{ key: 'rack:1', name: 'A', room: 'North' } as Row]).trim()).toBe('Name,Room\r\nA,North');
	expect(csv([]).trim()).toBe('Name,Room');
});
