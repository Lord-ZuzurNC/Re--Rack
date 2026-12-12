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
	import Callout from '#lib/Callout.svelte';

	type Changes = { renamed: number; merged: number };
	type Preview = Changes & { from: string; to: string; by_kind: Record<string, Changes> };

	let uses = $state<TagUse[]>([]);
	let matches = $state<TagUse[]>([]);
	let projects = $state<Project[]>([]);
	let admin = $state(false);
	let error = $state('');
	let loaded = $state(false);
	let search = $state('');
	let sort = $state('tag');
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
	const currentPreview = $derived(preview?.from === rename.from && preview.to === rename.to.trim() ? preview : null);

	const tagLoad = task(() => api<{ uses: TagUse[]; matches: TagUse[] }>('GET', 'tags?matches=1'), (value) => { uses = value.uses; matches = value.matches; loaded = true; });
	const projectLoad = task(() => api<Project[]>('GET', 'projects'), (value) => { projects = value; });
	const accessLoad = task(() => api<{ global_role: string }>('GET', 'me'), (value) => { admin = value.global_role === 'admin'; });
	const load = () => Promise.allSettled([tagLoad.run(), projectLoad.run(), accessLoad.run()]);
	onMount(() => {
		search = page.url.searchParams.get('q') ?? '';
		void load();
	});

	async function send(apply: boolean) {
		const { from, to } = { from: rename.from, to: rename.to.trim() };
		busy = true;
		preview = null;
		error = '';
		try {
			const result = await api<Preview>('POST', 'tags/rename', { from, to, apply });
			if (!apply) return void (preview = result);
			say(`“${from}” is now “${to}” on ${plural(result.renamed + result.merged, 'item')}.`);
			rename = { from: '', to: '' };
			await tick();
			document.querySelector<HTMLButtonElement>('[data-preview-button]')?.focus();
			await load();
		} catch (err) {
			error = errorText(err);
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>Tags - Re::Rack</title></svelte:head>

<main>
	<Load task={tagLoad} label="Tags" />
	<Load task={projectLoad} label="Project names" />
	<Load task={accessLoad} label="Tag permissions" />
	<header class="page-title"><h1>Tags</h1><Bell inline /></header>
	<p class="hint">A project’s own tag identifies it. Shared tags describe projects, devices and containers. Devices match their own tags and their project’s tags. Container tags describe the container itself.</p>
	<p class="hint"><code class="mono">internal</code> marks devices without a project and is set by admins. Approved requests tag shared racks and VM hosts for the project using them.</p>

	{#if loaded}
		<div class="row controls">
			<label>Search tags <input type="search" bind:value={search} /></label>
			<label>Sort by
				<select bind:value={sort}>
					<option value="tag">Tag name</option>
					<option value="devices">Most matching devices</option>
				</select>
			</label>
		</div>
		<!-- svelte-ignore a11y_no_noninteractive_tabindex (keyboard access to the horizontal scroll region) -->
		<div class="table-wrap" role="region" aria-labelledby="tag-inventory" tabindex="0">
			<table class="stack">
				<caption id="tag-inventory">Tag inventory</caption>
				<thead>
					<tr>
						<th scope="col" aria-sort={sort === 'tag' ? 'ascending' : undefined}>Tag</th>
						<th scope="col">Tagged directly</th>
						<th scope="col" class="num" aria-sort={sort === 'devices' ? 'descending' : undefined}>Matching devices</th>
						<th scope="col" class="num">VM hosts</th>
						<th scope="col" class="num">Shared racks</th>
						<th scope="col">Projects</th>
					</tr>
				</thead>
				<tbody>
					{#each shown as r (r.word)}
						<tr data-tag={r.word}>
							<td data-label="Tag" class="word">
								<a href={tagHref(r.word)}><code class="mono">{r.word}</code></a>
								{#if r.word === 'internal'}<span class="badge">Admin only</span>{/if}
							</td>
							<td data-label="Tagged directly">
								<ul class="direct">
									{#each Object.entries(r.on) as [kind, n] (kind)}
										<li><span class="tabular num">{n}</span> <span>{n === 1 ? kindName(kind) : (KIND_PLURALS[kind] ?? `${kindName(kind)}s`)}</span></li>
									{:else}<li class="muted">–</li>{/each}
								</ul>
							</td>
							<td data-label="Matching devices" class="tabular num">
								<a href={tagHref(r.word)} aria-label="{plural(r.devices, 'device')} matching {r.word}">{r.devices}</a>
							</td>
							<td data-label="VM hosts" class="tabular num">
								{#if r.vm}<a href={tagHref(`${r.word}::vm`)} aria-label="{plural(r.vm, 'VM host')} for {r.word}">{r.vm}</a>{:else}0{/if}
							</td>
							<td data-label="Shared racks" class="tabular num">
								{#if r.srv}<a href={tagHref(`${r.word}::srv`)} aria-label="{plural(r.srv, 'shared rack')} for {r.word}">{r.srv}</a>{:else}0{/if}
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
						</tr>
					{:else}
						<tr><td colspan="6" class="muted empty">{rows.length ? 'No tags match your search.' : 'No tags yet. Add a tag while editing a device, container or project.'}</td></tr>
					{/each}
				</tbody>
			</table>
		</div>
		<p class="hint">Matching devices includes direct, project and relation matches. The device list can also show the racks that hold matching devices.</p>
	{:else if !error}
		<div role="status" class="muted">Loading tags…</div>
	{/if}

	{#if admin && renamable.length}
		<section class="card" aria-labelledby="rename-title">
			<h2 id="rename-title">Rename or merge a tag</h2>
			<p class="hint">Choose a tag and preview the changes by kind. Items that already carry the new name keep one copy.</p>
			<form aria-label="Rename or merge a tag" onsubmit={(e) => { e.preventDefault(); send(false); }}>
				<label>
					Tag
					<select required bind:value={rename.from} disabled={busy} onchange={() => (preview = null)}>
						<option value="" disabled>Pick a tag</option>
						{#each renamable as r (r.word)}<option value={r.word}>{r.word}</option>{/each}
					</select>
				</label>
				<label>New name <input class="mono" required spellcheck="false" autocapitalize="off" disabled={busy} bind:value={rename.to} oninput={() => (preview = null)} /></label>
				<button type="submit" data-preview-button class="secondary" aria-disabled={busy}>Preview</button>
			</form>
			{#if currentPreview}
				<div class="preview">
					<div role="status">
						<p><code class="mono">{currentPreview.from}</code> → <code class="mono">{currentPreview.to}</code></p>
						<ul class="tabular">
							{#each Object.entries(currentPreview.by_kind) as [kind, change] (kind)}
								<li>{kindCount(kind, change.renamed + change.merged)}: {change.renamed} renamed, {change.merged} merged</li>
							{/each}
						</ul>
						{#if currentPreview.by_kind.project}
							<p class="hint">Devices owned by affected projects will match the updated shared tag.</p>
						{/if}
					</div>
					<p class="row">
						<button type="button" class="primary" aria-disabled={busy} onclick={() => send(true)}>Apply to {plural(currentPreview.renamed + currentPreview.merged, 'item')}</button>
						<button type="button" onclick={() => (preview = null)}>Cancel</button>
					</p>
				</div>
			{/if}
		</section>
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
	.preview {
		margin-top: var(--space-3);
		overflow-wrap: anywhere;
	}
	.preview p {
		margin: 0 0 var(--space-2);
	}
</style>
