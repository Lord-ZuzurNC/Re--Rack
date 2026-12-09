<script lang="ts">
	// The current color opens a popover. Arrows browse, and activating a swatch
	// commits the choice so keyboard navigation does not save intermediate colors.
	import { PROJECT_COLORS, type ProjectColor } from '#lib/ownership';
	import { COLORS, INK_ON } from '#lib/scope';

	let { value, label, pick }: { value: ProjectColor; label: string; pick: (c: ProjectColor) => void } = $props();

	const id = $props.id();
	let grid = $state<HTMLDivElement>();
	let swatch = $state<HTMLButtonElement>();
	let focused = $state<ProjectColor>();
	const steps: Record<string, number> = { ArrowRight: 1, ArrowLeft: -1, ArrowDown: 3, ArrowUp: -3 };

	function place(e: ToggleEvent) {
		if (e.newState !== 'open' || !grid || !swatch) return;
		focused = value;
		const r = swatch.getBoundingClientRect();
		grid.style.top = `${r.bottom + 4}px`;
		grid.style.left = `${r.left}px`;
	}
	function focusChoice() {
		grid?.querySelector<HTMLButtonElement>('button[tabindex="0"]')?.focus();
	}
	function browse(e: KeyboardEvent) {
		const step = steps[e.key];
		if (!step) return;
		e.preventDefault();
		const buttons = grid?.querySelectorAll<HTMLButtonElement>('button');
		const i = PROJECT_COLORS.indexOf(focused ?? value);
		const next = (i + step + PROJECT_COLORS.length) % PROJECT_COLORS.length;
		focused = PROJECT_COLORS[next];
		buttons?.[next]?.focus();
	}
	function choose(c: ProjectColor) {
		grid?.hidePopover();
		swatch?.focus();
		if (c !== value) pick(c);
	}
</script>

<button type="button" class="current" bind:this={swatch} popovertarget={id} aria-label="{label}: {value}, change" title={value}>
	<span class="swatch" style="background: {COLORS[value]}"></span>{value}
</button>
<div {id} popover="auto" class="colors" role="radiogroup" aria-label={label} aria-describedby="{id}-keys" tabindex="-1"
	bind:this={grid} onbeforetoggle={place} ontoggle={(e) => { if (e.newState === 'open') focusChoice(); }} onkeydown={browse}>
	{#each PROJECT_COLORS as c (c)}
		<button type="button" role="radio" aria-checked={c === value} tabindex={c === (focused ?? value) ? 0 : -1}
			aria-label={c} title={c} onclick={() => choose(c)}>
			<span class="swatch" style="background: {COLORS[c]}; color: {INK_ON[c]}">{c === value ? '✓' : ''}</span>
		</button>
	{/each}
	<span id="{id}-keys" hidden>Use arrow keys to browse colors. Press Enter or Space to choose.</span>
</div>

<style>
	/* The global .swatch gives the chip its shape; here only sizes. The grid is not the
	   global .grid layout class: that one would show the popover while it is closed. */
	.current {
		gap: var(--space-2);
	}
	.colors {
		position: fixed;
		inset: auto;
		margin: 0;
		padding: var(--space-2);
		border: 1px solid var(--border);
		border-radius: var(--radius);
		background: var(--surface);
		box-shadow: var(--shadow-lg);
		grid-template-columns: repeat(3, auto);
		gap: var(--space-1);
	}
	.colors:popover-open {
		display: grid;
	}
	.colors button {
		padding: var(--space-1);
		line-height: 0;
		box-shadow: none;
	}
	.colors .swatch {
		display: grid;
		place-items: center;
		line-height: 1;
		width: 1.5em;
		height: 1.5em;
	}
</style>
