<script lang="ts">
	// A tooltip panel that follows the pointer (SPEC §10): it starts at (`x`, `y`), where
	// the hover began (or the focused element, for the keyboard), then tracks every mouse
	// move, clamped inside the viewport (tipPosition) and below a phone's top bar. It never takes the pointer itself.
	// `follow` false: it stays where it was put, beside an anchor `span` px wide (the keyboard's, or a rack's faces).
	import type { Snippet } from 'svelte';
	import { tipPosition } from '#lib/tip';

	let { x, y, span = 0, follow = true, children, ...rest }: { x: number; y: number; span?: number; follow?: boolean; children: Snippet; [attr: string]: unknown } = $props();
	let at = $state({ x: 0, y: 0 });
	$effect.pre(() => {
		at = { x, y };
	});
	let w = $state(0);
	let h = $state(0);
	let vw = $state(0);
	let vh = $state(0);
	const pos = $derived(tipPosition(at.x, at.y, w, h, vw, vh, 16, span));
</script>

<svelte:window bind:innerWidth={vw} bind:innerHeight={vh} onmousemove={(e) => follow && (at = { x: e.clientX, y: e.clientY })} />

<div class="tip" role="tooltip" bind:offsetWidth={w} bind:offsetHeight={h} style="left: {pos.left}px; top: max({pos.top}px, var(--bar-h, 0px))" {...rest}>
	{@render children()}
</div>

<style>
	.tip {
		position: fixed;
		z-index: 20;
		width: max-content; /* its own width wherever it starts, not squeezed against the right edge, so tipPosition can flip it */
		padding: var(--space-3);
		background: var(--surface);
		border: 1px solid var(--border);
		border-radius: var(--radius);
		box-shadow: var(--shadow-lg);
		pointer-events: none;
	}
</style>
