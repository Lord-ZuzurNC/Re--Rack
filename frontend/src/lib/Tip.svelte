<script lang="ts" generics="T">
	import { onDestroy, type Snippet } from 'svelte';
	import { tipPosition } from '#lib/tip';

	type Anchor = { x: number; y: number; span?: number };
	type Trigger = { value: T; at: Anchor; source: EventTarget };
	let { id, children }: { id: string; children: Snippet<[T]> } = $props();
	let pointer = $state.raw<Trigger | null>(null);
	let focus = $state.raw<Trigger | null>(null);
	let panel = $state.raw<Trigger | null>(null);
	let leaveTimer: ReturnType<typeof setTimeout>;
	const active = $derived(focus ?? panel ?? pointer);

	export function dismiss() {
		clearTimeout(leaveTimer);
		pointer = focus = panel = null;
	}

	export function show(value: T, at: Anchor, source: EventTarget, keyboard = false) {
		const trigger = { value, at, source };
		if (keyboard) focus = trigger;
		else {
			clearTimeout(leaveTimer);
			pointer = trigger;
		}
	}

	export function leave(source: EventTarget, keyboard = false) {
		if (keyboard) {
			if (focus?.source === source) focus = null;
		} else if (pointer?.source === source) {
			// Give the pointer time to cross the gap between the trigger and the panel.
			clearTimeout(leaveTimer);
			leaveTimer = setTimeout(() => (pointer = null), 400);
		}
	}

	onDestroy(() => clearTimeout(leaveTimer));

	let w = $state(0);
	let h = $state(0);
	let vw = $state(0);
	let vh = $state(0);
	const pos = $derived(active && tipPosition(active.at.x, active.at.y, w, h, vw, vh, 16, active.at.span));
</script>

<svelte:window bind:innerWidth={vw} bind:innerHeight={vh} onkeydown={(e) => {
	if (active && e.key === 'Escape') dismiss();
}} />

<div {id} class="tip" role="tooltip" hidden={!active} bind:offsetWidth={w} bind:offsetHeight={h}
	style:left={pos ? `${pos.left}px` : undefined} style:top={pos ? `max(${pos.top}px, var(--bar-h, 0px))` : undefined}
	onpointerenter={() => {
		clearTimeout(leaveTimer);
		panel = active;
	}}
	onpointerleave={() => {
		panel = null;
		if (pointer) leave(pointer.source);
	}}>
	{#if active}{@render children(active.value)}{/if}
</div>

<style>
	.tip {
		position: fixed;
		z-index: 20;
		width: max-content;
		max-width: 100vw;
		max-height: calc(100dvh - var(--bar-h, 0px));
		overflow: hidden;
		padding: var(--space-3);
		background: var(--surface);
		border: 1px solid var(--border);
		border-radius: var(--radius);
		box-shadow: var(--shadow-lg);
	}
</style>
