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
	import Bell from '#lib/Bell.svelte';
	import { formatDate } from '#lib/dates';
	import { contentsText, nameFull, nextTemplateName, readTemplateFile, TEMPLATE_EXT, TEMPLATE_KEEPS, TEMPLATE_NAME_MAX, templateFile, templatesIntro, type BuildingTemplate } from '#lib/templates';
	import { sidebar } from '#lib/buildings.svelte';
	import TemplateThumb from '#lib/TemplateThumb.svelte';
	import { errorText } from '#lib/text';
	import Callout from '#lib/Callout.svelte';
	import { ask, dismissForm, say } from '#lib/notice.svelte';
	import { canWriteTemplates, type Me } from '#lib/roles';

	let templates = $state<BuildingTemplate[]>([]);
	let me = $state<Me>();
	const writable = $derived(me && canWriteTemplates(me.global_role));
	let error = $state('');
	let loaded = $state(false); // the first load came back: an empty list is truly empty
	let search = $state('');
	let order = $state<'name' | 'recent'>('name');
	let renaming = $state<number | null>(null);
	let renameName = $state('');
	let renameError = $state('');
	let sourceBuilding = $state<number | null>(null); // the building whose editor saves a template
	const visible = $derived(templates.filter((t) => t.name.toLowerCase().includes(search.trim().toLowerCase())).sort(
		(a, b) => order === 'recent' ? b.created_at.localeCompare(a.created_at) || a.name.localeCompare(b.name) : a.name.localeCompare(b.name)
	));
	let fileInput = $state<HTMLInputElement>();
	let nameInput: HTMLInputElement;
	let dialog: HTMLDialogElement;
	type Draft =
		| { action: 'Import'; layout: unknown; file: string }
		| { action: 'Duplicate'; template: BuildingTemplate };
	let draft = $state<Draft>();
	let name = $state('');
	let formError = $state('');
	let conflictName = $state('');
	let busy = $state(false);
	const nameTaken = $derived(name.trim() !== '' && (name.trim() === conflictName
		|| templates.some((t) => t.name === name.trim())));
	const draftTitle = $derived(!draft ? '' : draft.action === 'Import' ? 'Import with another name' : `${draft.action} ${draft.template.name}`);

	const suggestion = (base: string) => nextTemplateName(base.trim(), templates.map((t) => t.name));
	const nameConflict = (err: unknown) =>
		err instanceof ApiError && err.status === 409 && err.message === 'conflict: this already exists: reload the page to see it';
	const importError = (err: unknown, file: string) => {
		if (err instanceof ApiError && err.status >= 400 && err.status < 500 && err.status !== 401) {
			return err.status === 403
				? `Could not import “${file}”. Ask an admin or technician to import it.`
				: `Could not import “${file}”. ${errorText(err)} Check the layout or export it again, then retry.`;
		}
		return `Could not import “${file}”. ${errorText(err)}`;
	};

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
	const loading = $derived(templateLoad.loading);
	const accountLoad = task(() => api<Me>('GET', 'me'), (value) => { me = value; });
	onMount(() => {
		void accountLoad.run();
		void templateLoad.run().then(async () => {
			await tick();
			if (/^#template-\d+$/.test(location.hash)) document.getElementById(location.hash.slice(1))?.focus();
		});
	});

	// A new card, shown whatever the search was, and focused.
	async function reveal(t: BuildingTemplate) {
		search = '';
		await tick();
		document.getElementById(`template-${t.id}`)?.focus();
	}
	async function deleteTemplate(t: BuildingTemplate, button: HTMLButtonElement) {
		if (busy) return;
		const actions = Array.from(document.querySelectorAll<HTMLButtonElement>('[data-template-action]'));
		if (!(await ask(`Delete template ${t.name}?`, 'Buildings already made from it keep their plan.'))) return;
		run(async () => {
			await api('DELETE', `building-templates/${t.id}`);
			templates = templates.filter((x) => x.id !== t.id);
			await tick();
			focusAfterRemove(actions, button, document.getElementById('templates-title'));
			// Undo saves the same layout again under the same name: a new template, made now.
			say(`Template ${t.name} deleted.`, () => {
				void run(async () => {
					const back = await api<BuildingTemplate>('POST', 'building-templates', { name: t.name, layout: t.layout });
					templates = [...templates, back];
					await reveal(back);
					say(`Template ${back.name} restored.`);
				});
			});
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
	let initialName = '';
	async function openDraft(next: Draft, proposed: string, message = '') {
		draftOpener = document.activeElement instanceof HTMLElement && document.activeElement !== document.body ? document.activeElement : null;
		draft = next;
		name = initialName = proposed;
		formError = message;
		conflictName = '';
		await tick();
		dialog.showModal();
		nameInput.select();
	}
	async function beginRename(t: BuildingTemplate) {
		if (busy) return;
		renaming = t.id;
		renameName = t.name;
		renameError = '';
		await tick();
		document.querySelector<HTMLInputElement>('#rename-template')?.select();
	}
	async function closeRename(id: number) {
		renaming = null;
		await tick();
		document.getElementById(`rename-button-${id}`)?.focus();
	}
	async function renameTemplate(t: BuildingTemplate) {
		const proposed = renameName.trim();
		if (busy || !proposed || proposed === t.name) return;
		busy = true;
		renameError = '';
		try {
			const changed = await api<BuildingTemplate>('PUT', `building-templates/${t.id}`, { name: proposed, layout: t.layout });
			templates = templates.map((x) => x.id === t.id ? changed : x);
			search = '';
			await closeRename(t.id);
			say(`Template ${changed.name} renamed.`);
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return void goto('/login/');
			renameError = nameConflict(err) ? `This name is already in use. Try “${suggestion(proposed)}”.` : errorText(err);
			document.getElementById('rename-template')?.focus();
		} finally {
			busy = false;
		}
	}

	async function saveDraft(e: SubmitEvent) {
		e.preventDefault();
		if (!draft || busy || nameTaken || !name.trim()) return;
		const pending = draft;
		const proposed = name.trim();
		const layout = pending.action === 'Import' ? pending.layout : pending.template.layout;
		busy = true;
		formError = '';
		try {
			const t = await api<BuildingTemplate>('POST', 'building-templates', { name: proposed, layout });
			templates = [...templates, t];
			draftOpener = null;
			busy = false;
			dialog.close();
			const done = { Import: 'imported', Duplicate: 'created' };
			await reveal(t);
			say(`Template ${t.name} ${done[pending.action]}.`);
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return goto('/login/');
			if (nameConflict(err)) {
				conflictName = proposed;
				nameInput.focus();
				nameInput.select();
			} else {
				formError = pending.action === 'Import' ? importError(err, pending.file) : errorText(err);
			}
		} finally {
			busy = false;
		}
	}

	function importFile(e: Event) {
		const input = e.currentTarget as HTMLInputElement;
		const file = input.files?.[0];
		input.value = ''; // the same file can be picked again
		if (!file || busy || !loaded) return;
		busy = true;
		run(async () => {
			let content: ReturnType<typeof readTemplateFile>;
			try {
				content = readTemplateFile(await file.text());
			} catch (err) {
				throw new Error(importError(err, file.name));
			}
			const resolveClash = () => openDraft(
				{ action: 'Import', layout: content.layout, file: file.name }, suggestion(content.name),
				`“${content.name}” is already in use. Choose a name for the imported copy.`
			);
			if (templates.some((t) => t.name === content.name)) {
				resolveClash();
				return;
			}
			try {
				const t = await api<BuildingTemplate>('POST', 'building-templates', content);
				templates.push(t);
				await reveal(t);
				say(`Template ${t.name} imported.`);
			} catch (err) {
				if (nameConflict(err)) resolveClash();
				else if (err instanceof ApiError && err.status === 401) throw err;
				else throw new Error(importError(err, file.name));
			}
		}).finally(() => (busy = false));
	}

</script>

<svelte:head><title>Building templates - Re::Rack</title></svelte:head>

<main>
	<Bell />
	<h1 id="templates-title" tabindex="-1">Building templates</h1>
	<p>{templatesIntro(me?.global_role)}</p>
	<p class="hint keeps">{TEMPLATE_KEEPS}</p>
	<div class="row toolbar">
		{#if writable}
			<button type="button" aria-disabled={busy || !loaded} aria-describedby={loaded ? undefined : 'import-why'} onclick={() => { if (!busy && loaded) fileInput?.click(); }}>Import a template file…</button>
			<input bind:this={fileInput} type="file" accept="{TEMPLATE_EXT},.json,application/json" onchange={importFile} hidden />
			{#if !loaded}<span id="import-why" class="hint">Import waits for the templates to load: a name must not clash.</span>{/if}
			{#if sidebar.buildings.length}
				<label>Save from a building <select bind:value={sourceBuilding}>
					<option value={null}>Choose a building</option>
					{#each sidebar.buildings as b (b.id)}<option value={b.id}>{b.name}</option>{/each}
				</select></label>
				{#if sourceBuilding !== null}<a class="button" href="/building/?id={sourceBuilding}&saveTemplate=1">Open its Save as template</a>{/if}
			{/if}
		{/if}
		{#if templates.length}
			<label>Search templates <input type="search" bind:value={search} /></label>
			<label>Sort by <select bind:value={order}><option value="name">Name</option><option value="recent">Newest</option></select></label>
		{/if}
	</div>
	<Load task={templateLoad} label="Templates" />
	<Load task={accountLoad} label="Template permissions" />
	{#if loaded && !templates.length}
		<p>No templates yet.{#if writable}{' '}Import a file above, or choose a building above and use Save as template in its editor.{/if}</p>
	{:else if loaded && !visible.length}
		<p role="status">No templates match your search.</p>
	{/if}
	<div class="gallery" aria-busy={loading}>
		{#each visible as t (t.id)}
			<article class="card" data-template={t.name} aria-labelledby="template-{t.id}">
				<h2 id="template-{t.id}" tabindex="-1">{t.name}{#if t.seeded}{' '}<span class="badge">default</span>{/if}</h2>
				{#if renaming === t.id}
					<!-- svelte-ignore a11y_no_noninteractive_element_interactions (Escape dismisses this inline form.) -->
					<form aria-label="Rename {t.name}" onsubmit={(e) => { e.preventDefault(); void renameTemplate(t); }} onkeydown={(e) => { if (e.key === 'Escape' && !busy) { e.stopPropagation(); void closeRename(t.id); } }}>
						<label>Name <input id="rename-template" required maxlength={TEMPLATE_NAME_MAX} bind:value={renameName} aria-invalid={!!renameError} aria-describedby="rename-template-note" /></label>
						<button disabled={!renameName.trim() || renameName.trim() === t.name} aria-disabled={busy}>Save</button>
						<button type="button" aria-disabled={busy} onclick={() => { if (!busy) void closeRename(t.id); }}>Cancel</button>
						<p id="rename-template-note">
							{#if renameError}<span class="field-error" role="alert">{renameError}</span>
							{:else if nameFull(renameName)}<span class="hint">A name holds {TEMPLATE_NAME_MAX} characters at most.</span>{/if}
						</p>
					</form>
				{/if}
				<p data-contents class="tabular">{contentsText(t.layout)}</p>
				<ul class="floors" aria-label="Floors of {t.name}">
					{#each t.layout.floors ?? [] as floor, index (index)}
						{@const one = { ...t.layout, floors: [floor] }}
						<li>
							<TemplateThumb layout={one} label="Plan of {floor.name}" />
							<span>{floor.name}</span>
							<span class="hint tabular">{contentsText(one, false)}</span>
						</li>
					{:else}
						<li><TemplateThumb layout={t.layout} label="Plan of {t.name}" /></li>
					{/each}
				</ul>
				<details>
					<summary>Full {t.layout.floors && t.layout.floors.length > 1 ? 'plans' : 'plan'}</summary>
					{#each t.layout.floors ?? [] as floor, index (index)}
						<figure>
							<TemplateThumb large layout={{ ...t.layout, floors: [floor] }} label="Full plan of {floor.name}" />
							<figcaption>{floor.name}{#if floor.name !== `Floor ${index + 1}`}{' '}<span class="muted">· Floor {index + 1} of {t.layout.floors?.length}</span>{/if}</figcaption>
						</figure>
					{:else}
						<TemplateThumb large layout={t.layout} label="Full plan of {t.name}" />
					{/each}
				</details>
				<details>
					<summary>Rack details</summary>
					<ul>
						{#each (t.layout.floors ?? []).flatMap((f) => (f.rooms ?? []).flatMap((r) => (r.rack_spaces ?? []).filter((s) => s.rack).map((s) => ({ floor: f.name, room: r.name, space: s })))) as rack, i (i)}
							<li><span class="mono">{rack.space.rack?.name}</span> · <span class="tabular">{rack.space.rack?.height}U</span> · {rack.floor}, {rack.room}, <span class="mono">{rack.space.name}</span></li>
						{:else}
							<li>No racks in this plan.</li>
						{/each}
					</ul>
				</details>
				<p class="hint metadata">{#if t.seeded}Built in{:else}Created {t.created_at.startsWith('0001') ? '—' : formatDate(t.created_at)} · By {t.created_by_name || '—'}{/if}</p>
				<div class="row actions">
					{#if me?.global_role === 'admin'}<a class="button primary" href="/?new={t.id}&from=templates" aria-label="Use {t.name} to create a building">Use</a>{/if}
					{#if writable}
						<button type="button" class="small" id="rename-button-{t.id}" aria-disabled={busy} aria-expanded={renaming === t.id} aria-label="Rename {t.name}" onclick={() => { if (renaming !== t.id) void beginRename(t); }}>Rename</button>
						<button type="button" class="small" aria-disabled={busy} onclick={() => { if (!busy) void openDraft({ action: 'Duplicate', template: t }, suggestion(t.name)); }} aria-label="Duplicate {t.name}">Duplicate</button>
					{/if}
					<button class="small" data-template-action onclick={() => exportTemplate(t)} aria-label="Export {t.name} as a {TEMPLATE_EXT} file">Export</button>
					{#if writable && !t.seeded}
						<button type="button" class="danger small" data-template-action aria-disabled={busy} onclick={(e) => deleteTemplate(t, e.currentTarget)} aria-label="Delete {t.name}">Delete…</button>
					{/if}
				</div>
				{#if writable && t.seeded}<p class="hint">The default template is always available: it cannot be deleted.</p>{/if}
			</article>
		{/each}
	</div>
	<dialog bind:this={dialog} aria-labelledby="template-action-title" onclose={() => { if (draftOpener) restoreFocus(draftOpener, document.getElementById('templates-title')); }} oncancel={(e) => { e.preventDefault(); void dismissForm(dialog, name !== initialName, busy); }}>
		<form onsubmit={saveDraft} aria-labelledby="template-action-title">
			<h2 id="template-action-title">{draftTitle}</h2>
			<label>Name <input required maxlength={TEMPLATE_NAME_MAX} bind:this={nameInput} bind:value={name} aria-invalid={nameTaken} aria-describedby={nameTaken || formError ? 'template-name-error' : undefined} /></label>
			{#if nameFull(name)}<p class="hint">A name holds {TEMPLATE_NAME_MAX} characters at most.</p>{/if}
			{#if nameTaken || formError}
				<p id="template-name-error" role="alert">{nameTaken ? 'This name is already in use. Choose another name.' : formError}</p>
			{/if}
			<p class="row actions">
				<button aria-disabled={busy || nameTaken || !name.trim()}>{busy ? 'Saving…' : (draft?.action ?? 'Save')}</button>
				<button type="button" aria-disabled={busy} onclick={() => { void dismissForm(dialog, name !== initialName, busy); }}>Cancel</button>
			</p>
		</form>
	</dialog>
	<Callout bind:text={error} />
</main>

<style>
	.gallery {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 22rem), 1fr));
		gap: var(--space-5);
	}
	.gallery > .card { margin-bottom: 0; }
	.toolbar { flex-wrap: wrap; align-items: end; margin-block: var(--space-3); }
	.keeps { max-width: 50ch; }
	article { min-width: 0; overflow-wrap: anywhere; }
	h2 .badge { margin-inline-start: var(--space-1); }
	h2 { display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
	/* One small plan per floor, side by side: a template stays one short card. */
	.floors {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-3);
		margin: var(--space-3) 0;
		padding: 0;
		list-style: none;
	}
	.floors li {
		display: flex;
		flex-direction: column;
		gap: var(--space-1);
		width: 6rem;
	}
	figure { margin: var(--space-3) 0; background: var(--surface-2); padding: var(--space-2); border-radius: var(--radius); }
	figcaption { margin-top: var(--space-2); }
	.metadata { overflow-wrap: break-word; }
	article form { flex-wrap: wrap; align-items: end; }
	#rename-template-note:empty { display: none; }
	.actions { flex-wrap: wrap; }
</style>
