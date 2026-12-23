<script lang="ts">
	import Selection from './Selection.svelte';
	import { say } from '#lib/notice.svelte';
	import { getContext } from 'svelte';
	import { canWriteTemplates, type Me } from '#lib/roles';

	const account = getContext<() => Me | undefined>('account');
	const canCreate = $derived(canWriteTemplates(account()?.global_role ?? ''));
	// device-list (SPEC §10): one row per object in scope, sortable on any column (the sort
	// lives in the URL, as the filter does). A row's name
	// opens the object's own page (objectHref): the rack page for a rack, /object/ for any
	// other kind. CSV and PDF follow the visible ticks or all visible rows.
	// The URL's `kind` narrows the rows, columns, and available creation form.
	import { slotFromQuery } from '#lib/rack';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import Views from '#lib/Views.svelte';
	import CreateObject from '#lib/CreateObject.svelte';
	import { kindTitle, OBJECT_KINDS } from '#lib/nav';
	import { SvelteSet } from 'svelte/reactivity';
	import { chips, columnsFor, exportQuery, keyOf, locate, matches, ofKinds, readFilter, readSort, rowOf, sortRows, toCsv, withFilter, withSort, type Column, type Row } from '#lib/scope';
	import { breathes } from '#lib/milestones';
	import { plural } from '#lib/text';
	import { exportColumns, inDeviceList, selectRows, selectionRange } from '#lib/device-export';
	import { formatDate, utcDay } from '#lib/dates';


	const TITLES: Record<Column, string> = {
		name: 'Name',
		kind: 'Kind',
		rack: 'Rack',
		position: 'Position',
		size: 'Size',
		free: 'Free U',
		rackSpace: 'Rack space',
		location: 'Location',
		room: 'Room',
		building: 'Building',
		reservation: 'Reservation',
		power: 'Power',
		project: 'Project'
	};
	const COLUMN_HELP: Partial<Record<Column, string>> = {
		free: 'Largest contiguous free run on the rack.',
		rackSpace: 'The marked floor-plan position that holds the rack.'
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
	const powerAlert = $derived(page.url.searchParams.get('power_alert') === '1');
	const building = $derived(Number(page.url.searchParams.get('building')));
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
		q.delete('power_alert');
		q.delete('building');
		q.delete('milestone');
		return q.size ? `?${q}` : './';
	});
	const ticked = new SvelteSet<string>(); // row keys; read against the rows shown, so a filtered-out row is not exported
	let exportError = $state('');
	let pdfBusy = $state(false);
	let anchor = '';
	let activated = $state(false);
	let table = $state<HTMLTableElement>();
	// Horizontal overflow creates a scroll container, so sticky top alone cannot follow the page.
	function pinHeader() {
		if (!table?.tHead) return;
		const rect = table.getBoundingClientRect();
		const offset = Math.max(0, Math.min(-rect.top, rect.height - table.tHead.offsetHeight));
		table.tHead.style.transform = `translateY(${offset}px)`;
	}
	function toggle(rows: Row[], key: string, checked: boolean, range: boolean) {
		for (const row of selectionRange(rows, range ? anchor : key, key)) {
			if (checked) ticked.add(row.key);
			else ticked.delete(row.key);
		}
		anchor = key;
		activated = true;
	}
	function toggleAll(rows: Row[], checked: boolean) {
		anchor = '';
		activated = true;
		for (const row of rows) checked ? ticked.add(row.key) : ticked.delete(row.key);
	}
	const filename = (format: string) => `rerack-${(kindTitle(kind) || 'device-list').toLowerCase().replace(/[^a-z0-9]+/g, '-')}-${utcDay()}.${format}`;
	function download(blob: Blob, format: string) {
		const a = document.createElement('a');
		a.href = URL.createObjectURL(blob);
		a.download = filename(format);
		a.click();
		setTimeout(() => URL.revokeObjectURL(a.href));
	}
	function exportCsv(rows: Row[], cols: Column[]) {
		download(new Blob(['\ufeff', toCsv(rows, cols, TITLES)], { type: 'text/csv;charset=utf-8' }), 'csv');
	}
	async function exportPdf(rows: Row[], picked: boolean, filter: ReturnType<typeof readFilter>) {
		exportError = '';
		pdfBusy = true;
		try {
			const q = exportQuery(page.url.searchParams, filter, 'pdf', { sort: sorted.col, desc: sorted.desc ? '1' : '0', ...(kind && { kind }) });
			if (picked) {
				for (const row of rows) q.append('selected', row.key);
			}
			const res = await fetch(`/api/v1/views/device-list/export?${q}`);
			if (!res.ok) throw new Error((await res.json().catch(() => ({}))).error ?? `Export failed (${res.status}).`);
			download(await res.blob(), 'pdf');
			say('PDF download started.');
		} catch (error) {
			exportError = error instanceof Error ? error.message : String(error);
		} finally {
			pdfBusy = false;
		}
	}

</script>

<svelte:window onscroll={pinHeader} onresize={pinHeader} />

