export type TagAction = 'rename' | 'merge';

/** Validate a target against the same free-tag rules as the API. */
export function tagTargetError(action: TagAction, source: string, target: string, existing: readonly string[], reserved: readonly string[]): string {
	const name = target.trim();
	if (!name) return action === 'rename' ? 'Enter a new tag name.' : 'Choose a tag to merge into.';
	if (name === source) return 'Choose a different tag.';
	if (/\s|::/.test(name) || reserved.includes(name)) return 'Choose a free tag name without spaces or “::”.';
	const exists = existing.includes(name);
	if (action === 'rename' && exists) return 'This tag already exists. Use Merge into to combine the tags.';
	if (action === 'merge' && !exists) return 'Choose an existing free tag.';
	return '';
}
