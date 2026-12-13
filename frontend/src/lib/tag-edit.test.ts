import { expect, it } from 'vitest';
import { tagTargetError, type TagAction } from './tag-edit';

it.each<[TagAction, string, string]>([
	['rename', '  ', 'Enter a new tag name.'],
	['merge', '', 'Choose a tag to merge into.'],
	['rename', ' lab ', 'Choose a different tag.'],
	['merge', 'lab', 'Choose a different tag.'],
	['rename', 'two words', 'Choose a free tag name without spaces or “::”.'],
	['rename', 'orion::srv', 'Choose a free tag name without spaces or “::”.'],
	['rename', 'orion', 'Choose a free tag name without spaces or “::”.'],
	['rename', 'internal', 'Choose a free tag name without spaces or “::”.'],
	['rename', 'Storage', 'This tag already exists. Use Merge into to combine the tags.'],
	['rename', ' storage ', ''],
	['merge', 'storage', 'Choose an existing free tag.'],
	['merge', ' Storage ', '']
])('%s target %s', (action, target, expected) => {
	expect(tagTargetError(action, 'lab', target, ['lab', 'Storage'], ['orion', 'internal'])).toBe(expected);
});
