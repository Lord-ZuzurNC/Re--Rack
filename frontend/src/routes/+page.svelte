<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { api, ApiError, clearToken, getToken } from '#lib/api';

	let buildings = $state<{ id: number; name: string }[]>([]);
	let name = $state('');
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
			buildings = await api('GET', 'buildings');
		});
	});

	const create = (e: SubmitEvent) => {
		e.preventDefault();
		run(async () => {
			buildings.push(await api('POST', 'buildings', { name }));
			name = '';
		});
	};

	const logout = () => {
		clearToken();
		goto('/login/');
	};
</script>

<svelte:head><title>Re::Rack</title></svelte:head>

<main>
	<h1>Re::Rack</h1>
	<button onclick={logout}>Log out</button>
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
	{#if error}<p role="alert">{error}</p>{/if}
</main>
