<script lang="ts">
	// The head of a rack's or an object's own page (SPEC §10): Back and its title on the
	// left; top-right, Move (its form opens under the head, the page's own) and Delete as the
	// app's red trash icon, and under them, its reservation shortcut if available.
	// `open` is which of the two forms is shown;
	// `may` false (lib/roles.ts canMove) leaves Move and Delete out for a reader who cannot.
	import Bell from '#lib/Bell.svelte';
	import type { Snippet } from 'svelte';
	import Back from '#lib/Back.svelte';
	import Icon from '#lib/Icon.svelte';

	let {
		children,
		open,
		onmove,
		ondelete,
		reserve = null,
		reserveLabel = '',
		moreActions,
		may = true,
		notifications = false
	}: { children: Snippet; open: 'move' | 'delete' | null; onmove: () => void; ondelete: () => void; reserve?: string | null; reserveLabel?: string; moreActions?: Snippet; may?: boolean; notifications?: boolean } = $props();
</script>

<header class="head">
	<div class="title"><Back />{@render children()}</div>
	<div class="actions">
		{#if may || notifications}<div class="row">
			{#if notifications}<Bell inline />{/if}
			{#if may}
				<button type="button" onclick={onmove} aria-expanded={open === 'move'} data-move><Icon name="relocate" /> Move</button>
				<button type="button" class="danger icon" onclick={ondelete} aria-expanded={open === 'delete'} aria-label="Delete" title="Delete" data-delete><Icon name="trash" /></button>
			{/if}
		</div>{/if}
		{@render moreActions?.()}
		{#if reserve}<a class="button" href={reserve} data-reserve><Icon name="calendar" /> {reserveLabel}</a>{/if}
	</div>
</header>

<style>
	.head {
		display: flex;
		flex-wrap: wrap;
		align-items: flex-start;
		justify-content: space-between;
		gap: var(--space-3) var(--space-4);
		margin-bottom: var(--space-4);
	}
	.title {
		min-width: 0;
	}
	.actions {
		display: grid;
		justify-items: end;
		gap: var(--space-2);
		margin-left: auto;
	}
	.row {
		display: flex;
		align-items: center;
		gap: var(--space-1);
	}
	[data-move][aria-expanded='true'] {
		background: var(--accent-soft);
		border-color: var(--accent-text);
		color: var(--accent-text);
		box-shadow: none;
	}
	/* On a phone, one wrapping row under the title instead of a line per action. */
	@media (max-width: 45rem) {
		.actions {
			display: flex;
			flex-wrap: wrap;
			justify-content: flex-end;
			align-items: center;
		}
	}
	.row button,
	.button {
		display: inline-flex;
		align-items: center;
		gap: var(--space-2);
	}
	/* A link, as a real button: it goes to the request form, it does not act here. */
	.button {
		padding: 0.5rem 0.9rem;
		border: 1px solid var(--border-strong);
		border-radius: var(--radius-sm);
		background: var(--surface);
		box-shadow: var(--shadow-sm);
		color: var(--text);
		font-weight: 550;
		line-height: 1.2;
		text-decoration: none;
		white-space: nowrap;
	}
	.button:hover {
		background: var(--surface-2);
	}
</style>
