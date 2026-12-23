<script lang="ts">
	import { loadSection, type LoadTask } from './load.svelte';

	const { task, tasks, label, quiet = false }: { label: string; quiet?: boolean } & (
		{ task: LoadTask; tasks?: never } | { tasks: Record<string, LoadTask>; task?: never }
	) = $props();
	const state = $derived(tasks ? loadSection(tasks) : task);
</script>

{#if state.loading && !quiet}
	<div class="load muted" role="status">Loading {label.toLowerCase()}…</div>
{:else if state.error}
	<div class="row load">
		<p role="alert">{tasks ? state.error : `${label}: ${state.error}`}</p>
		<button type="button" class="small" onclick={state.run}>Retry <span class="sr-only">{label}</span></button>
	</div>
{/if}
