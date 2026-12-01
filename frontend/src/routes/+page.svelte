<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { api, ApiError, getToken } from '#lib/api';
	import { parseTags, PROJECT_COLORS, type Project, type ProjectColor } from '#lib/ownership';
	import { COLORS } from '#lib/scope';
	import Bell from '#lib/Bell.svelte';
	import { hasPowerSupplies, type BuildingTemplate } from '#lib/templates';

	let buildings = $state<{ id: number; name: string }[]>([]);
	let racks = $state<{ id: number; name: string; parent_type: string }[]>([]);
	let projects = $state<(Project & { project_code: string; tags: string[] })[]>([]);
	let name = $state('');
	let project = $state({ code: '', name: '', tags: '', color: '' as ProjectColor | '' });
	let error = $state('');
	let templates = $state<BuildingTemplate[]>([]);
	let fromTemplate = $state({ id: null as number | null, name: '', owner: '' });
	const picked = $derived(templates.find((t) => t.id === fromTemplate.id));
	// DESIGN §3, §15: the template's power-supplies need a real project, never internal.
	const needsProject = $derived(!!picked && hasPowerSupplies(picked.layout));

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
		});
	};

	// Creates a whole building from a template, then opens it.
	const applyTemplate = (e: SubmitEvent) => {
		e.preventDefault();
		const body = { name: fromTemplate.name, project_id: needsProject ? Number(fromTemplate.owner) : undefined };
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

	// A project's own tag is derived from its name by the server; tags are shared ones
	// such as "noc" (never "internal": that one marks objects only, never a project).
	const createProject = (e: SubmitEvent) => {
		e.preventDefault();
		const body = { project_code: project.code, project_name: project.name, color: project.color, tags: parseTags(project.tags) };
		run(async () => {
			projects.push(await api('POST', 'projects', body));
			project = { code: '', name: '', tags: '', color: '' };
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

{#snippet swatches(legend: string, value: ProjectColor | '', pick: (c: ProjectColor) => void, required = false)}
	<fieldset class="swatches">
		<legend>{legend}</legend>
		{#each PROJECT_COLORS as c (c)}
			<label title={c}>
				<input type="radio" name={legend} value={c} checked={value === c} {required} onchange={() => pick(c)} />
				<span class="swatch" style="background: {COLORS[c]}"></span>{c}
			</label>
		{/each}
	</fieldset>
{/snippet}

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
		{#if picked}<button type="button" onclick={() => deleteTemplate(picked)}>Delete template</button>{/if}
		<label>Name <input required bind:value={fromTemplate.name} /></label>
		{#if needsProject}
			<label>
				Project of its power-supplies
				<select required bind:value={fromTemplate.owner}>
					<option value="" disabled>pick a project</option>
					{#each projects as p (p.id)}<option value={String(p.id)}>{p.project_name} ({p.tag})</option>{/each}
				</select>
			</label>
		{/if}
		<button>Use template</button>
		<p>Its racks are created <code>internal</code>, which only an admin may do.</p>
	</form>
	<h2>Racks</h2>
	<ul>
		{#each racks as r (r.id)}
			<li><a href="/rack/?id={r.id}">{r.name}</a> ({r.parent_type})</li>
		{/each}
	</ul>
	<h2>Projects</h2>
	<ul>
		{#each projects as p (p.id)}
			<li>
				{p.project_code} {p.project_name}, tag <code>{p.tag}</code>{#if p.tags.length}, tags: {#each p.tags as t (t)}<code>{t}</code> {/each}{/if}
				<button onclick={() => deleteProject(p.id)}>Delete</button>
				{@render swatches(`Color of ${p.project_name}`, p.color, (c) => recolor(p, c))}
			</li>
		{/each}
	</ul>
	<form onsubmit={createProject} aria-label="New project">
		<label>Code <input required bind:value={project.code} /></label>
		<label>Name <input required bind:value={project.name} /></label>
		<label>Tags <input placeholder="noc" bind:value={project.tags} /></label>
		{@render swatches('Color', project.color, (c) => (project.color = c), true)}
		<button>Add project</button>
	</form>
	{#if error}<p role="alert">{error}</p>{/if}
</main>

<style>
	.swatches {
		display: flex;
		flex-wrap: wrap;
		gap: 0.25em 0.75em;
		border: none;
		padding: 0;
	}
	.swatch {
		display: inline-block;
		width: 1em;
		height: 1em;
		margin: 0 0.25em;
		vertical-align: middle;
		border: 1px solid #0003;
	}
</style>
