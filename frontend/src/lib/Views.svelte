<script lang="ts">
	// The shell of the three views (SPEC §10): loads every object and container once,
	// shows the shared filter bar and hands the view the in-scope set from scope(). The
	// filter lives in the URL, so it carries over from one view to the next.
	import { onDestroy, onMount, tick, type Snippet } from 'svelte';
	import { goto } from '$app/navigation';
	import { focusAfterRemove } from './focus';
	import { formatDate, utcDay } from './dates';
	import { OBJECT_KINDS } from '#lib/nav';
	import { page } from '$app/state';
	import { api, ApiError } from '#lib/api';
	import type { Project } from '#lib/ownership';
	import Bell from '#lib/Bell.svelte';
	import { breathing, covers, type Milestone } from '#lib/milestones';
	import type { Cable } from '#lib/power';
	import { chips, contentsOf, exportQuery, indexInventory, inScope, keyOf, kindLabel, ofKinds, OBJ_PATHS, PLACE_PATHS, readFilter, RESERVATIONS, scope, withFilter, type Filter, type Inventory, type Obj, type ObjKind, type Scope } from '#lib/scope';
	import { errorText, plural } from './text';
	import { capacityActive, capacityChips, capacityScope, orderPeriod, rackFit, readCapacity, withCapacity } from '#lib/capacity';
	import type { Request } from '#lib/requests';
	import Callout from './Callout.svelte';

	// `formats` the view exports in (SPEC §14), `extra` its own state the export needs (device-list's sort);
	// `title` and `kinds` are device-list's kind lists: their own heading, and the kinds its rows (so the count) keep.
	let {
		view,
		children,
		formats = ['svg', 'pdf'],
		extra = {},
		title = '',
		kinds = [],
		error = $bindable('')
	}: {
		view: string;
		children: Snippet<[Inventory & { downloads: Snippet; updateItem: (key: string, saved: Obj) => void; scope: Scope; filter: Filter; today: string; breathing: Set<number>; milestones: Milestone[]; milestoneFilter?: Milestone }]>;
		formats?: ('svg' | 'pdf')[];
		extra?: Record<string, string>;
		title?: string;
		kinds?: string[];
		error?: string;
	} = $props();

	const VIEWS = { 'global-visual': 'Floor plan', 'rack-view': 'Rack view', 'device-list': 'Device list' };
	const list = $derived(view === 'device-list');
	const promoteFree = $derived(list && (!kinds.length || kinds.includes(OBJECT_KINDS.rack)));
	let phoneFilters = $state(false);
	let nameField = $state<HTMLInputElement>();
	function focusName(e: KeyboardEvent) {
		if (!foldable || !nameField || e.key !== '/' || e.ctrlKey || e.metaKey || e.altKey ||
			(e.target as Element | null)?.closest('input, select, textarea, [contenteditable], dialog')) return;
		e.preventDefault();
		phoneFilters = true;
		requestAnimationFrame(() => nameField?.focus());
	}
	const heading = $derived(title || VIEWS[view as keyof typeof VIEWS]);
	const today = utcDay();

	let inv = $state<Inventory | null>(null);
	let loading = $state(true);
	// The milestones whose window is on today; their projects' objects breathe on global-visual and rack-view.
	let events = $state<Milestone[]>([]);
	function updateItem(key: string, saved: Obj) {
		const entry = inv?.entries.find(e => keyOf(e) === key);
		if (entry) Object.assign(entry.item, saved);
	}
	const live = $derived(events.filter((ev) => covers(ev, today)));
	const on = $derived(breathing(events, today));
	const filter = $derived(readFilter(page.url.searchParams));
	const milestoneFilter = $derived(view === 'device-list' ? events.find((ev) =>
		String(ev.id) === page.url.searchParams.get('milestone') && String(ev.project_id) === filter.project
	) : undefined);
	// The capacity search (SPEC §10): the period and headroom narrow the scope to the racks that fit.
	// Fetched only once a search is on, so the ordinary views never wait on it.
	let requests = $state<Request[] | null>(null);
	let requestsError = $state('');
	let requestsLoading = false;
	const capacity = $derived(readCapacity(page.url.searchParams));
	const searching = $derived(capacityActive(capacity));
	$effect(() => {
		if (!searching || requests || requestsLoading) return;
		requestsLoading = true;
		requestsError = '';
		api<Request[]>('GET', 'requests').then((list) => (requests = list), (err) => (requestsError = errorText(err))).finally(() => (requestsLoading = false));
	});
	const narrowed = $derived.by(() => {
		if (!inv) return null;
		const base = scope(inv.entries, inv.projects, filter, today, inv.index);
		if (!searching) return { scope: base, unknown: [] };
		// Not loaded yet or failed: no rack is shown as free, but the filters stay on screen to change.
		const filed = requests;
		if (!filed) return { scope: { items: new Set<string>(), racks: new Set<number>(), free: base.free }, unknown: [] };
		const { index } = inv;
		const fits = new Map(inv.entries.filter((e) => e.kind === 'rack').map((r) => [r.item.id, rackFit(r.item, contentsOf(index, r.item.id), filed, capacity)]));
		const out = capacityScope(base, fits, capacity, filter.freeU);
		return { scope: out.scope, unknown: out.unknown.map((id) => `${index.byKey.get(`rack:${id}`)!.item.name} (${fits.get(id)!.unknown.join(', ')})`) };
	});
	const s = $derived(narrowed?.scope);
	const tags = $derived(inv ? [...new Set([...inv.entries.flatMap((e) => e.item.tags), ...inv.projects.flatMap((p) => [p.tag, ...(p.tags ?? [])])])].sort() : []);
	const shown = $derived(inv && s ? ofKinds(inv.entries.filter((e) => inScope(e, s)), kinds) : []);
	const rackCount = $derived(shown.filter((e) => e.kind === 'rack').length);
	const foldable = $derived(list || view === 'rack-view' || view === 'global-visual');
	const showKind = $derived(kinds.length > 0 && !title);
	const active = $derived.by(() => {
		if (!inv) return [];
		const result = [...chips(filter, inv.projects), ...capacityChips(capacity)];
		if (!list) return result;
		const building = Number(page.url.searchParams.get('building'));
		if (building) result.push({ key: 'building', label: 'Building: ' + (inv.places.building?.find(p => p.id === building)?.name ?? '#' + building) });
		if (page.url.searchParams.get('power_alert') === '1') result.push({ key: 'power_alert', label: 'Power alerts' });
		if (milestoneFilter) result.push({ key: 'milestone', label: `Milestone: ${milestoneFilter.name} · ${formatDate(milestoneFilter.from)} – ${formatDate(milestoneFilter.to)}` });
		return result;
	});
	const moreCount = $derived(active.filter(c => ['tag', 'power', 'reservation', 'period_from', 'period_to', 'budget'].includes(c.key) || (!promoteFree && c.key === 'free_u')).length);
	const query = $derived(withCapacity(withFilter(new URLSearchParams(), filter), capacity).toString());

	onMount(async () => {
		try {
			const kinds = Object.keys(OBJ_PATHS) as ObjKind[];
			const [objs, places, projects, evs, cables] = await Promise.all([
				Promise.all(kinds.map((kind) => api<Obj[]>('GET', OBJ_PATHS[kind]).then((l) => l.map((item) => ({ kind, item }))))),
				Promise.all(Object.entries(PLACE_PATHS).map(async ([k, path]) => [k, await api('GET', path)])),
				api<Project[]>('GET', 'projects'),
				api<Milestone[]>('GET', 'milestone-events'),
				api<Cable[]>('GET', 'power-cables')
			]);
			events = evs;
			const entries = objs.flat();
			const containers = Object.fromEntries(places);
			inv = { entries, places: containers, index: indexInventory(entries, containers), projects, cables };
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return void goto('/login/');
			error = errorText(err);
		} finally {
			loading = false;
		}
	});

	// Fetch the export with the session cookie and save it from a blob URL.
	async function exportAs(format: 'svg' | 'pdf') {
		error = '';
		const res = await fetch(`/api/v1/views/${view}/export?${exportQuery(page.url.searchParams, filter, format, extra)}`, { credentials: 'same-origin' });
		if (!res.ok) return void (error = errorText(new ApiError(res.status, (await res.json().catch(() => ({}))).error ?? `${res.status} ${res.statusText}`)));
		const a = document.createElement('a');
		a.href = URL.createObjectURL(await res.blob());
		a.download = `rerack-${view}.${format}`;
		a.click();
		setTimeout(() => URL.revokeObjectURL(a.href));
	}

	// Active filters remain visible as chips when folded.
	let more = $state(false);
	// One model, live: a select, Enter, Clear or a removed chip pushes a history entry, so Back
	// undoes it; typing replaces the current one, after a pause.
	let typing: ReturnType<typeof setTimeout> | undefined;
	onDestroy(() => clearTimeout(typing)); // or it would write the filter into the next page's URL
	function apply(form: HTMLFormElement, replace = false, clearing = false) {
		clearTimeout(typing);
		// An end before its start swaps once settled (Enter, leaving the field, Clear), never while typing.
		const fields = orderPeriod(new URLSearchParams(new FormData(form) as unknown as Record<string, string>), replace ? page.url.searchParams : undefined);
		const q = withCapacity(withFilter(page.url.searchParams, readFilter(fields)), readCapacity(fields));
		if (list && q.get('project') !== page.url.searchParams.get('project')) q.delete('milestone');
		if (list && clearing) {
			for (const c of active) q.delete(c.key);
			if (showKind) q.delete('kind');
		}
		if (`${q}` !== `${page.url.searchParams}`) goto(`?${q}`, { replace, reset: false }); // reset: false keeps the focus in the field and the scroll
	}
	const formOf = (e: Event) => (e.target as HTMLElement).closest('form') as HTMLFormElement;
	const isSelect = (e: Event) => e.target instanceof HTMLSelectElement;
	const submit = (e: Event) => (e.preventDefault(), apply(formOf(e)));
	const change = (e: Event) => isSelect(e) && apply(formOf(e)); // a text field's change (on blur) was applied as typed
	// A date's change also fires per typed segment in some browsers: leaving the field settles it.
	const settle = (e: FocusEvent) => (e.target as HTMLInputElement).type === 'date' && apply(formOf(e));
	const input = (e: Event) => {
		if (isSelect(e)) return;
		const form = formOf(e);
		clearTimeout(typing);
		typing = setTimeout(() => apply(form, true), 300);
	};
	const clear = (e: Event) => {
		const form = formOf(e);
		for (const el of form.querySelectorAll<HTMLInputElement | HTMLSelectElement>('input, select')) el.value = '';
		apply(form, false, true);
	};
	const without = (key: string) => {
		const q = new URLSearchParams(page.url.search);
		q.delete(key);
		if (key === 'project') q.delete('milestone');
		return q.size ? `?${q}` : './';
	};
	// A removed chip takes its link with it: focus the next chip, else the name field, else Filters.
	async function removeChip(e: MouseEvent) {
		if (e.button || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
		e.preventDefault();
		const link = e.currentTarget as HTMLAnchorElement;
		const actions = Array.from(document.querySelectorAll<HTMLElement>('[data-remove-chip]'));
		await goto(link.href, { reset: false });
		await tick();
		focusAfterRemove(actions, link, nameField?.offsetParent ? nameField : document.querySelector<HTMLElement>('.phone-filter-toggle'));
	}
</script>

<svelte:window onkeydown={focusName} />

<svelte:head><title>{heading} - Re::Rack</title></svelte:head>

{#snippet freeField()}
	<label title="Minimum size of one contiguous run on the rack.">Free U at least <input name="free_u" type="number" min="0" step="0.5" value={filter.freeU ?? ''} /></label>
{/snippet}

{#snippet downloads()}
	<p class="row">
		{#each formats as f (f)}<button type="button" data-export={f} disabled={!shown.length} onclick={() => exportAs(f)}>Export {f.toUpperCase()}</button>{/each}
		{#if !shown.length}<span class="hint">Nothing to export</span>{/if}
	</p>
{/snippet}

<main class:rack-overview={view === 'rack-view'}>
	<Bell />
	<header class="head">
		<h1>{heading}</h1>
		<nav aria-label="Views" class="tabs">
			{#each Object.entries(VIEWS) as [v, label] (v)}
				<a href="/{v}/{query ? `?${query}` : ''}" aria-current={v === view ? 'page' : undefined}>{label}</a>
			{/each}
		</nav>
	</header>

	{#if inv && s}
		{#if foldable}<button class="phone-filter-toggle" type="button" aria-expanded={phoneFilters} aria-controls="view-filters" onclick={() => (phoneFilters = !phoneFilters)}>Filters ({active.length + Number(showKind)})</button>{/if}
		<form class="filters" class:phone-folded={foldable && !phoneFilters} id="view-filters" aria-label="Filter" onsubmit={submit} onchange={change} oninput={input} onfocusout={settle}>
			<label>
				Project
				<select name="project" value={filter.project}>
					<option value="">any</option>
					{#each inv.projects as p (p.id)}<option value={String(p.id)}>{p.project_name} ({p.tag})</option>{/each}
				</select>
			</label>
			<label>Name <input bind:this={nameField} name="name" type="search" placeholder={foldable ? "Search names — /" : "Search names"} value={filter.name} /></label>
			{#if promoteFree}{@render freeField()}{/if}
			<button type="button" aria-expanded={more} aria-controls="more-filters" onclick={() => (more = !more)}>More filters ({moreCount}) <span aria-hidden="true">{more ? "▴" : "▾"}</span></button>
			{#if view !== 'global-visual' || active.length}<button type="button" onclick={clear}>Clear</button>{/if}
			<!-- hidden, not removed: a filter set here stays in the form (and the URL) while folded -->
			<div class="more" id="more-filters" hidden={!more}>
				<label>Tag <input name="tag" list="filter-tags" value={filter.tag} /></label>
				<datalist id="filter-tags">{#each tags as t (t)}<option value={t}></option>{/each}</datalist>
				{#if !promoteFree}{@render freeField()}{/if}
				<label>Power at least (W) <input name="power" type="number" min="0" step="any" value={filter.power ?? ''} /></label>
				<label>
					Reservation
					<select name="reservation" value={filter.reservation}>
						<option value="">any</option>
						{#each RESERVATIONS as r (r)}<option>{r}</option>{/each}
					</select>
				</label>
				<fieldset class="capacity">
					<legend>Capacity search</legend>
					<label title="First day the space must be free. Empty: from now.">Free from <input name="period_from" type="date" max={capacity.to || undefined} value={capacity.from} /></label>
					<label title="Last day the space must be free. Empty: for good.">Free until <input name="period_to" type="date" min={capacity.from || undefined} value={capacity.to} /></label>
					<label title="Estimate: the maximum draw of the rack's power supplies minus the larger of the load declared by its mounted items and the load cabled to its supplies, other racks included. Does not check that cabling is possible.">Power headroom at least (W) <input name="budget" type="number" min="0" step="any" value={capacity.budget ?? ''} /></label>
				</fieldset>
			</div>
		</form>
		<div class="bar">
			{#if view === 'rack-view'}<p role="status" data-scope-count>Showing <span class="tabular">{plural(rackCount, 'rack')}, {plural(shown.length - rackCount, 'object')}</span>.</p>{/if}
			{#if showKind || active.length}
				<ul class="chips" aria-label="Active filters">
					{#if showKind}
						<li data-kinds>Kind: {kinds.map(kindLabel).join(', ')} <a href={without('kind')} data-remove-chip onclick={removeChip} aria-label="Remove kind filter" title="Remove kind filter" data-sveltekit-reset="false"><span aria-hidden="true">×</span></a></li>
					{/if}
					{#each active as c (c.key)}
						<li data-chip={c.key}>{c.label} <a href={without(c.key)} data-remove-chip onclick={removeChip} aria-label="Remove filter {c.label}" title="Remove filter {c.label}" data-sveltekit-reset="false"><span aria-hidden="true">×</span></a></li>
					{/each}
				</ul>
			{/if}
			{#if searching && narrowed}
				<p role="status" data-capacity>
					{#if requestsError}<strong>Capacity search unavailable, no rack shown:</strong> {requestsError}
					{:else if !requests}Capacity search: loading requests…
					{:else}Capacity search: <span class="tabular">{plural(s.racks.size, 'rack')}</span> {s.racks.size === 1 ? 'fits' : 'fit'}.{/if}
					{#if narrowed.unknown.length}<strong>Unknown, left out:</strong> {narrowed.unknown.join('; ')}.{/if}
					{#if formats.length}Exports ignore the period and headroom.{/if}
				</p>
			{/if}
			{#if formats.length && view !== 'global-visual'}
				{#if view === 'rack-view'}
					<details><summary>Export</summary>{@render downloads()}</details>
				{:else}
					{@render downloads()}
				{/if}
			{/if}
		</div>
	{/if}
	<div class="muted loading" role="status">{loading ? 'Loading the inventory…' : ''}</div>
	<div aria-busy={loading}>
		{#if inv && s}{@render children({ ...inv, downloads, updateItem, scope: s, filter, today, breathing: on, milestones: live, milestoneFilter })}{/if}
	</div>
	<Callout bind:text={error} />
</main>

<style>
	/* One row: the view's name and the way to the other two. */
	.head {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-3) var(--space-5);
		margin-bottom: var(--space-4);
	}
	.head > * {
		margin-bottom: 0;
	}
	.filters {
		margin-top: 0;
	}
	/* The rarer filters: a row of their own under the first, when asked for. */
	.more {
		flex-basis: 100%;
		grid-column: 1 / -1;
	}
	.more:not([hidden]) {
		display: flex;
		flex-wrap: wrap;
		align-items: flex-end;
		gap: var(--space-3) var(--space-4);
	}
	/* The head of the results: how many, under which filters, and their exports. */
	.bar {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2) var(--space-3);
		margin-bottom: var(--space-3);
	}
	.bar p {
		margin: 0;
	}
	.bar .row {
		margin-left: auto;
	}
	[data-scope-count],
	[data-capacity] {
		padding: 0;
		background: none;
		border: none;
		color: var(--muted);
	}
	[data-capacity] {
		flex-basis: 100%;
	}
	[data-capacity] strong {
		color: var(--warning-text);
	}
	.capacity {
		display: flex;
		flex-wrap: wrap;
		align-items: flex-end;
		gap: var(--space-3) var(--space-4);
		margin: 0;
		grid-column: 1 / -1;
	}
	.chips {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-2);
		margin: 0;
		padding: 0;
		list-style: none;
	}
	.chips li {
		display: inline-flex;
		align-items: center;
		gap: var(--space-1);
		padding-left: var(--space-2);
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		background: var(--surface-2);
		font-size: 0.9em;
	}
	/* The ×: a 24px target. */
	.chips a {
		display: grid;
		place-items: center;
		min-width: 1.5rem;
		min-height: 1.5rem;
		color: var(--text);
		font-weight: 700;
		text-decoration: none;
	}
	/* The phone: the filters two to a row (project and reservation, the long ones, alone),
	   so the results start half a screen sooner. */
	@media (max-width: 45rem), (max-height: 30rem) {
		.filters,
		.more:not([hidden]) {
			display: grid;
			grid-template-columns: 1fr 1fr;
		}
		.filters label {
			min-width: 0;
		}
		.filters label:has(select) {
			grid-column: 1 / -1;
		}
		.filters input {
			width: 100%;
		}
	}
	.phone-filter-toggle { display: none; }
	.rack-overview .head { margin-bottom: var(--space-2); }
	@media (max-width: 45rem), (max-height: 30rem) {
		.phone-filter-toggle { display: inline-flex; margin-bottom: var(--space-2); }
		.filters.phone-folded { display: none; }
	}
	.bar details { margin-inline-start: auto; }
	.bar summary { cursor: pointer; }
	@media (pointer: coarse), (max-width: 45rem) {
		.chips a { min-width: 44px; min-height: 44px; }
	}
</style>
