<script lang="ts">
	// Tags (DESIGN §4): every project's tag, even unused, and every tag word on a server or a
	// rack; how many servers carry `<word>::vm` and racks `<word>::srv`, and the project whose
	// tag the word is, if any.
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { api, ApiError, getToken } from '#lib/api';
	import { autoDismiss } from '#lib/dismiss.svelte';
	import { tagRows, type Owned, type Project, type TagRow } from '#lib/ownership';
	import { COLORS } from '#lib/scope';

	let rows = $state<TagRow[]>([]);
	let error = $state('');
	autoDismiss(() => error, () => (error = ''));

	onMount(() => {
		if (!getToken()) return void goto('/login/');
		Promise.all([api<Owned[]>('GET', 'servers'), api<Owned[]>('GET', 'racks'), api<Project[]>('GET', 'projects')])
			.then(([servers, racks, projects]) => (rows = tagRows(servers, racks, projects)))
			.catch((err) => (err instanceof ApiError && err.status === 401 ? goto('/login/') : (error = String(err))));
	});
</script>

<svelte:head><title>Tags - Re::Rack</title></svelte:head>

<main>
	<h1>Tags</h1>
	<div class="table-wrap"><table>
		<thead>
			<tr><th>Name</th><th><code>::vm</code></th><th><code>::srv</code></th><th>Project</th></tr>
		</thead>
		<tbody>
			{#each rows as r (r.word)}
				<tr data-tag={r.word}>
					<td><code>{r.word}</code></td>
					<td class="tabular">{r.vm}</td>
					<td class="tabular">{r.srv}</td>
					<td>{#if r.project}<span class="swatch" style="background: {COLORS[r.project.color]}" title={r.project.color}></span> {r.project.project_name}{:else}<span class="muted">–</span>{/if}</td>
				</tr>
			{:else}
				<tr><td colspan="4" class="muted">No project and no tag on any server or rack yet.</td></tr>
			{/each}
		</tbody>
	</table></div>
	{#if error}<p role="alert">{error}</p>{/if}
</main>

<style>
	/* The column title's uppercase would read ::VM, not the tag's own ::vm. */
	th code {
		text-transform: none;
	}
</style>
