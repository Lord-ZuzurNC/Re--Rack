import { describe, expect, it } from 'vitest';
import { BOTTOM, current, kindTitle, navGroups, OBJECT_KINDS, parentOf, returnTo } from './nav';

const nav = navGroups([
	{ id: 3, name: 'HQ' },
	{ id: 7, name: 'Annex' }
]);
const at = (path: string) => current(new URL(path, 'http://x'), [...nav, ...BOTTOM]);

describe('navGroups', () => {
	it('has buildings, objects, projects and templates, then the SPEC §13 groups', () => {
		expect(nav.map((g) => g.title)).toEqual(['Buildings', 'Objects', 'Projects', 'Templates', 'Views', 'Planning']);
	});
	it('keeps Report then Settings for the foot of the sidebar, not in the groups above', () => {
		expect(BOTTOM.map((g) => [g.title, ...g.items.map((i) => [i.href, i.label, i.icon])])).toEqual([
			['Report', ['/reports/', 'Reports', 'report']],
			['Settings', ['/settings/', 'Account and alerts', 'settings']]
		]);
	});
	it('links each building into its editor, after the home page', () => {
		expect(nav[0].items.map((i) => [i.href, i.label])).toEqual([
			['/', 'All buildings'],
			['/building/?id=3', 'HQ'],
			['/building/?id=7', 'Annex']
		]);
		expect(navGroups([])[0].items.map((i) => i.href)).toEqual(['/']);
	});
	it('opens device-list on racks, rack-mounted kinds (0U power-supply too), and the rest', () => {
		expect(nav[1].items.map((i) => [i.label, i.href])).toEqual([
			['Racks', '/device-list/?kind=rack'],
			['Rackable', '/device-list/?kind=server,equipment,power-supply'],
			['Not-Rackable', '/device-list/?kind=non-rack-equipment']
		]);
	});
	it('links every other page once, each with its label and icon', () => {
		expect(nav.slice(2).flatMap((g) => g.items.map((i) => [i.href, i.label, i.icon]))).toEqual([
			['/projects/', 'Projects', 'project'],
			['/tags/', 'Tags', 'tag'],
			['/templates/', 'Building', 'template'],
			['/global-visual/', 'Floor plan', 'map'],
			['/rack-view/', 'Rack view', 'columns'],
			['/device-list/', 'Device list', 'list'],
			['/requests/', 'Requests', 'inbox'],
			['/calendar/', 'Calendar', 'calendar']
		]);
		expect(nav.flatMap((g) => g.items).every((i) => i.icon)).toBe(true);
	});
});

describe('current', () => {
	it('is the page itself when the sidebar links it', () => {
		expect(at('/')).toBe('/');
		expect(at('/rack-view/')).toBe('/rack-view/');
		expect(at('/templates/')).toBe('/templates/');
		expect(at('/settings')).toBe('/settings/');
		expect(at('/reports/')).toBe('/reports/');
	});
	it('is the building link for that building, the home page for another', () => {
		expect(at('/building/?id=7')).toBe('/building/?id=7');
		expect(at('/building/?id=9')).toBe('/');
	});
	it('is the most specific device-list link, whatever filter rides along', () => {
		expect(at('/device-list/?kind=rack&project=2')).toBe('/device-list/?kind=rack');
		expect(at('/device-list/?project=2')).toBe('/device-list/');
		expect(at('/device-list/?kind=server')).toBe('/device-list/');
	});
	it('is Racks for a rack page', () => {
		expect(at('/rack/?id=2')).toBe('/device-list/?kind=rack');
	});
	it("is the list of its kind for an object's own page", () => {
		expect(at('/object/?kind=server&id=2')).toBe('/device-list/?kind=server,equipment,power-supply');
		expect(at('/object/?kind=power-supply&id=2')).toBe('/device-list/?kind=server,equipment,power-supply');
		expect(at('/object/?kind=non-rack-equipment&id=2')).toBe('/device-list/?kind=non-rack-equipment');
	});
	it('is nothing for a page outside the sidebar', () => {
		expect(at('/login/')).toBe('');
		expect(at('/nope/')).toBe('');
	});
});

describe('parentOf', () => {
	const up = (path: string) => parentOf(new URL(path, 'http://x'));
	it('is where a drilled-into page was reached from', () => {
		expect(up('/building/?id=3')).toBe('/');
		expect(up('/building?id=3')).toBe('/');
		expect(up('/rack/?id=2')).toBe('/device-list/?kind=rack');
		expect(up('/object/?kind=equipment&id=2')).toBe('/device-list/?kind=server,equipment,power-supply');
		expect(up('/object/?kind=non-rack-equipment&id=2')).toBe('/device-list/?kind=non-rack-equipment');
	});
	it('is nothing for a sidebar page', () => {
		expect(up('/')).toBe('');
		expect(up('/device-list/?kind=rack')).toBe('');
	});
});

describe('returnTo', () => {
	const u = (path: string) => new URL(path, 'http://x');
	it('goes back to the page the deleted object was opened from, query included', () => {
		expect(returnTo(u('/device-list/?kind=rack'), u('/rack/?id=4'))).toBe('/device-list/?kind=rack');
		expect(returnTo(u('/building/?id=2&floor=1'), u('/rack/?id=4'))).toBe('/building/?id=2&floor=1');
		expect(returnTo(u('/templates/'), u('/building/?id=2'))).toBe('/templates/');
	});
	it('falls back to the parent when opened directly or from a step within the page itself', () => {
		expect(returnTo(undefined, u('/rack/?id=4'))).toBe('/device-list/?kind=rack');
		expect(returnTo(u('/building/?id=2&floor=3'), u('/building/?id=2'))).toBe('/');
		expect(returnTo(u('/building?id=2'), u('/building/?id=2'))).toBe('/');
	});
});

describe('kindTitle', () => {
	it("is the sidebar's word for each of its three lists", () => {
		expect([OBJECT_KINDS.rack, OBJECT_KINDS.rackable, OBJECT_KINDS.notRackable].map(kindTitle)).toEqual(['Racks', 'Rackable', 'Not-Rackable']);
	});
	it('is empty for no kind, another kind or part of one', () => {
		expect(['', 'server', 'ack', 'equipment,power-supply'].map(kindTitle)).toEqual(['', '', '', '']);
	});
});
