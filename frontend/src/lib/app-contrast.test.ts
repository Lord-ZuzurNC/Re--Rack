import { readFileSync } from 'node:fs';
import { expect, it } from 'vitest';
import { COLORS, projectColor } from './scope';

const css = readFileSync(new URL('../tokens.css', import.meta.url), 'utf8');
const tokens = (rule: string) => Object.fromEntries(
	Array.from(rule.matchAll(/--([\w-]+):\s*([^;]+);/g), ([, key, value]) => [key, value])
);

function luminance(rgb: number[]): number {
	const linear = rgb.map((value) => value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4);
	return 0.2126 * linear[0] + 0.7152 * linear[1] + 0.0722 * linear[2];
}

it.each(['latte', 'frappe', 'macchiato', 'mocha'])('%s meets the contrast floors', (flavor) => {
	const values = { ...tokens(css.split(':root {')[1].split('}')[0]), ...tokens(css.split(`[data-theme='${flavor}'] {`)[1].split('}')[0]) };
	function resolve(value: string): number[] {
		if (value.startsWith('#')) {
			const hex = value.slice(1);
			return (hex.length === 3 ? [...hex].map((c) => c.repeat(2)) : hex.match(/../g)!).map((c) => parseInt(c, 16) / 255);
		}
		const alias = /^var\(--([\w-]+)\)$/.exec(value);
		if (alias) return resolve(values[alias[1]]);
		const mix = /^color-mix\(in srgb, (var\(--[\w-]+\)) (\d+)%, (var\(--[\w-]+\))\)$/.exec(value);
		if (!mix) throw new Error(`Unsupported color ${value}`);
		const weight = Number(mix[2]) / 100;
		const second = resolve(mix[3]);
		return resolve(mix[1]).map((channel, i) => channel * weight + second[i] * (1 - weight));
	}
	function check(ink: string, fill: string, floor = 4.5) {
		const a = luminance(resolve(values[ink]));
		const b = luminance(resolve(values[fill]));
		expect((Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05), `${ink} on ${fill}`).toBeGreaterThanOrEqual(floor);
	}
	for (const fill of ['surface', 'surface-2']) check('muted', fill);
	for (const fill of ['surface', 'surface-2', 'accent-soft']) check('accent-text', fill);
	for (const status of ['danger', 'success', 'warning']) check(`${status}-text`, `${status}-soft`);
	check('on-accent', 'accent');
	check('muted', 'accent-soft');
	check('border-strong', 'surface', 3);
	for (const fill of ['surface', 'accent-soft']) {
		check('event-line', fill, 3);
		const weight = parseFloat(values['reservation-color-weight']) / 100;
		const text = resolve(values.text);
		const cell = luminance(resolve(values[fill]));
		for (const color of [...Object.values(COLORS), projectColor(null, [])]) {
			const outline = luminance(resolve(color).map((channel, i) => channel * weight + text[i] * (1 - weight)));
			expect((Math.max(outline, cell) + 0.05) / (Math.min(outline, cell) + 0.05), `${color} outline on ${fill}`).toBeGreaterThanOrEqual(3);
		}
	}
	check('warning-strong-ink', 'warning');
	check('info', 'info-soft');
	check('focus-on-paper', 'paper', 3);
	for (const fill of ['plan-in-scope', 'plan-rack-fill', 'plan-free-fill', 'plan-hatch']) check('plan-paper-ink', fill);
	check('plan-rack-edge', 'plan-rack-fill', 3);
});
