import { nearTag, type Project } from './ownership';
import { plural } from './text';

export type TagAction = 'rename' | 'merge';
/** The most characters a renamed tag holds (models.MaxTagLength). */
export const TAG_MAX = 64;

type Owner = Pick<Project, 'tag' | 'project_name'>;

/**
 * Why `target` cannot be the new name of (or the tag merged with) `source`, '' when it can:
 * the API's free-tag rules. A new name is compared whatever its case with `internal`, the
 * projects' own tags and the other stored tags (`existing`); a tag may change its own case.
 */
export function tagTargetError(action: TagAction, source: string, target: string, existing: readonly string[], projects: readonly Owner[]): string {
	const name = target.trim();
	if (!name) return action === 'rename' ? 'Enter a new tag name.' : 'Choose a tag to merge into.';
	if (name === source) return 'Choose a different tag.';
	if (action === 'merge') return existing.includes(name) ? '' : 'Choose an existing free tag.';
	if (/\s/.test(name)) return 'A tag holds no space: a space separates tags.';
	if (name.includes(',')) return 'A tag holds no comma: a comma separates tags.';
	if (name.includes('::')) return 'Tags with “::” are written by approving a request.';
	const length = Array.from(name).length;
	if (length > TAG_MAX) return `Shorten the name to ${TAG_MAX} characters (it has ${length}).`;
	const lower = name.toLowerCase();
	if (lower === 'internal') return '“internal” marks items of no project.';
	const owner = projects.find((p) => p.tag === lower);
	if (owner) return `“${owner.tag}” is ${owner.project_name}’s project tag.`;
	const taken = existing.find((word) => word !== source && word.toLowerCase() === lower);
	return taken ? `“${taken}” already exists. Use Merge into to combine the tags.` : '';
}

/** A new name one edit or a plural away from another tag: allowed, but said. */
export function tagTargetWarning(source: string, target: string, existing: readonly string[]): string {
	const near = nearTag(target.trim(), existing.filter((word) => word !== source));
	return near ? `Close to the existing tag “${near}”. If they mean the same, use Merge into.` : '';
}

/** The tags `source` may merge into: the close spellings first, then the rest as given. */
export function mergeTargets(source: string, existing: readonly string[]): string[] {
	const others = existing.filter((word) => word !== source);
	const near = others.filter((word) => nearTag(source, [word]));
	return [...near, ...others.filter((word) => !near.includes(word))];
}

/** What a rename or merge does to the items of one kind, in words: no "renamed"/"merged" counts. */
export function changeText(change: { renamed: number; merged: number }, from: string, to: string): string {
	return [
		change.renamed && `${change.renamed} ${change.renamed === 1 ? 'gets' : 'get'} “${to}” in place of “${from}”`,
		change.merged && `${change.merged} already ${change.merged === 1 ? 'has' : 'have'} “${to}” and only ${change.merged === 1 ? 'loses' : 'lose'} “${from}”`
	].filter(Boolean).join('; ');
}

/** "5 tags", or "2 of 5 tags" while a search narrows them. */
export const tagCount = (shown: number, total: number, searching: boolean): string =>
	searching ? `${shown} of ${plural(total, 'tag')}` : plural(total, 'tag');

/** The page of a tagged item, '' for a container that has none of its own. */
export function tagItemHref(kind: string, id: number): string {
	if (kind === 'rack') return `/rack/?id=${id}`;
	if (kind === 'project') return `/projects/?id=${id}`;
	if (kind === 'building') return `/building/?id=${id}`;
	return OBJECT_KINDS.includes(kind) ? `/object/?kind=${kind}&id=${id}` : '';
}
const OBJECT_KINDS = ['server', 'equipment', 'non-rack-equipment', 'power-supply'];
