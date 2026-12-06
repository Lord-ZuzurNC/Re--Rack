import { afterEach, describe, expect, it, vi } from 'vitest';
import { freeColor, ownerFields, ownerLabel, ownsProject, PROJECT_COLORS, dropVmHost, splitTags, tagOf, tagRefusal, tagRows, takeTags, vmHosts } from './ownership';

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

describe('vmHosts', () => {
	const [acme, beta] = [projects[0], { id: 2, project_name: 'Beta', tag: 'beta', color: 'pink' as const }];
	it('lists the projects of its ::vm tags only, in project order', () => {
		expect(vmHosts(['internal', 'beta::vm', 'acme::srv', 'acme', 'acme::vm'], [acme, beta])).toEqual([acme, beta]);
		expect(vmHosts(['beta::vm', 'acme::vmx', 'xacme::vm', 'ghost::vm'], [acme, beta])).toEqual([beta]);
	});
	it('is empty with no relation', () => {
		expect(vmHosts(['internal', 'acme'], [acme, beta])).toEqual([]);
	});
});

describe('dropVmHost', () => {
	afterEach(() => vi.unstubAllGlobals());
	it('PUTs the server as it is, minus only that project\'s ::vm', async () => {
		const fetchMock = vi.fn().mockResolvedValue(new Response('{}', { status: 200 }));
		vi.stubGlobal('fetch', fetchMock);
		vi.stubGlobal('localStorage', { getItem: () => null });
		const server = { id: 7, name: 's', project_id: null, tags: ['internal', 'acme::vm', 'beta::vm', 'acme', 'acme::srv'] };
		await dropVmHost(server, projects[0]);
		const [url, init] = fetchMock.mock.calls[0];
		expect(url).toBe('/api/v1/servers/7');
		expect(init.method).toBe('PUT');
		expect(JSON.parse(init.body)).toEqual({ ...server, tags: ['internal', 'beta::vm', 'acme', 'acme::srv'] });
		expect(server.tags).toContain('acme::vm'); // the item itself is left as it is
	});
});

describe('tagRows', () => {
	const acme = projects[0];
	it('counts ::vm on servers and ::srv on racks per word, joined to the project of that tag, by word', () => {
		const servers = [{ tags: ['acme::vm', 'noc'] }, { tags: ['internal', 'acme::vm', 'b::vm'] }, { tags: [] }];
		const racks = [{ tags: ['internal', 'acme::srv'] }, { tags: ['noc', 'b::srv', 'acme::srv'] }];
		expect(tagRows(servers, racks, projects)).toEqual([
			{ word: 'acme', vm: 2, srv: 2, project: acme },
			{ word: 'b', vm: 1, srv: 1, project: undefined },
			{ word: 'internal', vm: 0, srv: 0, project: undefined },
			{ word: 'internal_it', vm: 0, srv: 0, project: projects[1] },
			{ word: 'noc', vm: 0, srv: 0, project: undefined }
		]);
	});
	it('lists a relation on the wrong kind without counting it', () => {
		expect(tagRows([{ tags: ['acme::srv'] }], [{ tags: ['acme::vm'] }], [acme])).toEqual([{ word: 'acme', vm: 0, srv: 0, project: acme }]);
	});
	it('lists every project tag at 0/0 though nothing carries it, next to a plain tag in use', () => {
		// The reported case: two projects, neither tag filed on anything, only `internal` in use.
		expect(tagRows([{ tags: ['internal'] }], [], projects)).toEqual([
			{ word: 'acme', vm: 0, srv: 0, project: acme },
			{ word: 'internal', vm: 0, srv: 0, project: undefined },
			{ word: 'internal_it', vm: 0, srv: 0, project: projects[1] }
		]);
	});
	it('is empty with no tag and no project', () => {
		expect(tagRows([], [], [])).toEqual([]);
	});
});

describe('takeTags', () => {
	it.each([
		['', [], ''],
		[' , ,', [], ''],
		['internal', [], 'internal'],
		['internal ', ['internal'], ''],
		[' internal , acme::vm,,x y', ['internal', 'acme::vm', 'x'], 'y'],
		['a\tb\nc ', ['a', 'b', 'c'], '']
	])('%j -> %j + %j', (input, tags, rest) => {
		expect(takeTags(input)).toEqual({ tags, rest });
	});
});

