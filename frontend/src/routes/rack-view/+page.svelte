<script lang="ts">
	// rack-view (DESIGN §10): every rack in scope side by side, front and rear, scrolling
	// horizontally. Hovering (or focusing) an object shows its details in a tooltip that
	// follows the pointer.
	// Objects in scope outside any rack are listed below the racks.
	import Views from '#lib/Views.svelte';
	import RackFaces from '#lib/RackFaces.svelte';
	import ItemInfo from '#lib/ItemInfo.svelte';
	import Tip from '#lib/Tip.svelte';
	import { anchorOf } from '#lib/tip';
	import { contentsOf, inScope, objectHref, type Entry } from '#lib/scope';

	let hovered = $state<{ entry: Entry; x: number; y: number } | null>(null);
	const hover = (entry: Entry | null, ev: Event) => (hovered = entry && { entry, ...anchorOf(ev) });
</script>

<Views view="rack-view">
	{#snippet children({ entries, projects, scope, today, breathing })}
		<div class="racks card" data-racks>
			{#each entries.filter((e) => e.kind === 'rack' && inScope(e, scope)) as r (r.item.id)}
				<RackFaces {projects} rack={r.item} contents={contentsOf(entries, r.item.id)} lit={scope.items} {breathing} onhover={hover} />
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
		<p class="hint">Hover an object for its details.</p>
		{#if hovered}
			<Tip x={hovered.x} y={hovered.y} aria-label="Hovered object" data-hover><ItemInfo entry={hovered.entry} {projects} {today} /></Tip>
		{/if}
	{/snippet}
</Views>

<style>
	.racks {
		display: flex;
		gap: var(--space-6);
		overflow-x: auto;
	}
	h2 {
		margin-top: 0;
	}
</style>
