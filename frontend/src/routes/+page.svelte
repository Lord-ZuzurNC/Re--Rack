<script lang="ts">
	import Load from '#lib/Load.svelte';
	import { loadTask, type LoadTask } from '#lib/load.svelte';
	const task = <T,>(get: () => Promise<T>, apply: (data: T) => void) => loadTask(get, apply, () => { void goto('/login/'); });
	import { onMount, tick } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError } from '#lib/api';
	import Bell from '#lib/Bell.svelte';
	import Icon from '#lib/Icon.svelte';
	import { loadBuildings } from '#lib/buildings.svelte';
	import { buildingCounts, sortBy, type Lists } from '#lib/inventory';
	import Logo from '#lib/Logo.svelte';
	import { contentsText, firstRackName, type BuildingTemplate } from '#lib/templates';
	import TemplateThumb from '#lib/TemplateThumb.svelte';
	import { errorText, plural } from '#lib/text';
	import { formatDate, utcDay } from '#lib/dates';
	import type { Milestone } from '#lib/milestones';
	import type { Project } from '#lib/ownership';
	import { KIND_LABELS, OBJ_PATHS, contentsOf, freeU, largestRun, projectColor, type Entry, type Obj, type ObjKind } from '#lib/scope';
	import type { Request } from '#lib/requests';
	import { leadsAny, type Me, type Membership } from '#lib/roles';
	import { freezeText, todayCounts, todayMilestones } from '#lib/today';
	import Callout from '#lib/Callout.svelte';
	import { say } from '#lib/notice.svelte';

	let buildings = $state<{ id: number; name: string }[]>([]);
	let entries = $state<Entry[]>([]);
	let requests = $state<Request[]>([]);
	let me = $state<Me>();
	let memberships = $state<Membership[]>([]);
	let milestones = $state<Milestone[]>([]);
	let projects = $state<Project[]>([]);
	const lead = $derived(!!me && leadsAny(me, memberships));
	const racks = $derived(entries.filter((e) => e.kind === 'rack').map(({ item }) => {
		const contents = contentsOf(entries, item.id);
		const height = item.height as number;
		return {
			parent_type: item.parent_type,
			parent_id: item.parent_id as number,
			free: freeU(height, contents),
			largest: largestRun(height, contents)?.size ?? 0
		};
	}));
	let lists = $state<Omit<Lists, 'racks'>>({ floors: [], rooms: [], stockAreas: [], rackSpaces: [] });
	const counts = $derived(buildingCounts({ ...lists, racks }));
	const COLS = [
		['name', 'Name'],
		['free', 'Free U'],
		['floors', 'Floors'],
		['rooms', 'Rooms'],
		['stock', 'Stock areas'],
		['racks', 'Racks placed']
	] as const;
	let sortCol = $state<(typeof COLS)[number][0]>('name');
	let desc = $state(false);
	let filter = $state(''); // on the name, offered past 8 buildings
	const rows = $derived(sortBy(buildings.filter((b) => b.name.toLowerCase().includes(filter.trim().toLowerCase())).map((b) => ({ ...b, ...counts(b.id) })), sortCol, desc));
	const sort = (c: typeof sortCol) => {
		desc = sortCol === c && !desc;
		sortCol = c;
	};
	const today = utcDay();
	const t = $derived(todayCounts(requests, entries, today, me?.id ?? 0));
	const planning = $derived(todayMilestones(milestones, entries, today));
	const hardwareStatus = $derived({
		loading: inventoryLoads.some(({ task }) => task.loading),
		error: inventoryLoads.some(({ task }) => task.error)
	});
	// A figure is shown only once every list it is counted from has loaded: no false zero.
	const ready = (...tasks: LoadTask[]) => tasks.every((task) => !task.loading && !task.error);
	const freeLoads = () => [floorsLoad, roomsLoad, spacesLoad, ...inventoryLoads.map(({ task }) => task)];
	const known = $derived({
		floors: ready(floorsLoad),
		rooms: ready(floorsLoad, roomsLoad),
		stock: ready(floorsLoad, roomsLoad, stockLoad),
		racks: ready(floorsLoad, roomsLoad, spacesLoad, inventoryLoads.find(({ kind }) => kind === 'rack')!.task),
		free: freeLoads().some((task) => task.loading) ? 'loading' : freeLoads().some((task) => task.error) ? 'error' : 'ok'
	});
	const requestsReady = $derived(!requestsLoad.loading && !requestsLoad.error);
	const inventoryReady = $derived(!hardwareStatus.loading && !hardwareStatus.error);
	const quiet = $derived.by(() => {
		const lines: string[] = [];
		if (requestsReady && (lead || admin) && !t.approve) lines.push('no requests to decide');
		if (requestsReady && me && !t.mine) lines.push('no pending requests of yours');
		if (requestsReady && inventoryReady && !t.expiring) lines.push('no reservations ending soon');
		if (inventoryReady && !t.power) lines.push('no power alerts');
		if (inventoryReady && !milestonesLoad.loading && !milestonesLoad.error && !planning.freezes.length) lines.push('no milestone freezes');
		return lines.join(' · ');
	});
	const projectName = (id: number) => projects.find((project) => project.id === id)?.project_name ?? `Project #${id}`;
	let name = $state('');
	let admin = $state(false);
	let templates = $state<BuildingTemplate[]>([]);
	let start = $state<'template' | 'empty'>('template');
	let templateId = $state<number | null>(null);
	let rackPrefix = $state('');
	const defaultRackPrefix = $derived(name.trim() ? `${name.trim()}-` : '');
	const picked = $derived(templates.find((t) => t.id === templateId));
	const firstRack = $derived(picked ? firstRackName(picked.layout) : '');
	let busy = $state(false);
	let nameInput = $state<HTMLInputElement>();
	let error = $state('');
	let loaded = $state(false); // the first load came back: an empty list is truly empty
	let createdBuilding = false;
	let newError = $state(''); // the modal's own, shown inside it
	let dialog: HTMLDialogElement;

	async function run(fn: () => Promise<void>, fail = (msg: string) => (error = msg)) {
		try {
			fail('');
			await fn();
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return goto('/login/');
			fail(errorText(err));
		}
	}

	const buildingsLoad = task(() => api<typeof buildings>('GET', 'buildings'), (value) => { buildings = value; loaded = true; });
	const floorsLoad = task(() => api<typeof lists.floors>('GET', 'floors'), (value) => { lists.floors = value; });
	const roomsLoad = task(() => api<typeof lists.rooms>('GET', 'rooms'), (value) => { lists.rooms = value; });
	const stockLoad = task(() => api<typeof lists.stockAreas>('GET', 'stock-areas'), (value) => { lists.stockAreas = value; });
	const spacesLoad = task(() => api<typeof lists.rackSpaces>('GET', 'rack-spaces'), (value) => { lists.rackSpaces = value; });
	const milestonesLoad = task(() => api<Milestone[]>('GET', 'milestone-events'), (value) => { milestones = value; });
	const projectsLoad = task(() => api<Project[]>('GET', 'projects?include_closed=true'), (value) => { projects = value; });
	const requestsLoad = task(() => api<Request[]>('GET', 'requests'), (value) => { requests = value; });
	const membershipLoad = task(() => api<Membership[]>('GET', 'project-memberships'), (value) => { memberships = value; });
	const accountLoad = task(() => api<Me>('GET', 'me'), (value) => { me = value; admin = value.global_role === 'admin'; if (admin) void templatesLoad.run(); });
	const templatesLoad = task(() => api<typeof templates>('GET', 'building-templates'), (value) => {
		templates = value;
		if (!page.url.searchParams.has('new')) return;
		const asked = Number(page.url.searchParams.get('new'));
		const found = templates.some((t) => t.id === asked);
		void openNew(found ? asked : null, found ? '' : 'Template not found: it may have been deleted. Pick another template or start from an empty plan.');
	});
	const inventoryLoads = (Object.keys(OBJ_PATHS) as ObjKind[]).map((kind) => ({
		kind,
		task: task(() => api<Obj[]>('GET', OBJ_PATHS[kind]), (value) => {
			entries = [...entries.filter((entry) => entry.kind !== kind), ...value.map((item) => ({ kind, item }))];
		})
	}));
	onMount(() => { void Promise.allSettled([buildingsLoad.run(), floorsLoad.run(), roomsLoad.run(), stockLoad.run(), spacesLoad.run(), requestsLoad.run(), milestonesLoad.run(), projectsLoad.run(), membershipLoad.run(), accountLoad.run(), ...inventoryLoads.map(({ task }) => task.run())]); });

	// The asked template, else the one already picked, else the only one. A draft left by
	// Cancel is kept: only a created building clears the name and prefix.
	async function openNew(picked: number | null = null, problem = '') {
		createdBuilding = false;
		newError = problem;
		templateId = picked ?? templateId ?? (templates.length === 1 ? templates[0].id : null);
		if (!templates.length) start = 'empty';
		dialog.showModal();
		await tick();
		nameInput?.focus();
	}

	// From a template, the whole layout at once; empty, just its row. Then its editor, either way.
	const create = (e: SubmitEvent) => {
		e.preventDefault();
		if (busy) return;
		busy = true;
		run(
			async () => {
				const b = start === 'template'
					? await api<{ id: number; name: string }>('POST', `building-templates/${templateId}/apply`, { name: name.trim(), rack_prefix: rackPrefix.trim() || defaultRackPrefix })
					: await api<{ id: number; name: string }>('POST', 'buildings', { name: name.trim() });
				createdBuilding = true;
				dialog.close();
				[name, rackPrefix] = ['', ''];
				say(`Building ${b.name} created.`);
				await loadBuildings(); // the sidebar links it too
				await goto(`/building/?id=${b.id}` + (start === 'template' ? `&from=${templateId}` : ''));
			},
			(msg) => (newError = msg)
		).finally(() => (busy = false));
	};
