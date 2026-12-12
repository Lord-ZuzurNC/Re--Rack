<script lang="ts">
	// The one confirmation modal (lib/notice.svelte.ts `ask`). Cancel holds the first focus, so
	// Enter alone never destroys; Escape or Cancel answers no; focus returns where it was.
	import { asking } from './notice.svelte';

	let dialog: HTMLDialogElement;
	let yes = false;

	$effect(() => {
		if (asking.q && !dialog.open) {
			yes = false;
			dialog.showModal();
		}
	});
	const closed = () => {
		const q = asking.q;
		asking.q = null;
		q?.answer(yes);
	};
</script>

<dialog bind:this={dialog} aria-labelledby="confirm-title" aria-describedby="confirm-body" onclose={closed}>
	{#if asking.q}
		<form method="dialog">
			<h2 id="confirm-title">{asking.q.title}</h2>
			{#if asking.q.body}<p id="confirm-body">{asking.q.body}</p>{/if}
			<p class="row actions">
				<button class:danger={asking.q.tone === 'danger'} onclick={() => (yes = true)}>{asking.q.action}</button>
				<!-- svelte-ignore a11y_autofocus -->
				<button type="button" autofocus onclick={() => dialog.close()}>Cancel</button>
			</p>
		</form>
	{/if}
</dialog>

<style>
	dialog {
		width: min(28rem, calc(100vw - 2rem));
	}
	h2 {
		text-wrap: balance;
		overflow-wrap: anywhere;
	}
	p:not(.actions) {
		text-wrap: pretty;
	}
</style>
