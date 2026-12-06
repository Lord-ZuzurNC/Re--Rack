<script lang="ts">
	// Building templates (DESIGN §15): a table of the saved ones, each exported as a .rrtmp
	// file, picked to apply or deleted (never the seeded default); a file imported as a new
	// template; a template applied to create a building. Saving one is the building editor's.
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { api, ApiError, getToken } from '#lib/api';
	import { autoDismiss } from '#lib/dismiss.svelte';
	import Icon from '#lib/Icon.svelte';
	import Bell from '#lib/Bell.svelte';
	import { loadBuildings } from '#lib/buildings.svelte';
	import { formatDate } from '#lib/dates';
	import { readTemplateFile, TEMPLATE_EXT, templateFile, type BuildingTemplate } from '#lib/templates';

	let templates = $state<BuildingTemplate[]>([]);
	let fromTemplate = $state({ id: null as number | null, name: '' });
	let error = $state('');
	autoDismiss(() => error, () => (error = ''));
	let newError = $state(''); // the modal's own, shown inside it
	let dialog: HTMLDialogElement;
	let nameInput = $state<HTMLInputElement>();
	let fileInput: HTMLInputElement;

	async function run(fn: () => Promise<void>, fail = (msg: string) => (error = msg)) {
		try {
			fail('');
			await fn();
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return goto('/login/');
			fail(String(err));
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
		run(
			async () => {
				const b = await api<{ id: number }>('POST', `building-templates/${fromTemplate.id}/apply`, body);
				dialog.close();
				await loadBuildings(); // the sidebar links it too
				await goto(`/building/?id=${b.id}`);
			},
			(msg) => (newError = msg)
		);
	};

	// A row's Use: opens the modal with it picked, which still asks the new building's name.
	function useTemplate(t: BuildingTemplate) {
		fromTemplate.id = t.id;
		dialog.showModal();
		nameInput?.focus();
	}

	const deleteTemplate = (t: BuildingTemplate) => {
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
		<section class="card wide" aria-label="Templates">
			<h2>Templates</h2>
			<p class="row">
				<button type="button" class="primary" data-new onclick={() => dialog.showModal()}><Icon name="plus" size={16} /> New building from a template</button>
				<button type="button" class="icon end" onclick={() => fileInput.click()} aria-label="Import a template file" title="Import a template file"><Icon name="upload" /></button>
				<input bind:this={fileInput} type="file" accept={TEMPLATE_EXT} onchange={importFile} hidden />
			</p>
			<div class="table-wrap"><table>
				<thead><tr><th>Name</th><th>Created</th><th>Created by</th><th></th></tr></thead>
				<tbody>
					{#each templates as t (t.id)}
						<tr data-template={t.name}>
							<td>{t.name}</td>
							<td class="tabular">{t.created_at.startsWith('0001') ? '—' : formatDate(t.created_at)}</td>
							<td>{#if t.seeded}<span class="badge">default</span>{:else}{t.created_by_name || '—'}{/if}</td>
							<td class="actions">
								<button class="icon" onclick={() => exportTemplate(t)} aria-label="Export {t.name}" title="Export"><Icon name="download" /></button>
								<button class="icon" onclick={() => useTemplate(t)} aria-label="Use {t.name}" title="Use"><Icon name="hand" /></button>
								{#if !t.seeded}<button class="danger icon" onclick={() => deleteTemplate(t)} aria-label="Delete {t.name}" title="Delete"><Icon name="trash" /></button>{/if}
							</td>
						</tr>
					{:else}
						<tr><td colspan="4" class="muted">No template yet.</td></tr>
					{/each}
				</tbody>
			</table></div>
			<p class="hint">A template is saved from a building, in its editor ("Save as template"), and exported as a <code>{TEMPLATE_EXT}</code> file to import elsewhere.</p>
		</section>
	</div>
	<dialog bind:this={dialog} aria-labelledby="from-template-title">
		<form onsubmit={applyTemplate} aria-label="New building from a template">
			<h2 id="from-template-title">New building from a template</h2>
			<label>
				Template
				<select required bind:value={fromTemplate.id}>
					<option value={null} disabled>pick a template</option>
					{#each templates as t (t.id)}<option value={t.id}>{t.name}</option>{/each}
				</select>
			</label>
			<label>Name <input required bind:this={nameInput} bind:value={fromTemplate.name} /></label>
			<p class="hint">Its racks and power-supplies are created <code>internal</code>, which only an admin may do.</p>
			{#if newError}<p role="alert">{newError}</p>{/if}
			<p class="row actions">
				<button>Use template</button>
				<button type="button" onclick={() => dialog.close()}>Cancel</button>
			</p>
		</form>
	</dialog>
	{#if error}<p role="alert">{error}</p>{/if}
</main>

<style>
	.table-wrap {
		margin-bottom: var(--space-4);
	}
	.wide {
		grid-column: 1 / -1; /* the table needs the whole row */
	}
	.end {
		margin-left: auto; /* import sits top-right, above the table */
	}
	.actions,
	.tabular {
		white-space: nowrap;
	}
</style>
