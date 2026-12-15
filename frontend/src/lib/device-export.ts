import { inScope, keyOf, type Entry, type Scope } from './scope';

export function selectRows<T extends { key: string }>(visible: T[], ticked: ReadonlySet<string>) {
	const picked = visible.filter((row) => ticked.has(row.key));
	return { picked, rows: picked.length ? picked : visible, hidden: ticked.size - picked.length };
}

export const exportColumns = <T extends string>(columns: readonly T[], rows: Partial<Record<T, string>>[]): T[] =>
	columns.filter((column) => !rows.length || column === 'name' || column === 'room' || column === 'building' || rows.some((row) => Boolean(row[column])));

export const inDeviceList = (entry: Entry, scope: Scope, allWithName: boolean): boolean =>
	allWithName ? scope.items.has(keyOf(entry)) : inScope(entry, scope);

/** The clicked row is visible. A filtered-out anchor starts a fresh range. */
export function selectionRange<T extends { key: string }>(rows: T[], anchor: string, clicked: string): T[] {
	const start = rows.findIndex(row => row.key === anchor);
	const end = rows.findIndex(row => row.key === clicked);
	if (start < 0) return [rows[end]];
	return rows.slice(Math.min(start, end), Math.max(start, end) + 1);
}
