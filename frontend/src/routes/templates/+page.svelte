<script lang="ts">
	// Building templates (SPEC §15), a library: each saved one exported as a .rrtmp file or
	// deleted (never the seeded default), a file imported as a new one. Using one is home's
	// New building form, opened with it picked; saving one is the building editor's.
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { api, ApiError, getToken } from '#lib/api';
	import Icon from '#lib/Icon.svelte';
	import Bell from '#lib/Bell.svelte';
	import { formatDate } from '#lib/dates';
	import { contentsText, readTemplateFile, TEMPLATE_EXT, templateFile, type BuildingTemplate } from '#lib/templates';
	import TemplateThumb from '#lib/TemplateThumb.svelte';
	import { errorText } from '#lib/text';
	import Callout from '#lib/Callout.svelte';
	import { ask, say } from '#lib/notice.svelte';
	import { canWriteTemplates, type Me } from '#lib/roles';

	let templates = $state<BuildingTemplate[]>([]);
	let me = $state<Me>();
	const writable = $derived(me && canWriteTemplates(me.global_role));
	let error = $state('');
	let loaded = $state(false); // the first load came back: an empty list is truly empty
	let fileInput = $state<HTMLInputElement>();

	async function run(fn: () => Promise<void>) {
		try {
			error = '';
			await fn();
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return goto('/login/');
			error = errorText(err);
		}
	}

	onMount(() => {
		if (!getToken()) return void goto('/login/');
		run(async () => {
			[templates, me] = await Promise.all([
				api<BuildingTemplate[]>('GET', 'building-templates'),
				api<Me>('GET', 'me')
			]);
			loaded = true;
		});
	});

	async function deleteTemplate(t: BuildingTemplate) {
		if (!(await ask(`Delete template ${t.name}?`, 'Buildings already made from it keep their plan.'))) return;
		run(async () => {
			await api('DELETE', `building-templates/${t.id}`);
			templates = templates.filter((x) => x.id !== t.id);
			say(`Template ${t.name} deleted.`);
		});
	}

	// The template as already loaded, saved to disk: no server round-trip.
	function exportTemplate(t: BuildingTemplate) {
		const a = document.createElement('a');
		a.href = URL.createObjectURL(new Blob([templateFile(t)], { type: 'application/json' }));
		a.download = t.name + TEMPLATE_EXT;
		a.click();
		setTimeout(() => URL.revokeObjectURL(a.href));
	}

	// A file is only checked for its two keys here; the server refuses the rest (a taken
	// name, a malformed layout) and that refusal is the alert.
	function importFile(e: Event) {
		const input = e.currentTarget as HTMLInputElement;
		const file = input.files?.[0];
		input.value = ''; // the same file can be picked again
		if (!file) return;
		run(async () => {
			const t = await api<BuildingTemplate>('POST', 'building-templates', readTemplateFile(await file.text()));
			templates.push(t);
			say(`Template ${t.name} imported.`);
		});
	}
</script>

<svelte:head><title>Building templates - Re::Rack</title></svelte:head>

<main>
	<Bell />
	<h1>Building templates</h1>
	<div class="grid">
		<section class="card wide" aria-label="Templates">
			<h2>Templates</h2>
			{#if writable}<p class="row">
				<button type="button" onclick={() => fileInput?.click()}><Icon name="upload" size={16} /> Import a template file…</button>
				<input bind:this={fileInput} type="file" accept="{TEMPLATE_EXT},.json,application/json" onchange={importFile} hidden />
			</p>{/if}
			<div class="table-wrap"><table>
				<thead><tr><th>Plan</th><th>Name</th><th>Contents</th><th>Created</th><th>Created by</th><th></th></tr></thead>
				<tbody>
					{#each templates as t (t.id)}
						<tr data-template={t.name}>
							<td><TemplateThumb layout={t.layout} label="Plan of {t.name}" /></td>
							<td>{t.name}</td>
							<td data-contents>{contentsText(t.layout)}</td>
							<td class="tabular">{t.created_at.startsWith('0001') ? '—' : formatDate(t.created_at)}</td>
							<td>{#if t.seeded}<span class="badge">default</span>{:else}{t.created_by_name || '—'}{/if}</td>
							<td class="actions">
								<button class="icon" onclick={() => exportTemplate(t)} aria-label="Export {t.name}" title="Export"><Icon name="download" /></button>
								{#if me?.global_role === 'admin'}<a class="button small" href="/?new={t.id}" aria-label="New building from {t.name}">Use</a>{/if}
								{#if writable && !t.seeded}<button class="danger icon" onclick={() => deleteTemplate(t)} aria-label="Delete {t.name}" title="Delete"><Icon name="trash" /></button>{/if}
							</td>
						</tr>
					{:else}
						<tr><td colspan="6" class="muted">{loaded ? 'No template yet.' : 'Loading…'}</td></tr>
					{/each}
				</tbody>
			</table></div>
			<p class="hint">A template is saved from a building, in its editor ("Save as template"), and exported as a <code>{TEMPLATE_EXT}</code> file to import elsewhere.</p>
		</section>
	</div>
	<Callout bind:text={error} />
</main>

<style>
	.table-wrap {
		margin-bottom: var(--space-4);
	}
	.wide {
		grid-column: 1 / -1; /* the table needs the whole row */
	}
	.actions,
	.tabular {
		white-space: nowrap;
	}
</style>
