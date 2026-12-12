<script lang="ts">
	import Load from '#lib/Load.svelte';
	import { loadTask } from '#lib/load.svelte';
	const task = <T,>(get: () => Promise<T>, apply: (data: T) => void) => loadTask(get, apply, () => { void goto('/login/'); });
	// Home: a "Today" strip of what needs a look (requests to decide, for whoever leads a
	// project; reservations under way and ending soon; power alerts), then every building with
	// its counts and free U, sortable, and filtered by name past 8 of them; with none yet, what
	// to do next instead. An admin creates one here (SPEC §5): from a
	// template by default, or empty. /?new=<template id> opens that form with the template
	// picked (Templates' Use).
	import { onMount, tick } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError } from '#lib/api';
	import Bell from '#lib/Bell.svelte';
	import Icon from '#lib/Icon.svelte';
	import { loadBuildings } from '#lib/buildings.svelte';
	import { buildingCounts, sortBy, type Lists } from '#lib/inventory';
	import Logo from '#lib/Logo.svelte';
	import { contentsText, type BuildingTemplate } from '#lib/templates';
	import TemplateThumb from '#lib/TemplateThumb.svelte';
	import { errorText } from '#lib/text';
	import { OBJ_PATHS, contentsOf, freeU, type Entry, type Obj, type ObjKind } from '#lib/scope';
	import type { Request } from '#lib/requests';
	import { leadsAny, type Me, type Membership } from '#lib/roles';
	import { todayCounts } from '#lib/today';
	import Callout from '#lib/Callout.svelte';
	import { say } from '#lib/notice.svelte';

	let buildings = $state<{ id: number; name: string }[]>([]);
	let entries = $state<Entry[]>([]);
	let requests = $state<Request[]>([]);
	let me = $state<Me>();
	let memberships = $state<Membership[]>([]);
	const lead = $derived(!!me && leadsAny(me, memberships));
	const racks = $derived(entries.filter((e) => e.kind === 'rack').map(({ item }) => ({ parent_type: item.parent_type, parent_id: item.parent_id as number, free: freeU(item.height as number, contentsOf(entries, item.id)) })));
	let lists = $state<Omit<Lists, 'racks'>>({ floors: [], rooms: [], stockAreas: [], rackSpaces: [] });
	const counts = $derived(buildingCounts({ ...lists, racks }));
	const COLS = [
		['name', 'Name'],
		['floors', 'Floors'],
		['rooms', 'Rooms'],
		['stock', 'Stock areas'],
		['racks', 'Racks placed'],
		['free', 'Free U']
	] as const;
	let sortCol = $state<(typeof COLS)[number][0]>('name');
	let desc = $state(false);
	let filter = $state(''); // on the name, offered past 8 buildings
	const rows = $derived(sortBy(buildings.filter((b) => b.name.toLowerCase().includes(filter.trim().toLowerCase())).map((b) => ({ ...b, ...counts(b.id) })), sortCol, desc));
	const sort = (c: typeof sortCol) => {
		desc = sortCol === c && !desc;
		sortCol = c;
	};
	const t = $derived(todayCounts(requests, entries, new Date().toISOString().slice(0, 10)));
	let name = $state('');
	let admin = $state(false);
	let templates = $state<BuildingTemplate[]>([]);
	let start = $state<'template' | 'empty'>('template');
	let templateId = $state<number | null>(null);
	let rackPrefix = $state('');
	const defaultRackPrefix = $derived(name.trim() ? `${name.trim()}-` : '');
	const picked = $derived(templates.find((t) => t.id === templateId));
	let busy = $state(false);
	let nameInput = $state<HTMLInputElement>();
	let error = $state('');
	let loaded = $state(false); // the first load came back: an empty list is truly empty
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
	const requestsLoad = task(() => api<Request[]>('GET', 'requests'), (value) => { requests = value; });
	const membershipLoad = task(() => api<Membership[]>('GET', 'project-memberships'), (value) => { memberships = value; });
	const accountLoad = task(() => api<Me>('GET', 'me'), (value) => { me = value; admin = value.global_role === 'admin'; if (admin) void templatesLoad.run(); });
	const templatesLoad = task(() => api<typeof templates>('GET', 'building-templates'), (value) => { templates = value; const asked = Number(page.url.searchParams.get('new')); if (page.url.searchParams.has('new')) void openNew(templates.some((t) => t.id === asked) ? asked : null); });
	const inventoryLoads = (Object.keys(OBJ_PATHS) as ObjKind[]).map((kind) => ({
		kind,
		task: task(() => api<Obj[]>('GET', OBJ_PATHS[kind]), (value) => {
			entries = [...entries.filter((entry) => entry.kind !== kind), ...value.map((item) => ({ kind, item }))];
		})
	}));
	onMount(() => { void Promise.allSettled([buildingsLoad.run(), floorsLoad.run(), roomsLoad.run(), stockLoad.run(), spacesLoad.run(), requestsLoad.run(), membershipLoad.run(), accountLoad.run(), ...inventoryLoads.map(({ task }) => task.run())]); });

	// The form, fresh: the asked template, else the only one, else none picked yet.
	async function openNew(picked: number | null = null) {
		[name, newError, rackPrefix] = ['', '', ''];
		templateId = picked ?? (templates.length === 1 ? templates[0].id : null);
		start = templates.length ? 'template' : 'empty';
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
				dialog.close();
				say(`Building ${b.name} created.`);
				await loadBuildings(); // the sidebar links it too
				await goto(`/building/?id=${b.id}` + (start === 'template' ? `&from=${templateId}` : ''));
			},
			(msg) => (newError = msg)
		).finally(() => (busy = false));
	};
