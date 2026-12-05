<script lang="ts">
	// Building templates (DESIGN §15): the saved ones, each exported as a .rrtmp file or
	// deleted (never the seeded default); a file imported as a new template; a template
	// applied to create a building. Saving one is the building editor's.
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { api, ApiError, getToken } from '#lib/api';
	import Bell from '#lib/Bell.svelte';
	import { loadBuildings } from '#lib/buildings.svelte';
	import { readTemplateFile, TEMPLATE_EXT, templateFile, type BuildingTemplate } from '#lib/templates';

	let templates = $state<BuildingTemplate[]>([]);
	let fromTemplate = $state({ id: null as number | null, name: '' });
	let error = $state('');

	async function run(fn: () => Promise<void>) {
		try {
			error = '';
			await fn();
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return goto('/login/');
			error = String(err);
		}
	}

	onMount(() => {
		if (!getToken()) return void goto('/login/');
		run(async () => {
			templates = await api('GET', 'building-templates');
		});
	});

	// Creates a whole building from a template, then opens it.
	const applyTemplate = (e: SubmitEvent) => {
		e.preventDefault();
		const body = { name: fromTemplate.name };
		run(async () => {
			const b = await api<{ id: number }>('POST', `building-templates/${fromTemplate.id}/apply`, body);
			await loadBuildings(); // the sidebar links it too
			await goto(`/building/?id=${b.id}`);
		});
	};

	const deleteTemplate = (t: BuildingTemplate) => {
		if (!confirm(`Delete template ${t.name}? Buildings made from it stay.`)) return;
		run(async () => {
			await api('DELETE', `building-templates/${t.id}`);
			templates = templates.filter((x) => x.id !== t.id);
			if (fromTemplate.id === t.id) fromTemplate.id = null;
		});
	};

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
			templates.push(await api('POST', 'building-templates', readTemplateFile(await file.text())));
		});
	}
</script>

<svelte:head><title>Building templates - Re::Rack</title></svelte:head>

<main>
	<Bell />
	<h1>Building templates</h1>
	<div class="grid">
		<section class="card" aria-label="Templates">
			<h2>Templates</h2>
			<ul class="list">
				{#each templates as t (t.id)}
					<li data-template={t.name}>
						{t.name}
						{#if t.seeded}<span class="badge">default</span>{/if}
						<button class="small" onclick={() => exportTemplate(t)}>Export</button>
						{#if !t.seeded}<button class="danger small" onclick={() => deleteTemplate(t)}>Delete template</button>{/if}
					</li>
				{:else}
					<li class="muted">No template yet.</li>
				{/each}
			</ul>
			<label>Import a template file <input type="file" accept={TEMPLATE_EXT} onchange={importFile} /></label>
			<p class="hint">A template is saved from a building, in its editor ("Save as template"), and exported as a <code>{TEMPLATE_EXT}</code> file to import elsewhere.</p>
		</section>
		<section class="card" aria-label="New building from a template">
			<h2>New building from a template</h2>
			<form onsubmit={applyTemplate}>
				<label>
					Template
					<select required bind:value={fromTemplate.id}>
						<option value={null} disabled>pick a template</option>
						{#each templates as t (t.id)}<option value={t.id}>{t.name}</option>{/each}
					</select>
				</label>
				<label>Name <input required bind:value={fromTemplate.name} /></label>
				<button>Use template</button>
				<p class="hint">Its racks and power-supplies are created <code>internal</code>, which only an admin may do.</p>
			</form>
		</section>
	</div>
	{#if error}<p role="alert">{error}</p>{/if}
</main>

<style>
	.list {
		margin-bottom: var(--space-4);
	}
</style>
