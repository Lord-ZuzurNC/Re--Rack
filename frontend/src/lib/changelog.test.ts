import { describe, expect, it } from 'vitest';
import { compareVersions } from './about-history';
import { VERSION } from './about';
import { CHANGELOG } from './changelog';

describe('changelog', () => {
	it('lists tags without their v, dated, summarized', () => {
		for (const r of CHANGELOG) {
			expect(r.version).toMatch(/^\d+\.\d+\.\d+[a-z]*$/);
			expect(r.date).toMatch(/^\d{4}-\d{2}-\d{2}$/);
			expect(r.summary).toMatch(/^[A-Z].*\.$/); // a sentence, not the tag's "vX.Y.Zb: " prefix
		}
		expect(CHANGELOG.at(-1)!.version).toBe('0.1.0b');
	});
	it('says what changed for users from 0.9.0b on: plain sentences, by kind', () => {
		const from = CHANGELOG.findIndex((r) => r.version === '0.9.0b');
		for (const r of CHANGELOG.slice(0, from + 1)) {
			const lists = Object.values(r.changes ?? {});
			expect(lists.length, r.version).toBeGreaterThan(0);
			for (const l of lists) expect(l.length, r.version).toBeGreaterThan(0); // a kind given has something under it
			for (const line of lists.flat()) expect(line, r.version).toMatch(/^[A-Z"].*[.)]$/);
		}
	});
	it('is newest first', () => {
		for (let i = 1; i < CHANGELOG.length; i++) {
			expect(compareVersions(CHANGELOG[i - 1].version, CHANGELOG[i].version)).toBeGreaterThan(0);
			expect(CHANGELOG[i - 1].date >= CHANGELOG[i].date).toBe(true);
		}
	});
});

describe('the running version', () => {
	// The entry is committed before its tag is pushed: a tag with no entry fails here.
	it('has its changelog entry, unless this is an untagged dev build', () => {
		expect(VERSION === '0.0.0-dev' || CHANGELOG.some((r) => r.version === VERSION), VERSION).toBe(true);
	});
});
