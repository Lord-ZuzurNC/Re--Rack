<script lang="ts">
	// device-list (SPEC §10): one row per object in scope, sortable on any column. A row
	// opens the object's own page (objectHref): the rack page for a rack, /object/ for any
	// other kind, never the container it sits in. The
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
	import { columnsFor, inScope, keyOf, locate, ofKinds, rowOf, sortRows, varying, type Column } from '#lib/scope';
	import { breathes } from '#lib/milestones';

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
	let sortBy = $state<Column>('name');
	let desc = $state(false);
	const kind = $derived(page.url.searchParams.get('kind') ?? '');
	const kinds = $derived(kind.split(',').filter((k) => k !== ''));
	// Not-Rackable trades the rack columns for Location; a sort on a column this list
	// lacks falls back to the name.
	const columns = $derived(columnsFor(kind));
	const sortCol = $derived(columns.includes(sortBy) ? sortBy : 'name');
	// "Mount here" from a rack's free U: /device-list/?kind=…&new=rack:<id>&u=<U> opens the creation on it.
	const preset = $derived.by(() => {
		const q = page.url.searchParams;
		return q.get('new')?.startsWith('rack:') ? { where: q.get('new')!, ...slotFromQuery(q) } : null;
	});
	const sort = (c: Column) => {
		desc = sortCol === c && !desc;
		sortBy = c;
	};
</script>

<Views view="device-list" title={kindTitle(kind)} {kinds} formats={['pdf']} extra={{ sort: sortCol, desc: desc ? '1' : '0', ...(kind && { kind }) }}>
	{#snippet children({ entries, projects, places, scope, breathing })}
		{@const rows = sortRows(
			ofKinds(entries.filter((e) => inScope(e, scope)), kinds).map((e) => rowOf(e, locate(e, entries, places), projects, entries)),
			sortCol,
			desc
		)}
		<!-- Room and Building, when every row shares one, say so once above the table instead (SPEC §10). -->
		{@const shown = varying(rows, columns)}
		<!-- A row of a project in a milestone window today breathes in its color (SPEC §10). -->
		{@const breathingRows = new Set(entries.filter((e) => breathes(e, breathing)).map(keyOf))}
		{#if kind === OBJECT_KINDS.rack || kind === OBJECT_KINDS.rackable || kind === OBJECT_KINDS.notRackable}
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
		<div class="table-wrap"><table>
			<thead>
				<tr>
					{#each shown.cols as c (c)}
						<th class:num={NUMERIC.has(c)} aria-sort={sortCol === c ? (desc ? 'descending' : 'ascending') : 'none'}>
							<button type="button" onclick={() => sort(c)}>{TITLES[c]}{sortCol === c ? (desc ? ' ▼' : ' ▲') : ''}</button>
						</th>
					{/each}
				</tr>
			</thead>
			<tbody>
				{#each rows as r (r.key)}
					<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions: the name cell's link is the keyboard path -->
					<tr data-row={r.key} class:link={r.href} class="tint" class:breathing={breathingRows.has(r.key)} data-breathing={breathingRows.has(r.key)} style="--breathe: {r.color}" onclick={() => r.href && goto(r.href)}>
						<td>{#if r.href}<a href={r.href} class:mono={r.kind === 'rack'}>{r.name}</a>{:else}<span class:mono={r.kind === 'rack'}>{r.name}</span>{/if}{#if breathingRows.has(r.key)}{' · Milestone today'}{/if}</td>
						{#each shown.cols.slice(1) as c (c)}<td class:num={NUMERIC.has(c)} class:mono={c === 'rack' || c === 'position'}>{#if c === 'project'}<span class="swatch" style="background: {r.color}"></span>{/if}{r[c]}</td>{/each}
					</tr>
				{:else}
					<tr><td colspan={shown.cols.length}>Nothing in scope.</td></tr>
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
	tr.link {
		cursor: pointer;
	}
	/* Under the milestone tint, not instead of it (app.css .tint): a hovered row still breathes. */
	tr.link:hover {
		--tint-base: var(--surface-2);
		--tint-cap: 15%;
	}
</style>
