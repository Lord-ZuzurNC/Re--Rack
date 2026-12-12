<script lang="ts">
	let { task, label }: { task: { loading: boolean; error: string; run: () => Promise<void> }; label: string } = $props();
</script>

{#if task.loading}
	<p class="muted" role="status">{label}: Loading…</p>
{:else if task.error}
	<div class="row">
		<p role="alert">{label}: {task.error}</p>
		<button type="button" class="small" onclick={task.run}>Retry <span class="sr-only">{label}</span></button>
	</div>
{/if}
