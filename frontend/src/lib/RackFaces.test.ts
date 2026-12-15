import { expect, it } from 'vitest';
import { createServer } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

it('keeps adjacent U slots distinct and offers a single full-name link per mounted item', async () => {
	const server = await createServer({
		configFile: false, logLevel: 'error', plugins: [svelte({ configFile: false })],
		server: { middlewareMode: true, hmr: false, ws: false, watch: null },
		optimizeDeps: { noDiscovery: true }
	});
	try {
		const { render } = await server.ssrLoadModule('svelte/server');
		const { default: RackFaces } = await server.ssrLoadModule('/src/lib/RackFaces.svelte');
		const props = {
			rack: { id: 1, name: 'Rack A', height: 2, shape: '4-posts' }, projects: [],
			contents: [
				{ kind: 'server', item: { id: 1, name: 'Lower', depth: 'full', size: 1, u_position: 1 } },
				{ kind: 'server', item: { id: 2, name: 'Upper long server name', rail: 'front', size: 1, u_position: 2 } },
				{ kind: 'power-supply', item: { id: 3, name: 'Strip', u_position: null } }
			]
		};
		const html = render(RackFaces, { props }).body;
		expect(html).toMatch(/data-item="Upper long server name"[^>]*grid-row: 1 \/ 3/);
		expect(html).toMatch(/data-item="Lower"[^>]*grid-row: 3 \/ 5/);
		expect(html).toContain('title="Upper long server name · front"');
		expect(html).toContain('title="Strip"');
		const list = html.match(/<details[^>]*>(.*?)<\/details>/s)?.[1];
		expect(list).toBeDefined();
		expect(list?.match(/<a /g)).toHaveLength(2);
		expect(list).toContain('Upper long server name');
		expect(list).toContain('U2');
		expect(list).toContain('/object/?kind=server&amp;id=2');
		expect(list).toContain('U1');
		expect(list).not.toContain('Strip');
		expect(render(RackFaces, { props: { ...props, preview: true } }).body).not.toContain('<details');
		const openRuns = [{ rail: 'front', run: { from: 1, to: 1, size: 1, pendingU: 0 } }];
		const picker = render(RackFaces, { props: { ...props, contents: [], preview: true, openRuns } }).body;
		expect(picker).toMatch(/<details[^>]*>.*<button[^>]*>Pick U1 on the front rail<\/button>/s);
	} finally {
		await server.close();
	}
});
