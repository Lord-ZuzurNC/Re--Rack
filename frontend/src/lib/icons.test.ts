import { describe, expect, it } from 'vitest';
import { ICONS } from './icons';

describe('ICONS', () => {
	it('has one icon per sidebar link and one-word action', () => {
		expect(Object.keys(ICONS)).toEqual([
			'home', 'building', 'rack', 'server', 'desktop', 'vm', 'project', 'map', 'columns', 'list',
			'inbox', 'calendar', 'report', 'settings', 'info', 'logout', 'trash', 'save', 'plus', 'template', 'hand', 'tag', 'back'
		]);
	});
	it('draws each as SVG path data, a move first', () => {
		for (const d of Object.values(ICONS)) expect(d).toMatch(/^M[\d.]+[ ,]?[\d.]+[MmLlHhVvAaZz\d. ,-]*$/);
	});
});
