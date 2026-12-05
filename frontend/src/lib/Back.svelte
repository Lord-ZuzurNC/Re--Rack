<script lang="ts">
	// The Back link above a drilled-into page's h1 (an object's, a rack's, a building's):
	// to the page nav.ts's parentOf says it was reached from.
	import { page } from '$app/state';
	import Icon from '#lib/Icon.svelte';
	import { parentOf } from '#lib/nav';

	const href = $derived(parentOf(page.url));
</script>

{#if href}<a class="back" {href} data-back><Icon name="back" size={16} /> Back</a>{/if}

<style>
	.back {
		display: inline-flex;
		align-items: center;
		gap: var(--space-1);
		color: var(--muted);
		text-decoration: none;
	}
	.back:hover {
		color: var(--text);
	}
</style>
