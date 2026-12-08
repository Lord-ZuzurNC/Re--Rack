<script lang="ts">
	// An in-page form that opens under its button (Move, Delete, an editor): focus goes into it
	// (its first field, else the form itself, never a destructive button), Escape closes it,
	// and focus returns to whatever opened it. The wrapper has no box of its own.
	import { onMount, type Snippet } from 'svelte';

	let { onclose, children }: { onclose: () => void; children: Snippet } = $props();
	let node: HTMLDivElement;

	onMount(() => {
		const back = document.activeElement as HTMLElement | null;
		const field = node.querySelector<HTMLElement>('input, select, textarea');
		const form = node.querySelector<HTMLElement>('form');
		if (field) field.focus();
		else if (form) {
			form.tabIndex = -1;
			form.focus();
		}
		// Closed by its own Cancel or Escape, focus would fall to the page: give it back.
		return () => queueMicrotask(() => (document.activeElement === document.body || !document.activeElement) && back?.isConnected && back.focus());
	});
	const key = (e: KeyboardEvent) => {
		if (e.key !== 'Escape') return;
		e.stopPropagation();
		onclose();
	};
</script>

<div bind:this={node} class="panel-wrap" role="presentation" onkeydown={key}>{@render children()}</div>

<style>
	.panel-wrap {
		display: contents;
	}
	.panel-wrap :global(form:focus) {
		outline: none;
	}
</style>
