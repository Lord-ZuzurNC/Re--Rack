import { describe, expect, it } from 'vitest';
import { VERSION } from './about';
import { CHANGELOG, clauses, compareVersions, foldAt, newSince, type Release } from './changelog';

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

describe('compareVersions', () => {
	it('compares numbers, not strings', () => {
		expect(compareVersions('0.9.10b', '0.9.9b')).toBe(1);
		expect(compareVersions('0.9.9b', '0.9.10b')).toBe(-1);
		expect(compareVersions('0.9.11b', '0.9.9b')).toBe(2);
	});
	it('decides on the first number that differs', () => {
		expect(compareVersions('1.0.0', '0.9.11b')).toBe(1);
		expect(compareVersions('0.10.0b', '0.9.11b')).toBe(1);
		expect(compareVersions('0.8.2b', '0.9.0b')).toBe(-1);
	});
	it('sets the stage suffix aside', () => {
		expect(compareVersions('0.9.11b', '0.9.11')).toBe(0);
		expect(compareVersions('0.0.0-dev', '0.0.0')).toBe(0);
	});
	it('finds nothing above a value that is no version', () => {
		expect(compareVersions('0.9.11b', 'nope') > 0).toBe(false);
		expect(compareVersions('nope', '0.9.11b')).toBe(0); // no number to compare, no throw
	});
});

const log: Release[] = ['0.9.11b', '0.9.10b', '0.9.9b', '0.9.8b', '0.9.7b'].map((version) => ({ version, date: '2026-12-09', summary: 'S.' }));

describe('what is new to a reader', () => {
	it('is nothing on a first visit, or once the newest was seen', () => {
		expect(newSince(log, null)).toEqual([]);
		expect(newSince(log, '0.9.11b')).toEqual([]);
	});
	it('is every release above the one last seen, itself excluded', () => {
		expect(newSince(log, '0.9.9b')).toEqual(['0.9.11b', '0.9.10b']);
		expect(newSince(log, '0.9.8b')).toEqual(['0.9.11b', '0.9.10b', '0.9.9b']);
		expect(newSince(log, '0.5.0b')).toEqual(log.map((r) => r.version));
	});
	it('shows three releases, or all the new ones, never more than there are', () => {
		expect(foldAt(log, null)).toBe(3);
		expect(foldAt(log, '0.9.10b')).toBe(3);
		expect(foldAt(log, '0.9.7b')).toBe(4);
		expect(foldAt(log, '0.1.0b')).toBe(5);
		expect(foldAt(log.slice(0, 2), null)).toBe(2);
	});
});

describe('clauses', () => {
	it('cuts at semicolons, keeping the commas inside each item', () => {
		expect(clauses('Callouts move, and clear; a stock-area picks its room; done.')).toEqual(['Callouts move, and clear', 'a stock-area picks its room', 'done.']);
	});
	it('cuts at commas when there is no semicolon', () => {
		expect(clauses('Zoom, tags fix, quick fixes.')).toEqual(['Zoom', 'tags fix', 'quick fixes.']);
	});
	it('never cuts inside parentheses', () => {
		expect(clauses('Themes (Latte, Mocha), Macchiato default.')).toEqual(['Themes (Latte, Mocha)', 'Macchiato default.']);
		expect(clauses('Editor (grid; snap); templates (a (b; c); d); end.')).toEqual(['Editor (grid; snap)', 'templates (a (b; c); d)', 'end.']);
		expect(clauses('Bottom block (Report, Settings, About) flush.')).toEqual(['Bottom block (Report, Settings, About) flush.']);
	});
	it('needs the space after the mark, and leaves a plain sentence whole', () => {
		expect(clauses('a;b,c')).toEqual(['a;b,c']);
		expect(clauses('First beta.')).toEqual(['First beta.']);
	});
	it('rewrites nothing', () => {
		for (const r of CHANGELOG) {
			expect(clauses(r.summary).join('; ') === r.summary || clauses(r.summary).join(', ') === r.summary, r.version).toBe(true);
		}
	});
});
