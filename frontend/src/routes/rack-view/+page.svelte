<script lang="ts">
	import { getContext } from 'svelte';
	import { canWriteTemplates, type Me } from '#lib/roles';

	const account = getContext<() => Me | undefined>('account');
	const canCreate = $derived(canWriteTemplates(account()?.global_role ?? ''));
	// rack-view (SPEC §10): every rack in scope side by side, front and rear, grouped by
	// building and room, scrolling horizontally (a focusable region: the arrow keys scroll it,
	// "Go to rack" jumps, a line says when racks are hidden either side). Hovering or focusing
	// an item shows its details in a tooltip beside its rack, tied to it by aria-describedby;
	// a left-button press on a rack that moves past isPan drags the row
	// of racks sideways (drag right, view moves left), as the building plan pans (G3); the
	// click the release would fire on an item link is swallowed. Under it, a plain click.
	// Objects in scope outside any rack are listed below the racks.
	import Views from '#lib/Views.svelte';
	import RackFaces from '#lib/RackFaces.svelte';
	import ItemInfo from '#lib/ItemInfo.svelte';
	import Tip from '#lib/Tip.svelte';
	import { anchorOf, besideOf } from '#lib/tip';
	import { chips, contentsOf, groupRacks, inScope, KIND_LABELS, locate, objectHref, placeHref, type Entry } from '#lib/scope';
	import { clipped, isPan } from '#lib/viewport';

	let tip: ReturnType<typeof Tip<Entry>>;
	const hover = (entry: Entry | null, ev: Event) => {
		const source = ev.currentTarget!;
		const keyboard = ev.type === 'focus' || ev.type === 'blur';
		if (entry) tip?.show(entry, besideOf(ev, '[data-rack]') ?? anchorOf(ev), source, keyboard);
		else tip?.leave(source, keyboard);
	};

	let racks = $state<HTMLElement>();
	// What the frame hides either side, said above it.
	let view = $state(0);
	let content = $state(0);
	let left = $state(0);
	const edge = $derived(clipped(left, view, content));
	const jump = (e: SubmitEvent) => {
		e.preventDefault();
		const id = new FormData(e.currentTarget as HTMLFormElement).get('rack');
		const rack = racks?.querySelector(`[data-rack-id="${id}"]`);
		rack?.scrollIntoView({ inline: 'start', block: 'nearest' });
		rack?.querySelector('a')?.focus({ preventScroll: true });
	};
	let grab: { pointer: number; x: number; y: number; left: number; panning: boolean } | null = $state(null);
	let dragged = false; // the press just released panned: swallow its click
	const press = (e: PointerEvent) => {
		if (!e.isPrimary || grab) return;
		dragged = false;
		if (!racks || e.pointerType === 'touch' || e.button !== 0 || !(e.target as Element).closest('[data-rack]')) return;
		grab = { pointer: e.pointerId, x: e.clientX, y: e.clientY, left: racks.scrollLeft, panning: false };
		// Capturing on the pressed element preserves ordinary clicks on links.
		(e.target as Element).setPointerCapture(e.pointerId);
	};
	const drag = (e: PointerEvent) => {
		if (grab?.pointer !== e.pointerId || !racks) return;
		const dx = e.clientX - grab.x;
		if (grab.panning || isPan(dx, e.clientY - grab.y)) {
			grab.panning = true;
			racks.scrollLeft = grab.left - dx;
		}
	};
	const release = (e: PointerEvent) => {
		if (grab?.pointer !== e.pointerId) return;
		dragged = e.type === 'pointerup' && grab.panning;
		grab = null;
	};
	const swallow = (e: Event) => {
		if (dragged && (e as MouseEvent).detail > 0) {
			e.preventDefault();
			e.stopPropagation();
		}
		dragged = false;
	};
	// While a press is held on a rack: no text selection, no native link drag, which would eat the moves.
	const hold = (e: Event) => grab && e.preventDefault();
</script>