describe('tagOf', () => {
	it.each([
		['Network Ops', 'network_ops'],
		[' Padded ', 'padded'],
		['Big  Client\tRack', 'big__client_rack'],
		['', '']
	])('%j -> %j', (name, want) => {
		expect(tagOf(name)).toBe(want);
	});
});

describe('freeColor', () => {
	it('is the first color no project has, else the first', () => {
		expect(freeColor([])).toBe('red');
		expect(freeColor([{ color: 'red' }, { color: 'orange' }])).toBe('yellow');
		expect(freeColor(PROJECT_COLORS.map((color) => ({ color })))).toBe('red');
	});
});

describe('tagRefusal', () => {
	const admin = 'Only an admin may add or remove internal.';
	const kind = 'Only an object (rack, server, equipment, non-rack-equipment, power-supply) may be tagged internal.';
	const owned = 'An internal item belongs to no project: pick none, or drop internal.';
	const relation = 'Relation tags (…::srv, …::vm) are written by approving a request, not by hand.';
	const pickOrInternal = 'Pick a project, or tag it internal.';
	it.each([
		['racks', 'tech', [], ['internal'], null, admin],
		['racks', 'tech', ['noc'], ['noc', 'internal'], 3, admin],
		['servers', 'tech', [], ['internal'], null, admin],
		['racks', 'viewer', [], ['internal'], null, admin],
		['racks', 'tech', ['internal'], [], 3, admin],
		['servers', 'tech', ['internal', 'a::vm'], ['a::vm', 'internal'], null, ''],
		['racks', 'admin', [], ['internal'], null, ''],
		// relation tags: kept as they are, never added or removed by hand, an admin included.
		['servers', 'admin', [], ['internal', 'a::vm'], null, relation],
		['servers', 'admin', ['internal', 'a::vm'], ['internal'], null, relation],
		['racks', 'admin', ['internal', 'a::srv'], ['internal', 'a::srv', 'b::srv'], null, relation],
		['racks', 'tech', ['internal', 'a::srv'], ['a::srv', 'internal', 'noc'], null, ''],
		['racks', 'tech', ['internal', 'b::srv', 'a::vm'], ['a::vm', 'internal', 'b::srv'], null, ''], // reordered, not changed
		['racks', 'admin', ['internal'], [], 3, ''],
		['racks', 'tech', ['internal'], ['internal', 'noc'], null, ''],
		['racks', 'tech', [], ['noc'], 3, ''],
		['equipment', 'tech', [], [], 3, ''],
		['power-supplies', 'tech', [], [], 0, ''],
		['racks', 'admin', [], ['internal'], 3, owned],
		['servers', 'tech', ['internal'], ['internal'], 0, owned],
		['equipment', 'admin', [], ['internal'], null, ''],
		['power-supplies', 'admin', ['internal'], ['internal'], null, ''],
		['non-rack-equipment', 'tech', ['internal'], ['internal', 'noc'], null, ''],
		['equipment', 'admin', [], ['internal'], 3, owned],
		['rack-spaces', 'admin', [], ['internal'], null, kind],
		['projects', 'admin', [], ['internal'], null, kind],
		// an object has a project, or is internal: never neither.
		['racks', 'tech', [], [], null, pickOrInternal],
		['servers', 'admin', [], ['noc'], null, pickOrInternal],
		['racks', 'admin', ['internal'], [], null, pickOrInternal],
		['equipment', 'admin', [], [], null, pickOrInternal],
		['non-rack-equipment', 'tech', [], ['noc'], null, pickOrInternal],
		['power-supplies', 'tech', [], [], null, pickOrInternal],
		// a container never has one, and needs none.
		['buildings', 'tech', [], ['noc'], null, ''],
		['rack-spaces', 'tech', [], [], null, '']
	])('%s as %s, had %j, saving %j with project %j', (path, role, had, tags, project, want) => {
		expect(tagRefusal(path, role, had, tags, project)).toBe(want);
	});
});