<Views view="device-list" title={kindTitle(kind)} {kinds} formats={[]} bind:error={exportError}>
	{#snippet children({ entries, updateItem, projects, places, index, scope, breathing, filter, milestones, milestoneFilter, today })}
		{@const candidates = ofKinds(entries, kinds)}
		{@const visible = candidates.filter((e) => (!milestoneFilter || e.item.project_id === milestoneFilter.project_id) && inDeviceList(e, scope, !kinds.length && !!filter.name)
			&& (!powerAlert || (e.kind === 'power-supply' && e.item.power_alert))
			&& (!building || (e.item.parent_type === 'rack-space' && locate(e, entries, places, index).building?.id === building)))}
		{@const asRow = (e: typeof entries[number]) => rowOf(e, locate(e, entries, places, index), projects, index)}
		{@const rows = sortRows(visible.map(asRow), sorted.col, sorted.desc)}
		{@const shown = exportColumns(columns, rows.length ? candidates.map(asRow) : [])}
		{@const selected = selectRows(rows, ticked)}
		{@const fields = exportColumns(columns, selected.rows)}
		{@const breathingRows = new Set(visible.filter((e) => breathes(e, breathing)).map(keyOf))}
		{@const projectsByRow = new Map(visible.map((e) => [keyOf(e), e.item.project_id]))}
		{@const nearest = candidates.reduce((best, e) => e.kind === 'rack' && matches(e, { ...filter, freeU: null }, { projects, free: scope.free, today })
			? Math.max(best, scope.free.get(e.item.id) ?? 0) : best, -1)}
		{@const live = milestones.filter(event => [...projectsByRow.values()].includes(event.project_id))}
		{#each live as event (event.id)}
			<p class="hint">◆ {projects.find(project => project.id === event.project_id)?.tag} · {event.name} · until <span class="tabular">{formatDate(event.to)}</span></p>
		{/each}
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
		{#if selected.hidden}
			<div class="row hidden-ticks" role="status">
				{plural(selected.hidden, 'ticked row')} hidden —
				<a href="/device-list/">Show them</a>
				<button onclick={() => { ticked.clear(); anchor = ''; }}>Clear selection</button>
			</div>
		{/if}
		{@const count = selected.rows.length + (selected.picked.length ? ' selected' : ' visible')}
		<div class="row results">
			<span class="tabular muted" role="status" data-rows>{selected.picked.length ? selected.picked.length + ' of ' + plural(rows.length, 'row') + ' selected' : plural(rows.length, 'row')}</span>
			{#if ticked.size && !selected.hidden}<button type="button" class="small" onclick={() => { ticked.clear(); anchor = ''; }}>Clear selection</button>{/if}
			<div class="row exports" role="group" aria-label={selected.picked.length ? 'Export selected rows' : 'Export all visible rows'}>
				<button type="button" data-export="csv" disabled={!rows.length} onclick={() => exportCsv(selected.rows, fields)}>Export CSV ({count})</button>
				<button type="button" data-export="pdf" disabled={!rows.length || pdfBusy} aria-busy={pdfBusy} onclick={() => exportPdf(selected.rows, !!selected.picked.length || !!milestoneFilter || powerAlert || !!building, filter)}>{pdfBusy ? 'PDF…' : 'Export PDF (' + count + ')'}</button>
			</div>
			{#if !rows.length}<span class="hint">Nothing to export</span>{/if}
		</div>
		{#if activated && canCreate && account()}
			<Selection me={account()!} {projects} {today} selected={selected.picked.map(row => index.byKey.get(row.key)!)}
				done={(key, saved) => { if (saved) updateItem(key, saved); ticked.delete(key); }} />
		{/if}
		<p class="hint">
			{#if shown.includes('free')}Free U is the largest contiguous free run. {/if}
			{#if shown.includes('rackSpace')}Rack space is the marked floor position holding the rack. {/if}
			Shift-click to select a range.
		</p>
		<div class="row mobile-controls">
			<label><input type="checkbox" disabled={!rows.length} checked={rows.length > 0 && selected.picked.length === rows.length}
				indeterminate={selected.picked.length > 0 && selected.picked.length < rows.length}
				onchange={e => toggleAll(rows, e.currentTarget.checked)} />Select all visible</label>
			<label>Sort by <select value={sorted.col} onchange={e => sort(e.currentTarget.value as Column)}>
				{#each shown as c}<option value={c}>{TITLES[c]}</option>{/each}
			</select></label>
			<button onclick={() => sort(sorted.col)}>{sorted.desc ? 'Reset sort' : 'Sort descending'}</button>
		</div>
		<a class="skip-rows" href="#device-rows">Skip to rows</a>
		<div class="table-wrap" role="region" aria-label="Device inventory"><table class="inventory stack" bind:this={table}>
			<thead>
				<tr>
					<th class="pick">
						<input
							type="checkbox"
							aria-label="Select all rows"
							disabled={!rows.length}
							checked={rows.length > 0 && selected.picked.length === rows.length}
							indeterminate={selected.picked.length > 0 && selected.picked.length < rows.length}
							onchange={(e) => toggleAll(rows, e.currentTarget.checked)}
						/>
					</th>
					{#each shown as c (c)}
						<th class:num={NUMERIC.has(c)} class:identifier={c === 'name'} aria-label={TITLES[c]} aria-sort={sorted.col === c ? (sorted.desc ? 'descending' : 'ascending') : 'none'}>
							<!-- The arrow shows the sort state and aria-sort announces it. -->
							<button type="button" title={COLUMN_HELP[c]} aria-describedby={COLUMN_HELP[c] ? `inventory-help-${c}` : undefined} onclick={() => sort(c)}><span class="arrow" aria-hidden="true">{sorted.col === c ? (sorted.desc ? '▼' : '▲') : '↕'}</span> {TITLES[c]}</button>{#if COLUMN_HELP[c]}<span id="inventory-help-{c}" hidden>{COLUMN_HELP[c]}</span>{/if}
						</th>
					{/each}
				</tr>
			</thead>
			<tbody id="device-rows" tabindex="-1">
				{#each rows as r (r.key)}
					<tr data-row={r.key} class="tint" class:checked={ticked.has(r.key)} class:breathing={breathingRows.has(r.key)} data-breathing={breathingRows.has(r.key)} style="--breathe: {r.color}">
						<td class="pick"><input type="checkbox" aria-label="Select {r.name}" checked={ticked.has(r.key)} onclick={(e) => toggle(rows, r.key, e.currentTarget.checked, e.shiftKey)} /></td>
						<th class="identifier" scope="row">{#if r.href}<a href={r.href} class="mono name" title={r.name}>{r.name}</a>{:else}<span class="mono name" title={r.name}>{r.name}</span>{/if}{#if breathingRows.has(r.key)}<span aria-label="Active milestone" role="img"> ◆</span>{/if}</th>
						{#each shown.slice(1) as c (c)}<td data-label={TITLES[c]} class:tabular={NUMERIC.has(c) || c === 'reservation'} class:num={NUMERIC.has(c)} class:mono={IDS.has(c)} class:id={IDS.has(c)}>{#if c === 'project'}<span class="swatch" style="background: {r.color}"></span>{/if}{r[c]}</td>{/each}
					</tr>
				{:else}
					{@const what = WHAT.get(kind) ?? 'objects'}
					<tr><td colspan={shown.length + 1} data-empty>
						{#if chips(filter, projects).length || milestoneFilter || powerAlert || building || (kind && !WHAT.has(kind))}
							No {what} with these filters.{#if filter.freeU !== null && nearest >= 0}{' '}Largest run with the other filters: <strong>{nearest}U</strong>.{/if}{' '}<a href={cleared} data-sveltekit-reset="false">Clear filters</a>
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
		text-transform: none;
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
	/* Keep the idle sort control visible in muted ink. */
	th[aria-sort='none'] .arrow {
		color: var(--muted);
	}


	.table-wrap {
		overflow-x: auto;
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
	thead { position: relative; z-index: 2; }
	.identifier { position: sticky; left: 0; z-index: 1; }
	.pick {
		width: 1px; /* as narrow as its checkbox */
	}
	.id {
		white-space: nowrap;
	}
	/* A name: one line, cut short past 24rem, whole in its title. */
	.name {
		display: inline-block;
		max-width: min(24rem, 26vw);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
		vertical-align: bottom;
	}
	.inventory tbody tr th.identifier a.name {
		color: var(--text);
		text-decoration: underline;
	}
	.hidden-ticks { color: var(--warning-text); }
	.results { margin-block: var(--space-3); }
	thead th, td, th[scope="row"] { padding-inline: var(--space-2); }
	td { white-space: nowrap; }
	tbody tr { --tint-base: var(--surface); }
	tbody tr:hover { --tint-base: var(--surface-2); --tint-cap: 15%; }
	tbody tr.checked { --tint-base: var(--accent-soft); }
	tbody th.identifier { background: inherit; }
	.skip-rows:not(:focus) { position: absolute; clip-path: inset(50%); }
	.mobile-controls { display: none; }
	input[type="checkbox"] {
		appearance: none;
		display: inline-grid;
		place-content: center;
		border: 1px solid var(--muted);
		border-radius: var(--radius-sm);
		background: var(--surface);
		color: var(--accent-text);
		padding: 0;
		cursor: pointer;
	}
	input[type="checkbox"]:checked::before { content: '✓'; font-weight: bold; }
	input[type="checkbox"]:indeterminate::before { content: '−'; }
	@media (max-width: 45rem) {
		.mobile-controls { display: flex; }
		.table-wrap { overflow: visible; }
		.inventory.stack thead { display: none; }
		.inventory.stack tbody th.identifier { position: static; background: inherit; padding-inline-start: 4rem; }
		.inventory.stack tbody tr { position: relative; }
		.inventory.stack tbody td.pick { position: absolute; top: var(--space-1); left: var(--space-1); padding: 0; }
		/* The page's cell padding would otherwise cover the shared label gutter. */
		.inventory.stack tbody td:not(.pick) { padding-inline-start: max(6rem, 38%); }
		.name { max-width: 100%; white-space: normal; overflow-wrap: anywhere; }
	}
</style>
