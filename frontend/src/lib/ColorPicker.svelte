<script lang="ts">
	// A project's color (DESIGN §10): one swatch, the current color. Clicking it opens a 3×3
	// grid of the 9 others; picking one sets it and closes the grid. The grid is a native
	// popover (Escape and a click outside close it), placed under the swatch when it opens.
	import { PROJECT_COLORS, type ProjectColor } from '#lib/ownership';
	import { COLORS } from '#lib/scope';

	let { value, label, pick }: { value: ProjectColor; label: string; pick: (c: ProjectColor) => void } = $props();

	const id = $props.id();
	let grid = $state<HTMLElement>();
	let swatch = $state<HTMLElement>();
	const others = $derived(PROJECT_COLORS.filter((c) => c !== value));

	function place(e: ToggleEvent) {
		if (e.newState !== 'open' || !grid || !swatch) return;
		const r = swatch.getBoundingClientRect();
		grid.style.top = `${r.bottom + 4}px`;
		grid.style.left = `${r.left}px`;
	}
	function choose(c: ProjectColor) {
		grid?.hidePopover();
		pick(c);
	}
</script>

<button type="button" class="current" bind:this={swatch} popovertarget={id} aria-label="{label}: {value}, change" title={value}>
	<span class="swatch" style="background: {COLORS[value]}"></span>{value}
</button>
<div {id} popover="auto" class="grid" role="group" aria-label={label} bind:this={grid} onbeforetoggle={place}>
	{#each others as c (c)}
		<button type="button" aria-label={c} title={c} onclick={() => choose(c)}><span class="swatch" style="background: {COLORS[c]}"></span></button>
	{/each}
</div>

<style>
	.swatch {
		display: inline-block;
		width: 1em;
		height: 1em;
		vertical-align: middle;
		border: 1px solid #0003;
	}
	.current .swatch {
		margin-right: 0.3em;
	}
	.grid {
		position: fixed;
		inset: auto;
		margin: 0;
		padding: 0.3em;
		border: 1px solid #bbb;
		grid-template-columns: repeat(3, auto);
		gap: 0.3em;
	}
	.grid:popover-open {
		display: grid;
	}
	.grid button {
		padding: 0.25em;
		line-height: 0;
	}
	.grid .swatch {
		width: 1.5em;
		height: 1.5em;
	}
</style>