</script>

<svelte:head><title>Home - Re::Rack</title></svelte:head>

<main>
	<h1>Home</h1>
	<Bell />
	<section class="today" aria-labelledby="today-title">
		<h2 id="today-title">Today</h2>
		<p class="muted">Requests, reservations and milestones affecting work today or in the next 7 days.</p>
		<Load label="Today" tasks={{
			Requests: requestsLoad, 'Project roles': membershipLoad, 'Building permissions': accountLoad,
			Milestones: milestonesLoad, Projects: projectsLoad,
			...Object.fromEntries(inventoryLoads.map(({ kind, task }) => [KIND_LABELS[kind], task]))
		}} />
		{#snippet tile(n: number, label: string, href: string, key: string, tone = '')}
			{#if n}
				<a class="tile card" class:warning={tone === 'warning'} class:accent={tone === 'accent'} {href} data-tile={key}><strong class="tabular">{n}</strong><span>{label}</span></a>
			{/if}
		{/snippet}
		<div class="tiles">
			{#if requestsLoad.loading || accountLoad.loading || membershipLoad.loading}
				<div class="tile card" aria-busy="true"><strong aria-hidden="true">…</strong><span>Checking requests</span></div>
			{:else}
				{@render tile(t.approve, t.approve === 1 ? 'Request to decide' : 'Requests to decide', '/requests/?scope=toDecide&status=pending', 'approve', 'accent')}
				{@render tile(t.mine, lead ? 'Yours, waiting on others' : t.mine === 1 ? 'Your pending request' : 'Your pending requests', '/requests/?scope=mine&status=pending', 'mine')}
			{/if}
			{@render tile(t.expiring, t.expiring === 1 ? 'Reservation ending soon' : 'Reservations ending soon', '/calendar/?ending=soon', 'expiring')}
			{@render tile(t.power, t.power === 1 ? 'Power alert' : 'Power alerts', '/device-list/?kind=power-supply&power_alert=1', 'power', me && me.global_role !== 'viewer' ? 'warning' : '')}
		</div>
		{#if planning.freezes.length}
			<h3 id="freezes-title">Do not move</h3>
			<ul class="freezes" aria-labelledby="freezes-title" data-freezes>
				{#each planning.freezes as line (line.projectId)}
					<li>
						<span class="swatch" style:background={projectColor(line.projectId, projects)}></span>
						<a href={line.href}>{projectName(line.projectId)}</a>
						<span class="tabular">{plural(line.count, 'item')}</span>
						<span class="muted">{freezeText(line, today)}</span>
					</li>
				{/each}
			</ul>
		{/if}
		{#if quiet}<p class="muted quiet">{quiet}</p>{/if}
		{#if planning.next}
			<p class="next">Next milestone <a href="/calendar/?project={planning.next.project_id}&month={planning.next.from.slice(0, 7)}&date={planning.next.from.slice(0, 10)}#day-{planning.next.from.slice(0, 10)}">{planning.next.name}</a> · <span class="tabular">{formatDate(planning.next.from)}</span></p>
		{/if}
	</section>
	<section class="buildings" aria-labelledby="buildings">
		<h2 id="buildings">Buildings</h2>
		{#snippet count(ok: boolean, value: number | string)}
			{#if ok}{value}{:else}<span class="muted" title="Unavailable">–<span class="sr-only"> unavailable</span></span>{/if}
		{/snippet}
		{#snippet newBuilding()}
			<button type="button" class="primary" data-new onclick={() => openNew()}><Icon name="plus" size={16} /> New building</button>
		{/snippet}
		{#if loaded && buildings.length && (admin || buildings.length > 1)}
			<p class="row" class:phone-only={!admin && buildings.length <= 8}>
				{#if admin}{@render newBuilding()}{/if}
				{#if buildings.length > 8}<label>Filter by name <input type="search" bind:value={filter} /></label>{/if}
				{#if buildings.length > 1}
					<label class="phone-sort">Sort by
						<select value={sortCol} onchange={(e) => { sortCol = e.currentTarget.value as typeof sortCol; desc = sortCol !== 'name'; }}>
							{#each COLS as [c, label] (c)}<option value={c}>{label}{c === 'name' ? '' : ', most first'}</option>{/each}
						</select>
					</label>
				{/if}
			</p>
		{/if}

		<Load label="Buildings" tasks={{
			Buildings: buildingsLoad, Floors: floorsLoad, Rooms: roomsLoad, 'Stock areas': stockLoad,
			'Rack spaces': spacesLoad, ...(admin ? { 'Building templates': templatesLoad } : {})
		}} />
		{#if loaded}
		{#if !buildings.length}
			<!-- The first run: what the app is for, and the one next step this role has. -->
			<div class="empty" data-empty>
				<span class="motif"><Logo size={48} /></span>
				<h3>No buildings yet</h3>
				{#if admin}
					<p>Start from a template to get rooms, rack-spaces and racks at once, or draw an empty plan.</p>
					<p>{@render newBuilding()}</p>
				{:else}
					<p>Buildings appear here once an admin creates one. Ask a Re::Rack admin to add the first.</p>
				{/if}
			</div>
		{:else}
			<!-- svelte-ignore a11y_no_noninteractive_tabindex (Keyboard scrolling.) -->
			<div class="table-wrap" role="region" aria-label="Building inventory" tabindex="0"><table class="stack">
				<thead>
					<tr>
						{#each COLS as [c, label] (c)}
							<th class:num={c !== 'name' && c !== 'free'} aria-label={label} aria-sort={sortCol === c ? (desc ? 'descending' : 'ascending') : 'none'}>
								<button type="button" onclick={() => sort(c)}><span class="arrow" aria-hidden="true">{sortCol === c ? (desc ? '▼' : '▲') : '↕'}</span> {label}</button>
							</th>
						{/each}
					</tr>
				</thead>
				<tbody>
					{#each rows as b (b.id)}
						<tr>
							<td data-label="Name"><a class="name" href="/building/?id={b.id}" title={b.name}>{b.name}</a></td>
							<td data-label="Free U" data-free>
								{#if known.free === 'loading'}…
								{:else if known.free === 'error'}<span class="muted">Unavailable</span>
								{:else if b.free}<a href="/device-list/?kind=rack&building={b.id}&free_u=1&sort=free&desc=1">{b.free} U</a><span class="muted detail">{plural(b.freeRacks, 'rack')} · largest {b.largest} U</span>
								{:else}0 U{/if}
							</td>
							<td data-label="Floors" class="num">{@render count(known.floors, b.floors)}</td>
							<td data-label="Rooms" class="num">{@render count(known.rooms, b.rooms)}</td>
							<td data-label="Stock areas" class="num">{@render count(known.stock, b.stock)}</td>
							<td data-label="Racks placed" class="num">{#if !known.racks}{@render count(false, '')}{:else if b.spaces}{b.racks} of {b.spaces}<span class="sr-only"> rack-spaces</span>{:else}–<span class="sr-only"> no rack-spaces</span>{/if}</td>
						</tr>
					{:else}
						<tr><td colspan={COLS.length} class="muted">No building matches “{filter.trim()}”.</td></tr>
					{/each}
				</tbody>
			</table></div>
		{/if}
	{/if}
	</section>
	<dialog bind:this={dialog} aria-labelledby="new-building-title" onclose={() => { if (!createdBuilding && page.url.searchParams.get('from') === 'templates') void goto('/templates/', { replaceState: true }); }}>
		<form onsubmit={create} aria-label="New building">
			<h2 id="new-building-title">{start === 'template' && picked ? `New building from ${picked.name}` : 'New building'}</h2>
			<label>Name <input required maxlength="100" bind:this={nameInput} bind:value={name} /></label>
			<fieldset class="start">
				<legend>Start from</legend>
				<label class="choice"><input type="radio" value="template" bind:group={start} disabled={!templates.length} /> A template</label>
				<label class="choice"><input type="radio" value="empty" bind:group={start} /> An empty plan</label>
			</fieldset>
			{#if start === 'template'}
				<label>
					Template
					<select required bind:value={templateId}>
						<option value={null} disabled>pick a template</option>
						{#each templates as t (t.id)}<option value={t.id}>{t.name}</option>{/each}
					</select>
				</label>
				{#if picked}
					<div class="preview" data-preview>
						<TemplateThumb layout={picked.layout} label="Plan of {picked.name}" />
						<p>Creates {contentsText(picked.layout).replace(/^Walls only$/, 'the walls only')}. The racks belong to no project yet: assign them afterwards.</p>
					</div>
					{#if firstRack}
						<label>Rack name prefix <input class="mono" bind:value={rackPrefix} maxlength="20" placeholder={defaultRackPrefix} aria-describedby="rack-prefix-hint" data-prefix /></label>
						<p class="hint" id="rack-prefix-hint" data-prefix-example>The first rack will be named <span class="mono">{rackPrefix.trim() || defaultRackPrefix || 'Name-'}{firstRack}</span>. Leave blank to use the building name and a hyphen.</p>
					{/if}
				{/if}
			{/if}
			{#if newError}<p role="alert">{newError}</p>{/if}
			<p class="row actions">
				<button class="primary" disabled={busy}>{busy ? 'Creating…' : 'Create building'}</button>
				<button type="button" onclick={() => dialog.close()}>Cancel</button>
			</p>
		</form>
	</dialog>
	<Callout bind:text={error} />
</main>

<style>
	/* The picked template, seen before it is used: its plan beside what it creates. */
	.preview {
		flex-basis: 100%;
		display: flex;
		align-items: center;
		gap: var(--space-3);
	}
	.preview p {
		margin: 0;
	}
	/* Large enough to tell rooms from racks. */
	.preview :global(.thumb) {
		flex: none;
		width: 10rem;
		height: 6.5rem;
	}
	.buildings {
		margin-bottom: var(--space-5);
	}
	.empty {
		max-width: 34rem;
	}
	.motif {
		color: var(--accent);
	}
	.empty h3 {
		margin-top: var(--space-3);
	}
	th button {
		font: inherit;
		text-transform: inherit;
		letter-spacing: inherit;
		color: inherit;
		background: none;
		border: none;
		box-shadow: none;
		padding: 0;
	}
	th[aria-sort='ascending'] button,
	th[aria-sort='descending'] button {
		color: var(--accent-text);
	}
	/* Keep the idle sort control visible in muted ink. */
	th[aria-sort='none'] .arrow {
		color: var(--muted);
	}
	/* A long name: one line, cut short, whole in its title. */
	.name {
		display: block; /* a block keeps the row's baseline; an inline-block that clips sits above it */
		max-width: 18rem;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	/* The figure that matters most: one line, the total first, its detail quieter. */
	td[data-free] {
		white-space: nowrap;
		min-width: 15rem;
	}
	.detail {
		margin-inline-start: var(--space-2);
	}
	.phone-sort, .phone-only {
		display: none;
	}
	@media (max-width: 45rem) {
		.phone-sort, .phone-only {
			display: flex;
		}
		/* A compact card per building: name, free U, then the four counts on one line. */
		table.stack tbody tr {
			display: flex;
			flex-wrap: wrap;
			gap: 0 var(--space-4);
			padding-inline: 0.85rem;
		}
		table.stack tbody td {
			min-width: 0;
			min-height: 0;
			padding-inline: 0;
		}
		table.stack tbody td:first-child,
		table.stack tbody td[data-free] {
			flex-basis: 100%;
		}
		table.stack tbody td[data-label]::before {
			position: static;
			width: auto;
			margin-inline-end: var(--space-1);
		}
		table.stack tbody td:first-child::before {
			content: none;
		}
		.name {
			max-width: 100%;
			font-weight: 650;
		}
		/* The 44px coarse target would otherwise leave the text at the top of an empty box. */
		table.stack tbody td a {
			display: inline-flex;
			align-items: center;
		}
	}
	.freezes {
		display: grid;
		gap: var(--space-1);
		margin: 0 0 var(--space-3);
		padding: 0;
		list-style: none;
	}
	.freezes li {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-1) var(--space-3);
	}
	.today h3 {
		margin: var(--space-4) 0 var(--space-2);
	}
	.today {
		margin-bottom: var(--space-5);
	}
	.tiles {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 9rem), 1fr));
		gap: var(--space-3);
	}
	.quiet, .next {
		margin: var(--space-2) 0;
	}
	.quiet::first-letter {
		text-transform: uppercase;
	}
	.tile {
		display: flex;
		flex-direction: column;
		gap: var(--space-1);
		margin: 0;
		padding: var(--space-4);
		color: var(--text);
		text-align: start;
		text-decoration: none;
	}
	.tile strong {
		font-size: 1.8em;
		line-height: 1;
		color: var(--text);
	}
	.tile:hover {
		background: var(--surface-2);
	}
	.tile.warning {
		border-color: var(--warning-line);
		background: var(--warning-soft);
	}
	.tile.accent {
		border-color: var(--accent-line);
		background: var(--accent-soft);
	}
	.tile:is(.warning, .accent):hover {
		text-decoration: underline;
	}
	.start {
		display: flex;
		gap: var(--space-4);
		border: 0;
		padding: 0;
		margin: 0;
	}
	.start legend {
		padding: 0;
		margin-bottom: var(--space-2);
	}
	.choice {
		display: flex;
		align-items: center;
		gap: var(--space-2);
	}
	.num {
		text-align: end;
		font-variant-numeric: tabular-nums;
	}
</style>
