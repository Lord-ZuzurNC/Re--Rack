<script lang="ts">
	import { getContext } from 'svelte';
	import { canWriteTemplates, type Me } from '#lib/roles';

	const account = getContext<() => Me | undefined>('account');
	const canCreate = $derived(canWriteTemplates(account()?.global_role ?? ''));
	// device-list (SPEC §10): one row per object in scope, sortable on any column (the sort
	// lives in the URL, as the filter does). A row's name
	// opens the object's own page (objectHref): the rack page for a rack, /object/ for any
	// other kind, never the container it sits in. Rows can be ticked, to export those alone as CSV. The
	// URL's `kind` (a comma-separated list, the sidebar's Racks/Rackable/Not-Rackable) keeps
	// only rows of those kinds (Views counts them, titles the list and shows the kind as a
	// removable chip); the export gets it too. The Racks, Rackable and Not-Rackable
	// lists also create an object of their kinds (CreateObject), the only place one is created.
	import { slotFromQuery } from '#lib/rack';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import Views from '#lib/Views.svelte';
	import CreateObject from '#lib/CreateObject.svelte';
	import { kindTitle, OBJECT_KINDS } from '#lib/nav';
	import { SvelteSet } from 'svelte/reactivity';
	import { chips, columnsFor, inScope, keyOf, locate, ofKinds, readFilter, readSort, rowOf, sortRows, toCsv, varying, withFilter, withSort, type Column, type Row } from '#lib/scope';
	import { breathes } from '#lib/milestones';
	import { plural } from '#lib/text';

	const TITLES: Record<Column, string> = {
		name: 'Name',
		kind: 'Kind',
		rack: 'Rack',
		position: 'Position',
		size: 'Size',
		free: 'Free U',
		rackSpace: 'Rack-space',
		location: 'Location',
		room: 'Room',
		building: 'Building',
		reservation: 'Reservation',
		power: 'Power',
		project: 'Project'
	};
	const NUMERIC = new Set<Column>(['position', 'size', 'free', 'power']);
	const IDS = new Set<Column>(['rack', 'position', 'rackSpace']); // identifiers: mono, on one line
	// What each sidebar list holds, for its empty state; any other kind is a filter on them all.
	const WHAT = new Map([
		[OBJECT_KINDS.rack, 'racks'],
		[OBJECT_KINDS.rackable, 'rackable objects'],
		[OBJECT_KINDS.notRackable, 'non-rack equipment']
	]);
	const kind = $derived(page.url.searchParams.get('kind') ?? '');
	const kinds = $derived(kind.split(',').filter((k) => k !== ''));
	// Not-Rackable trades the rack columns for Location; a sort on a column this list
	// lacks falls back to the name.
	const columns = $derived(columnsFor(kind));
	const sorted = $derived(readSort(page.url.searchParams, columns));
	// "Mount here" from a rack's free U: /device-list/?kind=…&new=rack:<id>&u=<U> opens the creation on it.
	const preset = $derived.by(() => {
		const q = page.url.searchParams;
		return q.get('new')?.startsWith('rack:') ? { where: q.get('new')!, ...slotFromQuery(q) } : null;
	});
	// Replaces the entry: Back leaves the list rather than replaying every sort.
	const sort = (c: Column) => {
		const q = withSort(page.url.searchParams, c, sorted);
		goto(q.size ? `?${q}` : './', { replace: true, reset: false });
	};
	// The URL without its filters, for an empty list's way out.
	const cleared = $derived.by(() => {
		const q = withFilter(page.url.searchParams, readFilter(new URLSearchParams()));
		if (!WHAT.has(kind)) q.delete('kind');
		return q.size ? `?${q}` : './';
	});
	const ticked = new SvelteSet<string>(); // row keys; read against the rows shown, so a filtered-out row is not exported
	// Built here from the rows on screen: the ticked ones, or all of them. The BOM is for Excel.
	function exportCsv(rows: Row[], cols: Column[]) {
		const a = document.createElement('a');
		a.href = URL.createObjectURL(new Blob(['\ufeff', toCsv(rows, cols, TITLES)], { type: 'text/csv;charset=utf-8' }));
		a.download = 'rerack-device-list.csv';
		a.click();
		setTimeout(() => URL.revokeObjectURL(a.href));
	}
</script>

