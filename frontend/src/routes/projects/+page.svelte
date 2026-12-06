<script lang="ts">
	import Icon from '#lib/Icon.svelte';
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { api, ApiError, getToken } from '#lib/api';
	import { autoDismiss } from '#lib/dismiss.svelte';
	import { freeColor, tagOf, type Project, type ProjectColor } from '#lib/ownership';
	import Bell from '#lib/Bell.svelte';
	import ColorPicker from '#lib/ColorPicker.svelte';
	import TagInput from '#lib/TagInput.svelte';
	import { COLORS, inScope, OBJ_PATHS, readFilter, scope, type Entry, type Obj, type ObjKind } from '#lib/scope';

	let projects = $state<(Project & { project_code: string; tags: string[] })[]>([]);
	// tag and color: '' until the user picks one; meanwhile the tag is the name's, the color the first unused.
	let project = $state({ code: '', name: '', tag: '', tags: [] as string[], color: '' as ProjectColor | '' });
	const projectTag = $derived(project.tag || tagOf(project.name));
	const projectColor = $derived(project.color || freeColor(projects));
	let error = $state('');
	let newError = $state(''); // the modal's own, shown inside it
	let newDialog: HTMLDialogElement;
	let entries = $state<Entry[]>([]);
	// A project's count is what its link opens: the device-list rows under its project filter.
	const count = (id: number) => {
		const s = scope(entries, projects, readFilter(new URLSearchParams({ project: String(id) })), '');
		return entries.filter((e) => inScope(e, s)).length;
	};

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
			const kinds = Object.keys(OBJ_PATHS) as ObjKind[];
			let objs: Entry[][];
			[projects, objs] = await Promise.all([
				api('GET', 'projects'),
				Promise.all(kinds.map((kind) => api<Obj[]>('GET', OBJ_PATHS[kind]).then((l) => l.map((item) => ({ kind, item })))))
			]);
			entries = objs.flat();
		});
	});

	// A project's own tag is derived from its name (by the server too), unless the user edits
	// the live preview; tags are shared ones such as "acme" (never "internal": that one marks
	// objects only, never a project).
	const createProject = (e: SubmitEvent) => {
		e.preventDefault();
		const body = { project_code: project.code, project_name: project.name, tag: project.tag || undefined, color: projectColor, tags: project.tags };
		run(
			async () => {
				projects.push(await api('POST', 'projects', body));
				project = { code: '', name: '', tag: '', tags: [], color: '' };
				newDialog.close();
			},
			(msg) => (newError = msg)
		);
	};
	// An edited tag follows the project tag rule as it is typed: lowercase, a space is "_".
	const typedTag = (e: Event) => (e.currentTarget as HTMLInputElement).value.toLowerCase().replace(/\s/g, '_');
	const retag = (e: Event) => (project.tag = typedTag(e));

	// Editing a project's code, name and tag (DESIGN §4): the server renames the relation tags
	// naming its old tag in the same save. A tag left as it was keeps following the name if it
	// did; a cleared one goes back to the name's.
	let dialog: HTMLDialogElement;
	let editing = $state<(Project & { project_code: string; tags: string[] }) | null>(null);
	// Only main's callout clears itself: a refusal in the edit form stays next to it.
	autoDismiss(() => !editing && error, () => (error = ''));
	let edit = $state({ code: '', name: '', tag: '' });
	const openEdit = (p: (typeof projects)[number]) => {
		editing = p;
		edit = { code: p.project_code, name: p.project_name, tag: p.tag };
		error = '';
		dialog.showModal();
	};
	const saveEdit = (e: SubmitEvent) => {
		e.preventDefault();
		const p = editing!;
		run(async () => {
			Object.assign(p, await api('PUT', `projects/${p.id}`, { ...p, project_code: edit.code, project_name: edit.name, tag: edit.tag }));
			dialog.close();
		});
	};

	// A project's color stays editable, like its name.
	const recolor = (p: Project, color: ProjectColor) =>
		run(async () => {
			Object.assign(p, await api('PUT', `projects/${p.id}`, { ...p, color }));
		});

	const deleteProject = (id: number) =>
		run(async () => {
			await api('DELETE', `projects/${id}`);
			projects = projects.filter((p) => p.id !== id);
		});
</script>

<svelte:head><title>Projects · Re::Rack</title></svelte:head>

