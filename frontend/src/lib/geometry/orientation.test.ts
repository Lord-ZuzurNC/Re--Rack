import { describe, expect, it } from 'vitest';
import { normalizeAngleDeg } from './orientation';

describe('normalizeAngleDeg', () => {
	it.each([
		[0, 0],
		[360, 0],
		[-10, 350],
		[725, 5],
		[90, 90],
		[359.5, 359.5],
		[-360, 0],
		[-370, 350],
		[-725, 355],
		[720, 0],
		[45.25, 45.25],
		[-0.5, 359.5],
		[3600090, 90]
	])('%d -> %d', (input, expected) => {
		expect(normalizeAngleDeg(input)).toBe(expected);
	});

	it('never returns negative zero or 360', () => {
		expect(Object.is(normalizeAngleDeg(-0), 0)).toBe(true);
		expect(Object.is(normalizeAngleDeg(-360), 0)).toBe(true);
		// so close to 0 from below that adding 360 rounds to exactly 360
		expect(normalizeAngleDeg(-1e-20)).toBe(0);
	});

	it('yields NaN for a non-finite input', () => {
		expect(normalizeAngleDeg(NaN)).toBeNaN();
		expect(normalizeAngleDeg(Infinity)).toBeNaN();
	});
});
