import { inScope, keyOf, type Entry, type Scope } from './scope';

export function selectRows<T extends { key: string }>(visible: T[], ticked: ReadonlySet<string>) {
	const picked = visible.filter((row) => ticked.has(row.key));
	return { picked, rows: picked.length ? picked : visible, hidden: ticked.size - picked.length };
}

export const exportColumns = <T extends string>(columns: readonly T[], rows: Partial<Record<T, string>>[]): T[] =>
	columns.filter((column) => column === 'room' || column === 'building' || rows.some((row) => Boolean(row[column])));

export const inDeviceList = (entry: Entry, scope: Scope, allWithName: boolean): boolean =>
	allWithName ? scope.items.has(keyOf(entry)) : inScope(entry, scope);
