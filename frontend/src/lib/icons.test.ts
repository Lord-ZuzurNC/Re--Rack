import { describe, expect, it } from 'vitest';
import { ICONS } from './icons';

describe('ICONS', () => {
	it('has one icon per sidebar link, one-word action and ribbon tool', () => {
		expect(Object.keys(ICONS)).toEqual([
			'home', 'building', 'rack', 'server', 'desktop', 'vm', 'project', 'map', 'columns', 'list',
			'inbox', 'calendar', 'report', 'settings', 'info', 'logout', 'trash', 'save', 'plus', 'template', 'hand', 'tag', 'back',
			'minus', 'chevron', 'close', 'walls', 'move', 'room', 'table', 'box', 'plug', 'upload', 'download', 'cord', 'relocate', 'menu', 'link'
		]);
	});
	it('draws each as SVG path data, a move first', () => {
		for (const d of Object.values(ICONS)) expect(d).toMatch(/^M[\d.]+[ ,]?[\d.]+[MmLlHhVvAaZz\d. ,-]*$/);
	});
});
