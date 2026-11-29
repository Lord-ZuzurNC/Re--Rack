import { describe, expect, it } from 'vitest';
import { label, MAINS, maxCables, POWER_UNITS, powerFields, preview, watts, type Load, type Power } from './power';

const p = (value: number, unit: Power['unit']): Power => ({ value, unit });
const load = (load_watts: number, maximum_watts: number | null): Load => ({
	power_alert: false,
	load_watts,
	maximum_watts,
	load_uncomputed: '',
	incomparable_loads: []
});

describe('constants', () => {
	it('match the server', () => {
		expect(MAINS).toBe(230);
		expect(POWER_UNITS).toEqual(['W', 'kW', 'VA', 'kVA', 'A', 'V']);
	});
});

describe('watts', () => {
	it.each<[Power, number | null]>([
		[p(400, 'W'), 400],
		[p(1.5, 'kW'), 1500],
		[p(300, 'VA'), 300],
		[p(2.5, 'kVA'), 2500],
		[p(2, 'A'), 460],
		[p(0.5, 'A'), 115],
		[p(230, 'V'), null],
		[p(0.0004, 'W'), 0],
		[p(0.0006, 'W'), 0.001],
		[p(0.1234, 'kW'), 123.4]
	])('%o -> %s', (power, want) => {
		expect(watts(power)).toBe(want);
	});
});

describe('preview', () => {
	it.each<[string, Load, Power | null | undefined, ReturnType<typeof preview>]>([
		['400 + 700 over 1000', load(400, 1000), p(700, 'W'), { watts: 1100, alert: true, skipped: '' }],
		['exactly at the maximum', load(400, 1000), p(0.6, 'kW'), { watts: 1000, alert: false, skipped: '' }],
		['2 A lands as 460 W', load(500, 1000), p(2, 'A'), { watts: 960, alert: false, skipped: '' }],
		['2 A pushes it over', load(541, 1000), p(2, 'A'), { watts: 1001, alert: true, skipped: '' }],
		['decimals compare exactly', load(0.1, 0.3), p(0.2, 'W'), { watts: 0.3, alert: false, skipped: '' }],
		['V adds nothing', load(990, 1000), p(48, 'V'), { watts: 990, alert: false, skipped: 'in V' }],
		['V on an already over load', load(1200, 1000), p(48, 'V'), { watts: 1200, alert: true, skipped: 'in V' }],
		['no usage adds nothing', load(10, 1000), null, { watts: 10, alert: false, skipped: 'no power_usage' }],
		['undefined usage too', load(10, 1000), undefined, { watts: 10, alert: false, skipped: 'no power_usage' }],
		['no maximum: never an alert', load(5000, null), p(1, 'kW'), { watts: 6000, alert: false, skipped: '' }]
	])('%s', (_, l, usage, want) => {
		expect(preview(l, usage)).toEqual(want);
	});
});

describe('maxCables', () => {
	it.each<[string | undefined, number]>([
		['single', 1],
		['redundant', 2],
		[undefined, 1],
		['', 1]
	])('%s -> %d', (mode, want) => {
		expect(maxCables(mode)).toBe(want);
	});
});

describe('label', () => {
	it.each<[Power, string]>([
		[p(400, 'W'), '400 W'],
		[p(2, 'A'), '2 A (460 W)'],
		[p(1.2, 'kVA'), '1.2 kVA (1200 W)'],
		[p(48, 'V'), '48 V']
	])('%o -> %s', (power, want) => {
		expect(label(power)).toBe(want);
	});
});

describe('powerFields', () => {
	it('puts power_usage on a server or equipment, maximum_draw on a power-supply', () => {
		expect(powerFields('server', 'redundant', 400, 'W')).toEqual({ power_mode: 'redundant', power_usage: { value: 400, unit: 'W' } });
		expect(powerFields('equipment', 'single', 2, 'A')).toEqual({ power_mode: 'single', power_usage: { value: 2, unit: 'A' } });
		expect(powerFields('power-supply', 'single', 16, 'A')).toEqual({ power_mode: 'single', maximum_draw: { value: 16, unit: 'A' } });
	});
	it.each([null, undefined, 0])('leaves the power unset for %s', (value) => {
		expect(powerFields('server', 'single', value, 'W')).toEqual({ power_mode: 'single', power_usage: null });
	});
});
