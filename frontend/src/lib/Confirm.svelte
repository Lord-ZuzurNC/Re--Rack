<script lang="ts">
	// The one confirmation modal (lib/notice.svelte.ts `ask`). Cancel holds the first focus, so
	// Enter alone never destroys; Escape or Cancel answers no; focus returns where it was.
	import { asking } from './notice.svelte';
	import Stakes from './Stakes.svelte';

	let checked = $state(false);
	let dialog: HTMLDialogElement;
	let yes = false;
	let reason = $state('');
	let selected = $state<number[]>([]);

	$effect(() => {
		if (asking.q) {
			yes = false;
			checked = false;
			reason = '';
			selected = [];
			if (!dialog.open) dialog.showModal();
		}
	});
	const closed = () => {
		const q = asking.q;
		asking.q = null;
		q?.answer(yes, reason, [...selected]);
	};
</script>

<dialog bind:this={dialog} aria-labelledby="confirm-title" aria-describedby="confirm-body" onclose={closed}>
	{#if asking.q}
		<form method="dialog">
			<h2 id="confirm-title">{asking.q.title}</h2>
			{#if asking.q.body}<p id="confirm-body">{asking.q.body}</p>{/if}
			{#if asking.q.fields?.stakes}<Stakes data={asking.q.fields.stakes} bind:checked onlink={() => dialog.close()} />{/if}
			{#if asking.q.fields?.links?.length}
				<ul>
					{#each asking.q.fields.links as link (link.href)}
						<li><a href={link.href} onclick={() => dialog.close()}>{link.label}</a></li>
					{/each}
				</ul>
			{/if}
			{#if asking.q.fields?.reason}
				<label>Reason (optional) <textarea rows="3" bind:value={reason}></textarea></label>
			{/if}
			{#each asking.q.fields?.choices ?? [] as choice (choice.id)}
				<label class="row"><input type="checkbox" value={choice.id} bind:group={selected} />{choice.label}</label>
			{/each}
			<p class="row actions">
				{#if !asking.q.fields?.blocked}
					<button disabled={!!asking.q.fields?.stakes && !checked} class:danger={asking.q.tone === 'danger'} onclick={() => (yes = true)}>
						{asking.q.fields?.choiceAction?.(selected) ?? asking.q.action}
					</button>
				{/if}
				<!-- svelte-ignore a11y_autofocus -->
				<button type="button" autofocus onclick={() => dialog.close()}>{asking.q.fields?.cancel ?? (asking.q.fields?.blocked ? 'Close' : 'Cancel')}</button>
			</p>
		</form>
	{/if}
</dialog>

<style>
	textarea { display: block; width: 100%; }
	dialog {
		width: min(28rem, calc(100vw - 2rem));
	}
	h2 {
		text-wrap: balance;
		overflow-wrap: anywhere;
	}
	/* One link alone is an action, not a list. */
	ul:has(> li:only-child) {
		padding-left: 0;
		list-style: none;
	}
	p:not(.actions) {
		text-wrap: pretty;
		white-space: pre-line;
	}
</style>
