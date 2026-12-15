<script lang="ts">
	let { filtered = false }: { filtered?: boolean } = $props();
</script>

<ul data-legend aria-label="Rack symbols">
	<li><span class="ghost"></span>Opposite rail of a half-depth item</li>
	<li><span class="pending"></span>Pending request</li>
	{#if !filtered}<li><span class="picked"></span>Picked position</li>{/if}
	<li><span class="ring"></span>Frozen for a milestone</li>
	{#if filtered}<li><span class="out"></span>Outside the filter</li>{/if}
	<li><span>◆</span>Reserved or upcoming</li>
	<li><span>◆!</span>Ends within seven days</li>
</ul>

<style>
	ul {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(100%, 16rem), 1fr));
		gap: var(--space-2);
		list-style: none;
		padding: 0;
	}
	li { display: flex; align-items: center; gap: var(--space-2); }
	span {
		flex: none;
		width: 2em;
		height: 1.3em;
		text-align: center;
		line-height: 1.3;
		background: var(--paper);
		color: var(--plan-paper-ink);
	}
	.ghost { border: 1px dashed var(--paper-ghost-stroke); background: var(--paper-ghost-fill); }
	.pending { border: 1px dashed var(--paper-pending); background: var(--paper-pending-fill); }
	.picked { border: 2px solid var(--plan-selection); }
	.ring { border: 2px solid currentColor; background: var(--paper-u-line); }
	.out { background: var(--paper-hatch) var(--paper-ghost-ink); }
</style>
