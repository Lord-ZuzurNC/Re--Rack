<script lang="ts">
	import { onMount } from 'svelte';
	import { page } from '$app/state';
	import { api } from '#lib/api';
	import { floorFigures, floorSpaceRows, previewUnit, spaceLabel, type FloorSpaceRow } from '#lib/floor-plan';
	import type { Point } from '#lib/geometry/grid';
	import { breathes, breathingPlaces } from '#lib/milestones';
	import type { Project } from '#lib/ownership';
	import { offset, powerLines, roomOrigin, type RackSpace, type Room, type Shaped, type Socket, type StockArea } from '#lib/plan';
	import type PlanComponent from '#lib/Plan.svelte';
	import { powerLinks } from '#lib/power';
	import RackFaces from '#lib/RackFaces.svelte';
	import { slotReserveHref } from '#lib/requests';
	import type { Me } from '#lib/roles';
	import { chips, COLORS, contentsOf, inScope, keyOf, KIND_LABELS, largestRun, litPlaces, locate, objectHref, projectColor, rackNote, RACK_NOTES, rackSpaceColors, readFilter, withFilter, type Place, type RackNote } from '#lib/scope';
	import { errorText } from '#lib/text';
	import Tip from '#lib/Tip.svelte';
	import Views from '#lib/Views.svelte';

	let error = $state('');
	let shell = $state<HTMLDivElement>();
	let fileable = $state<Project[]>([]);
	let canDraw = $state(false);
	onMount(() => {
		void api<Project[]>('GET', 'me/projects').then((value) => { fileable = value; }, (err) => {
			error += ` Request and reservation actions unavailable. Could not load project roles. ${errorText(err)}`;
		});
		void api<Me>('GET', 'me').then(({ global_role }) => {
			canDraw = global_role === 'admin' || global_role === 'tech';
		}, (err) => {
			error += ` Building editor links unavailable. Could not load your role. ${errorText(err)}`;
		});
	});

	let tip: ReturnType<typeof Tip<FloorSpaceRow>>;
	let show = $state<RackNote>('free');
	let onlyScope = $state(false);
	let planModule: Promise<typeof import('#lib/Plan.svelte')>;
	const loadPlan = () => (planModule ??= import('#lib/Plan.svelte'));
	let plan: PlanComponent | undefined = $state();
	let shownSpace = $state<number | null>(null);
	let phone = $state(false);
	onMount(() => {
		const media = matchMedia('(max-width: 45rem)');
		const update = () => { phone = media.matches; };
		update();
		media.addEventListener('change', update);
		return () => media.removeEventListener('change', update);
	});
	function clearSelection() {
		shownSpace = null;
		tip?.dismiss();
	}
	$effect(() => {
		// Floor, building and inventory filters live in the URL, including Back/Forward.
		page.url.search;
		clearSelection();
	});

	const tab = (key: string, id: number) => {
		const q = new URLSearchParams(page.url.searchParams);
		q.set(key, String(id));
		if (key === 'building') q.delete('floor');
		return `?${q}`;
	};
	const param = (k: string) => Number(page.url.searchParams.get(k));
	const requestRack = (id: number) => `/requests/?type=rack-space&rack_space=${id}`;
	function rackPoint(space: RackSpace, room?: Room) {
		return room?.corners && space.x !== null && space.y !== null
			? offset({ x: space.x, y: space.y }, roomOrigin(room.corners))
			: null;
	}

	function showRack(id: number, point: Point, preview = false) {
		shownSpace = id;
		shell?.scrollIntoView({ block: 'start', behavior: 'instant' });
		plan?.showPoint(point, !preview, phone && preview);
	}

	function openPreview(row: FloorSpaceRow, source: HTMLElement) {
		const tableRow = source.closest('tr');
		if (!tableRow) return;
		const { left, bottom } = source.getBoundingClientRect();
		void tip?.open(row, { x: left, y: bottom }, source, { row: tableRow });
	}

	function blurPreview(event: FocusEvent) {
		if (!(event.relatedTarget as Element | null)?.closest?.('#rack-preview')) tip?.dismiss();
	}
</script>

