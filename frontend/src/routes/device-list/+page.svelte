<script lang="ts">
	// device-list (DESIGN §10): one row per object in scope, sortable on any column. A row
	// opens the object's detail where one already exists: the rack page for a rack or
	// anything in one, the building plan on its room for anything else (see hrefOf). The
	// URL's `kind` (a comma-separated list, the sidebar's Racks/Rackable/Not-Rackable) keeps
	// only rows of those kinds; the export gets it too.
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import Views from '#lib/Views.svelte';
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
						<td>{#if r.href}<a href={r.href}>{r.name}</a>{:else}{r.name}{/if}</td>
						{#each COLUMNS.slice(1) as c (c)}<td class:tabular={c === 'height'}>{r[c]}</td>{/each}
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
	tr.link {
		cursor: pointer;
	}
	tr.link:hover {
		background: var(--surface-2);
	}
</style>
