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
	import { offset, roomOrigin, type RackSpace, type Room, type Shaped, type Socket, type StockArea } from '#lib/plan';
	import { contentsOf, freeU, inScope, litPlaces, locate, objectHref, projectColor, rackSpaceColors, type Entry, type Place } from '#lib/scope';
	import { breathes, breathingPlaces } from '#lib/milestones';
	import { powerLinks } from '#lib/power';

	let preview = $state<{ rack: Entry; x: number; y: number } | null>(null);
	let plan: Plan | undefined = $state();
	let focusedSpace = $state<number | null>(null);
	let shownSpace = $state<number | null>(null);
	const pick = (key: string, id: number) => {
		focusedSpace = shownSpace = null;
		preview = null;
		const q = new URLSearchParams(page.url.searchParams);
		q.set(key, String(id));
		if (key === 'building') q.delete('floor');
		goto(`?${q}`, { replace: true, reset: false });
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
		{@const rackHref = (rs: RackSpace) => {
			const rack = rackIn(rs);
			return rack ? objectHref(rack) : `/requests/?type=rack-space&rack_space=${rs.id}`;
		}}
		<div class="row where">
		<nav aria-label="Buildings" class="tabs">
			{#each places.building as b (b.id)}
				{@const n = shown.filter((e) => e.kind === 'rack' && where(e).building?.id === b.id).length}
				<button aria-current={b.id === building?.id ? 'page' : undefined} onclick={() => pick('building', b.id)}>{b.name} <span class="tabular muted">({n})</span></button>
			{/each}
		</nav>
		{#if building}
			<span class="muted" aria-hidden="true">›</span>
			<nav aria-label="Floors" class="tabs">
				{#each floors as f (f.id)}
					<button aria-current={f.id === floor?.id ? 'page' : undefined} onclick={() => pick('floor', f.id)}>{f.name}</button>
				{:else}
					No floor in {building.name}.
				{/each}
			</nav>
		{/if}
		</div>
		{#if floor}
			{@const rooms = (places.room as Room[]).filter((r) => r.floor_id === floor.id)}
			{@const rackSpaces = places['rack-space'] as RackSpace[]}
			{@const sockets = places['power-socket'] as Socket[]}
			{@const lit = litPlaces(entries, scope)}
			{@const planBreathing = breathingPlaces(entries, breathing, (e) => projectColor(e.item.project_id, projects))}
			{@const capacity = (rack: Entry) => freeU(rack.item.height as number, contentsOf(entries, rack.item.id))}
			{@const spaces = rackSpaces.filter((rs) => rooms.some((room) => room.id === rs.room_id))}
			{@const highlighted = focusedSpace ?? shownSpace}
			<div class="frame" id="floor-plan">
			<Plan
				bind:this={plan}
				label="Floor plan for {floor.name}"
				summary="{building?.name}, {floor.name}. Rooms, rack-spaces and power connections. See Floor contents for rack links and empty rack-space requests."
				walls={(building as Place & { walls: Point[] | null }).walls ?? []}
				floorId={floor.id}
				{rooms}
				tables={places.table as Shaped[]}
				stockAreas={places['stock-area'] as unknown as StockArea[]}
				rackSpaces={spaces}
				{sockets}
				inset={{ x: 16, y: 16 }}
				{lit}
				selected={highlighted === null ? null : `rack-space:${highlighted}`}
				gridOpacity={0.4}
				free={new Set(spaces.filter((rs) => !rackIn(rs)).map((rs) => rs.id))}
				notes={new Map(racks.filter((r) => r.item.parent_type === 'rack-space').map((r) => [r.item.parent_id as number, `${capacity(r)}U free`]))}
				onrackclick={(rs) => goto(rackHref(rs))}
				onstageclick={() => (shownSpace = null)}
				rackColors={rackSpaceColors(entries, projects)}
				powerLinks={powerLinks(racks.map((e) => e.item), entries.filter((e) => e.kind === 'power-supply').map((e) => e.item), cables)}
				breathing={planBreathing}
				onrackhover={(rs: RackSpace | null, e: KonvaEventObject<MouseEvent>) => {
					const rack = rs && rackIn(rs);
					preview = rack ? { rack, x: e.evt.clientX, y: e.evt.clientY } : null;
				}}
			/>
			</div>
			<p class="hint legend" data-legend>
				<span class="key lit"></span> in scope · <span class="key out"></span> out of scope · <span class="key free"></span> empty rack-space (free in any scope), click to request a rack ·
				<span class="key edge"></span> front edge, its rack's project color · <span class="key power"></span> power cable · glow: a milestone today. Click a rack to open it. Drag
				or use arrow keys to pan. Zoom with Ctrl+wheel, pinch, or +/−. Press 0 to reset zoom.
			</p>
			<p class="sr-only" aria-live="polite">{shownSpace === null ? '' : `${spaces.find((rs) => rs.id === shownSpace)?.name} shown on the plan.`}</p>
			<section class="card" aria-labelledby="floor-contents">
				<h2 id="floor-contents">Floor contents</h2>
				{#each rooms as room (room.id)}
					{@const roomSpaces = spaces.filter((rs) => rs.room_id === room.id)}
					{@const roomSockets = sockets.filter((s) => s.room_id === room.id)}
					<h3 id="plan-room-{room.id}">{room.name}</h3>
					{#if roomSockets.length}
						<p>Power-sockets
							{#each roomSockets as socket, i (socket.id)}{i ? ', ' : ' '}<span class="mono">{socket.name}</span>{/each}
						</p>
					{/if}
					{#if roomSpaces.length}
						<div class="table-wrap">
							<table aria-labelledby="plan-room-{room.id}">
								<thead>
									<tr>
										<th scope="col">Rack-space</th><th scope="col">Rack</th><th scope="col">Project</th><th scope="col">Free U</th><th scope="col">Scope</th><th scope="col">Plan</th>
									</tr>
								</thead>
								<tbody>
									{#each roomSpaces as rs (rs.id)}
										{@const rack = rackIn(rs)}
										{@const project = rack && projects.find((p) => p.id === rack.item.project_id)}
										{@const onPlan = room.corners && rs.x !== null && rs.y !== null ? offset({ x: rs.x, y: rs.y }, roomOrigin(room.corners)) : null}
										{@const inFilter = lit.has(`rack-space:${rs.id}`)}
										<tr>
											<th scope="row" class="mono">{rs.name}</th>
											<td><a href={rackHref(rs)} class:mono={rack} aria-label={rack ? `Open rack ${rack.item.name}` : `Request a rack in ${rs.name}`}
												onfocus={() => (focusedSpace = rs.id)} onblur={() => (focusedSpace = null)}>{rack ? rack.item.name : 'Request a rack'}</a></td>
											<td>{#if project}<span class="swatch" style:background={projectColor(project.id, projects)}></span> {project.name}{:else}—{/if}</td>
											<td class="tabular">{rack ? capacity(rack) : '—'}</td>
											<td>{rack ? (inFilter ? 'In scope' : 'Out of scope') : 'Empty'}{#if inFilter && planBreathing.has(`rack-space:${rs.id}`)}{' · Milestone today'}{/if}</td>
											<td>
												{#if onPlan}
													<button class="small" aria-label="Show {rs.name} on plan" aria-controls="floor-plan"
														onfocus={() => (focusedSpace = rs.id)} onblur={() => (focusedSpace = null)}
														onclick={() => { shownSpace = rs.id; plan?.showPoint(onPlan); }}>Show on plan</button>
												{:else}
													Unplaced
												{/if}
											</td>
										</tr>
									{/each}
								</tbody>
							</table>
						</div>
					{:else}
						<p class="hint">No rack-spaces in this room.</p>
					{/if}
				{:else}
					<p class="hint">No rooms on this floor.</p>
				{/each}
			</section>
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
	/* One row: the building, then its floors. */
	.where {
		margin-bottom: var(--space-4);
	}
	.tabs {
		display: flex;
		width: fit-content;
		margin-bottom: 0;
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
