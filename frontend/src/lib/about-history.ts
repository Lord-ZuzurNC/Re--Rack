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

/** Releases from `since` on, newest first as given. */
export const releasesSince = (releases: Release[], since: string): Release[] =>
	releases.filter((release) => compareVersions(release.version, since) >= 0);

/**
 * The Since filter: the one asked for (?since=) when it is a listed release, else `fallback`;
 * all releases when a permalinked one would fall outside it.
 */
export function pickSince(releases: Release[], asked: string | null, fallback: string, target: string): string {
	const since = releases.some((release) => release.version === asked) ? asked! : fallback;
	const linked = releases.find((release) => `v${release.version}` === target);
	return linked && isFuture(since, linked.version) ? releases[releases.length - 1].version : since;
}

/**
 * The seen version before this visit, kept for this tab (one key per account and build), so
 * the releases new to the reader stay marked after About saves the running one as seen.
 */
export function visitBaseline(storage: Pick<Storage, 'getItem' | 'setItem'>, key: string, saved: string): string {
	const kept = storage.getItem(key);
	if (kept !== null) return kept;
	storage.setItem(key, saved);
	return saved;
}