<Views view="rack-view">
	{#snippet children({ entries, projects, places, index, scope, filter, today, breathing, milestones })}
		{@const shown = entries.filter((e) => e.kind === 'rack' && inScope(e, scope))}
		<!-- No rack to draw them in, but in scope all the same: listed so every view shows the whole set. -->
		{@const outside = entries.filter((e) => e.kind !== 'rack' && e.item.parent_type !== 'rack' && inScope(e, scope))}
		{@const groups = groupRacks(shown, entries, places, index)}
		{@const active = chips(filter, projects)}
		{#if !shown.length && !outside.length}
			<section class="card" data-empty>
				{#if active.length}
					<p>Nothing matches {active.map((c) => c.label).join(', ')}.</p>
					<a class="button" href="./" data-sveltekit-reset="false">Clear filters</a>
				{:else}
					<p>No rack or object exists yet.</p>
					{#if canCreate}<a class="button" href="/device-list/?kind=rack">Create a rack</a>{/if}
				{/if}
			</section>
		{:else}
			<div class="card">
				<div class="row top">
					<p class="hint">Hover or focus an item for its details.</p>
					{#if shown.length > 1}
						<form class="row" onsubmit={jump}>
							<label>
								Go to rack
								<select name="rack">
									{#each groups as g (g.label)}
										<optgroup label={g.label}>
											{#each g.racks as r (r.item.id)}<option value={r.item.id}>{r.item.name}</option>{/each}
										</optgroup>
									{/each}
								</select>
							</label>
							<button>Go</button>
						</form>
					{/if}
					<p class="hint more" data-more>{edge.before ? '← more racks' : ''}{edge.before && edge.after ? ' · ' : ''}{edge.after ? 'more racks →' : ''}</p>
				</div>
				<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions (Keyboard scrolling and pointer panning.) -->
				<div
					class="racks"
					class:panning={grab?.panning}
					data-racks
					bind:this={racks}
					bind:clientWidth={view}
					onscroll={() => (left = racks?.scrollLeft ?? 0)}
					onpointerdown={press}
					onpointermove={drag}
					onpointerup={release}
					onpointercancel={release}
					onlostpointercapture={release}
					onclickcapture={swallow}
					onselectstart={hold}
					ondragstart={hold}
					role="region"
					aria-label="Racks in scope, by room. Scrolls sideways: arrow keys, or drag a rack."
					tabindex={edge.before || edge.after ? 0 : undefined}
				>
					<div class="strip" bind:clientWidth={content}>
						{#each groups as g (g.label)}
							<section class="group" aria-label={g.label} data-group={g.label}>
								<h2>{g.label}</h2>
								<div class="strip">
									{#each g.racks as r (r.item.id)}
										<RackFaces {projects} rack={r.item} contents={contentsOf(index, r.item.id)} lit={scope.items} {breathing} {milestones} tipId="item-tip" onhover={hover} />
									{/each}
								</div>
							</section>
						{:else}
							<p>No rack in scope.</p>
						{/each}
					</div>
				</div>
			</div>
			<section class="card" aria-labelledby="outside-title">
				<h2 id="outside-title">In scope outside any rack</h2>
				<ul class="list">
					{#each outside as e (e.kind + e.item.id)}
						{@const l = locate(e, entries, places, index)}
						<li data-scope={e.kind}>
							{KIND_LABELS[e.kind]} <a href={objectHref(e)} aria-describedby="item-tip" onmouseenter={(ev) => hover(e, ev)} onmouseleave={(ev) => hover(null, ev)} onfocus={(ev) => hover(e, ev)} onblur={(ev) => hover(null, ev)}>{e.item.name}</a>, in {e.item.parent_type}
							{#if l.holder && placeHref(l)}<a href={placeHref(l)}>{l.holder.name}</a>{:else}{l.holder?.name ?? ''}{/if}{l.room ? `, ${l.room.name}` : ''}
						</li>
					{:else}
						<li>Nothing in scope outside a rack.</li>
					{/each}
				</ul>
			</section>
		{/if}
		<p class="hint" data-legend>
			<span class="key ghost"></span> dashed: the free side of a half-depth item ·
			<span class="key ringed"></span> ringed: its project has a milestone today (the rack breathes) ·
			<span class="key out"></span> hatched: out of scope.
		</p>
		<Tip id="item-tip" bind:this={tip}>
			{#snippet children(entry: Entry)}
				<div data-hover><ItemInfo {entry} {projects} {today} {milestones} rack={entry.kind === 'rack' ? '' : locate(entry, entries, places, index).rack?.name} /></div>
			{/snippet}
		</Tip>
	{/snippet}
</Views>

<style>
	.top {
		justify-content: space-between;
		margin-bottom: var(--space-3);
	}
	.top > * {
		margin-block: 0;
	}
	.racks {
		overflow-x: auto;
	}
	/* The racks, and the groups of them, side by side at their own width. */
	.strip {
		display: grid;
		grid-auto-flow: column;
		column-gap: var(--space-6);
		width: max-content;
	}
	/* Share the heading and caption rows across rooms so the faces start together. */
	.racks > .strip {
		grid-template-rows: auto auto auto;
	}
	.group {
		display: grid;
		grid-row: span 3;
		grid-template-rows: subgrid;
	}
	.group > .strip,
	.group :global([data-rack]) {
		display: grid;
		grid-row: span 2;
		grid-template-rows: subgrid;
	}
	.group + .group {
		padding-left: var(--space-6);
		border-left: 1px solid var(--border);
	}
	/* The place stays in sight while its racks scroll under it. */
	.group h2 {
		position: sticky;
		left: 0;
		width: fit-content;
		margin: 0 0 var(--space-3);
	}
	/* A rack is the handle that drags the row (its links keep their own pointer). */
	.racks :global([data-rack]) {
		cursor: grab;
	}
	.racks.panning :global([data-rack]) {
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
		border: 1px dashed var(--paper-ghost-stroke);
		background: var(--paper-ghost-fill);
	}
	.key.out {
		background: var(--paper-hatch) var(--muted);
	}
	.key.ringed {
		background: var(--accent);
		box-shadow: inset 0 0 0 2px var(--text);
	}
</style>
