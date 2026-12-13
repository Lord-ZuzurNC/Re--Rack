import type { Release } from './changelog';

const numbers = (version: string): number[] => version.split('.', 3).map((part) => parseInt(part, 10));

/** Compare major, minor and patch in order, ignoring the stage suffix. */
export function compareVersions(a: string, b: string): number {
	const other = numbers(b);
	return numbers(a).map((n, i) => n - other[i]).find((difference) => difference !== 0) ?? 0;
}

export const isFuture = (version: string, running: string): boolean => compareVersions(version, running) > 0;

export const hasUnseenVersion = (running: string, seen: string): boolean => seen === '' || isFuture(running, seen);

// A never-set seen ('') parses to NaN, so no release counts as newer than it: nothing is marked new.
export const isNewRelease = (version: string, running: string, seen: string): boolean =>
	!isFuture(version, running) && isFuture(version, seen);

export const minorVersion = (version: string): string => version.split('.', 2).join('.');

export function releaseGroups(releases: Release[], since: string): [string, Release[]][] {
	const groups = new Map<string, Release[]>();
	for (const release of releases) {
		if (compareVersions(release.version, since) < 0) continue;
		const minor = minorVersion(release.version);
		const group = groups.get(minor) ?? [];
		group.push(release);
		groups.set(minor, group);
	}
	return [...groups];
}
