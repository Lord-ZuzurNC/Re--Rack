<script lang="ts">
	import { focusAfterRemove, restoreFocus } from '#lib/focus';
	import Load from '#lib/Load.svelte';
	import { loadTask } from '#lib/load.svelte';
	const task = <T,>(get: () => Promise<T>, apply: (data: T) => void) => loadTask(get, apply, () => { void goto('/login/'); });
	// Building templates (SPEC §15), a library: each saved one exported as a .rrtmp file or
	// deleted (never the seeded default), a file imported as a new one. Using one is home's
	// New building form, opened with it picked; saving one is the building editor's.
	import { onMount, tick } from 'svelte';
	import { goto } from '$app/navigation';
	import { api, ApiError } from '#lib/api';
	import Icon from '#lib/Icon.svelte';
	import Bell from '#lib/Bell.svelte';
	import { formatDate } from '#lib/dates';
	import { contentsText, nextTemplateName, readTemplateFile, TEMPLATE_EXT, templateFile, type BuildingTemplate } from '#lib/templates';
	import TemplateThumb from '#lib/TemplateThumb.svelte';
	import { errorText } from '#lib/text';
	import Callout from '#lib/Callout.svelte';
	import { ask, say } from '#lib/notice.svelte';
	import { canWriteTemplates, type Me } from '#lib/roles';

	let templates = $state<BuildingTemplate[]>([]);
	let me = $state<Me>();
	const writable = $derived(me && canWriteTemplates(me.global_role));
	let error = $state('');
	const loading = $derived(templateLoad.loading);
	let loaded = $state(false); // the first load came back: an empty list is truly empty
	let fileInput = $state<HTMLInputElement>();
	let nameInput: HTMLInputElement;
	let dialog: HTMLDialogElement;
	type Draft =
		| { action: 'Import'; layout: unknown }
		| { action: 'Rename' | 'Duplicate'; template: BuildingTemplate };
	let draft = $state<Draft>();
	let name = $state('');
	let formError = $state('');
	let conflictName = $state('');
	let busy = $state(false);
	const nameTaken = $derived(name.trim() !== '' && (name.trim() === conflictName
		|| templates.some((t) => t.name === name.trim() && (draft?.action !== 'Rename' || t.id !== draft.template.id))));
	const draftTitle = $derived(!draft ? '' : draft.action === 'Import' ? 'Import with another name' : `${draft.action} ${draft.template.name}`);

	const suggestion = (base: string) => nextTemplateName(base.trim(), templates.map((t) => t.name));
	const nameConflict = (err: unknown) =>
		err instanceof ApiError && err.status === 409 && err.message === 'conflict: this already exists: reload the page to see it';
	const importError = (err: unknown) =>
		err instanceof ApiError && err.status === 400
			? 'The layout could not be read. Export the template again and retry with the new file.'
			: errorText(err);

	async function run(fn: () => Promise<void>) {
		try {
			error = '';
			await fn();
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return goto('/login/');
			error = errorText(err);
		}
	}

	const templateLoad = task(() => api<BuildingTemplate[]>('GET', 'building-templates'), (value) => { templates = value; loaded = true; });
	const accountLoad = task(() => api<Me>('GET', 'me'), (value) => { me = value; });
	onMount(() => { void Promise.allSettled([templateLoad.run(), accountLoad.run()]); });

	async function deleteTemplate(t: BuildingTemplate, button: HTMLButtonElement) {
		if (busy) return;
		const actions = Array.from(document.querySelectorAll<HTMLButtonElement>('[data-delete-template]'));
		if (!(await ask(`Delete template ${t.name}?`, 'Buildings already made from it keep their plan.'))) return;
		run(async () => {
			await api('DELETE', `building-templates/${t.id}`);
			templates = templates.filter((x) => x.id !== t.id);
			await tick();
			focusAfterRemove(actions, button, document.getElementById('templates-title'));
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

	let draftOpener: HTMLElement | null = null;
	function openDraft(next: Draft, proposed: string, message = '') {
		draftOpener = document.activeElement instanceof HTMLElement && document.activeElement !== document.body ? document.activeElement : null;
		draft = next;
		name = proposed;
		formError = message;
		conflictName = '';
		dialog.showModal();
		nameInput.select();
	}
	function openTemplateAction(action: 'Rename' | 'Duplicate', template: BuildingTemplate) {
		openDraft({ action, template }, action === 'Rename' ? template.name : suggestion(template.name));
	}

	async function saveDraft(e: SubmitEvent) {
		e.preventDefault();
		if (!draft || busy || nameTaken || !name.trim()) return;
		const pending = draft;
		const proposed = name.trim();
		const renaming = pending.action === 'Rename';
		const path = renaming ? `building-templates/${pending.template.id}` : 'building-templates';
		const layout = pending.action === 'Import' ? pending.layout : pending.template.layout;
		busy = true;
		formError = '';
		try {
			const t = await api<BuildingTemplate>(renaming ? 'PUT' : 'POST', path, { name: proposed, layout });
			templates = renaming ? templates.map((x) => x.id === t.id ? t : x) : [...templates, t];
			dialog.close();
			const done = { Import: 'imported', Rename: 'renamed', Duplicate: 'created' };
			say(`Template ${t.name} ${done[pending.action]}.`);
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return goto('/login/');
			if (nameConflict(err)) {
				conflictName = proposed;
				nameInput.focus();
				nameInput.select();
			} else {
				formError = pending.action === 'Import' ? importError(err) : errorText(err);
			}
		} finally {
			busy = false;
		}
	}

	function importFile(e: Event) {
		const input = e.currentTarget as HTMLInputElement;
		const file = input.files?.[0];
		input.value = ''; // the same file can be picked again
		if (!file || busy) return;
		busy = true;
		run(async () => {
			const text = await file.text().catch(() => {
				throw new Error('This file could not be opened. Choose a readable .rrtmp or .json template export.');
			});
			const content = readTemplateFile(text);
			const resolveClash = () => openDraft(
				{ action: 'Import', layout: content.layout }, suggestion(content.name),
				`“${content.name}” is already in use. Choose a name for the imported copy.`
			);
			if (templates.some((t) => t.name === content.name)) {
				resolveClash();
				return;
			}
			try {
				const t = await api<BuildingTemplate>('POST', 'building-templates', content);
				templates.push(t);
				say(`Template ${t.name} imported.`);
			} catch (err) {
				if (nameConflict(err)) resolveClash();
				else if (err instanceof ApiError && err.status === 400) throw new Error(importError(err));
				else throw err;
			}
		}).finally(() => (busy = false));
	}

</script>

<svelte:head><title>Building templates - Re::Rack</title></svelte:head>

<main>
	<Bell />
	<h1 id="templates-title" tabindex="-1">Building templates</h1>
	<div class="grid">
		<div class="card wide">
			{#if writable}<p class="row">
				<button type="button" aria-disabled={busy} onclick={() => { if (!busy) fileInput?.click(); }}><Icon name="upload" size={16} /> Import a template file…</button>
				<input bind:this={fileInput} type="file" accept="{TEMPLATE_EXT},.json,application/json" onchange={importFile} hidden />
			</p>{/if}
			<div class="sr-only" role="status">{loading ? 'Loading templates…' : !loaded || templates.length ? '' : 'No template yet.'}</div>
			<!-- svelte-ignore a11y_no_noninteractive_tabindex (Keyboard scrolling.) -->
			<div class="table-wrap" role="region" aria-labelledby="templates-title" tabindex="0" aria-busy={loading}>
			<Load task={templateLoad} label="Templates" />
			<Load task={accountLoad} label="Template permissions" />
			<!-- svelte-ignore a11y_no_redundant_roles (The explicit roles preserve table semantics when cells stack on phones.) -->
			<table class="stack" aria-labelledby="templates-title" role="table">
				<thead>
					<tr>
						<th scope="col">Plan</th>
						<th scope="col">Name</th>
						<th scope="col">Contents</th>
						<th scope="col">Created</th>
						<th scope="col">Created by</th>
						<th scope="col">Actions</th>
					</tr>
				</thead>
				<!-- svelte-ignore a11y_no_redundant_roles (Stacked table on phones.) -->
				<tbody role="rowgroup">
					{#each templates as t (t.id)}
						<!-- svelte-ignore a11y_no_redundant_roles (Stacked table on phones.) -->
						<tr data-template={t.name} role="row">
							<td data-label="Plan" role="cell"><TemplateThumb layout={t.layout} label="Plan of {t.name}" /></td>
							<th class="name" scope="row" role="rowheader">{t.name}</th>
							<td data-label="Contents" class="tabular" role="cell" data-contents>{contentsText(t.layout)}</td>
							<td data-label="Created" class="tabular" role="cell">{t.created_at.startsWith('0001') ? '—' : formatDate(t.created_at)}</td>
							<td data-label="Created by" role="cell">{#if t.seeded}<span class="badge">default</span>{:else}{t.created_by_name || '—'}{/if}</td>
							<td data-label="Actions" role="cell">
								<div class="row actions">
									<button class="icon" onclick={() => exportTemplate(t)} aria-label="Export {t.name} as a {TEMPLATE_EXT} file" title="Export {TEMPLATE_EXT} file"><Icon name="download" /></button>
									{#if me?.global_role === 'admin'}<a class="button small" href="/?new={t.id}" aria-label="Use {t.name} to create a building">Use</a>{/if}
									{#if writable}
										<button type="button" class="small" aria-disabled={busy} onclick={() => { if (!busy) openTemplateAction('Rename', t); }} aria-label="Rename {t.name}">Rename</button>
										<button type="button" class="small" aria-disabled={busy} onclick={() => { if (!busy) openTemplateAction('Duplicate', t); }} aria-label="Duplicate {t.name}">Duplicate</button>
										{#if !t.seeded}<button class="danger icon" data-delete-template aria-disabled={busy} onclick={(e) => deleteTemplate(t, e.currentTarget)} aria-label="Delete {t.name}" title="Delete"><Icon name="trash" /></button>{/if}
									{/if}
								</div>
							</td>
						</tr>
					{:else}
						<!-- svelte-ignore a11y_no_redundant_roles (Stacked table on phones.) -->
						<tr role="row"><td colspan="6" role="cell" class="muted">{loaded ? 'No template yet.' : loading ? 'Loading…' : 'Could not load templates.'}</td></tr>
					{/each}
				</tbody>
			</table>
			</div>
			<p class="hint">A template is saved from a building, in its editor ("Save as template"), and exported as a <code>{TEMPLATE_EXT}</code> file to import elsewhere.</p>
		</div>
	</div>
	<dialog bind:this={dialog} aria-labelledby="template-action-title" onclose={() => restoreFocus(draftOpener, document.getElementById('templates-title'))} oncancel={(e) => { if (busy) e.preventDefault(); }}>
		<form onsubmit={saveDraft} aria-labelledby="template-action-title">
			<h2 id="template-action-title">{draftTitle}</h2>
			<label>Name <input required bind:this={nameInput} bind:value={name} aria-invalid={nameTaken} aria-describedby={nameTaken || formError ? 'template-name-error' : undefined} /></label>
			{#if nameTaken || formError}
				<p id="template-name-error" role="alert">{nameTaken ? 'This name is already in use. Choose another name.' : formError}</p>
			{/if}
			<p class="row actions">
				<button aria-disabled={busy || nameTaken || !name.trim()}>{busy ? 'Saving…' : draft?.action}</button>
				<button type="button" aria-disabled={busy} onclick={() => { if (!busy) dialog.close(); }}>Cancel</button>
			</p>
		</form>
	</dialog>
	<Callout bind:text={error} />
</main>

<style>
	.wide {
		grid-column: 1 / -1;
		min-width: 0;
	}
	table {
		margin-bottom: var(--space-4);
		overflow: visible;
	}
	tbody :is(th, td) {
		overflow-wrap: anywhere;
	}
	.name {
		background: none;
		color: var(--text);
		font-size: inherit;
		letter-spacing: normal;
		text-transform: none;
		white-space: normal;
	}
	tbody tr:last-child .name {
		border-bottom: none;
	}

	td[data-contents] { white-space: normal; }
</style>
