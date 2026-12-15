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
	import { say } from '#lib/notice.svelte';
	import { tagRows, type Project, type TagUse } from '#lib/ownership';
	import { COLORS } from '#lib/scope';
	import { errorText, plural } from '#lib/text';
	import { tagTargetError, type TagAction } from '#lib/tag-edit';

	type Changes = { renamed: number; merged: number };
	type Preview = Changes & { from: string; to: string; by_kind: Record<string, Changes>; items: { kind: string; item_id: number; name: string }[] };

	let uses = $state<TagUse[]>([]);
	let matches = $state<TagUse[]>([]);
	let projects = $state<Project[]>([]);
	let admin = $state(false);
	let error = $state('');
	let loaded = $state(false);
	const search = $derived(page.url.searchParams.get('q') ?? '');
	const sort = $derived(page.url.searchParams.get('sort') === 'devices' ? 'devices' : 'tag');
	function setQuery(key: string, value: string) {
		const url = new URL(page.url);
		if (value) url.searchParams.set(key, value);
		else url.searchParams.delete(key);
		void goto(url, { replaceState: true, keepFocus: true, noScroll: true });
	}
	let action = $state<TagAction>('rename');
	let highlighted = $state('');
	let editorTitle = $state<HTMLHeadingElement>();
	let opener: HTMLButtonElement | null = null;
	let rename = $state({ from: '', to: '' });
	let preview = $state<Preview | null>(null);
	let busy = $state(false);

	const KIND_NAMES: Record<string, string> = { 'non-rack-equipment': 'non-rack equipment' };
	const KIND_PLURALS: Record<string, string> = { equipment: 'equipment', 'non-rack-equipment': 'non-rack equipment', 'power-supply': 'power supplies' };
	const kindName = (kind: string) => KIND_NAMES[kind] ?? kind.replace(/-/g, ' ');
	const kindCount = (kind: string, n: number) => plural(n, kindName(kind), KIND_PLURALS[kind]);
	const tagHref = (word: string) => `/device-list/?tag=${encodeURIComponent(word)}`;

	const totals = $derived.by(() => {
		const counts = new Map<string, number>();
		for (const { tag, count } of matches) counts.set(tag, (counts.get(tag) ?? 0) + count);
		return counts;
	});
	const rows = $derived(tagRows(uses, projects).map((row) => ({
		...row,
		devices: totals.get(row.word) ?? 0,
		sharedBy: projects.filter((p) => p.tags?.includes(row.word))
	})));
	const renamable = $derived(rows.filter((r) => !r.project && r.word !== 'internal' && Object.keys(r.on).length));
	const sourceRow = $derived(renamable.find((r) => r.word === rename.from));
	const targetError = $derived(tagTargetError(action, rename.from, rename.to,
		renamable.map((r) => r.word), ['internal', ...projects.map((p) => p.tag)]));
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
	const load = () => Promise.allSettled([tagLoad.run(), projectLoad.run(), accessLoad.run()]);
	onMount(() => { void load(); });

	function reset(focus = false) {
		rename = { from: '', to: '' };
		preview = null;
		error = '';
		if (focus) (opener?.isConnected ? opener : editorTitle)?.focus();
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
	let lastUndo = $state<(() => void) | undefined>();
	async function undoRename(from: string, to: string) {
		if (busy) return;
		busy = true;
		try {
			await api('POST', 'tags/rename', { from, to, apply: true });
			lastUndo = undefined;
			highlighted = to;
			say(`Tag rename undone. “${to}” restored.`);
		} catch (err) {
			say(`Could not undo the rename. ${errorText(err)}`);
		} finally {
			await load();
			if (highlighted === to && !shown.some((r) => r.word === to)) setQuery('q', '');
			busy = false;
		}
	}
	async function send(apply: boolean) {
		if (busy || targetError || !rename.from) return;
		const { from, to } = { from: rename.from, to: rename.to.trim() };
		const operation = action;
		busy = true;
		error = '';
		try {
			const result = await api<Preview>('POST', `tags/${operation}`, { from, to, apply });
			if (!apply) {
				preview = result;
				await tick();
				document.querySelector<HTMLButtonElement>('[data-apply-tag]')?.focus();
				return;
			}
			highlighted = to;
			lastUndo = operation === 'rename' ? () => { void undoRename(to, from); } : undefined;
			say(`“${from}” is now “${to}” on ${plural(result.renamed + result.merged, 'item')}.`, lastUndo);
			reset();
			await tick();
			editorTitle?.focus();
			await load();
			if (!shown.some((r) => r.word === to)) setQuery('q', '');
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return void goto('/login/');
			error = errorText(err);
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
			<label>Search tags <input type="search" value={search} oninput={(e) => setQuery('q', e.currentTarget.value)} /></label>
			<label class="phone-sort">Sort by <select value={sort} onchange={(e) => setQuery('sort', e.currentTarget.value === 'devices' ? 'devices' : '')}>
				<option value="tag">Tag name</option><option value="devices">Most matching devices</option>
			</select></label>
			<p class="count" role="status">{shown.length} of {rows.length} tags</p>
		</form>
	{/if}
	<Load label="Tags" tasks={{ Tags: tagLoad, 'Project names': projectLoad, 'Tag permissions': accessLoad }} />
	{#if loaded && rows.length}
		<!-- svelte-ignore a11y_no_noninteractive_tabindex (keyboard access to the horizontal scroll region) -->
		<div class="table-wrap" role="region" aria-labelledby="tag-inventory" tabindex="0">
			<table class="stack">
				<caption id="tag-inventory">Tag inventory</caption>
				<thead>
					<tr>
						<th scope="col" aria-sort={sort === 'tag' ? 'ascending' : undefined}><button type="button" class="small" onclick={() => setQuery('sort', '')}>Tag</button></th>
						<th scope="col">Tagged directly <small>Stored on the item</small></th>
						<th scope="col" class="num" aria-sort={sort === 'devices' ? 'descending' : undefined}><button type="button" class="small" onclick={() => setQuery('sort', 'devices')}>Matching devices</button><small>Own, project and relation tags</small></th>
						<th scope="col">Via relation <small>VM hosts and shared racks</small></th>
						<th scope="col">Projects</th>
						{#if admin}<th scope="col">Actions</th>{/if}
					</tr>
				</thead>
				<tbody>
					{#each shown as r (r.word)}
						<tr data-tag={r.word} class:highlighted={r.word === highlighted}>
							<td data-label="Tag" class="word">
								<code class="mono">{r.word}</code>
								{#if r.word === 'internal'}<span class="badge">Set by admins</span>{/if}
							</td>
							<td data-label="Tagged directly">
								<ul class="direct">
									{#each Object.entries(r.on) as [kind, n] (kind)}
										<li><span class="tabular num">{n}</span> <span>{n === 1 ? kindName(kind) : (KIND_PLURALS[kind] ?? `${kindName(kind)}s`)}</span></li>
									{:else}<li class="muted">–</li>{/each}
								</ul>
							</td>
							<td data-label="Matching devices" class="tabular num">
								{#if r.devices}<a href={tagHref(r.word)} aria-label="{plural(r.devices, 'device')} matching {r.word}">{r.devices}</a>{:else}–{/if}
							</td>
							<td data-label="Via relation">
								{#if r.vm}<a href={tagHref(`${r.word}::vm`)}>{plural(r.vm, 'VM host')}</a>{/if}
								{#if r.srv}<a href={tagHref(`${r.word}::srv`)}>{plural(r.srv, 'shared rack')}</a>{/if}
								{#if !r.vm && !r.srv}–{/if}
							</td>
							<td data-label="Projects" class="projects">
								{#if r.project}
									<div><span class="swatch" style="background: {COLORS[r.project.color]}"></span> <a href="/device-list/?project={r.project.id}">{r.project.project_name}</a> <span class="muted">(own)</span></div>
								{/if}
								{#each r.sharedBy as p (p.id)}
									<div><span class="swatch" style="background: {COLORS[p.color]}"></span> <a href="/device-list/?project={p.id}">{p.project_name}</a> <span class="muted">(shared)</span></div>
								{/each}
								{#if !r.project && !r.sharedBy.length}<span class="muted">–</span>{/if}
							</td>
							{#if admin}
								<td data-label="Actions">
									{#if renamable.some((tag) => tag.word === r.word)}
										<div class="row">
											<button type="button" class="small" aria-disabled={busy} onclick={(e) => start(r.word, 'rename', e.currentTarget)}>Rename</button>
											<button type="button" class="small" aria-disabled={busy} disabled={renamable.length < 2} onclick={(e) => start(r.word, 'merge', e.currentTarget)}>Merge into…</button>
										</div>
									{:else}–{/if}
								</td>
							{/if}
						</tr>
					{:else}
						<tr><td colspan={admin ? 6 : 5} class="muted empty">No tags match your search.</td></tr>
					{/each}
				</tbody>
			</table>
		</div>
	{:else if loaded}
		<p>No tags yet. Add a tag while editing a <a href="/device-list/">device</a>, a container in <a href="/">Buildings</a> or a <a href="/projects/">project</a>.</p>
	{/if}

	{#if admin && loaded}
		<!-- svelte-ignore a11y_no_noninteractive_element_interactions (Escape dismisses this inline editor.) -->
		<section class="card" aria-labelledby="rename-title" onkeydown={(e) => { if (e.key === 'Escape' && !busy) reset(true); }}>
			<h2 id="rename-title" tabindex="-1" bind:this={editorTitle}>
				{rename.from ? `${action === 'rename' ? 'Rename' : 'Merge'} “${rename.from}”` : 'Rename or merge a tag'}
			</h2>
			{#if rename.from}
				<p class="hint">{Object.entries(sourceRow?.on ?? {}).map(([kind, count]) => kindCount(kind, count)).join(', ')}</p>
				<form aria-labelledby="rename-title" onsubmit={(e) => { e.preventDefault(); void send(false); }}>
					{#if action === 'rename'}
						<label>New name <input id="tag-target" class="mono" spellcheck="false" autocapitalize="off" disabled={busy} bind:value={rename.to} oninput={() => { preview = null; error = ''; }} aria-describedby="tag-feedback" aria-invalid={!!error || (!!rename.to && !!targetError)} /></label>
					{:else}
						<label>Merge into <select id="tag-target" disabled={busy} bind:value={rename.to} onchange={() => { preview = null; error = ''; }} aria-describedby="tag-feedback" aria-invalid={!!error}>
							<option value="">Choose an existing tag</option>
							{#each renamable.filter((r) => r.word !== rename.from) as r (r.word)}<option value={r.word}>{r.word}</option>{/each}
						</select></label>
					{/if}
					<button type="submit" class="secondary" disabled={!!targetError} aria-disabled={busy} data-preview-button>Preview</button>
					<button type="button" aria-disabled={busy} onclick={() => { if (!busy) reset(true); }}>Cancel</button>
				</form>
				<p id="tag-feedback" role={error ? 'alert' : 'status'}>{error || targetError}</p>
				{#if preview}
					<div class="preview">
						<p><strong>{action === 'merge' ? `Merge “${preview.from}” into “${preview.to}”` : `Rename “${preview.from}” to “${preview.to}”`}</strong></p>
						{#if action === 'merge'}<p>This merge is permanent and can’t be undone.</p>{/if}
						<ul class="tabular">
							{#each Object.entries(preview.by_kind) as [kind, change] (kind)}
								<li>{kindCount(kind, change.renamed + change.merged)}: {[change.renamed && `${change.renamed} renamed`, change.merged && `${change.merged} merged`].filter(Boolean).join(', ')}</li>
							{/each}
						</ul>
						{#if action === 'merge'}
							<details open><summary>Affected items</summary>
								<ul>{#each preview.items as item (item.kind + item.item_id)}<li>{kindName(item.kind)} {item.name || `#${item.item_id}`}</li>{/each}</ul>
							</details>
						{/if}
						{#if preview.by_kind.project}<p class="hint">Devices owned by affected projects will match the updated shared tag.</p>{/if}
						<button type="button" class="primary" data-apply-tag aria-disabled={busy} onclick={() => send(true)}>{action === 'merge' ? 'Merge' : 'Rename'} {plural(preview.renamed + preview.merged, 'item')}</button>
					</div>
				{/if}
			{:else}
				<p class="hint">{renamable.length ? `${plural(renamable.length, 'free tag')}: rename or merge one from its row. Project identifiers, relation tags and internal are managed by the app.` : 'There are no free tags to rename or merge.'}</p>
			{/if}
		</section>
	{/if}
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
	.word, .projects {
		white-space: normal;
		overflow-wrap: anywhere;
		min-width: 9rem;
		max-width: 15rem;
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
	.card {
		margin-top: var(--space-5);
	}
	form {
		flex-wrap: wrap;
		align-items: flex-end;
	}
	form button.secondary {
		background: var(--surface);
		border-color: var(--border-strong);
		color: var(--text);
	}
	form select {
		max-width: min(60vw, 20rem);
	}
	th small { display: block; font-size: max(11px, 1em); text-transform: none; letter-spacing: normal; }
	td[data-label="Via relation"] a { display: block; }
	.highlighted > td { background: var(--surface-2); }
	.phone-sort { display: none; }
	@media (max-width: 45rem) {
		.controls { align-items: stretch; flex-direction: column; }
		.phone-sort { display: flex; }
	}
	.preview {
		margin-top: var(--space-3);
		overflow-wrap: anywhere;
	}
	.preview p {
		margin: 0 0 var(--space-2);
	}
	/* A result count, not a message: no callout box. */
	p.count { padding: 0; border: 0; background: none; color: var(--muted); }
</style>
