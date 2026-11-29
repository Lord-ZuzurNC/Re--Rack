<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { api, ApiError, clearToken, getToken } from '#lib/api';
	import { parseTags, type Project } from '#lib/ownership';

	let buildings = $state<{ id: number; name: string }[]>([]);
	let racks = $state<{ id: number; name: string; parent_type: string }[]>([]);
	let projects = $state<(Project & { project_code: string; tags: string[] })[]>([]);
	let name = $state('');
	let project = $state({ code: '', name: '', tags: '' });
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
			[buildings, racks, projects] = await Promise.all([api('GET', 'buildings'), api('GET', 'racks'), api('GET', 'projects')]);
		});
	});

	const create = (e: SubmitEvent) => {
		e.preventDefault();
		run(async () => {
			buildings.push(await api('POST', 'buildings', { name }));
			name = '';
		});
	};

	// A project's own tag is derived from its name by the server; tags are shared ones
	// such as "noc" (never "internal": that one marks racks and servers only).
	const createProject = (e: SubmitEvent) => {
		e.preventDefault();
		const body = { project_code: project.code, project_name: project.name, tags: parseTags(project.tags) };
		run(async () => {
			projects.push(await api('POST', 'projects', body));
			project = { code: '', name: '', tags: '' };
		});
	};

	const deleteProject = (id: number) =>
		run(async () => {
			await api('DELETE', `projects/${id}`);
			projects = projects.filter((p) => p.id !== id);
		});

	const logout = () => {
		clearToken();
		goto('/login/');
	};
</script>

<svelte:head><title>Re::Rack</title></svelte:head>

<main>
	<h1>Re::Rack</h1>
	<button onclick={logout}>Log out</button>
	<nav aria-label="Views"><a href="/global-visual/">Global visual</a> <a href="/rack-view/">Rack view</a> <a href="/device-list/">Device list</a></nav>
	<p><a href="/requests/">Reservation requests</a></p>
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
			</li>
		{/each}
	</ul>
	<form onsubmit={createProject} aria-label="New project">
		<label>Code <input required bind:value={project.code} /></label>
		<label>Name <input required bind:value={project.name} /></label>
		<label>Tags <input placeholder="noc" bind:value={project.tags} /></label>
		<button>Add project</button>
	</form>
	{#if error}<p role="alert">{error}</p>{/if}
</main>
