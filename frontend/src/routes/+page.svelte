<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { api, ApiError, getToken } from '#lib/api';
	import { freeColor, tagOf, type Project, type ProjectColor } from '#lib/ownership';
	import Bell from '#lib/Bell.svelte';
	import ColorPicker from '#lib/ColorPicker.svelte';
	import TagInput from '#lib/TagInput.svelte';
	import type { BuildingTemplate } from '#lib/templates';
	import { loadBuildings } from '#lib/buildings.svelte';

	let buildings = $state<{ id: number; name: string }[]>([]);
	let racks = $state<{ id: number; name: string; parent_type: string }[]>([]);
	let projects = $state<(Project & { project_code: string; tags: string[] })[]>([]);
	let name = $state('');
	// tag and color: '' until the user picks one; meanwhile the tag is the name's, the color the first unused.
	let project = $state({ code: '', name: '', tag: '', tags: [] as string[], color: '' as ProjectColor | '' });
	const projectTag = $derived(project.tag || tagOf(project.name));
	const projectColor = $derived(project.color || freeColor(projects));
	let error = $state('');
	let templates = $state<BuildingTemplate[]>([]);
	let fromTemplate = $state({ id: null as number | null, name: '' });
	const picked = $derived(templates.find((t) => t.id === fromTemplate.id));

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
			[buildings, racks, projects, templates] = await Promise.all([api('GET', 'buildings'), api('GET', 'racks'), api('GET', 'projects'), api('GET', 'building-templates')]);
		});
	});

	const create = (e: SubmitEvent) => {
		e.preventDefault();
		run(async () => {
			buildings.push(await api('POST', 'buildings', { name }));
			name = '';
			await loadBuildings(); // the sidebar links it too
		});
	};

	// Creates a whole building from a template, then opens it.
	const applyTemplate = (e: SubmitEvent) => {
		e.preventDefault();
		const body = { name: fromTemplate.name };
		run(async () => {
			const b = await api<{ id: number }>('POST', `building-templates/${fromTemplate.id}/apply`, body);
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

	// A project's own tag is derived from its name (by the server too), unless the user edits
	// the live preview; tags are shared ones such as "acme" (never "internal": that one marks
	// objects only, never a project).
	const createProject = (e: SubmitEvent) => {
		e.preventDefault();
		const body = { project_code: project.code, project_name: project.name, tag: project.tag || undefined, color: projectColor, tags: project.tags };
		run(async () => {
			projects.push(await api('POST', 'projects', body));
			project = { code: '', name: '', tag: '', tags: [], color: '' };
		});
	};
	// An edited tag follows the project tag rule as it is typed: lowercase, a space is "_".
	const retag = (e: Event) => (project.tag = (e.currentTarget as HTMLInputElement).value.toLowerCase().replace(/\s/g, '_'));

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

<svelte:head><title>Re::Rack</title></svelte:head>

<main>
	<h1>Re::Rack</h1>
	<Bell />
	<h2>Buildings</h2>
	<ul>
		{#each buildings as b (b.id)}
			<li><a href="/building/?id={b.id}">{b.name}</a></li>
		{/each}
	</ul>
	<form onsubmit={create}>
		<label>New building <input required bind:value={name} /></label>
		<button>Create</button>
	</form>
	<form onsubmit={applyTemplate} aria-label="New building from a template">
		<label>
			Template
			<select required bind:value={fromTemplate.id}>
				<option value={null} disabled>pick a template</option>
				{#each templates as t (t.id)}<option value={t.id}>{t.name}</option>{/each}
			</select>
		</label>
		{#if picked && !picked.seeded}<button type="button" onclick={() => deleteTemplate(picked)}>Delete template</button>{/if}
		<label>Name <input required bind:value={fromTemplate.name} /></label>
		<button>Use template</button>
		<p>Its racks and power-supplies are created <code>internal</code>, which only an admin may do.</p>
	</form>
	<h2>Racks</h2>
	<ul>
		{#each racks as r (r.id)}
			<li><a href="/rack/?id={r.id}">{r.name}</a> ({r.parent_type})</li>
		{/each}
	</ul>
	<h2 id="projects">Projects</h2>
	<ul>
		{#each projects as p (p.id)}
			<li>
				{p.project_code} {p.project_name}, tag <code>{p.tag}</code>{#if p.tags.length}, tags: {#each p.tags as t (t)}<code>{t}</code> {/each}{/if}
				<button onclick={() => deleteProject(p.id)}>Delete</button>
				<ColorPicker label="Color of {p.project_name}" value={p.color} pick={(c) => recolor(p, c)} />
			</li>
		{/each}
	</ul>
	<form onsubmit={createProject} aria-label="New project">
		<label>Code <input required bind:value={project.code} /></label>
		<label>Name <input required bind:value={project.name} /></label>
		<label>
			Tag
			<input class="tag-preview" value={projectTag} oninput={retag} aria-describedby="tag-source" />
		</label>
		<span id="tag-source">
			{#if project.tag}edited <button type="button" onclick={() => (project.tag = '')}>Back to the name's</button>{:else}from the name{/if}
		</span>
		<TagInput bind:tags={project.tags} placeholder="acme, projet1" />
		Color <ColorPicker label="Color" value={projectColor} pick={(c) => (project.color = c)} />
		<button>Add project</button>
	</form>
	{#if error}<p role="alert">{error}</p>{/if}
</main>

<style>
	.tag-preview {
		font-family: monospace;
	}
</style>
