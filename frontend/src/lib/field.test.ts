import { expect, it } from 'vitest';
import { assetIds, fieldReport, idError, LINES_MAX, NOTE_MAX, rackLink, reconcile, reportFile, type FieldItem } from './field';

const item = (name: string, tags: string[] | undefined, u: number | null = 1, parent_id = 7, parent_type = 'rack', kind = 'server'): FieldItem =>
	({ kind, item: { name, u_position: u, tags, parent_type, parent_id } });

it('links to the rack page on the origin alone', () => {
	expect(rackLink('https://rack.example', 7)).toBe('https://rack.example/rack/?id=7');
	expect(rackLink('https://rack.example:8443/some/path?token=x#frag', 12)).toBe('https://rack.example:8443/rack/?id=12');
});

it('reads asset IDs from asset- tags, prefix in any case', () => {
	expect(assetIds(['asset-SN1', 'Asset-sn2', 'ASSET-x', 'asset-', 'assets-y', 'vega', 'my-asset-z'])).toEqual(['SN1', 'sn2', 'x']);
	expect(assetIds()).toEqual([]);
});

it.each([
	['SN-1', ''],
	['a b', 'one ID per line, no space or comma'],
	['a\tb', 'one ID per line, no space or comma'],
	['a,b', 'one ID per line, no space or comma'],
	['a::b', 'no “::” in an ID'],
	['a:b', ''],
	['x'.repeat(58), ''],
	['😀'.repeat(58), ''],
	['x'.repeat(59), 'longer than 58 characters']
])('checks the pasted ID %j', (id, reason) => {
	expect(idError(id)).toBe(reason);
});

const contents = [
	item('web-1', ['asset-A1', 'vega'], 4),
	item('web-2', ['asset-B2', 'asset-b3'], 6),
	item('db-1', ['asset-a1'], 8),
	item('pdu', [], null, 7, 'rack', 'power-supply'),
	item('bare', undefined, 10),
	item('other-rack', ['asset-C9'], 1, 8),
	item('in-stock', ['asset-D4'], null, 7, 'stock-area')
];

it('compares the pasted list with this rack’s asset tags only', () => {
	const r = reconcile(7, contents, ' b2 \r\nZ9\n\nz9\nZ9\nbad id\nc9\nd4\n');
	expect(r.matched).toEqual([{ id: 'B2', item: contents[1] }]);
	expect(r.missing).toEqual([{ id: 'A1', item: contents[0] }, { id: 'b3', item: contents[1] }, { id: 'a1', item: contents[2] }]);
	expect(r.unexpected).toEqual(['Z9', 'c9', 'd4']);
	expect(r.duplicates).toEqual([{ id: 'Z9', where: 'list', count: 3 }, { id: 'A1', where: 'plan', count: 2 }]);
	expect(r.errors).toEqual([{ line: 6, text: 'bad id', reason: 'one ID per line, no space or comma' }]);
	expect(r.unidentified).toEqual([contents[3], contents[4]]);
	expect(r.ignored).toBe(0);
});

it('matches every item carrying a seen ID', () => {
	const r = reconcile(7, contents, 'A1');
	expect(r.matched.map((e) => e.item.item.name)).toEqual(['web-1', 'db-1']);
	expect(r.unexpected).toEqual([]);
});

it('names a plan duplicate by its first tag, wherever it sits in the rack', () => {
	const r = reconcile(7, [item('a', ['asset-Q']), item('b', ['asset-r']), item('c', ['asset-R'])], '');
	expect(r.duplicates).toEqual([{ id: 'r', where: 'plan', count: 2 }]);
});

it('reads the first lines only and counts the other filled ones', () => {
	const r = reconcile(7, [], [...Array(LINES_MAX).fill('ok'), 'late', '', '  ', 'later'].join('\n'));
	expect(r.unexpected).toEqual(['ok']);
	expect(r.duplicates).toEqual([{ id: 'ok', where: 'list', count: LINES_MAX }]);
	expect(r.ignored).toBe(2);
	expect(reconcile(7, [], Array(LINES_MAX).fill('ok').join('\n')).ignored).toBe(0);
	expect(reconcile(7, [], '').ignored).toBe(0);
});

const base = { rack: { id: 7, name: 'R-12' }, where: 'rack-space A3', link: 'https://rack.example/rack/?id=7', at: new Date('2026-12-27T09:30:00Z') };

it('writes a report with the note alone', () => {
	expect(fieldReport({ ...base, note: '  Door\nbroken  ', result: null })).toBe([
		'Re::Rack field report',
		'Rack: R-12 (#7)',
		'Location: rack-space A3',
		'Link: https://rack.example/rack/?id=7',
		'Written: 2026-12-27T09:30:00.000Z',
		'',
		'Note:',
		'Door\nbroken',
		''
	].join('\n'));
	expect(fieldReport({ ...base, note: ' ', result: null })).toContain('Note:\n(none)\n');
	expect(fieldReport({ ...base, note: 'x'.repeat(NOTE_MAX + 5), result: null })).toContain(`Note:\n${'x'.repeat(NOTE_MAX)}\n`);
});

it('writes the comparison into the report', () => {
	const result = reconcile(7, contents, 'B2\nZ9\nZ9\nbad id');
	expect(fieldReport({ ...base, note: '', result })).toBe([
		'Re::Rack field report',
		'Rack: R-12 (#7)',
		'Location: rack-space A3',
		'Link: https://rack.example/rack/?id=7',
		'Written: 2026-12-27T09:30:00.000Z',
		'',
		'Note:',
		'(none)',
		'',
		'Asset check (read only: nothing was changed in Re::Rack)',
		'Matched: 1',
		'Missing: planned here, not seen (3)',
		'- A1: web-1 (server, U4)',
		'- b3: web-2 (server, U6)',
		'- a1: db-1 (server, U8)',
		'Unexpected: seen, not planned here (1)',
		'- Z9',
		'Duplicates (2)',
		'- Z9: 2 times in the pasted list',
		'- A1: 2 times in the plan',
		'Invalid lines (1)',
		'- line 4: one ID per line, no space or comma: bad id',
		'No asset tag (2)',
		'- pdu (power-supply, no U)',
		'- bare (server, U10)',
		''
	].join('\n'));
});

it('leaves empty sections out and says what was ignored', () => {
	const result = reconcile(7, [item('web-1', ['asset-A1'])], [...Array(LINES_MAX).fill(''), 'A2'].join('\n'));
	expect(fieldReport({ ...base, note: 'ok', result }).split('\n').slice(9)).toEqual([
		'Asset check (read only: nothing was changed in Re::Rack)',
		'Matched: 0',
		'Missing: planned here, not seen (1)',
		'- A1: web-1 (server, U1)',
		`Ignored: 1 lines after the first ${LINES_MAX}`,
		''
	]);
});

it.each([
	['R-12', 'rerack-field-r-12-2026-12-27.txt'],
	[' Baie A/3 ', 'rerack-field-baie-a-3-2026-12-27.txt'],
	['--x--', 'rerack-field-x-2026-12-27.txt'],
	['éé', 'rerack-field-rack-2026-12-27.txt']
])('names the report file of %j', (name, file) => {
	expect(reportFile(name, '2026-12-27')).toBe(file);
});