<Views view="device-list" title={kindTitle(kind)} {kinds} formats={['pdf']} extra={{ sort: sorted.col, desc: sorted.desc ? '1' : '0', ...(kind && { kind }) }}>
	{#snippet children({ entries, projects, places, index, scope, breathing, filter })}
		{@const rows = sortRows(
			ofKinds(entries.filter((e) => inScope(e, scope)), kinds).map((e) => rowOf(e, locate(e, entries, places, index), projects, index)),
			sorted.col,
			sorted.desc
		)}
		<!-- Room and Building, when every row shares one, say so once above the table instead (SPEC §10). -->
		{@const shown = varying(rows, columns)}
		<!-- A row of a project in a milestone window today breathes in its color (SPEC §10). -->
		{@const breathingRows = new Set(entries.filter((e) => breathes(e, breathing)).map(keyOf))}
		{@const picked = rows.filter((r) => ticked.has(r.key))}
		{#if canCreate && (kind === OBJECT_KINDS.rack || kind === OBJECT_KINDS.rackable || kind === OBJECT_KINDS.notRackable)}
			{@const racks = entries.filter((e) => e.kind === 'rack').map((e) => e.item)}
			<p>
				{#if kind === OBJECT_KINDS.rack}
					<CreateObject kinds={['rack']} label="rack" {racks} {places} {projects} />
				{:else if kind === OBJECT_KINDS.rackable}
					<CreateObject kinds={['server', 'equipment', 'power-supply']} label="rackable object" {racks} {places} {projects} {preset} />
				{:else}
					<CreateObject kinds={['non-rack-equipment']} label="non-rack equipment" {racks} {places} {projects} />
				{/if}
			</p>
		{/if}
		{#if shown.same.length}<p data-same>All in {shown.same.join(', ')}.</p>{/if}
		<p class="row">
			<span class="tabular muted" role="status" data-rows>{picked.length ? `${picked.length} of ${plural(rows.length, 'row')} selected` : plural(rows.length, 'row')}</span>
			<button type="button" data-export="csv" class="tabular" disabled={!rows.length} onclick={() => exportCsv(picked.length ? picked : rows, shown.cols)}>
				{picked.length ? `Export ${picked.length} selected (CSV)` : 'Export CSV'}
			</button>
		</p>
		<!-- svelte-ignore a11y_no_noninteractive_tabindex (Keyboard scrolling.) -->
		<div class="table-wrap" role="region" aria-label="Device inventory" tabindex="0"><table class="inventory">
			<thead>
				<tr>
					<th class="pick">
						<input
							type="checkbox"
							aria-label="Select all rows"
							disabled={!rows.length}
							checked={rows.length > 0 && picked.length === rows.length}
							indeterminate={picked.length > 0 && picked.length < rows.length}
							onchange={(e) => rows.forEach((r) => (e.currentTarget.checked ? ticked.add(r.key) : ticked.delete(r.key)))}
						/>
					</th>
					{#each shown.cols as c (c)}
						<th class:num={NUMERIC.has(c)} aria-sort={sorted.col === c ? (sorted.desc ? 'descending' : 'ascending') : 'none'}>
							<!-- The arrow repeats aria-sort for the eye; an idle column shows that it sorts once pointed at or focused. -->
							<button type="button" onclick={() => sort(c)}>{TITLES[c]} <span class="arrow" aria-hidden="true">{sorted.col === c ? (sorted.desc ? '▼' : '▲') : '↕'}</span></button>
						</th>
					{/each}
				</tr>
			</thead>
			<tbody>
				{#each rows as r (r.key)}
					<tr data-row={r.key} class="tint" class:breathing={breathingRows.has(r.key)} data-breathing={breathingRows.has(r.key)} style="--breathe: {r.color}">
						<td class="pick"><input type="checkbox" aria-label="Select {r.name}" checked={ticked.has(r.key)} onchange={(e) => (e.currentTarget.checked ? ticked.add(r.key) : ticked.delete(r.key))} /></td>
						<th scope="row">{#if r.href}<a href={r.href} class="mono name" title={r.name}>{r.name}</a>{:else}<span class="mono name" title={r.name}>{r.name}</span>{/if}{#if breathingRows.has(r.key)}{' · Milestone today'}{/if}</th>
						{#each shown.cols.slice(1) as c (c)}<td class:tabular={NUMERIC.has(c) || c === 'reservation'} class:num={NUMERIC.has(c)} class:mono={IDS.has(c)} class:id={IDS.has(c)}>{#if c === 'project'}<span class="swatch" style="background: {r.color}"></span>{/if}{r[c]}</td>{/each}
					</tr>
				{:else}
					{@const what = WHAT.get(kind) ?? 'objects'}
					<tr><td colspan={shown.cols.length + 1} data-empty>
						{#if chips(filter, projects).length || (kind && !WHAT.has(kind))}
							No {what} with these filters. <a href={cleared} data-sveltekit-reset="false">Clear filters</a>
						{:else}
							No {what} yet.
						{/if}
					</td></tr>
				{/each}
			</tbody>
		</table></div>
	{/snippet}
</Views>

<style>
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
	/* Counts and positions: right-aligned, tabular digits, to compare down a column. */
	.num {
		text-align: end;
		font-variant-numeric: tabular-nums;
		white-space: nowrap;
	}
	td .swatch {
		margin-inline-end: var(--space-2);
	}
	/* An idle column's arrow keeps its room, and shows once its button is pointed at or focused. */
	th[aria-sort='none'] .arrow {
		visibility: hidden;
	}
	th button:hover .arrow,
	th button:focus-visible .arrow {
		visibility: visible;
	}
	/* The header stays in view down a long list: the wrap scrolls, and is the box instead of the table. */
	.table-wrap {
		max-height: 100vh;
		overflow: auto;
		border: 1px solid var(--border);
		border-radius: var(--radius);
		box-shadow: var(--shadow-sm);
	}
	table {
		border: none;
		border-radius: 0;
		box-shadow: none;
		overflow: visible;
	}
	th {
		position: sticky;
		top: 0;
		z-index: 1;
	}
	.pick {
		width: 1px; /* as narrow as its checkbox */
	}
	.id {
		white-space: nowrap;
	}
	/* A name: one line, cut short past 24rem, whole in its title. */
	.name {
		display: inline-block;
		max-width: 24rem;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
		vertical-align: bottom;
	}
	/* Keep underlined links in text ink over the raised hover surface and milestone tint. */
	td a {
		color: var(--text);
		text-decoration: underline;
	}
	tr:not(.breathing):not(:hover) th[scope="row"] a:focus-visible {
		color: var(--accent-text);
	}
</style>
