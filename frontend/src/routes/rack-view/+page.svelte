<script lang="ts">
	// rack-view (SPEC §10): every rack in scope side by side, front and rear, scrolling
	// horizontally. Hovering (or focusing) an object shows its details in a tooltip that
	// follows the pointer. A left-button press on a rack that moves past isPan drags the row
	// of racks sideways (drag right, view moves left), as the building plan pans (G3); the
	// click the release would fire on an item link is swallowed. Under it, a plain click.
	// Objects in scope outside any rack are listed below the racks.
	import Views from '#lib/Views.svelte';
	import RackFaces from '#lib/RackFaces.svelte';
	import ItemInfo from '#lib/ItemInfo.svelte';
	import Tip from '#lib/Tip.svelte';
	import { anchorOf } from '#lib/tip';
	import { contentsOf, inScope, objectHref, type Entry } from '#lib/scope';
	import { isPan } from '#lib/viewport';

	let hovered = $state<{ entry: Entry; x: number; y: number } | null>(null);
	const hover = (entry: Entry | null, ev: Event) => (hovered = entry && { entry, ...anchorOf(ev) });

	let racks = $state<HTMLElement>();
	let grab: { x: number; y: number; left: number; panning: boolean } | null = $state(null);
	let dragged = false; // the press just released panned: swallow its click
	const press = (e: MouseEvent) => {
		dragged = false;
		if (racks && e.button === 0 && (e.target as Element).closest('[data-rack]')) grab = { x: e.clientX, y: e.clientY, left: racks.scrollLeft, panning: false };
	};
	const drag = (e: MouseEvent) => {
		if (!grab || !racks) return;
		const dx = e.clientX - grab.x;
		if (grab.panning || isPan(dx, e.clientY - grab.y)) {
			grab.panning = true;
			racks.scrollLeft = grab.left - dx;
		}
	};
	const release = () => {
		dragged = !!grab?.panning;
		grab = null;
	};
	const swallow = (e: Event) => {
		if (dragged) {
			e.preventDefault();
			e.stopPropagation();
		}
		dragged = false;
	};
	// While a press is held on a rack: no text selection, no native link drag, which would eat the moves.
	const hold = (e: Event) => grab && e.preventDefault();
</script>

<svelte:window onmousemove={drag} onmouseup={release} />

<Views view="rack-view">
	{#snippet children({ entries, projects, scope, today, breathing, milestones })}
		<div
			class="racks card"
			class:panning={grab?.panning}
			data-racks
			bind:this={racks}
			onmousedown={press}
			onclickcapture={swallow}
			onselectstart={hold}
			ondragstart={hold}
			role="presentation"
		>
			{#each entries.filter((e) => e.kind === 'rack' && inScope(e, scope)) as r (r.item.id)}
				<RackFaces {projects} rack={r.item} contents={contentsOf(entries, r.item.id)} lit={scope.items} {breathing} {milestones} onhover={hover} />
			{:else}
				<p>No rack in scope.</p>
			{/each}
		</div>
		<!-- No rack to draw them in, but in scope all the same: listed so every view shows the whole set. -->
		<section class="card" aria-label="In scope outside any rack">
			<h2>In scope outside any rack</h2>
			<ul class="list">
				{#each entries.filter((e) => e.kind !== 'rack' && e.item.parent_type !== 'rack' && inScope(e, scope)) as e (e.kind + e.item.id)}
					<li data-scope={e.kind} onmouseenter={(ev) => hover(e, ev)} onmouseleave={(ev) => hover(null, ev)}>{e.kind} <a href={objectHref(e)}>{e.item.name}</a>, in {e.item.parent_type}</li>
				{:else}
					<li>nothing</li>
				{/each}
			</ul>
		</section>
		<p class="hint" data-legend>
			Hover an object for its details. <span class="key ghost"></span> dashed: the free side of a half-depth item ·
			<span class="key ringed"></span> ringed: its project has a milestone today (the rack breathes) ·
			<span class="key out"></span> hatched: out of scope.
		</p>
		{#if hovered}
			<Tip x={hovered.x} y={hovered.y} aria-label="Hovered object" data-hover><ItemInfo entry={hovered.entry} {projects} {today} {milestones} /></Tip>
		{/if}
	{/snippet}
</Views>

<style>
	.racks {
		display: flex;
		gap: var(--space-6);
		overflow-x: auto;
	}
	.racks.panning {
		cursor: grabbing;
	}
	h2 {
		margin-top: 0;
	}
	.key {
		display: inline-block;
		width: 1.6em;
		height: 0.9em;
		vertical-align: -0.1em;
	}
	.key.ghost {
		border: 1px dashed #888;
		background: #ececec;
	}
	.key.out {
		background: repeating-linear-gradient(135deg, var(--paper) 0 2px, var(--muted) 2px 6px);
	}
	.key.ringed {
		background: var(--accent);
		box-shadow: inset 0 0 0 2px var(--text);
	}
</style>
