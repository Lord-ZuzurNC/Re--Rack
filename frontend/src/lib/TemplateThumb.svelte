<script lang="ts">
	// A template's first floor in miniature (SPEC §15): its walls, rooms and rack-spaces, a
	// rack-space holding a rack filled. Seen before using it, on Templates and home's New building.
	import { thumbnail, type Layout } from '#lib/templates';

	let { layout, label, large = false }: { layout: Layout; label: string; large?: boolean } = $props();
	const th = $derived(thumbnail(layout));
	// A tenth of the box as margin, so the walls' stroke is not cut.
	const pad = $derived(th ? Math.max(th.box.w, th.box.h) / 20 : 0);
</script>

{#if th}
	<svg class="thumb" class:large viewBox="{th.box.x - pad} {th.box.y - pad} {th.box.w + 2 * pad} {th.box.h + 2 * pad}" role="img" aria-label={label} data-thumb>
		<polyline class="walls" points={th.walls} />
		{#each th.rooms as r, i (i)}<polygon class="room" points={r} />{/each}
		{#each th.racks as r, i (i)}<polygon class="rack" class:full={r.full} points={r.points} />{/each}
	</svg>
{:else}
	<span class="thumb none muted" class:large data-thumb>no plan</span>
{/if}

<style>
	.thumb {
		display: block;
		width: 6rem;
		height: 4rem;
	}
	.thumb.large { width: 100%; height: 12rem; }
	.none {
		display: grid;
		place-items: center;
		font-size: 0.8em;
		border: 1px dashed var(--border);
		border-radius: var(--radius);
	}
	polyline,
	polygon {
		vector-effect: non-scaling-stroke;
		stroke-linejoin: round;
	}
	.walls {
		fill: none;
		stroke: var(--text);
		stroke-width: 1.5;
	}
	.room {
		fill: var(--surface-2);
		stroke: var(--muted);
		stroke-width: 1;
	}
	/* Neutral ink, not Mauve (One Accent Rule): a full rack is filled, an empty one outlined. */
	.rack {
		fill: none;
		stroke: var(--text);
		stroke-width: 1;
	}
	.rack.full {
		fill: var(--muted);
	}
</style>
