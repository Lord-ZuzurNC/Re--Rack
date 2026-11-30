import { describe, expect, it } from 'vitest';
import { current, NAV } from './nav';

describe('NAV', () => {
	it('has the DESIGN §13 groups, plus inventory and planning', () => {
		expect(NAV.map((g) => g.title)).toEqual(['Inventory', 'Views', 'Planning', 'Report', 'Settings', 'About']);
	});
	it('links every top-level page once', () => {
		const hrefs = NAV.flatMap((g) => g.items.map((i) => i.href));
		expect(hrefs).toEqual(['/', '/global-visual/', '/rack-view/', '/device-list/', '/requests/', '/calendar/', '/reports/', '/settings/', '/about/']);
		expect(NAV.flatMap((g) => g.items.map((i) => i.label))).toEqual([
			'Buildings, racks, projects',
			'Global visual',
			'Rack view',
			'Device list',
			'Reservation requests',
			'Calendar',
			'Reports',
			'Account and alerts',
			'About Re::Rack'
		]);
	});
});

describe('current', () => {
	it('is the page itself when the sidebar links it', () => {
		expect(current('/')).toBe('/');
		expect(current('/rack-view/')).toBe('/rack-view/');
		expect(current('/settings')).toBe('/settings/');
	});
	it('is the inventory for a building or a rack', () => {
		expect(current('/building/')).toBe('/');
		expect(current('/rack')).toBe('/');
	});
	it('is nothing for a page outside the sidebar', () => {
		expect(current('/login/')).toBe('');
		expect(current('/nope/')).toBe('');
	});
});
