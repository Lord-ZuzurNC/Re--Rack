<script lang="ts">
	import type { StakesData } from './move';

	let { data, checked = $bindable(false), onlink }: {
		data: StakesData;
		checked?: boolean;
		onlink?: () => void;
	} = $props();

	let input: HTMLInputElement;
	let invalid = $state(false);
	const uid = $props.id();

	export function validate() {
		invalid = !checked;
		if (invalid) input.focus();
		return checked;
	}
</script>

<div class="stakes">
	<ul>
		{#each data.holds as hold}
			<li><a href={hold.href} onclick={onlink}>{hold.label}</a> {hold.window}</li>
		{/each}
		{#each data.lines as line}<li>{line}</li>{/each}
	</ul>
	{#if data.retry}
		<button type="button" class="small" onclick={() => { onlink?.(); data.retry?.(); }}>Retry checks</button>
	{/if}
	<label class="row">
		<input type="checkbox" bind:this={input} bind:checked aria-required="true" aria-invalid={invalid}
			aria-describedby={invalid ? uid : undefined} onchange={() => (invalid = false)} />
		I have checked with {data.contacts}.
	</label>
	{#if invalid}<span id={uid} class="field-error" role="alert">Confirm you have checked before continuing.</span>{/if}
</div>

<style>
	.stakes {
		flex-basis: 100%;
		max-width: 60rem;
		padding: var(--space-3) var(--space-4);
		border: 1px solid var(--warning-line);
		border-radius: var(--radius);
		background: var(--warning-soft);
		overflow-wrap: anywhere;
	}
	ul { margin: 0 0 var(--space-2); padding-left: var(--space-5); }
</style>
