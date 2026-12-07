<script lang="ts">
	// Tags (SPEC §4, §12): every project's tag, even unused, and every tag on any item, by
	// word: what carries the word itself, per kind; how many servers carry `<word>::vm` and
	// racks `<word>::srv`; the project whose tag the word is, if any. A word on objects links
	// to them in the device list. An admin renames a free tag everywhere, or merges it into
	// another, after a preview of what it changes.
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { api, ApiError, getToken } from '#lib/api';
	import { autoDismiss } from '#lib/dismiss.svelte';
	import { tagRows, type Project, type TagRow, type TagUse } from '#lib/ownership';
	import { COLORS, OBJ_PATHS } from '#lib/scope';

	let rows = $state<TagRow[]>([]);
	let admin = $state(false);
	let error = $state('');
	let saved = $state('');
	autoDismiss(() => error, () => (error = ''));
	autoDismiss(() => saved, () => (saved = ''));

	const OBJECTS = [...Object.keys(OBJ_PATHS), 'rack'];
	const PLURAL: Record<string, string> = { equipment: 'equipment', 'non-rack-equipment': 'non-rack equipment', 'power-supply': 'power supplies' };
	const kindCount = (kind: string, n: number) => `${n} ${n === 1 ? kind.replace(/-/g, ' ') : (PLURAL[kind] ?? `${kind.replace(/-/g, ' ')}s`)}`;
	const onObjects = (r: TagRow) => OBJECTS.some((k) => r.on[k]);
	// A free word: no project's own tag, not the admin's `internal`, carried by something.
	const renamable = $derived(rows.filter((r) => !r.project && r.word !== 'internal' && Object.keys(r.on).length));

	async function load() {
		const [uses, projects, me] = await Promise.all([
			api<TagUse[]>('GET', 'tags'),
			api<Project[]>('GET', 'projects'),
			api<{ global_role: string }>('GET', 'me')
		]);
		rows = tagRows(uses, projects);
		admin = me.global_role === 'admin';
	}

	onMount(() => {
		if (!getToken()) return void goto('/login/');
		load().catch((err) => {
			if (err instanceof ApiError && err.status === 401) return void goto('/login/');
			error = String(err);
		});
	});

	// Rename or merge: Preview asks the server what it would do, Apply does it.
	let rename = $state({ from: '', to: '' });
	let preview = $state<{ renamed: number; merged: number } | null>(null);
	let busy = $state(false);
	$effect(() => {
		void rename.from, rename.to;
		preview = null; // a changed field needs a new preview
	});
	async function send(apply: boolean) {
		busy = true;
		error = '';
		try {
			const r = await api<{ renamed: number; merged: number }>('POST', 'tags/rename', { from: rename.from, to: rename.to.trim(), apply });
			if (!apply) return void (preview = r);
			saved = `“${rename.from}” is now “${rename.to.trim()}” on ${r.renamed + r.merged} ${r.renamed + r.merged === 1 ? 'item' : 'items'}.`;
			rename = { from: '', to: '' };
			await load();
		} catch (err) {
			error = err instanceof ApiError ? err.message.replace(/^[a-z ]+: /, '') : String(err);
		} finally {
			busy = false;
		}
	}
	const onPreview = (e: SubmitEvent) => {
		e.preventDefault();
		send(false);
	};
</script>

<svelte:head><title>Tags - Re::Rack</title></svelte:head>

<main>
	<h1>Tags</h1>
	<div class="table-wrap"><table>
		<thead>
			<tr><th>Tag</th><th>On</th><th><code>::vm</code></th><th><code>::srv</code></th><th>Project</th></tr>
		</thead>
		<tbody>
			{#each rows as r (r.word)}
				<tr data-tag={r.word}>
					<td>{#if onObjects(r)}<a href="/device-list/?tag={encodeURIComponent(r.word)}"><code>{r.word}</code></a>{:else}<code>{r.word}</code>{/if}</td>
					<td>{#each Object.entries(r.on) as [kind, n], i (kind)}{i ? ' · ' : ''}<span class="tabular">{kindCount(kind, n)}</span>{:else}<span class="muted">–</span>{/each}</td>
					<td class="tabular">{r.vm}</td>
					<td class="tabular">{r.srv}</td>
					<td>{#if r.project}<span class="swatch" style="background: {COLORS[r.project.color]}" title={r.project.color}></span> {r.project.project_name}{:else}<span class="muted">–</span>{/if}</td>
				</tr>
			{:else}
				<tr><td colspan="5" class="muted">No project and no tag on anything yet.</td></tr>
			{/each}
		</tbody>
	</table></div>
	<p class="hint">A project's own tag changes with the project, on Projects. <code>::vm</code> and <code>::srv</code> tags are written by approving a request.</p>

	{#if admin && renamable.length}
		<section class="card" aria-labelledby="rename-title">
			<h2 id="rename-title">Rename or merge a tag</h2>
			<p class="hint">Renaming onto a tag already in use merges the two: an item carrying both keeps one.</p>
			<form onsubmit={onPreview} aria-label="Rename or merge a tag">
				<label>
					Tag
					<select required bind:value={rename.from}>
						<option value="" disabled>pick a tag</option>
						{#each renamable as r (r.word)}<option value={r.word}>{r.word}</option>{/each}
					</select>
				</label>
				<label>New name <input class="mono" required spellcheck="false" autocapitalize="off" bind:value={rename.to} /></label>
				<button type="submit" class="secondary" disabled={busy}>Preview</button>
			</form>
			{#if preview}
				<div class="preview" role="status">
					<p>
						{#if preview.renamed}“{rename.from}” becomes “{rename.to.trim()}” on {preview.renamed} {preview.renamed === 1 ? 'item' : 'items'}.{/if}
						{#if preview.merged}{preview.merged} {preview.merged === 1 ? 'item already carries' : 'items already carry'} “{rename.to.trim()}”: {preview.merged === 1 ? 'it loses' : 'they lose'} “{rename.from}”.{/if}
					</p>
					<p class="row">
						<button type="button" class="primary" disabled={busy} onclick={() => send(true)}>{preview.merged && !preview.renamed ? 'Merge' : 'Rename'} on {preview.renamed + preview.merged} {preview.renamed + preview.merged === 1 ? 'item' : 'items'}</button>
						<button type="button" onclick={() => (preview = null)}>Cancel</button>
					</p>
				</div>
			{/if}
		</section>
	{/if}
	{#if saved}<p role="status">{saved}</p>{/if}
	{#if error}<p role="alert">{error}</p>{/if}
</main>

<style>
	/* The column title's uppercase would read ::VM, not the tag's own ::vm. */
	th code {
		text-transform: none;
	}
	.card {
		margin-top: var(--space-5);
	}
	form {
		flex-wrap: wrap;
		align-items: flex-end;
	}
	/* Preview asks, it changes nothing: not the form's primary face. */
	form button.secondary {
		background: var(--surface);
		border-color: var(--border-strong);
		color: var(--text);
	}
	.preview {
		margin-top: var(--space-3);
	}
	.preview p {
		margin: 0 0 var(--space-2);
	}
</style>
