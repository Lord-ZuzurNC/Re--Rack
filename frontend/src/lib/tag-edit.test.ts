import { expect, it } from 'vitest';
import { changeText, mergeTargets, tagCount, tagItemHref, tagTargetError, tagTargetWarning, TAG_MAX, type TagAction } from './tag-edit';

const projects = [{ tag: 'vega', project_name: 'Vega' }, { tag: 'orion', project_name: 'Orion' }];

it.each<[TagAction, string, string]>([
	['rename', '  ', 'Enter a new tag name.'],
	['merge', '', 'Choose a tag to merge into.'],
	['rename', ' lab ', 'Choose a different tag.'],
	['merge', 'lab', 'Choose a different tag.'],
	['rename', 'two words', 'A tag holds no space: a space separates tags.'],
	['rename', 'a,b', 'A tag holds no comma: a comma separates tags.'],
	['rename', 'orion::srv', 'Tags with “::” are written by approving a request.'],
	['rename', 'x'.repeat(TAG_MAX + 1), 'Shorten the name to 64 characters (it has 65).'],
	['rename', '😀'.repeat(TAG_MAX), ''],
	['rename', 'orion', '“orion” is Orion’s project tag.'],
	['rename', 'ORION', '“orion” is Orion’s project tag.'],
	['rename', 'internal', '“internal” marks items of no project.'],
	['rename', 'Internal', '“internal” marks items of no project.'],
	['rename', 'Storage', '“Storage” already exists. Use Merge into to combine the tags.'],
	['rename', ' storage ', '“Storage” already exists. Use Merge into to combine the tags.'],
	['rename', 'LAB', ''],
	['rename', 'fresh', ''],
	['merge', 'storage', 'Choose an existing free tag.'],
	['merge', 'two words', 'Choose an existing free tag.'],
	['merge', ' Storage ', '']
])('%s target %s', (action, target, expected) => {
	expect(tagTargetError(action, 'lab', target, ['lab', 'Storage'], projects)).toBe(expected);
});

it('warns about a close spelling of another tag, never of the source', () => {
	expect(tagTargetWarning('lab', ' nocs ', ['lab', 'noc'])).toBe('Close to the existing tag “noc”. If they mean the same, use Merge into.');
	expect(tagTargetWarning('lab', 'labs', ['lab', 'noc'])).toBe('');
	expect(tagTargetWarning('lab', 'fresh', ['lab', 'noc'])).toBe('');
	expect(tagTargetWarning('lab', ' noc ', ['lab', 'noc'])).toBe('');
});

it('lists merge targets with close spellings first, without the source', () => {
	expect(mergeTargets('nocs', ['alpha', 'nocs', 'noc', 'zeta', 'Noc'])).toEqual(['noc', 'Noc', 'alpha', 'zeta']);
});

it('describes a change by what each item gets', () => {
	expect(changeText({ renamed: 1, merged: 0 }, 'a', 'b')).toBe('1 gets “b” in place of “a”');
	expect(changeText({ renamed: 2, merged: 1 }, 'a', 'b')).toBe('2 get “b” in place of “a”; 1 already has “b” and only loses “a”');
	expect(changeText({ renamed: 0, merged: 3 }, 'a', 'b')).toBe('3 already have “b” and only lose “a”');
});

it('counts tags, and matches only while searching', () => {
	expect(tagCount(5, 5, false)).toBe('5 tags');
	expect(tagCount(1, 1, false)).toBe('1 tag');
	expect(tagCount(2, 5, true)).toBe('2 of 5 tags');
});

it('links an item to its page when it has one', () => {
	expect(tagItemHref('rack', 4)).toBe('/rack/?id=4');
	expect(tagItemHref('project', 2)).toBe('/projects/?id=2');
	expect(tagItemHref('building', 7)).toBe('/building/?id=7');
	expect(tagItemHref('server', 9)).toBe('/object/?kind=server&id=9');
	expect(tagItemHref('equipment', 9)).toBe('/object/?kind=equipment&id=9');
	expect(tagItemHref('non-rack-equipment', 9)).toBe('/object/?kind=non-rack-equipment&id=9');
	expect(tagItemHref('power-supply', 9)).toBe('/object/?kind=power-supply&id=9');
	expect(tagItemHref('room', 9)).toBe('');
});
