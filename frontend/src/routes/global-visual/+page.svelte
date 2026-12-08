<script lang="ts">
	// global-visual (SPEC §10): one tab per building, one sub-tab per floor, the floor's
	// plan (the building editor's, read-only) with what is in scope lit and the rest dimmed.
	// Hovering a rack-space that holds a rack previews that rack, front and rear, in a tooltip
	// that follows the pointer; clicking it opens that rack, or, on an empty (dashed) rack-space,
	// a request for a rack there. The plan fills its frame and pans and zooms as the editor's does.
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import type { KonvaEventObject } from 'konva/lib/Node';
	import Views from '#lib/Views.svelte';
	import Plan from '#lib/Plan.svelte';
	import RackFaces from '#lib/RackFaces.svelte';
	import Tip from '#lib/Tip.svelte';
	import type { Point } from '#lib/geometry/grid';
	import type { RackSpace, Room, Shaped, Socket, StockArea } from '#lib/plan';
	import { contentsOf, freeU, inScope, litPlaces, locate, objectHref, projectColor, rackSpaceColors, type Entry, type Place } from '#lib/scope';
	import { breathes, breathingPlaces } from '#lib/milestones';
	import { powerLinks } from '#lib/power';

	let preview = $state<{ rack: Entry; x: number; y: number } | null>(null);
	const pick = (key: string, id: number) => {
		const q = new URLSearchParams(page.url.searchParams);
		q.set(key, String(id));
		if (key === 'building') q.delete('floor');
		goto(`?${q}`, { replaceState: true, keepFocus: true, noScroll: true });
	};
	const param = (k: string) => Number(page.url.searchParams.get(k));
</script>

<Views view="global-visual">
	{#snippet children({ entries, places, projects, cables, scope, breathing, milestones })}
		{@const shown = entries.filter((e) => inScope(e, scope))}
		{@const where = (e: Entry) => locate(e, entries, places)}
		{@const building = places.building.find((b) => b.id === param('building')) ?? places.building[0]}
		{@const floors = places.floor.filter((f) => f.building_id === building?.id)}
		{@const floor = floors.find((f) => f.id === param('floor')) ?? floors[0]}
		{@const here = shown.filter((e) => e.item.parent_type !== 'rack' && where(e).floor?.id === floor?.id)}
		{@const racks = entries.filter((e) => e.kind === 'rack')}
		{@const rackIn = (rs: RackSpace) => racks.find((r) => r.item.parent_type === 'rack-space' && r.item.parent_id === rs.id)}
		<nav aria-label="Buildings" class="tabs">
			{#each places.building as b (b.id)}
				{@const n = shown.filter((e) => e.kind === 'rack' && where(e).building?.id === b.id).length}
				<button aria-current={b.id === building?.id ? 'page' : undefined} onclick={() => pick('building', b.id)}>{b.name} <span class="tabular muted">({n})</span></button>
			{/each}
		</nav>
		{#if building}
			<nav aria-label="Floors" class="tabs">
				{#each floors as f (f.id)}
					<button aria-current={f.id === floor?.id ? 'page' : undefined} onclick={() => pick('floor', f.id)}>{f.name}</button>
				{:else}
					No floor in {building.name}.
				{/each}
			</nav>
		{/if}
		{#if floor}
			<div class="frame">
			<Plan
				walls={(building as Place & { walls: Point[] | null }).walls ?? []}
				floorId={floor.id}
				rooms={(places.room as Room[]).filter((r) => r.floor_id === floor.id)}
				tables={places.table as Shaped[]}
				stockAreas={places['stock-area'] as unknown as StockArea[]}
				rackSpaces={places['rack-space'] as RackSpace[]}
				sockets={places['power-socket'] as Socket[]}
				inset={{ x: 16, y: 16 }}
				lit={litPlaces(entries, scope)}
				gridOpacity={0.4}
				free={new Set((places['rack-space'] as RackSpace[]).filter((rs) => !rackIn(rs)).map((rs) => rs.id))}
				notes={new Map(racks.filter((r) => r.item.parent_type === 'rack-space').map((r) => [r.item.parent_id as number, `${freeU(r.item.height as number, contentsOf(entries, r.item.id))}U free`]))}
				onrackclick={(rs: RackSpace) => {
					const rack = rackIn(rs);
					goto(rack ? `/rack/?id=${rack.item.id}` : `/requests/?type=rack-space&rack_space=${rs.id}`);
				}}
				rackColors={rackSpaceColors(entries, projects)}
				powerLinks={powerLinks(racks.map((e) => e.item), entries.filter((e) => e.kind === 'power-supply').map((e) => e.item), cables)}
				breathing={breathingPlaces(entries, breathing, (e) => projectColor(e.item.project_id, projects))}
				onrackhover={(rs: RackSpace | null, e: KonvaEventObject<MouseEvent>) => {
					const rack = rs && rackIn(rs);
					preview = rack ? { rack, x: e.evt.clientX, y: e.evt.clientY } : null;
				}}
			/>
			</div>
			<p class="hint legend" data-legend>
				<span class="key lit"></span> in scope · <span class="key out"></span> out of scope · <span class="key free"></span> empty rack-space (free in any scope), click to request a rack ·
				<span class="key edge"></span> front edge, its rack's project color · <span class="key power"></span> power cable · glow: a milestone today. Click a rack to open it; drag
				to pan, Ctrl+wheel or pinch to zoom.
			</p>
			<section class="card" aria-label="In scope on this floor">
				<h2>In scope on {floor.name}</h2>
				<ul class="list">
					{#each here as e (e.kind + e.item.id)}
						<li data-scope={e.kind} class="tint" class:breathing={breathes(e, breathing)} data-breathing={breathes(e, breathing)} style="--breathe: {projectColor(e.item.project_id, projects)}">{e.kind} <a href={objectHref(e)}>{e.item.name}</a>, {where(e).holder?.name ?? ''} in {where(e).room?.name ?? where(e).floor?.name ?? ''}</li>
					{:else}
						<li>nothing</li>
					{/each}
				</ul>
			</section>
		{/if}
		{#if preview}
			<Tip x={preview.x} y={preview.y} data-preview={preview.rack.item.name}>
				<RackFaces {projects} rack={preview.rack.item} contents={contentsOf(entries, preview.rack.item.id)} lit={scope.items} {breathing} {milestones} />
			</Tip>
		{/if}
	{/snippet}
</Views>

<style>
	.tabs {
		display: flex;
		width: fit-content;
	}
	section {
		margin-top: var(--space-5);
	}
	.frame {
		height: min(70vh, 44rem);
		border: 1px solid var(--border-strong);
		border-radius: var(--radius);
		overflow: hidden;
		background: var(--surface);
	}
	/* The plan's own inks (Plan.svelte): themed, but for the fixed in-scope fill and project colour. */
	.key {
		display: inline-block;
		width: 1.6em;
		height: 0.9em;
		vertical-align: -0.1em;
		border: 1px solid var(--muted);
	}
	.key.lit {
		background: #c4c9cf;
	}
	.key.out {
		background: var(--surface-2);
		opacity: 0.4;
	}
	.key.free {
		background: var(--surface-2);
		border-style: dashed;
	}
	.key.edge {
		background: var(--surface-2);
		border-top: 4px solid #1565c0;
	}
	.key.power {
		height: 0;
		border: none;
		border-top: 3px solid var(--power-line);
		vertical-align: 0.25em;
	}
	section h2 {
		margin-top: 0;
	}
</style>