<main>
	<h1>Projects</h1>
	<Bell />
	<p class="projects"><button type="button" class="primary" data-new onclick={() => newDialog.showModal()}><Icon name="plus" size={16} /> New project</button></p>
	<ul class="grid cards" aria-label="Projects">
		{#each projects as p (p.id)}
			{@const n = count(p.id)}
			<li class="card" style="border-top-color: {COLORS[p.color]}">
				<div class="head">
					<h3><span class="code">{p.project_code}</span> <span class="swatch" style="background: {COLORS[p.color]}"></span> {p.project_name}</h3>
					<span class="row">
						<button type="button" class="small" onclick={() => openEdit(p)} aria-label="Edit {p.project_name}">Edit</button>
						<button class="danger icon" onclick={() => deleteProject(p.id)} aria-label="Delete {p.project_name}" title="Delete"><Icon name="trash" /></button>
					</span>
				</div>
				<p class="tags"><code>{p.tag}</code>{#each p.tags as t (t)}<code>{t}</code>{/each}</p>
				<div class="foot">
					<a class="tabular" href="/device-list/?project={p.id}">{n} {n === 1 ? 'item' : 'items'}</a>
					<ColorPicker label="Color of {p.project_name}" value={p.color} pick={(c) => recolor(p, c)} />
				</div>
			</li>
		{:else}
			<li class="muted">No project yet.</li>
		{/each}
	</ul>
	<dialog bind:this={dialog} aria-labelledby="edit-title" onclose={() => (editing = null)}>
		<form onsubmit={saveEdit} aria-label="Edit project">
			<h2 id="edit-title">Edit {editing?.project_name}</h2>
			<label>Code <input required bind:value={edit.code} /></label>
			<label>Name <input required bind:value={edit.name} /></label>
			<label>Tag <input class="tag-preview" value={edit.tag} oninput={(e) => (edit.tag = typedTag(e))} placeholder={tagOf(edit.name)} /></label>
			<p class="hint">Changing the tag renames its <code>::vm</code> and <code>::srv</code> relation tags too. Left empty, it follows the name.</p>
			{#if editing && error}<p role="alert">{error}</p>{/if}
			<p class="row actions">
				<button>Save</button>
				<button type="button" onclick={() => dialog.close()}>Cancel</button>
			</p>
		</form>
	</dialog>
	<dialog bind:this={newDialog} aria-labelledby="new-project-title">
		<form onsubmit={createProject} aria-label="New project">
			<h2 id="new-project-title">New project</h2>
			<label>Code <input required bind:value={project.code} /></label>
			<label>Name <input required bind:value={project.name} /></label>
			<label>
				Tag
				<input class="tag-preview" value={projectTag} oninput={retag} aria-describedby="tag-source" />
			</label>
			<span id="tag-source" class="hint">
				{#if project.tag}edited <button type="button" class="small" onclick={() => (project.tag = '')}>Back to the name's</button>{:else}from the name{/if}
			</span>
			<TagInput bind:tags={project.tags} placeholder="acme, projet1" />
			<span class="field"><span class="caption">Color</span> <ColorPicker label="Color" value={projectColor} pick={(c) => (project.color = c)} /></span>
			{#if newError}<p role="alert">{newError}</p>{/if}
			<p class="row actions">
				<button>Add project</button>
				<button type="button" onclick={() => newDialog.close()}>Cancel</button>
			</p>
		</form>
	</dialog>
	{#if !editing && error}<p role="alert">{error}</p>{/if}
</main>

<style>
	.projects {
		margin-bottom: var(--space-5);
	}
	.cards {
		list-style: none;
		padding: 0;
		margin: 0 0 var(--space-5);
		grid-template-columns: repeat(auto-fill, minmax(16rem, 1fr));
		gap: var(--space-4);
	}
	/* The project's color as the card's header strip. */
	.cards > .card {
		border-top-width: 4px;
		padding: var(--space-4);
		display: flex;
		flex-direction: column;
		gap: var(--space-2);
	}
	.head {
		display: flex;
		align-items: flex-start;
		justify-content: space-between;
		gap: var(--space-2);
	}
	.head h3 {
		margin: 0;
		text-wrap: balance;
	}
	.code {
		display: block;
		font-family: var(--mono);
		font-size: 0.8em;
		font-weight: 600;
		color: var(--muted);
	}
	.tags {
		margin: 0;
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-1);
	}
	.foot {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-2);
		margin-top: auto;
	}
	.tag-preview {
		font-family: var(--mono);
	}
	/* "edited / from the name" sits level with the Tag field it explains. */
	#tag-source {
		align-self: center;
	}
	/* The color picker is a button, not a labelable field: its caption looks like a label. */
	.field {
		display: inline-flex;
		flex-direction: column;
		align-items: flex-start;
		gap: var(--space-1);
	}
	.caption {
		font-size: 0.85em;
		font-weight: 550;
		color: var(--muted);
	}
</style>