<Views view="global-visual" bind:error>
	{#snippet children({ downloads, entries, places, index, projects, cables, scope, filter, today, breathing, milestones })}
		{@const building = places.building.find((b) => b.id === param('building')) ?? places.building[0]}
		{@const floors = places.floor.filter((f) => f.building_id === building?.id)}
		{@const floor = floors.find((f) => f.id === param('floor')) ?? floors[0]}
		{@const allRooms = places.room as Room[]}
		{@const rooms = allRooms.filter((r) => r.floor_id === floor?.id)}
		{@const rackSpaces = places['rack-space'] as RackSpace[]}
		{@const rowsAt = (id: number) => {
			const roomIds = new Set(allRooms.filter((room) => room.floor_id === id).map((room) => room.id));
			return floorSpaceRows(rackSpaces.filter((space) => roomIds.has(space.room_id)), index, scope);
		}}
		{@const drawn = (id: number) => allRooms.some(r => r.floor_id === id && r.corners)
			|| (places['stock-area'] as unknown as StockArea[]).some(a => a.parent_type === 'floor' && a.parent_id === id && a.corners)}
		<div class="row where">
			{#if places.building.length > 1}
				<nav aria-label="Buildings" class="tabs">
					{#each places.building as b (b.id)}
						<a href={tab('building', b.id)} data-sveltekit-reset="false" aria-current={b.id === building?.id ? 'page' : undefined}>{b.name}</a>
					{/each}
				</nav>
			{:else if building}
				<p data-building><strong>{building.name}</strong></p>
			{/if}
			{#if floors.length}
				<nav aria-label="Floors" class="tabs">
					{#each floors as f (f.id)}
						<a href={tab('floor', f.id)} data-sveltekit-reset="false" aria-current={f.id === floor?.id ? 'page' : undefined}>
							{f.name}<span class="tabular muted">&nbsp;· {drawn(f.id) ? floorFigures(rowsAt(f.id)) : 'not drawn yet'}</span>
						</a>
					{/each}
				</nav>
			{:else if building}
				<p>No floor in {building.name}.{#if canDraw}{' '}<a href="/building/?id={building.id}">Add one in the building editor</a>.{/if}</p>
			{/if}
		</div>
		{#if building && floor}
			{@const editor = `/building/?id=${building.id}&floor=${floor.id}`}
			{@const rows = rowsAt(floor.id)}
			{@const roomById = new Map(rooms.map((room) => [room.id, room]))}
			{@const visibleRows = onlyScope ? rows.filter((row) => row.scope === 'In scope') : rows}
			{@const rowBySpace = new Map(rows.map((row) => [row.space.id, row]))}
			{@const spaces = rows.map((row) => row.space)}
			{@const here = entries.filter((e) => e.kind !== 'rack' && e.item.parent_type !== 'rack' && inScope(e, scope) && locate(e, entries, places, index).floor?.id === floor.id)}
			{@const racks = entries.filter((e) => e.kind === 'rack')}
			{@const sockets = (places['power-socket'] as Socket[]).filter((socket) => roomById.has(socket.room_id))}
			{@const tables = (places.table as Shaped[]).filter((table) => roomById.has(table.room_id))}
			{@const stockAreas = (places['stock-area'] as unknown as StockArea[]).filter((area) => area.parent_type === 'room' ? roomById.has(area.parent_id) : area.parent_id === floor.id)}
			{@const links = powerLinks(racks.map((e) => e.item), entries.filter((e) => e.kind === 'power-supply').map((e) => e.item), cables)}
			{@const placed = rows.filter(({ space }) => rackPoint(space, roomById.get(space.room_id)))}
			{@const lit = litPlaces(entries, scope)}
			{@const planBreathing = breathingPlaces(entries, breathing, (e) => projectColor(e.item.project_id, projects))}
			<p class="sr-only" role="status">{floor.name} · {drawn(floor.id) ? floorFigures(rows) : 'not drawn yet'}</p>
			{#if !rooms.length && !stockAreas.length}
				<p class="card" data-empty>No rooms on {floor.name}.{#if canDraw}{' '}<a href={editor}>Draw rooms in the building editor</a>.{/if}</p>
			{:else}
				<div bind:this={shell} class="plan-shell" id="floor-plan">
					<div class="toolbar">
						<div class="segments" role="group" aria-label="Show on each rack">
							<span>Show:</span>
							{#each Object.keys(RACK_NOTES) as key (key)}
								<button type="button" class="small" aria-pressed={show === key} onclick={() => (show = key as RackNote)}>{RACK_NOTES[key as RackNote]}</button>
							{/each}
						</div>
						<div class="segments" role="group" aria-label="Plan zoom">
							<button type="button" class="small" aria-label="Zoom out" onclick={() => plan?.zoomBy(1 / 1.2)}>−</button>
							<button type="button" class="small" aria-label="Zoom in" onclick={() => plan?.zoomBy(1.2)}>+</button>
							<button type="button" class="small" aria-keyshortcuts="0" onclick={() => plan?.fit()}>Fit</button>
						</div>
						<details><summary>Export</summary>{@render downloads()}</details>
					</div>
					<div class="frame">
						{#await loadPlan() then { default: Plan }}
							<Plan
								bind:this={plan}
								viewOnly
								label="Plan for {floor.name}"
								summary="{building.name}, {floor.name}. Rooms, rack-spaces and power connections. See Floor contents for rack links and empty rack-spaces."
								keys="Arrow keys pan, plus and minus zoom, and 0 fits the floor."
								walls={(building as Place & { walls: Point[] | null }).walls ?? []}
								floorId={floor.id}
								fitOn="{building.id}:{floor.id}"
								{rooms}
								{tables}
								{stockAreas}
								rackSpaces={spaces}
								{sockets}
								inset={{ x: 16, y: 16 }}
								{lit}
								selected={shownSpace === null ? null : `rack-space:${shownSpace}`}
								gridOpacity={0.4}
								free={new Set(rows.filter(({ rack }) => !rack).map(({ space }) => space.id))}
								rackNames={new Map(rows.flatMap(({ rack, space }) => rack ? [[space.id, rack.item.name]] : []))}
								notes={new Map(rows.flatMap(({ rack, space }) => rack ? [[space.id, rackNote(rack, index, show, today)]] : []))}
								onrackclick={(space, { evt }, source) => {
									const row = rowBySpace.get(space.id);
									if (!row) return;
									shownSpace = space.id;
									if (phone) {
										const point = rackPoint(space, roomById.get(space.room_id));
										if (point) showRack(space.id, point, true);
									}
									void tip?.open(row, { x: evt.clientX, y: evt.clientY }, source, { bounds: source });
								}}
								onstageclick={clearSelection}
								rackColors={rackSpaceColors(entries, projects)}
								powerLinks={links}
								breathing={planBreathing}
								onrackhover={(space, { evt }) => {
									const frame = (evt.target as Element | null)?.closest<HTMLElement>('.plan');
									const row = space && rowBySpace.get(space.id);
									if (!frame) return;
									if (!phone && row?.rack) tip?.show(row, { x: evt.clientX, y: evt.clientY }, frame, false, frame);
									else tip?.leave(frame);
								}}
							/>
						{/await}
					</div>
				</div>
				<ul class="legend" aria-label="Plan key" data-legend>
					{#if placed.some(r => r.rack && lit.has(`rack-space:${r.space.id}`))}<li><span class="key lit"></span> In scope</li>{/if}
					{#if placed.some(r => r.rack && !lit.has(`rack-space:${r.space.id}`))}<li><svg class="key out" viewBox="0 0 24 12" aria-hidden="true"><path d="M0 10 10 0 M3 12 15 0 M8 12 20 0 M13 12 24 1 M18 12 24 6" /></svg> Out of scope</li>{/if}
					{#if placed.some(r => !r.rack)}<li><span class="key free"></span> Free rack-space</li>{/if}
					{#if placed.some(r => r.rack)}<li><span class="key edge" style:--edge-swatch={COLORS['dark-blue']}></span> Front edge in project color</li>{/if}
					{#if powerLines(links, spaces, sockets, rooms).length}<li><span class="key power"></span> Power cable</li>{/if}
					{#if placed.some(r => planBreathing.has(`rack-space:${r.space.id}`))}<li><span class="key milestone"></span> Milestone today</li>{/if}
					{#if shownSpace !== null}<li><span class="key selection"></span> Selected</li>{/if}
				</ul>
				<p class="hint">{phone ? 'Tap to preview. Drag to pan, pinch or use + and − to zoom.' : 'Click a rack or press Enter on its table button to preview. Down arrow enters preview actions. Drag or use arrow keys to pan. Ctrl+wheel or + and − zoom. Press 0 to fit.'}</p>
				<p class="sr-only" aria-live="polite">{shownSpace === null ? '' : `${rowBySpace.get(shownSpace)?.space.name} shown on the plan.`}</p>
				<section class="card" aria-labelledby="floor-contents">
					<div class="row contents-head">
						<h2 id="floor-contents">Floor contents</h2>
						<label class="scope-toggle"><input type="checkbox" bind:checked={onlyScope} onchange={clearSelection} /> Only in scope</label>
					</div>
					{#if visibleRows.length}
						{#if phone}
							{#each visibleRows as row (row.space.id)}
								{@const { space, rack } = row}
								{@const room = roomById.get(space.room_id)}
								{@const point = rackPoint(space, room)}
								<button class="compact-row" aria-haspopup="dialog" onclick={(event) => {
									if (point) showRack(space.id, point, true);
									void tip?.open(row, { x: 0, y: 0 }, event.currentTarget);
								}}>
									<strong>{rack?.item.name ?? 'Empty'} · {spaceLabel(space.name)}</strong>
									<span>{room?.name} · {row.scope}{rack ? ` · ${row.freeU}U free` : ''}{point ? '' : ' · Unplaced'}</span>
								</button>
							{/each}
						{:else}
							<!-- svelte-ignore a11y_no_noninteractive_tabindex (Keyboard scrolling.) -->
							<div class="table-wrap" role="region" aria-label="Rack-spaces" tabindex="0">
								<table class="stack" aria-label="Rack-spaces">
									<thead>
										<tr>
											<th scope="col">Rack-space</th><th scope="col">Room</th><th scope="col">Rack</th><th scope="col">Project</th><th scope="col">Free U</th><th scope="col">Scope</th><th scope="col">Plan</th>
										</tr>
									</thead>
									<tbody>
										{#each visibleRows as row (row.space.id)}
											{@const { space, rack } = row}
											{@const room = roomById.get(space.room_id)}
											{@const point = rackPoint(space, room)}
											{@const project = rack && projects.find((p) => p.id === rack.item.project_id)}
											<tr>
												<th scope="row" class="mono">{spaceLabel(space.name)}</th>
												<td data-label="Room">{room?.name}</td>
												<td data-label="Rack">
													<button class="small mono" aria-haspopup="dialog" aria-controls="rack-preview"
														onclick={(ev) => openPreview(row, ev.currentTarget)} onblur={blurPreview}>
														{rack?.item.name ?? 'Preview empty space'}
													</button>
												</td>
												<td data-label="Project">{#if project}<span class="swatch" style:background={projectColor(project.id, projects)}></span> {project.project_name}{:else}—{/if}</td>
												<td data-label="Free U" class="tabular">{rack ? row.freeU : '—'}</td>
												<td data-label="Scope">{row.scope}{#if planBreathing.has(`rack-space:${space.id}`)}{' · '}Milestone today{/if}</td>
												<td data-label="Plan">
													{#if point}
														<button class="small" aria-label="Show {spaceLabel(space.name)} on plan" aria-controls="floor-plan"
															onclick={() => showRack(space.id, point)}>Show on plan</button>
													{:else}Unplaced{/if}
												</td>
											</tr>
										{/each}
									</tbody>
								</table>
							</div>
						{/if}
					{:else}
						<p class="hint">
							{onlyScope ? 'No racks in scope.' : 'No rack-spaces on this floor.'}
							{#if onlyScope && chips(filter, projects).length}
								<a href="?{withFilter(page.url.searchParams, readFilter(new URLSearchParams()))}" data-sveltekit-reset="false">Clear filters</a>
							{/if}
						</p>
					{/if}
				</section>
				{#if here.length || tables.length || stockAreas.length || sockets.length}
					<section class="card" aria-labelledby="other-contents">
						<h2 id="other-contents">Other floor contents</h2>
						<ul>
							{#each tables as table (table.id)}
								<li><span class="mono">{table.name}</span> · Table · {roomById.get(table.room_id)?.name}</li>
							{/each}
							{#each stockAreas as area (area.id)}
								<li><span class="mono">{area.name}</span> · Stock area · {area.parent_type === 'room' ? roomById.get(area.parent_id)?.name : floor.name}</li>
							{/each}
							{#each sockets as socket (socket.id)}
								<li><span class="mono">{socket.name}</span> · Power socket · {roomById.get(socket.room_id)?.name}</li>
							{/each}
							{#each here as e (keyOf(e))}
								{@const location = locate(e, entries, places, index)}
								{@const project = projects.find((p) => p.id === e.item.project_id)}
								<li>
									<a href={objectHref(e)} class="mono">{e.item.name}</a> · {KIND_LABELS[e.kind]}
									{#if project}{' · '}<span class="swatch" style:background={projectColor(project.id, projects)}></span> {project.project_name}{/if}
									{#if location.holder}{' · '}{location.holder.name}{/if}
									{#if breathes(e, breathing)}{' · '}Milestone today{/if}
								</li>
							{/each}
						</ul>
					</section>
				{/if}
			{/if}
		{/if}
		<Tip id="rack-preview" bind:this={tip} planPreview bottomSheet={phone}>
			{#snippet children({ rack, space }: FloorSpaceRow, actionable: boolean)}
				{@const contents = rack ? contentsOf(index, rack.item.id) : []}
				{@const run = rack && largestRun(rack.item.height as number, contents)}
				{@const reserve = rack && slotReserveHref('rack', rack.item, fileable, run ? { u: run.from, rail: 'front' } : undefined)}
				<div data-preview={rack?.item.name ?? space.name} data-preview-unit={previewUnit(contents, run?.from ?? 1)}>
					<div class="row actions" data-preview-header>
						<h3>{rack?.item.name ?? spaceLabel(space.name)}</h3>
						{#if rack && [rack, ...contents].some(e => breathes(e, breathing))}<span class="badge">Milestone today</span>{/if}
						{#if actionable}
							{#if rack}
								<a class="button" href={objectHref(rack)}>Open rack</a>
								{#if reserve}<a class="button" href={reserve}>Reserve</a>{/if}
							{:else if fileable.length}
								<a class="button" href={requestRack(space.id)}>Request a rack here</a>
							{/if}
							<button type="button" onclick={() => tip?.close()}>Close</button>
						{/if}
					</div>
					{#if rack}
						<RackFaces {projects} rack={rack.item} {contents} lit={scope.items} {breathing} {milestones} currentRack compact={phone} preview />
					{:else}
						<p>Empty rack-space <span class="mono">{spaceLabel(space.name)}</span></p>
					{/if}
				</div>
			{/snippet}
		</Tip>
	{/snippet}
</Views>

<style>
	.where {
		margin-bottom: var(--space-3);
	}
	.where p, .contents-head h2 {
		margin: 0;
	}
	.tabs {
		display: flex;
		flex-wrap: wrap;
		width: fit-content;
		margin-bottom: 0;
	}
	section {
		margin-top: var(--space-5);
	}
	section > h2 {
		margin-top: 0;
	}
	.plan-shell {
		scroll-margin-top: var(--bar-h, 0px);
		border: 1px solid var(--border-strong);
		border-radius: var(--radius);
		background: var(--surface);
		overflow: hidden;
	}
	.toolbar, .contents-head {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-2);
	}
	.toolbar {
		padding: var(--space-2);
		border-bottom: 1px solid var(--border);
	}
	.contents-head {
		margin-bottom: var(--space-3);
	}
	.segments {
		display: inline-flex;
		align-items: center;
		flex-wrap: wrap;
		gap: var(--space-1);
	}
	.segments [aria-pressed='true'] {
		background: var(--accent-soft);
		border-color: var(--accent-text);
		color: var(--accent-text);
	}
	.frame {
		height: min(70svh, 44rem);
	}
	.legend {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-1) var(--space-3);
		padding: 0;
		list-style: none;
		color: var(--muted);
	}
	.legend li, .scope-toggle {
		display: inline-flex;
		align-items: center;
		gap: var(--space-2);
	}
	.key {
		display: inline-block;
		width: 1.6em;
		height: 0.9em;
		border: 1px solid var(--border-strong);
	}
	.key.lit {
		background: var(--plan-in-scope);
	}
	.key.out {
		background: var(--plan-rack-fill);
		border-color: var(--plan-rack-edge);
	}
	.key.free {
		background: var(--plan-free-fill);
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
	}
	.legend:empty { display: none; }
	.key.milestone {
		width: 0.65em;
		height: 0.65em;
		border-radius: 50%;
		background: var(--plan-paper-ink);
		border-color: var(--paper);
	}
	.key.selection { border: 2px dashed var(--plan-view-selection); background: var(--paper); }
	.toolbar summary { cursor: pointer; min-height: 24px; }
	.compact-row {
		width: 100%;
		min-height: 44px;
		flex-direction: column;
		align-items: start;
		text-align: left;
		white-space: normal;
		overflow-wrap: anywhere;
	}
	.actions h3 {
		margin: 0 auto 0 0;
		overflow-wrap: anywhere;
		min-width: 0;
	}
	.actions {
		position: sticky;
		top: calc(-1 * var(--space-3));
		padding-block: var(--space-2);
		background: var(--surface);
		z-index: 1;
	}
	@media (max-width: 45rem) {
		.frame {
			height: 55svh;
		}
	}
	@media (min-width: 45.01rem) {
		:global(main:has([data-table-preview])) .table-wrap { margin-right: 28rem; }
	}
	@media (pointer: coarse) {
		.toolbar summary { min-height: 44px; }
		.scope-toggle {
			min-height: 44px;
		}
	}
</style>
