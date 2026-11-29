import { describe, expect, it } from 'vitest';
import { ownerLabel, parseTags, splitTags, tagRefusal } from './ownership';

const projects = [
	{ id: 1, project_name: 'Acme', tag: 'acme' },
	{ id: 2, project_name: 'Internal IT', tag: 'internal_it' }
];

describe('ownerLabel', () => {
	it.each([
		[null, 'unowned'],
		[{ project_id: 2, inherited: false, from_kind: 'server', from_id: 5 }, 'Internal IT (internal_it), set here'],
		[{ project_id: 1, inherited: true, from_kind: 'rack', from_id: 3 }, 'Acme (acme), inherited from rack 3'],
		[{ project_id: 9, inherited: true, from_kind: 'room', from_id: 1 }, 'project 9, inherited from room 1']
	])('%j -> %s', (owner, want) => {
		expect(ownerLabel(owner, projects)).toBe(want);
	});
});

describe('splitTags', () => {
	it('keeps relations apart from shared tags, in order', () => {
		expect(splitTags(['z', 'acme::vm', 'internal', 'b::srv'])).toEqual({
			shared: ['z', 'internal'],
			relations: ['acme::vm', 'b::srv']
		});
	});
	it('handles no tags', () => {
		expect(splitTags([])).toEqual({ shared: [], relations: [] });
	});
});

describe('parseTags', () => {
	it.each([
		['', []],
		[' , ,', []],
		['internal', ['internal']],
		[' internal , acme::vm,,x y ', ['internal', 'acme::vm', 'x y']]
	])('%j -> %j', (input, want) => {
		expect(parseTags(input)).toEqual(want);
	});
});

describe('tagRefusal', () => {
	const no = 'Only an admin may tag a rack internal.';
	it.each([
		['racks', 'tech', [], ['internal'], no],
		['racks', 'tech', ['noc'], ['noc', 'internal'], no],
		['racks', 'viewer', [], ['internal'], no],
		['racks', 'admin', [], ['internal'], ''],
		['racks', 'tech', ['internal'], ['internal', 'noc'], ''],
		['racks', 'tech', ['internal'], [], ''],
		['racks', 'tech', [], ['noc'], ''],
		['servers', 'tech', [], ['internal'], ''],
		['projects', 'tech', [], ['internal'], '']
	])('%s as %s, had %j, saving %j', (path, role, had, tags, want) => {
		expect(tagRefusal(path, role, had, tags)).toBe(want);
	});
});
