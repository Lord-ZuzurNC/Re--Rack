<script lang="ts">
	// A page's error line (app.css: fixed at the top of the content pane, so it is seen wherever
	// the page is scrolled). It stays until dismissed or replaced: an error is never read on a
	// timer. Put it last in main, as `<Callout bind:text={error} />`.
	import Icon from './Icon.svelte';

	let { text = $bindable('') }: { text?: string } = $props();
</script>

{#if text}
	<p role="alert" class="callout">
		<span>{text}</span>
		<button type="button" class="icon" aria-label="Dismiss this message" title="Dismiss" onclick={() => (text = '')}><Icon name="close" /></button>
	</p>
{/if}

<style>
	.callout {
		display: flex;
		align-items: flex-start;
		gap: var(--space-3);
	}
	span {
		text-wrap: pretty;
		overflow-wrap: anywhere;
		align-self: center;
	}
	.callout button {
		flex: none;
		margin: calc(-1 * var(--space-1)) calc(-1 * var(--space-2)) calc(-1 * var(--space-1)) 0;
		color: inherit;
	}
</style>
