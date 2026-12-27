// Field check on the rack page: a label linking to the rack, and a read-only comparison of the
// asset IDs seen on site with the `asset-<id>` tags of what the plan mounts there. Nothing here
// writes to the server: the report is a text file the technician hands to support.
import { TAG_MAX } from './tag-edit';

export const ASSET_PREFIX = 'asset-';
/** Pasted lines read at most; the rest are counted as ignored. */
export const LINES_MAX = 500;
/** The textarea caps: a pasted list and a note. */
export const LIST_CHARS_MAX = 20_000;
export const NOTE_MAX = 2_000;

export interface FieldItem {
	kind: string;
	item: { name: string; u_position: number | null; tags?: string[]; parent_type: string; parent_id: number };
}
export interface Expected { id: string; item: FieldItem }
export interface Reconciliation {
	matched: Expected[];
	missing: Expected[];
	unexpected: string[];
	duplicates: { id: string; where: 'list' | 'plan'; count: number }[];
	errors: { line: number; text: string; reason: string }[];
	unidentified: FieldItem[];
	ignored: number;
}

/** The rack's page on this origin, path and query fixed: no token, session or other query in it. */
export const rackLink = (origin: string, id: number): string => new URL(`/rack/?id=${id}`, origin).href;

/** The asset IDs an item's tags carry: each `asset-<id>` tag, prefix in any case. */
export const assetIds = (tags?: readonly string[]): string[] =>
	tags?.filter((tag) => tag.length > ASSET_PREFIX.length && tag.slice(0, ASSET_PREFIX.length).toLowerCase() === ASSET_PREFIX).map((tag) => tag.slice(ASSET_PREFIX.length)) ?? [];

/** Why a pasted ID could not be the tail of an `asset-` tag (tag rules, SPEC §4), '' when it can. */
export function idError(id: string): string {
	if (/[\s,]/.test(id)) return 'one ID per line, no space or comma';
	if (id.includes('::')) return 'no “::” in an ID';
	if (Array.from(ASSET_PREFIX + id).length > TAG_MAX) return `longer than ${TAG_MAX - ASSET_PREFIX.length} characters`;
	return '';
}

/**
 * Compares the IDs pasted one per line with the asset tags of the items mounted in rack `rackId`.
 * Items placed elsewhere are dropped, so another rack's contents never enter the result.
 * IDs compare whatever their case, as tag names do.
 */
export function reconcile(rackId: number, contents: readonly FieldItem[], pasted: string): Reconciliation {
	const here = contents.filter(({ item }) => item.parent_type === 'rack' && item.parent_id === rackId);
	const expected = here.flatMap((p) => assetIds(p.item.tags).map((id) => ({ id, item: p })));
	const lines = pasted.split('\n');
	const seen = new Map<string, { id: string; count: number }>();
	const errors: Reconciliation['errors'] = [];
	lines.slice(0, LINES_MAX).forEach((raw, i) => {
		const text = raw.trim();
		if (!text) return;
		const reason = idError(text);
		if (reason) return void errors.push({ line: i + 1, text, reason });
		const entry = seen.get(text.toLowerCase()) ?? { id: text, count: 0 };
		entry.count++;
		seen.set(text.toLowerCase(), entry);
	});
	const planned = new Map<string, number>();
	for (const { id } of expected) planned.set(id.toLowerCase(), (planned.get(id.toLowerCase()) ?? 0) + 1);
	return {
		matched: expected.filter(({ id }) => seen.has(id.toLowerCase())),
		missing: expected.filter(({ id }) => !seen.has(id.toLowerCase())),
		unexpected: [...seen].filter(([key]) => !planned.has(key)).map(([, { id }]) => id),
		duplicates: [
			...[...seen.values()].filter(({ count }) => count > 1).map(({ id, count }) => ({ id, where: 'list' as const, count })),
			...[...planned].filter(([, count]) => count > 1).map(([key, count]) => ({ id: expected.find(({ id }) => id.toLowerCase() === key)!.id, where: 'plan' as const, count }))
		],
		errors,
		unidentified: here.filter((p) => !assetIds(p.item.tags).length),
		ignored: lines.slice(LINES_MAX).filter((line) => line.trim()).length
	};
}

const at = ({ kind, item }: FieldItem) => `${item.name} (${kind}, ${item.u_position === null ? 'no U' : `U${item.u_position}`})`;

/** The text file for support: the rack, where and when, the technician's note, the comparison. */
export function fieldReport(r: { rack: { id: number; name: string }; where: string; link: string; at: Date; note: string; result: Reconciliation | null }): string {
	const section = (title: string, rows: string[]) => (rows.length ? [`${title} (${rows.length})`, ...rows.map((row) => `- ${row}`)] : []);
	const res = r.result;
	return [
		'Re::Rack field report',
		`Rack: ${r.rack.name} (#${r.rack.id})`,
		`Location: ${r.where}`,
		`Link: ${r.link}`,
		`Written: ${r.at.toISOString()}`,
		'',
		'Note:',
		r.note.trim().slice(0, NOTE_MAX) || '(none)',
		...(res ? [
			'',
			'Asset check (read only: nothing was changed in Re::Rack)',
			`Matched: ${res.matched.length}`,
			...section('Missing: planned here, not seen', res.missing.map((e) => `${e.id}: ${at(e.item)}`)),
			...section('Unexpected: seen, not planned here', res.unexpected),
			...section('Duplicates', res.duplicates.map((d) => `${d.id}: ${d.count} times in the ${d.where === 'list' ? 'pasted list' : 'plan'}`)),
			...section('Invalid lines', res.errors.map((e) => `line ${e.line}: ${e.reason}: ${e.text}`)),
			...section('No asset tag', res.unidentified.map(at)),
			...(res.ignored ? [`Ignored: ${res.ignored} lines after the first ${LINES_MAX}`] : [])
		] : []),
		''
	].join('\n');
}

/** "rerack-field-r-12-2026-12-27.txt": the rack name in lowercase letters, digits and dashes. */
export const reportFile = (name: string, day: string): string =>
	`rerack-field-${name.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '') || 'rack'}-${day}.txt`;
