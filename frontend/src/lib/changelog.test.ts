import { describe, expect, it } from 'vitest';
import { CHANGELOG } from './changelog';

// Newest first: each version strictly above the next, dates never increasing.
const key = (v: string) => v.match(/\d+/g)!.map(Number);
const newer = (a: string, b: string) => {
	const [x, y] = [key(a), key(b)];
	for (let i = 0; i < 3; i++) if (x[i] !== y[i]) return x[i] > y[i];
	return false;
};

describe('changelog', () => {
	it('lists tags without their v, dated, summarized', () => {
		for (const r of CHANGELOG) {
			expect(r.version).toMatch(/^\d+\.\d+\.\d+[a-z]*$/);
			expect(r.date).toMatch(/^\d{4}-\d{2}-\d{2}$/);
			expect(r.summary).toMatch(/^[A-Z].*\.$/); // a sentence, not the tag's "vX.Y.Zb: " prefix
		}
		expect(CHANGELOG.at(-1)!.version).toBe('0.1.0b');
	});
	it('is newest first', () => {
		for (let i = 1; i < CHANGELOG.length; i++) {
			expect(newer(CHANGELOG[i - 1].version, CHANGELOG[i].version)).toBe(true);
			expect(CHANGELOG[i - 1].date >= CHANGELOG[i].date).toBe(true);
		}
	});
});
