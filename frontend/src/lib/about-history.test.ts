import { expect, it } from 'vitest';
import { compareVersions, hasUnseenVersion, isFuture, isNewRelease, minorVersion, releaseGroups } from './about-history';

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

it('groups filtered releases by minor, inclusively', () => {
	const [a, b, c, d] = ['0.10.0b', '0.9.2b', '0.9.1b', '0.8.0b'].map((version) => ({ version, date: '', summary: '' }));
	expect(minorVersion(a.version)).toBe('0.10');
	expect(releaseGroups([a, b, c, d], c.version)).toEqual([['0.10', [a]], ['0.9', [b, c]]]);
	expect(releaseGroups([], c.version)).toEqual([]);
});
