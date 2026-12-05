<script lang="ts">
	// device-list (DESIGN §10): one row per object in scope, sortable on any column. A row
	// opens the object's own page (objectHref): the rack page for a rack, /object/ for any
	// other kind, never the container it sits in. The
	// URL's `kind` (a comma-separated list, the sidebar's Racks/Rackable/Not-Rackable) keeps
	// only rows of those kinds; the export gets it too. The Rackable and Not-Rackable lists
	// also create an object of their kinds (CreateObject).
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import Views from '#lib/Views.svelte';
	import CreateObject from '#lib/CreateObject.svelte';
	import { OBJECT_KINDS } from '#lib/nav';
	import { COLUMNS, inScope, locate, rowOf, sortRows, type Column } from '#lib/scope';

	const TITLES: Record<Column, string> = { name: 'Name', kind: 'Kind', rack: 'Rack', height: 'Rack height', rackSpace: 'Rack-space', room: 'Room', building: 'Building', project: 'Project' };
	let sortBy = $state<Column>('name');
	let desc = $state(false);
	const kind = $derived(page.url.searchParams.get('kind') ?? '');
	const kinds = $derived(kind.split(',').filter((k) => k !== ''));
	const allKinds = $derived.by(() => {
		const q = new URLSearchParams(page.url.searchParams);
		q.delete('kind');
		return q.size ? `?${q}` : './';
	});
	const sort = (c: Column) => {
		desc = sortBy === c && !desc;
		sortBy = c;
	};
</script>

<Views view="device-list" formats={['pdf']} extra={{ sort: sortBy, desc: desc ? '1' : '0', ...(kind && { kind }) }}>
	{#snippet children({ entries, projects, places, scope })}
		{@const rows = sortRows(
			entries.filter((e) => inScope(e, scope) && (kinds.length === 0 || kinds.includes(e.kind))).map((e) => rowOf(e, locate(e, entries, places), projects)),
			sortBy,
			desc
		)}
		{#if kinds.length}<p data-kinds>Only: {kinds.join(', ')}. <a href={allKinds}>Every kind</a></p>{/if}
		{#if kind === OBJECT_KINDS.rackable || kind === OBJECT_KINDS.notRackable}
			{@const racks = entries.filter((e) => e.kind === 'rack').map((e) => e.item)}
			<p>
				{#if kind === OBJECT_KINDS.rackable}
					<CreateObject kinds={['server', 'equipment', 'power-supply']} label="rackable object" {racks} {places} {projects} />
				{:else}
					<CreateObject kinds={['non-rack-equipment']} label="non-rack equipment" {racks} {places} {projects} />
				{/if}
			</p>
		{/if}
		<div class="table-wrap"><table>
			<thead>
				<tr>
					{#each COLUMNS as c (c)}
						<th aria-sort={sortBy === c ? (desc ? 'descending' : 'ascending') : 'none'}>
							<button type="button" onclick={() => sort(c)}>{TITLES[c]}{sortBy === c ? (desc ? ' ▼' : ' ▲') : ''}</button>
						</th>
					{/each}
				</tr>
			</thead>
			<tbody>
				{#each rows as r (r.key)}
					<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions: the name cell's link is the keyboard path -->
					<tr data-row={r.key} class:link={r.href} onclick={() => r.href && goto(r.href)}>
						<td class:mono={r.kind === 'rack'}>{#if r.href}<a href={r.href}>{r.name}</a>{:else}{r.name}{/if}</td>
						{#each COLUMNS.slice(1) as c (c)}<td class:tabular={c === 'height'} class:mono={c === 'rack' || c === 'height'}>{#if c === 'project'}<span class="swatch" style="background: {r.color}"></span>{/if}{r[c]}</td>{/each}
					</tr>
				{:else}
					<tr><td colspan={COLUMNS.length}>Nothing in scope.</td></tr>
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
	td .swatch {
		margin-inline-end: var(--space-2);
	}
	tr.link {
		cursor: pointer;
	}
	tr.link:hover {
		background: var(--surface-2);
	}
</style>
