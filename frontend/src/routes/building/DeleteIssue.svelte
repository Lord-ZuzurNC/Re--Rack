<script lang="ts">
	// Why a container could not be deleted: the contents that block it, each linked or inspectable.
	import type { ContainerBlocker } from '#lib/api';
	import { OBJ_PATHS, objectHref, type ObjKind } from '#lib/scope';

	let { issue, buildingId, oninspect, ondismiss }: {
		issue: { title: string; blockers: ContainerBlocker[] };
		buildingId: number;
		oninspect: (blocker: ContainerBlocker) => void;
		ondismiss: () => void;
	} = $props();
</script>

<p role="alert">Cannot delete {issue.title}. Move or delete its contents first.</p>
<ul>
	{#each issue.blockers as child (`${child.kind}:${child.id}`)}
		<li>
			{#if child.kind === 'floor'}
				<a href="?id={buildingId}&floor={child.id}">{child.kind} {child.name}</a>
			{:else if child.kind in OBJ_PATHS}
				<a href={objectHref({ kind: child.kind as ObjKind, item: child })}>{child.kind} {child.name}</a>
			{:else}
				<button type="button" class="small" onclick={() => oninspect(child)}>{child.kind} {child.name}</button>
			{/if}
		</li>
	{/each}
</ul>
<button type="button" class="small" onclick={ondismiss}>Dismiss</button>

<style>
	ul {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-1) var(--space-3);
		max-height: 7rem;
		overflow: auto;
		margin: var(--space-2) 0;
		padding: 0;
		list-style: none;
	}
	/* The page's .ribbon touch-target rule does not reach into this component. */
	@media (pointer: coarse) {
		button {
			min-width: 44px;
			min-height: 44px;
		}
	}
</style>
