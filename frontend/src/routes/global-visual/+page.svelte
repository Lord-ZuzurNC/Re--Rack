<script lang="ts">
	import { onMount } from 'svelte';
	import { api } from '#lib/api';
	import type { Project } from '#lib/ownership';

	let fileable = $state<Project[]>([]);
	onMount(() => { void api<Project[]>('GET', 'me/projects').then((value) => { fileable = value; }, () => {}); });
	// global-visual (SPEC §10): one tab per building, one sub-tab per floor, the floor's
	// plan (the building editor's, read-only) with what is in scope lit and the rest dimmed.
	// Hovering a rack-space that holds a rack previews that rack, front and rear, in a tooltip
	// beside the pointer; clicking it opens that rack, or, on an empty (dashed) rack-space,
	// a request for a rack there. A finger's first tap previews, its second opens; the keyboard
	// gets the same preview on a rack's link under Floor contents. Buildings and floors are links,
	// so Back returns to the one before. The plan fills its frame and pans and zooms as the editor's does.
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import type { KonvaEventObject } from 'konva/lib/Node';
	import Views from '#lib/Views.svelte';
	import type PlanComponent from '#lib/Plan.svelte';
	import RackFaces from '#lib/RackFaces.svelte';
	import Tip from '#lib/Tip.svelte';
	import type { Point } from '#lib/geometry/grid';
	import { anchorOf } from '#lib/tip';
	import { plural } from '#lib/text';
	import { offset, roomOrigin, type RackSpace, type Room, type Shaped, type Socket, type StockArea } from '#lib/plan';
	import { chips, COLORS, contentsOf, freeU, inScope, keyOf, KIND_LABELS, litPlaces, locate, objectHref, projectColor, rackNote, RACK_NOTES, rackSpaceColors, readFilter, withFilter, type Entry, type Location, type Place, type RackNote } from '#lib/scope';
	import { breathes, breathingPlaces } from '#lib/milestones';
	import { powerLinks } from '#lib/power';

	function rackCounts(racks: Entry[], where: (entry: Entry) => Location) {
		const counts = { building: new Map<number, number>(), floor: new Map<number, number>() };
		for (const rack of racks) {
			const location = where(rack);
			for (const kind of ['building', 'floor'] as const) {
				const place = location[kind];
				if (place) counts[kind].set(place.id, (counts[kind].get(place.id) ?? 0) + 1);
			}
		}
		return counts;
	}

	// `rack`: none on an empty rack-space a finger tapped. `touch`: says what the second tap does.
	type Preview = { rack?: Entry; name: string; touch: boolean };
	let tip: ReturnType<typeof Tip<Preview>>;
	const canvasTrigger = new EventTarget();
	let show = $state<RackNote>('free'); // the line under each rack's name on the plan
	let planModule: Promise<typeof import('#lib/Plan.svelte')>;
	const loadPlan = () => (planModule ??= import('#lib/Plan.svelte'));
	let plan: PlanComponent | undefined = $state();
	let focusedSpace = $state<number | null>(null);
	let shownSpace = $state<number | null>(null);
	const leave = () => {
		focusedSpace = shownSpace = null;
		tip?.dismiss();
	};
	const tab = (key: string, id: number) => {
		const q = new URLSearchParams(page.url.searchParams);
		q.set(key, String(id));
		if (key === 'building') q.delete('floor');
		return `?${q}`;
	};
	const param = (k: string) => Number(page.url.searchParams.get(k));
</script>