</script>

<svelte:head><title>Buildings - Re::Rack</title></svelte:head>

<main>
	<Load task={floorsLoad} label="Floors" />
	<Load task={roomsLoad} label="Rooms" />
	<Load task={stockLoad} label="Stock areas" />
	<Load task={spacesLoad} label="Rack spaces" />
	<Load task={requestsLoad} label="Requests" />
	<Load task={membershipLoad} label="Project roles" />
	<Load task={accountLoad} label="Building permissions" />
	<h1>Buildings</h1>
	<Bell />
	<!-- Today: what needs a look now, each a link to where it is dealt with. -->
	<section class="today" aria-label="Today">
		{#each inventoryLoads as { kind, task } (kind)}<Load {task} label={OBJ_PATHS[kind]} />{/each}
		{#snippet tile(n: number, label: string, href: string, key: string, hot: boolean)}
			<a class="tile card" class:hot={hot && n > 0} {href} data-tile={key}><strong class="tabular">{loaded ? n : '…'}</strong><span>{label}</span></a>
		{/snippet}
		{#if lead || t.approve}{@render tile(t.approve, (t.approve === 1 ? 'request' : 'requests') + ' to decide', '/requests/', 'approve', true)}{/if}
		{@render tile(t.frozen, 'reserved now', '/device-list/?reservation=active', 'frozen', false)}
		{@render tile(t.expiring, 'released within 7 days', '/calendar/', 'expiring', true)}
		{@render tile(t.power, t.power === 1 ? 'power alert' : 'power alerts', '/device-list/?kind=power-supply', 'power', true)}
	</section>
	<section class="buildings" aria-label="Buildings">
		<Load task={buildingsLoad} label="Buildings" />
		{#if admin}<Load task={templatesLoad} label="Building templates" />{/if}
		{#snippet newBuilding()}
			<button type="button" class="primary" data-new onclick={() => openNew()}><Icon name="plus" size={16} /> New building</button>
		{/snippet}
		{#if loaded}
		{#if !buildings.length}
			<!-- The first run: what the app is for, and the one next step this role has. -->
			<div class="empty" data-empty>
				<span class="motif"><Logo size={48} /></span>
				<h2>No buildings yet</h2>
				<p class="muted">Plan. Reserve. Deploy.</p>
				{#if admin}
					<p>Start from a template to get rooms, rack-spaces and racks at once, or draw an empty plan.</p>
					<p>{@render newBuilding()}</p>
				{:else}
					<p>Buildings appear here once an admin creates one. Ask a Re::Rack admin to add the first.</p>
				{/if}
			</div>
		{:else}
			{#if admin || buildings.length > 8}
				<p class="row">
					{#if admin}{@render newBuilding()}{/if}
					{#if buildings.length > 8}<label>Filter <input type="search" bind:value={filter} /></label>{/if}
				</p>
			{/if}
			<!-- svelte-ignore a11y_no_noninteractive_tabindex (Keyboard scrolling.) -->
			<div class="table-wrap" role="region" aria-label="Buildings" tabindex="0"><table class="stack">
				<thead>
					<tr>
						{#each COLS as [c, label] (c)}
							<th class:num={c !== 'name'} aria-sort={sortCol === c ? (desc ? 'descending' : 'ascending') : 'none'}>
								<button type="button" onclick={() => sort(c)}>{label}<span aria-hidden="true">{sortCol === c ? (desc ? ' ▼' : ' ▲') : ''}</span></button>
							</th>
						{/each}
					</tr>
				</thead>
				<tbody>
					{#each rows as b (b.id)}
						<tr>
							<td data-label="Name"><a class="name" href="/building/?id={b.id}" title={b.name}>{b.name}</a></td>
							<td data-label="Floors" class="num">{b.floors}</td>
							<td data-label="Rooms" class="num">{b.rooms}</td>
							<td data-label="Stock areas" class="num">{b.stock}</td>
							<td data-label="Racks" class="num">{b.racks} of {b.spaces}<span class="sr-only"> rack-spaces</span></td>
							<td data-label="Free U" class="num" data-free>{b.free}</td>
						</tr>
					{:else}
						<tr><td colspan={COLS.length} class="muted">No building matches “{filter.trim()}”.</td></tr>
					{/each}
				</tbody>
			</table></div>
		{/if}
	{/if}
	</section>
	<dialog bind:this={dialog} aria-labelledby="new-building-title">
		<form onsubmit={create} aria-label="New building">
			<h2 id="new-building-title">New building</h2>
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
						<p>{contentsText(picked.layout)}, created at once.</p>
					</div>
					<label>Rack name prefix <input class="mono" bind:value={rackPrefix} maxlength="20" placeholder={defaultRackPrefix || 'e.g. PAR-'} aria-describedby="rack-prefix-hint" data-prefix /></label>
					<p class="hint" id="rack-prefix-hint">Leave blank to prefix each rack name with the building name and a hyphen.</p>
				{/if}
				<p class="hint">The racks start unassigned (<code>internal</code>), to hand to a project afterwards. <a href="/templates/">See every template</a>.</p>
			{/if}
			<label>Name <input required maxlength="100" bind:this={nameInput} bind:value={name} /></label>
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
	.buildings {
		margin-bottom: var(--space-5);
	}
	.empty {
		max-width: 34rem;
	}
	.motif {
		color: var(--accent);
	}
	.empty h2 {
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
	/* A long name: one line, cut short, whole in its title. */
	.name {
		display: inline-block;
		max-width: 28rem;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
		vertical-align: bottom;
	}
	/* The Today strip: one row of equal tiles, two per row on a phone; a big count over its label.
	   A tile with something to act on takes the warning hue; a zero stays quiet. */
	.today {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(11rem, 1fr));
		gap: var(--space-4);
		margin-bottom: var(--space-5);
	}
	.tile {
		display: flex;
		flex-direction: column;
		gap: var(--space-1);
		margin: 0;
		padding: var(--space-4);
		color: var(--muted);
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
	.tile.hot {
		border-color: var(--warning-line);
		background: var(--warning-soft);
	}
	.tile.hot strong {
		color: var(--warning);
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
