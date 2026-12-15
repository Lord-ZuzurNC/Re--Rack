import { expect, it } from 'vitest';
import { compareVersions, hasUnseenVersion, isFuture, isNewRelease, pickSince, releasesSince, visitBaseline } from './about-history';

it('compares major, minor and patch numerically and ignores suffixes', () => {
	expect(compareVersions('1.0.0', '0.10.99b')).toBe(1);
	expect(compareVersions('0.10.0', '0.9.99b')).toBe(1);
	expect(compareVersions('0.9.9b', '0.9.11b')).toBe(-2);
	expect(compareVersions('0.9.10b', '0.9.9b')).toBe(1);
	expect(compareVersions('0.9.10b', '0.9.10')).toBe(0);
	expect(compareVersions('0.0.0-dev', '0.0.0')).toBe(0);
});

it('limits new badges to shipped versions newer than the previous visit', () => {
	expect(isFuture('0.9.11b', '0.9.10b')).toBe(true);
	expect(isFuture('0.9.10b', '0.9.10b')).toBe(false);
	expect(isNewRelease('0.9.11b', '0.9.10b', '0.9.9b')).toBe(false);
	expect(isNewRelease('0.9.10b', '0.9.10b', '0.9.9b')).toBe(true);
	expect(isNewRelease('0.9.9b', '0.9.10b', '0.9.9b')).toBe(false);
	expect(isNewRelease('0.9.10b', '0.9.10b', '')).toBe(false);
});

it('shows the dot for an unseen running version', () => {
	expect(hasUnseenVersion('0.9.10b', '')).toBe(true);
	expect(hasUnseenVersion('0.9.10b', '0.9.9b')).toBe(true);
	expect(hasUnseenVersion('0.9.10b', '0.9.10b')).toBe(false);
	expect(hasUnseenVersion('0.9.10b', '0.9.11b')).toBe(false);
});

const [a, b, c, d] = ['0.10.0b', '0.9.2b', '0.9.1b', '0.8.0b'].map((version) => ({ version, date: '', summary: '' }));

it('lists releases from Since on, inclusively', () => {
	expect(releasesSince([a, b, c, d], c.version)).toEqual([a, b, c]);
	expect(releasesSince([], c.version)).toEqual([]);
});

it('takes Since from the URL, else the fallback, widened for a permalink outside it', () => {
	expect(pickSince([a, b, c, d], 'v0.9.2b', c.version, '')).toBe(c.version);
	expect(pickSince([a, b, c, d], null, c.version, '')).toBe(c.version);
	expect(pickSince([a, b, c, d], b.version, c.version, '')).toBe(b.version);
	expect(pickSince([a, b, c, d], b.version, c.version, 'v0.10.0b')).toBe(b.version);
	expect(pickSince([a, b, c, d], b.version, c.version, 'v0.9.2b')).toBe(b.version);
	expect(pickSince([a, b, c, d], b.version, c.version, 'v0.9.1b')).toBe(d.version);
	expect(pickSince([a, b, c, d], b.version, c.version, '0.9.1b')).toBe(b.version);
	expect(pickSince([a, b, c, d], b.version, c.version, 'v0.7.0b')).toBe(b.version);
});

it('keeps the first seen version of a visit for the tab', () => {
	const kept = new Map<string, string>();
	const storage = { getItem: (key: string) => kept.get(key) ?? null, setItem: (key: string, value: string) => void kept.set(key, value) };
	expect(visitBaseline(storage, 'k1', '0.9.20b')).toBe('0.9.20b');
	expect(visitBaseline(storage, 'k1', '0.9.31b')).toBe('0.9.20b');
	expect(visitBaseline(storage, 'k2', '')).toBe('');
	expect(visitBaseline(storage, 'k2', '0.9.31b')).toBe('');
	expect([...kept]).toEqual([['k1', '0.9.20b'], ['k2', '']]);
});
