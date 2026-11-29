import { describe, expect, it } from 'vitest';
import { ownerFields, ownerLabel, ownsProject, parseTags, splitTags, tagRefusal } from './ownership';

const projects = [
	{ id: 1, project_name: 'Acme', tag: 'acme', color: 'red' },
	{ id: 2, project_name: 'Internal IT', tag: 'internal_it', color: 'brown' }
];

describe('ownerLabel', () => {
	it.each([
		[null, 'none (internal)'],
		[2, 'Internal IT (internal_it)'],
		[9, 'project 9']
	])('%j -> %s', (id, want) => {
		expect(ownerLabel(id, projects)).toBe(want);
	});
});

describe('ownsProject', () => {
	it.each([
		['racks', true],
		['servers', true],
		['equipment', true],
		['non-rack-equipment', true],
		['power-supplies', true],
		['buildings', false],
		['floors', false],
		['rooms', false],
		['rack-spaces', false],
		['tables', false],
		['stock-areas', false],
		['power-sockets', false],
		['projects', false]
	])('%s -> %s', (path, want) => {
		expect(ownsProject(path)).toBe(want);
	});
});

describe('ownerFields', () => {
	it.each([
		['', {}],
		['internal', { tags: ['internal'] }],
		['7', { project_id: 7 }]
	])('%j -> %j', (choice, want) => {
		expect(ownerFields(choice)).toEqual(want);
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
	const owned = 'An internal item belongs to no project: pick none, or drop internal.';
	const pickOrInternal = 'Pick a project, or tag it internal.';
	const pick = 'Pick a project.';
	it.each([
		['racks', 'tech', [], ['internal'], null, admin],
		['racks', 'tech', ['noc'], ['noc', 'internal'], 3, admin],
		['servers', 'tech', [], ['internal'], null, admin],
		['racks', 'viewer', [], ['internal'], null, admin],
		['racks', 'tech', ['internal'], [], 3, admin],
		['servers', 'tech', ['internal', 'a::vm'], ['a::vm'], null, admin],
		['racks', 'admin', [], ['internal'], null, ''],
		['servers', 'admin', [], ['internal', 'a::vm'], null, ''],
		['racks', 'admin', ['internal'], [], 3, ''],
		['racks', 'tech', ['internal'], ['internal', 'noc'], null, ''],
		['racks', 'tech', ['internal'], ['internal', 'a::srv'], null, ''],
		['racks', 'tech', [], ['noc'], 3, ''],
		['equipment', 'tech', [], [], 3, ''],
		['power-supplies', 'tech', [], [], 0, ''],
		['racks', 'admin', [], ['internal'], 3, owned],
		['servers', 'tech', ['internal'], ['internal'], 0, owned],
		['equipment', 'admin', [], ['internal'], null, kind],
		['power-supplies', 'admin', ['internal'], ['internal'], null, kind],
		['rack-spaces', 'admin', [], ['internal'], null, kind],
		['projects', 'admin', [], ['internal'], null, kind],
		// an object has a project, or is an internal rack or server: never neither.
		['racks', 'tech', [], [], null, pickOrInternal],
		['servers', 'admin', [], ['noc'], null, pickOrInternal],
		['racks', 'admin', ['internal'], [], null, pickOrInternal],
		['equipment', 'admin', [], [], null, pick],
		['non-rack-equipment', 'tech', [], ['noc'], null, pick],
		['power-supplies', 'tech', [], [], null, pick],
		// a container never has one, and needs none.
		['buildings', 'tech', [], ['noc'], null, ''],
		['rack-spaces', 'tech', [], [], null, '']
	])('%s as %s, had %j, saving %j with project %j', (path, role, had, tags, project, want) => {
		expect(tagRefusal(path, role, had, tags, project)).toBe(want);
	});
});
