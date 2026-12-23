<script lang="ts">
	import Load from '#lib/Load.svelte';
	import { loadTask } from '#lib/load.svelte';
	const task = <T,>(get: () => Promise<T>, apply: (data: T) => void) => loadTask(get, apply, () => { void goto('/login/'); });
	import Bell from '#lib/Bell.svelte';
	// The tag directory and its admin tools (SPEC §4 and §13).
	import { onMount, tick } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError } from '#lib/api';
	import Callout from '#lib/Callout.svelte';
	import { ask, say } from '#lib/notice.svelte';
	import { tagRows, type Project, type TagUse } from '#lib/ownership';
	import { COLORS } from '#lib/scope';
	import { errorText, plural } from '#lib/text';
	import { changeText, mergeTargets, tagCount, tagItemHref, tagTargetError, tagTargetWarning, TAG_MAX, type TagAction } from '#lib/tag-edit';

	type Changes = { renamed: number; merged: number };
	type Item = { kind: string; item_id: number; name: string };
	type Preview = Changes & { from: string; to: string; by_kind: Record<string, Changes>; items: Item[] };
	type Removal = { tag: string; removed: number; by_kind: Record<string, number>; items: Item[] };

	let uses = $state<TagUse[]>([]);
	let matches = $state<TagUse[]>([]);
	let projects = $state<Project[]>([]);
	let admin = $state(false);
	let error = $state('');
	let editError = $state('');
	let loaded = $state(false);
	const search = $derived(page.url.searchParams.get('q') ?? '');
	const sort = $derived(page.url.searchParams.get('sort') === 'devices' ? 'devices' : 'tag');
	function setQuery(key: string, value: string) {
		const url = new URL(page.url);
		if (value) url.searchParams.set(key, value);
		else url.searchParams.delete(key);
		return goto(url, { replaceState: true, keepFocus: true, noScroll: true });
	}
	let action = $state<TagAction>('rename');
	// The row a change just landed on, and the word saying which change.
	let highlighted = $state({ word: '', label: '' });
	let opener: HTMLButtonElement | null = null;
	let rename = $state({ from: '', to: '' });
	let touched = $state(false); // a refusal shows once something was typed or sent, not before
	let preview = $state<Preview | null>(null);
	let busy = $state(false);

	const KIND_NAMES: Record<string, string> = { 'non-rack-equipment': 'non-rack equipment' };
	const KIND_PLURALS: Record<string, string> = { equipment: 'equipment', 'non-rack-equipment': 'non-rack equipment', 'power-supply': 'power supplies' };
	const kindName = (kind: string) => KIND_NAMES[kind] ?? kind.replace(/-/g, ' ');
	const kindCount = (kind: string, n: number) => plural(n, kindName(kind), KIND_PLURALS[kind]);
	const tagHref = (word: string) => `/device-list/?tag=${encodeURIComponent(word)}`;
	const rowOf = (word: string) => document.querySelector<HTMLElement>(`tr[data-tag="${CSS.escape(word)}"]`);

	const totals = $derived.by(() => {
		const counts = new Map<string, number>();
		for (const { tag, count } of matches) counts.set(tag, (counts.get(tag) ?? 0) + count);
		return counts;
	});
	const rows = $derived(tagRows(uses, projects).map((row) => ({
		...row,
		devices: totals.get(row.word) ?? 0,
		items: Object.values(row.on).reduce((sum, n) => sum + n, 0),
		sharedBy: projects.filter((p) => p.tags?.includes(row.word))
	})));
	const renamable = $derived(rows.filter((r) => !r.project && r.word !== 'internal' && r.items));
	const free = $derived(renamable.map((r) => r.word));
	const targetError = $derived(tagTargetError(action, rename.from, rename.to, free, projects));
	const targetWarning = $derived(action === 'rename' && !targetError ? tagTargetWarning(rename.from, rename.to, free) : '');
	const shown = $derived.by(() => {
		const q = search.trim().toLowerCase();
		const result = rows.filter((r) =>
			[r.word, ...(r.vm ? [`${r.word}::vm`] : []), ...(r.srv ? [`${r.word}::srv`] : []),
				...r.sharedBy.flatMap((p) => [p.tag, p.project_name]), r.project?.project_name]
				.some((label) => label?.toLowerCase().includes(q))
		);
		if (sort === 'devices') result.sort((a, b) => b.devices - a.devices || a.word.localeCompare(b.word));
		return result;
	});

	const tagLoad = task(() => api<{ uses: TagUse[]; matches: TagUse[] }>('GET', 'tags?matches=1'), (value) => { uses = value.uses; matches = value.matches; loaded = true; });
	const projectLoad = task(() => api<Project[]>('GET', 'projects'), (value) => { projects = value; });
	const accessLoad = task(() => api<{ global_role: string }>('GET', 'me'), (value) => { admin = value.global_role === 'admin'; });
	const sources = { Tags: tagLoad, 'Project names': projectLoad, 'Tag permissions': accessLoad };
	// Which tag is a project's, hence which may change, is only known once every source loaded.
	const partial = $derived(!!(tagLoad.error || projectLoad.error || accessLoad.error));
	const acting = $derived(admin && !partial && !projectLoad.loading);
	const columns = $derived(acting ? 6 : 5);
	const load = () => Promise.allSettled([tagLoad.run(), projectLoad.run(), accessLoad.run()]);
	onMount(() => { void load(); });

	function reset(focus = false) {
		rename = { from: '', to: '' };
		preview = null;
		editError = '';
		touched = false;
		if (focus) opener?.focus();
	}
	async function start(word: string, next: TagAction, button: HTMLButtonElement) {
		if (busy) return;
		reset();
		action = next;
		rename.from = word;
		opener = button;
		await tick();
		document.querySelector<HTMLElement>('#tag-target')?.focus();
	}
	// The changed tag's row, scrolled to and focused, the search cleared if it hid it.
	async function reveal(word: string, label: string) {
		highlighted = { word, label };
		if (!shown.some((r) => r.word === word)) await setQuery('q', '');
		await tick();
		rowOf(word)?.focus();
	}
	let lastUndo = $state<(() => void) | undefined>();
	async function undoRename(from: string, to: string) {
		if (busy) return;
		busy = true;
		try {
			await api('POST', 'tags/rename', { from, to, apply: true });
			lastUndo = undefined;
			say(`Tag rename undone. “${to}” restored.`);
			await load();
			await reveal(to, 'Restored');
		} catch (err) {
			say(`Could not undo the rename. ${errorText(err)}`);
			await load();
		} finally {
			busy = false;
		}
	}
	async function send(apply: boolean) {
		touched = true;
		if (busy || !rename.from) return;
		if (targetError) return void document.querySelector<HTMLElement>('#tag-target')?.focus();
		const { from, to } = { from: rename.from, to: rename.to.trim() };
		const operation = action;
		if (apply && operation === 'merge' && !(await ask(`Merge “${from}” into “${to}”?`,
			`${plural(preview!.renamed + preview!.merged, 'item')} lose “${from}”, which disappears. A merge is permanent: it cannot be undone.`,
			'Merge'))) return;
		busy = true;
		editError = '';
		try {
			const result = await api<Preview>('POST', `tags/${operation}`, { from, to, apply });
			if (!apply) {
				preview = result;
				await tick();
				document.getElementById('tag-preview')?.focus();
				return;
			}
			lastUndo = operation === 'rename' ? () => { void undoRename(to, from); } : undefined;
			say(`“${from}” is now “${to}” on ${plural(result.renamed + result.merged, 'item')}.`, lastUndo);
			reset();
			await load();
			await reveal(to, operation === 'rename' ? 'Renamed' : 'Merged');
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return void goto('/login/');
			editError = errorText(err);
			preview = null;
		} finally {
			busy = false;
		}
	}
	// Removing a free tag from everything (SPEC §13): the items named first, counted again by the server on apply.
	async function removeTag(word: string) {
		if (busy) return;
		busy = true;
		error = '';
		try {
			const found = await api<Removal>('POST', 'tags/remove', { tag: word });
			const kinds = Object.entries(found.by_kind).map(([kind, n]) => kindCount(kind, n)).join(', ');
			const links = found.items.map((item) => ({ href: tagItemHref(item.kind, item.item_id), label: `${kindName(item.kind)} ${item.name || `#${item.item_id}`}` })).filter((link) => link.href);
			const more = found.removed - Math.min(links.length, 10);
			if (!(await ask(`Remove “${word}” from ${plural(found.removed, 'item')}?`,
				`${kinds}. The items stay, only this tag goes, and it leaves the list. This cannot be undone.${more > 0 && links.length ? `\n${plural(more, 'other item')} not listed below.` : ''}`,
				`Remove from ${plural(found.removed, 'item')}`, 'danger', { links: links.slice(0, 10) }))) return;
			await api('POST', 'tags/remove', { tag: word, apply: true, expected: found.removed });
			if (rename.from === word) reset();
			say(`“${word}” removed from ${plural(found.removed, 'item')}.`);
			await load();
			await tick();
			document.getElementById('tag-search')?.focus();
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return void goto('/login/');
			error = errorText(err);
			await load();
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>Tags - Re::Rack</title></svelte:head>

<main>
	<header class="page-title">
		<h1>Tags</h1>
		{#if admin && lastUndo}<button type="button" class="small" disabled={busy} onclick={lastUndo}>Undo last rename</button>{/if}
		<Bell inline />
	</header>
	<p>Browse the tags used to identify projects and group devices and containers.</p>
	<details>
		<summary>How tags match</summary>
		<p class="hint">Devices match their own tags and shared tags on their project. Container tags describe the container itself. <code>internal</code> marks devices without a project. Approved requests tag shared racks and VM hosts for the project using them.</p>
	</details>

	{#if loaded && rows.length}
		<form role="search" class="controls" onsubmit={(e) => e.preventDefault()}>
			<label>Search tags <input id="tag-search" type="search" value={search} oninput={(e) => void setQuery('q', e.currentTarget.value)} /></label>
			<label class="phone-sort">Sort by <select value={sort} onchange={(e) => void setQuery('sort', e.currentTarget.value === 'devices' ? 'devices' : '')}>
				<option value="tag">Tag name</option><option value="devices">Most matching devices</option>
			</select></label>
			<p class="count" role="status">{tagCount(shown.length, rows.length, !!search.trim())}</p>
		</form>
	{/if}
	<Load label="Tags" tasks={sources} />
	{#if partial && loaded}
		<p class="hint">{projectLoad.error ? 'Project tags are not shown and may appear as free tags. ' : ''}{accessLoad.error || admin ? 'Rename, Merge and Remove come back once everything has loaded: use Retry above.' : ''}</p>
	{/if}
	{#if loaded && rows.length}
		<!-- svelte-ignore a11y_no_noninteractive_tabindex (keyboard access to the horizontal scroll region) -->
		<div class="table-wrap" role="region" aria-labelledby="tag-inventory" tabindex="0">
			<table class="stack">
				<caption id="tag-inventory">Tag inventory</caption>
				<thead>
					<tr>
						<th scope="col" aria-label="Tag" aria-sort={sort === 'tag' ? 'ascending' : 'none'}><button type="button" onclick={() => void setQuery('sort', '')}><span class="arrow" aria-hidden="true">{sort === 'tag' ? '▲' : '↕'}</span> Tag</button></th>
						<th scope="col">Tagged directly <small>Stored on the item</small></th>
						<th scope="col" class="num" aria-label="Matching devices, own, project and relation tags" aria-sort={sort === 'devices' ? 'descending' : 'none'}><button type="button" onclick={() => void setQuery('sort', 'devices')}><span class="arrow" aria-hidden="true">{sort === 'devices' ? '▼' : '↕'}</span> Matching devices</button><small>Own, project and relation tags</small></th>
						<th scope="col">Via relation <small>VM hosts and shared racks</small></th>
						<th scope="col">Projects</th>
						{#if acting}<th scope="col">Actions</th>{/if}
					</tr>
				</thead>
				<tbody>
					{#each shown as r (r.word)}
						{@const editing = r.word === rename.from}
						<tr data-tag={r.word} tabindex="-1" class:highlighted={r.word === highlighted.word} class:editing>
							<td class="word">
								<code class="mono">{r.word}</code>
								{#if r.word === 'internal'}<span class="badge">Set by admins</span>{/if}
								{#if editing}<span class="badge accent">{action === 'rename' ? 'Renaming' : 'Merging'}</span>{/if}
								{#if r.word === highlighted.word}<span class="badge accent">{highlighted.label}</span>{/if}
							</td>
							<td data-label="Tagged directly" class:blank={!r.items}>
								<ul class="direct">
									{#each Object.entries(r.on) as [kind, n] (kind)}
										<li><span class="tabular num">{n}</span> <span>{n === 1 ? kindName(kind) : (KIND_PLURALS[kind] ?? `${kindName(kind)}s`)}</span></li>
									{:else}<li class="muted">–</li>{/each}
								</ul>
							</td>
							<td data-label="Matching devices" class="tabular num" class:blank={!r.devices}>
								{#if r.devices}<a href={tagHref(r.word)} aria-label="{plural(r.devices, 'device')} matching {r.word}">{r.devices}</a>{:else}–{/if}
							</td>
							<td data-label="Via relation" class:blank={!r.vm && !r.srv}>
								{#if r.vm}<a href={tagHref(`${r.word}::vm`)}>{plural(r.vm, 'VM host')}</a>{/if}
								{#if r.srv}<a href={tagHref(`${r.word}::srv`)}>{plural(r.srv, 'shared rack')}</a>{/if}
								{#if !r.vm && !r.srv}–{/if}
							</td>
							<td data-label="Projects" class="projects" class:blank={!r.project && !r.sharedBy.length}>
								{#if r.project}
									<div><span class="swatch" style="background: {COLORS[r.project.color]}"></span> <a href="/device-list/?project={r.project.id}">{r.project.project_name}</a> <span class="muted">(own)</span></div>
								{/if}
								{#each r.sharedBy as p (p.id)}
									<div><span class="swatch" style="background: {COLORS[p.color]}"></span> <a href="/device-list/?project={p.id}">{p.project_name}</a> <span class="muted">(shared)</span></div>
								{/each}
								{#if !r.project && !r.sharedBy.length}<span class="muted">–</span>{/if}
							</td>
							{#if acting}
								<td data-label="Actions">
									{#if free.includes(r.word)}
										<div class="row tag-actions">
											<button type="button" class="small" aria-disabled={busy} aria-expanded={editing && action === 'rename'} aria-label="Rename {r.word}" onclick={(e) => start(r.word, 'rename', e.currentTarget)}>Rename</button>
											<button type="button" class="small" aria-disabled={busy || free.length < 2} aria-expanded={editing && action === 'merge'} aria-label="Merge {r.word} into another tag" title={free.length < 2 ? 'There is no other free tag to merge into' : undefined} onclick={(e) => { if (free.length > 1) void start(r.word, 'merge', e.currentTarget); }}>Merge into…</button>
											<button type="button" class="small danger" aria-disabled={busy} aria-label="Remove {r.word} from {plural(r.items, 'item')}" onclick={() => removeTag(r.word)}>Remove…</button>
										</div>
									{:else}
										<span class="hint">{r.project ? 'Renamed with its project' : r.word === 'internal' ? 'Managed by the app' : 'Written by approving requests'}</span>
									{/if}
								</td>
							{/if}
						</tr>
						{#if editing && acting}
							<!-- svelte-ignore a11y_no_noninteractive_element_interactions (Escape dismisses this inline editor.) -->
							<tr class="editor" onkeydown={(e) => { if (e.key === 'Escape' && !busy) { e.stopPropagation(); reset(true); } }}>
								<td colspan={columns}>
									<form aria-label="{action === 'rename' ? 'Rename' : 'Merge'} {r.word}" novalidate onsubmit={(e) => { e.preventDefault(); void send(false); }}>
										{#if action === 'rename'}
											<label>New name for <span class="mono">{r.word}</span> <input id="tag-target" class="mono" spellcheck="false" autocapitalize="off" autocomplete="off" maxlength={TAG_MAX * 2} disabled={busy} bind:value={rename.to} oninput={() => { preview = null; editError = ''; touched = true; }} aria-describedby="tag-feedback" aria-invalid={!!editError || (touched && !!targetError)} /></label>
										{:else}
											<label>Merge <span class="mono">{r.word}</span> into <input id="tag-target" class="mono" list="merge-targets" spellcheck="false" autocapitalize="off" autocomplete="off" placeholder="Type to search {plural(free.length - 1, 'tag')}" disabled={busy} bind:value={rename.to} oninput={() => { preview = null; editError = ''; }} onchange={() => (touched = true)} aria-describedby="tag-feedback" aria-invalid={!!editError || (touched && !!targetError)} /></label>
											<datalist id="merge-targets">
												{#each mergeTargets(r.word, free) as word (word)}<option value={word} label={plural(rows.find((x) => x.word === word)?.items ?? 0, 'item')}></option>{/each}
											</datalist>
										{/if}
										<button type="submit" class="secondary" aria-disabled={busy} data-preview-button>Preview</button>
										<button type="button" aria-disabled={busy} onclick={() => { if (!busy) reset(true); }}>Cancel</button>
										<p id="tag-feedback">
											{#if editError}<span class="field-error" role="alert">{editError}</span>
											{:else if touched && targetError}<span class="field-error">{targetError}</span>
											{:else if targetWarning}<span class="hint">{targetWarning}</span>{/if}
										</p>
									</form>
									{#if preview}
										<div class="preview" id="tag-preview" tabindex="-1">
											<p><strong>{action === 'merge' ? 'Merge' : 'Rename'} <span class="mono">{preview.from}</span> {action === 'merge' ? 'into' : 'to'} <span class="mono">{preview.to}</span></strong></p>
											<ul class="tabular">
												{#each Object.entries(preview.by_kind) as [kind, change] (kind)}
													<li>{kindCount(kind, change.renamed + change.merged)}: {changeText(change, preview.from, preview.to)}</li>
												{/each}
											</ul>
											<details open={action === 'merge'}><summary>Affected items</summary>
												<ul>{#each preview.items as item (item.kind + item.item_id)}
													{@const href = tagItemHref(item.kind, item.item_id)}
													<li>{kindName(item.kind)} {#if href}<a class="mono" {href}>{item.name || `#${item.item_id}`}</a>{:else}<span class="mono">{item.name || `#${item.item_id}`}</span>{/if}</li>
												{/each}</ul>
											</details>
											{#if preview.by_kind.project}<p class="hint">Devices owned by affected projects will match the updated shared tag.</p>{/if}
											{#if action === 'merge'}<p class="permanent">A merge is permanent: <span class="mono">{preview.from}</span> disappears and cannot be brought back.</p>{/if}
											<button type="button" class={action === 'merge' ? 'danger' : 'primary'} data-apply-tag aria-disabled={busy} onclick={() => send(true)}>{action === 'merge' ? 'Merge' : 'Rename'} {plural(preview.renamed + preview.merged, 'item')}{action === 'merge' ? '…' : ''}</button>
										</div>
									{/if}
								</td>
							</tr>
						{/if}
					{:else}
						<tr><td colspan={columns} class="muted empty">No tags match your search. <button type="button" class="small" onclick={() => { void setQuery('q', ''); document.getElementById('tag-search')?.focus(); }}>Clear search</button></td></tr>
					{/each}
				</tbody>
			</table>
		</div>
		{#if acting}<p class="hint">{free.length ? `${plural(free.length, 'free tag')} can be renamed, merged or removed from its row. Project tags, relation tags and internal are managed by the app.` : 'There are no free tags to rename, merge or remove.'}</p>{/if}
	{:else if loaded}
		<p>No tags yet. Add a tag while editing a <a href="/device-list/">device</a>, a container in <a href="/">Buildings</a> or a <a href="/projects/">project</a>.</p>
	{/if}
	<Callout bind:text={error} />
</main>

<style>
	.page-title {
		display: flex;
		align-items: flex-start;
		justify-content: space-between;
		gap: var(--space-3);
	}

	.controls {
		flex-wrap: wrap;
		align-items: end;
		margin-block: var(--space-3);
	}
	caption {
		text-align: start;
		padding-block: var(--space-2);
		font-weight: 650;
	}
	.num {
		text-align: end;
		white-space: nowrap;
	}
	/* A long tag wraps inside its cell, so Actions stay on screen. */
	.word, .projects {
		white-space: normal;
		overflow-wrap: anywhere;
		min-width: 9rem;
		max-width: 15rem;
	}
	.word code {
		white-space: normal;
		overflow-wrap: anywhere;
	}
	.word .badge {
		display: table;
		margin-top: var(--space-1);
	}
	.direct {
		display: grid;
		grid-template-columns: auto 1fr;
		gap: var(--space-1);
		white-space: nowrap;
	}
	.direct li {
		display: grid;
		grid-column: span 2;
		grid-template-columns: subgrid;
	}
	.empty {
		white-space: normal;
	}
	.empty button {
		margin-inline-start: var(--space-2);
	}
	/* Sort headers read as the overline they sit in (as the device list's). */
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
	th[aria-sort='none'] .arrow {
		color: var(--muted);
	}
	/* Wrapping keeps Merge into and Remove on screen instead of behind a sideways scroll. */
	.tag-actions {
		flex-wrap: wrap;
		gap: var(--space-1);
	}
	tr:focus {
		outline: 2px solid var(--accent);
		outline-offset: -2px;
	}
	tr.editing > td {
		border-bottom-color: transparent;
	}
	tr.editing > td, tr.editor > td {
		background: var(--surface-2);
	}
	tr.editor > td {
		white-space: normal;
	}
	tr.editor form {
		margin-top: 0;
	}
	form button.secondary {
		background: var(--surface);
		border-color: var(--border-strong);
		color: var(--text);
	}
	#tag-target {
		width: min(60vw, 20rem);
	}
	#tag-feedback:empty {
		display: none;
	}
	th small { display: block; font-size: max(11px, 1em); text-transform: none; letter-spacing: normal; }
	td[data-label="Via relation"] a { display: block; }
	.highlighted > td { background: var(--surface-2); }
	.phone-sort { display: none; }
	@media (max-width: 45rem) {
		.controls { align-items: stretch; flex-direction: column; }
		.phone-sort { display: flex; }
		/* A phone card leads with its tag and drops the fields that hold nothing. */
		td.blank { display: none; }
		td.word { padding-inline-start: 0.85rem; min-height: 0; max-width: none; font-weight: 650; }
		tr.editor > td { padding-inline-start: 0.85rem; }
		.tag-actions { flex-wrap: wrap; }
		#tag-target { width: 100%; }
	}
	.preview {
		overflow-wrap: anywhere;
	}
	.preview p {
		margin: 0 0 var(--space-2);
	}
	.permanent {
		padding: var(--space-2) var(--space-3);
		border: 1px solid var(--danger-line);
		border-radius: var(--radius);
		background: var(--danger-soft);
		color: var(--danger-text);
	}
	/* A result count, not a message: no callout box. */
	p.count { padding: 0; border: 0; background: none; color: var(--muted); }
</style>