<Views view="global-visual">
	{#snippet children({ entries, places, index, projects, cables, scope, filter, today, breathing, milestones })}
		{@const shown = entries.filter((e) => inScope(e, scope))}
		{@const where = (e: Entry) => locate(e, entries, places, index)}
		{@const building = places.building.find((b) => b.id === param('building')) ?? places.building[0]}
		{@const floors = places.floor.filter((f) => f.building_id === building?.id)}
		{@const floor = floors.find((f) => f.id === param('floor')) ?? floors[0]}
		{@const here = shown.filter((e) => e.item.parent_type !== 'rack' && where(e).floor?.id === floor?.id)}
		{@const racks = entries.filter((e) => e.kind === 'rack')}
		{@const rackIn = (rs: RackSpace) => index.byParent.get(`rack-space:${rs.id}`)?.find((r) => r.kind === 'rack')}
		{@const rackHref = (rs: RackSpace) => {
			const rack = rackIn(rs);
			return rack ? objectHref(rack) : `/requests/?type=rack-space&rack_space=${rs.id}`;
		}}
		{@const counts = rackCounts(racks.filter((e) => inScope(e, scope)), where)}
		{@const racksAt = (key: 'building' | 'floor', id: number) => plural(counts[key].get(id) ?? 0, 'rack')}
		<div class="row where">
		{#if places.building.length > 1}
			<nav aria-label="Buildings" class="tabs">
				{#each places.building as b (b.id)}
					<a href={tab('building', b.id)} data-sveltekit-reset="false" aria-current={b.id === building?.id ? 'page' : undefined} onclick={leave}>{b.name} <span class="tabular muted">· {racksAt('building', b.id)} in scope</span></a>
				{/each}
			</nav>
		{:else if building}
			<!-- One building: nothing to pick, so no tab bar. -->
			<p data-building><strong>{building.name}</strong> <span class="tabular muted">· {racksAt('building', building.id)} in scope</span></p>
		{/if}
		{#if building}
			<span class="muted" aria-hidden="true">›</span>
			{#if floors.length}
				<nav aria-label="Floors" class="tabs">
					{#each floors as f (f.id)}
						<a href={tab('floor', f.id)} data-sveltekit-reset="false" aria-current={f.id === floor?.id ? 'page' : undefined} onclick={leave}>{f.name} <span class="tabular muted">· {racksAt('floor', f.id)}</span></a>
					{/each}
				</nav>
			{:else}
				<p>No floor in {building.name}. <a href="/building/?id={building.id}">Add one in the building editor</a>.</p>
			{/if}
		{/if}
		{#if floor}
			<label class="show">Show on each rack <select bind:value={show}>{#each Object.entries(RACK_NOTES) as [k, label] (k)}<option value={k}>{label}</option>{/each}</select></label>
		{/if}
		</div>
		{#if floor}
			{@const rooms = (places.room as Room[]).filter((r) => r.floor_id === floor.id)}
			{@const rackSpaces = places['rack-space'] as RackSpace[]}
			{@const sockets = places['power-socket'] as Socket[]}
			{@const lit = litPlaces(entries, scope)}
			{@const planBreathing = breathingPlaces(entries, breathing, (e) => projectColor(e.item.project_id, projects))}
			{@const capacity = (rack: Entry) => freeU(rack.item.height as number, contentsOf(index, rack.item.id))}
			{@const roomIds = new Set(rooms.map((room) => room.id))}
			{@const spaces = rackSpaces.filter((rs) => roomIds.has(rs.room_id))}
			{@const highlighted = focusedSpace ?? shownSpace}
			<div class="frame" id="floor-plan">
			{#await loadPlan() then { default: Plan }}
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
				notes={new Map(racks.filter((r) => r.item.parent_type === 'rack-space').map((r) => [r.item.parent_id as number, rackNote(r, index, show, today)]))}
				onrackclick={(rs) => { if (!rackIn(rs) && !fileable.length) return; tip?.dismiss(); void goto(rackHref(rs)); }}
				onstageclick={() => { shownSpace = null; tip?.dismiss(); }}
				rackColors={rackSpaceColors(entries, projects)}
				powerLinks={powerLinks(racks.map((e) => e.item), entries.filter((e) => e.kind === 'power-supply').map((e) => e.item), cables)}
				breathing={planBreathing}
				onrackhover={(rs: RackSpace | null, e: KonvaEventObject<MouseEvent>) => {
					const rack = rs ? rackIn(rs) : undefined;
					const touch = (e.evt as PointerEvent).pointerType === 'touch';
					if (rs && (rack || (touch && fileable.length))) tip?.show({ rack, name: rs.name, touch }, { x: e.evt.clientX, y: e.evt.clientY }, canvasTrigger);
					else tip?.leave(canvasTrigger);
				}}
			/>
			{/await}
			</div>
			<p class="hint legend" data-legend>
				<span class="key lit"></span> in scope · <span class="key out"></span> out of scope · <span class="key free"></span> empty rack-space (free in any scope), click to request a rack ·
				<span class="key edge" style:--edge-swatch={COLORS['dark-blue']}></span> front edge, its rack's project color · <span class="key power"></span> power cable · glow: a milestone today. Click a rack to open it; a finger's first
				tap previews it, the second opens it; a rack's link under Floor contents previews it on focus. Drag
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
						<!-- svelte-ignore a11y_no_noninteractive_tabindex (Keyboard scrolling.) -->
						<div class="table-wrap" role="region" aria-labelledby="plan-room-{room.id}" tabindex="0">
							<table class="stack" aria-labelledby="plan-room-{room.id}">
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
											<td data-label="Rack">{#if rack || fileable.length}<a href={rackHref(rs)} class:mono={rack} aria-label={rack ? `Open rack ${rack.item.name}` : `Request a rack in ${rs.name}`}
												aria-describedby={rack ? 'rack-preview' : undefined}
												onfocus={(ev) => { focusedSpace = rs.id; if (rack) tip?.show({ rack, name: rs.name, touch: false }, anchorOf(ev), ev.currentTarget, true); }}
												onblur={(ev) => { focusedSpace = null; tip?.leave(ev.currentTarget, true); }}>{rack ? rack.item.name : 'Request a rack'}</a>{:else}—{/if}</td>
											<td data-label="Project">{#if project}<span class="swatch" style:background={projectColor(project.id, projects)}></span> {project.project_name}{:else}—{/if}</td>
											<td data-label="Free U" class="tabular">{rack ? capacity(rack) : '—'}</td>
											<td data-label="Scope">{rack ? (inFilter ? 'In scope' : 'Out of scope') : 'Empty'}{#if inFilter && planBreathing.has(`rack-space:${rs.id}`)}{' · Milestone today'}{/if}</td>
											<td data-label="Plan">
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
			<section class="card" aria-labelledby="in-scope-title">
				<h2 id="in-scope-title">In scope on {floor.name}</h2>
				{#if here.length}
					<!-- svelte-ignore a11y_no_noninteractive_tabindex (Keyboard scrolling.) -->
					<div class="table-wrap" role="region" aria-labelledby="in-scope-title" tabindex="0">
						<table class="stack" aria-labelledby="in-scope-title">
							<thead>
								<tr><th scope="col">Name</th><th scope="col">Kind</th><th scope="col">Project</th><th scope="col">Free U</th><th scope="col">Place</th></tr>
							</thead>
							<tbody>
								{#each here as e (keyOf(e))}
									{@const l = where(e)}
									{@const project = projects.find((p) => p.id === e.item.project_id)}
									<tr data-scope={e.kind} class="tint" class:breathing={breathes(e, breathing)} data-breathing={breathes(e, breathing)} style="--breathe: {projectColor(e.item.project_id, projects)}">
										<th scope="row"><a href={objectHref(e)} class="mono">{e.item.name}</a>{#if breathes(e, breathing)}{' · Milestone today'}{/if}</th>
										<td data-label="Kind">{KIND_LABELS[e.kind]}</td>
										<td data-label="Project">{#if project}<span class="swatch" style:background={projectColor(project.id, projects)}></span> {project.project_name}{:else}—{/if}</td>
										<td data-label="Free U" class="tabular">{e.kind === 'rack' ? capacity(e) : '—'}</td>
										<td data-label="Place"><span class:mono={l.rackSpace}>{l.holder?.name ?? '—'}</span>{l.room ? `, ${l.room.name}` : ''}</td>
									</tr>
								{/each}
							</tbody>
						</table>
					</div>
				{:else}
					<p data-empty>
						Nothing in scope on {floor.name}.
						{#if chips(filter, projects).length}
							<a href="?{withFilter(page.url.searchParams, readFilter(new URLSearchParams()))}" data-sveltekit-reset="false">Clear filters</a>
						{:else}
							<a href="/building/?id={building?.id}&floor={floor.id}">Place racks in the building editor</a>
						{/if}
					</p>
				{/if}
			</section>
		{/if}
		<Tip id="rack-preview" bind:this={tip}>
			{#snippet children(preview: Preview)}
				<div data-preview={preview.rack?.item.name ?? preview.name}>
					{#if preview.rack}
						<RackFaces {projects} rack={preview.rack.item} contents={contentsOf(index, preview.rack.item.id)} lit={scope.items} {breathing} {milestones} preview />
					{:else}
						<p>Empty rack-space <span class="mono">{preview.name}</span></p>
					{/if}
					{#if preview.touch}<p class="hint">Tap again to {preview.rack ? 'open this rack' : 'request a rack here'}.</p>{/if}
				</div>
			{/snippet}
		</Tip>
	{/snippet}
</Views>

<style>
	/* One row: the building, then its floors. */
	.where {
		margin-bottom: var(--space-4);
	}
	.where p {
		margin: 0;
	}
	.show {
		margin-left: auto;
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
		background: var(--plan-in-scope);
	}
	.key.out {
		background: var(--plan-rack-fill);
		opacity: 0.25;
	}
	.key.free {
		background: var(--plan-rack-fill);
		border-style: dashed;
	}
	.key.edge {
		background: var(--plan-rack-fill);
		border-top: 4px solid var(--edge-swatch);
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
