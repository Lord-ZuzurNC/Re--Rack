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
	const admin = 'Only an admin may add or remove internal.';
	const kind = 'Only a rack or a server may be tagged internal.';
	const owned = 'An internal item belongs to no project: inherit from container, or drop internal.';
	it.each([
		['racks', 'tech', [], ['internal'], null, admin],
		['racks', 'tech', ['noc'], ['noc', 'internal'], null, admin],
		['servers', 'tech', [], ['internal'], null, admin],
		['racks', 'viewer', [], ['internal'], null, admin],
		['racks', 'tech', ['internal'], [], null, admin],
		['servers', 'tech', ['internal', 'a::vm'], ['a::vm'], null, admin],
		['racks', 'admin', [], ['internal'], null, ''],
		['servers', 'admin', [], ['internal', 'a::vm'], null, ''],
		['racks', 'admin', ['internal'], [], 3, ''],
		['racks', 'tech', ['internal'], ['internal', 'noc'], null, ''],
		['racks', 'tech', ['internal'], ['internal', 'a::srv'], null, ''],
		['racks', 'tech', [], ['noc'], 3, ''],
		['racks', 'tech', [], [], null, ''],
		['racks', 'admin', [], ['internal'], 3, owned],
		['servers', 'tech', ['internal'], ['internal'], 0, owned],
		['equipment', 'admin', [], ['internal'], null, kind],
		['power-supplies', 'admin', ['internal'], ['internal'], null, kind],
		['rack-spaces', 'admin', [], ['internal'], 3, kind],
		['projects', 'admin', [], ['internal'], null, kind]
	])('%s as %s, had %j, saving %j with project %j', (path, role, had, tags, project, want) => {
		expect(tagRefusal(path, role, had, tags, project)).toBe(want);
	});
});
