<script lang="ts">
	// rack-view (DESIGN §10): every rack in scope side by side, front and rear, scrolling
	// horizontally. Hovering (or focusing) an object shows its details in the corner panel.
	// Objects in scope outside any rack are listed below the racks.
	import Views from '#lib/Views.svelte';
	import RackFaces from '#lib/RackFaces.svelte';
	import ItemInfo from '#lib/ItemInfo.svelte';
	import { contentsOf, inScope, type Entry } from '#lib/scope';

	let hovered = $state<Entry | null>(null);
</script>

<Views view="rack-view">
	{#snippet children({ entries, projects, scope, today, breathing })}
		<div class="racks" data-racks>
			{#each entries.filter((e) => e.kind === 'rack' && inScope(e, scope)) as r (r.item.id)}
				<RackFaces {projects} rack={r.item} contents={contentsOf(entries, r.item.id)} lit={scope.items} {breathing} onhover={(e) => (hovered = e)} />
			{:else}
				<p>No rack in scope.</p>
			{/each}
		</div>
		<!-- No rack to draw them in, but in scope all the same: listed so every view shows the whole set. -->
		<section aria-label="In scope outside any rack">
			<h2>In scope outside any rack</h2>
			<ul>
				{#each entries.filter((e) => e.kind !== 'rack' && e.item.parent_type !== 'rack' && inScope(e, scope)) as e (e.kind + e.item.id)}
					<li data-scope={e.kind} onmouseenter={() => (hovered = e)} onmouseleave={() => (hovered = null)}>{e.kind} {e.item.name}, in {e.item.parent_type}</li>
				{:else}
					<li>nothing</li>
				{/each}
			</ul>
		</section>
		<aside aria-label="Hovered object" data-hover>
			{#if hovered}<ItemInfo entry={hovered} {projects} {today} />{:else}Hover an object for its details.{/if}
		</aside>
	{/snippet}
</Views>

<style>
	.racks {
		display: flex;
		gap: 2em;
		overflow-x: auto;
		padding-bottom: 1em;
	}
	aside {
		position: fixed;
		right: 1em;
		bottom: 1em;
		min-width: 18em;
		padding: 0.5em;
		background: #fff;
		border: 1px solid #888;
	}
</style>
