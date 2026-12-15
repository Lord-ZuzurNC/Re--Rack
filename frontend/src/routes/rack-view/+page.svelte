<script lang="ts">
	import { getContext, onMount } from 'svelte';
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
	import { page } from '$app/state';
	import RackKey from '#lib/RackKey.svelte';
	import Views from '#lib/Views.svelte';
	import RackFaces from '#lib/RackFaces.svelte';
	import ItemInfo from '#lib/ItemInfo.svelte';
	import Tip from '#lib/Tip.svelte';
	import { anchorOf, besideOf } from '#lib/tip';
	import { chips, contentsOf, groupRacks, inScope, KIND_LABELS, locate, objectHref, placeHref, projectColor, type Entry, type Obj } from '#lib/scope';
	import { api } from '#lib/api';
	import { loadTask } from '#lib/load.svelte';
	import Load from '#lib/Load.svelte';
	import { goto } from '$app/navigation';
	import { itemReserveHref, pendingSlots, slotReserveHref, type Request } from '#lib/requests';
	import type { Project } from '#lib/ownership';
	import type { Rail } from '#lib/rack';
	import { clipped, isPan } from '#lib/viewport';

	let requests = $state<Request[]>([]);
	let fileable = $state<Project[]>([]);
	let phoneFace = $state<Rail>('front');
	let phone = $state(false);
	const requestLoad = loadTask(() => api<Request[]>('GET', 'requests'), (value) => { requests = value; }, () => { void goto('/login/'); });
	const filingLoad = loadTask(() => api<Project[]>('GET', 'me/projects'), (value) => { fileable = value; }, () => { void goto('/login/'); });
	onMount(() => {
		void requestLoad.run();
		void filingLoad.run();
		const breakpoint = matchMedia('(max-width: 45rem)');
		const update = () => { phone = breakpoint.matches; };
		update();
		breakpoint.addEventListener('change', update);
		return () => breakpoint.removeEventListener('change', update);
	});

	function reserveItem(entry: Entry, rack?: Obj) {
		if (rack && !slotReserveHref('rack', rack, fileable)) return null;
		const href = itemReserveHref(entry.kind, entry.item, fileable);
		return href && withReturn(href);
	}

	const withReturn = (href: string) => href + '&return=' + encodeURIComponent('/rack-view/' + page.url.search);
	$effect(() => {
		void page.url.search;
		tip?.dismiss();
	});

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
	let hidden = $state({ before: 0, after: 0 });
	function measure() {
		if (!racks) return;
		left = racks.scrollLeft;
		const frame = racks.getBoundingClientRect();
		const boxes = [...racks.querySelectorAll('[data-rack-id]')].map((rack) => rack.getBoundingClientRect());
		hidden = { before: boxes.filter((box) => box.left + box.width / 2 < frame.left).length,
			after: boxes.filter((box) => box.right - box.width / 2 > frame.right).length };
	}
	$effect(() => {
		void view;
		void content;
		void phoneFace;
		measure();
	});
	const jump = (e: Event) => {
		const select = e.currentTarget as HTMLSelectElement;
		const id = Number(select.value);
		if (!id) return;
		tip?.dismiss();
		const rack = racks?.querySelector(`[data-rack-id="${id}"]`);
		rack?.scrollIntoView({ inline: 'start', block: 'nearest' });
		if (rack) {
			rack.classList.add('jumped');
			setTimeout(() => rack.classList.remove('jumped'), 1800);
		}
		select.value = '';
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
		{@const owners = new Set(entries.filter((e) => inScope(e, scope)).map((e) => e.item.project_id))}
		<Load task={requestLoad} label="Pending requests" />
		<Load task={filingLoad} label="Available projects" />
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
			{#if shown.length}<div class="card rack-card">
				<div class="row top">
					<p class="hint"><span class="fine">Point to an item for details.{#if shown.some(e => slotReserveHref('rack', e.item, fileable))} Point to a free row to request space.{/if}</span><span class="coarse">Tap an item for details.</span></p>
					{#if shown.length > 1}
						<label>
							Go to rack
							<select onchange={jump}>
								<option value="">Choose a rack</option>
								{#each groups as g (g.label)}
									<optgroup label={g.label}>
										{#each g.racks as r (r.item.id)}<option value={r.item.id}>{r.item.name}</option>{/each}
									</optgroup>
								{/each}
							</select>
						</label>
					{/if}
					{#if shown.some(e => e.item.shape !== '2-posts')}
					<div class="tabs face-toggle" role="group" aria-label="Rack face">
						{#each ['front', 'rear'] as const as rail (rail)}
							<button type="button" aria-pressed={phoneFace === rail} onclick={() => { phoneFace = rail; tip?.dismiss(); }}>{rail === 'front' ? 'Front' : 'Rear'}</button>
						{/each}
					</div>
					{/if}
				</div>
				<details>
					<summary>Rack key and project colours</summary>
					<RackKey filtered />
					<ul class="project-key" aria-label="Project colours">
					{#each projects.filter((project) => owners.has(project.id)) as project (project.id)}
						<li><span class="swatch" style:background={projectColor(project.id, projects)}></span> {project.project_name} (<span class="mono">{project.tag}</span>)</li>
					{/each}
					<li><span class="swatch" style:background={projectColor(null, projects)}></span> Grey: no project</li>
				</ul>
				</details>
				{#if hidden.before || hidden.after}
					<div class="row more" data-more>
						{#if hidden.before}<button type="button" onclick={() => racks?.scrollBy(-view, 0)}>← {hidden.before} more {hidden.before === 1 ? 'rack' : 'racks'}</button>{/if}
						{#if hidden.after}<button type="button" onclick={() => racks?.scrollBy(view, 0)}>{hidden.after} more {hidden.after === 1 ? 'rack' : 'racks'} →</button>{/if}
					</div>
				{/if}
				<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions (Keyboard scrolling and pointer panning.) -->
				<div
					class="racks"
					class:panning={grab?.panning}
					class:clipped-before={edge.before}
					class:clipped-after={edge.after}
					data-racks
					bind:this={racks}
					bind:clientWidth={view}
					onscroll={measure}
					onpointerdown={press}
					onpointermove={drag}
					onpointerup={release}
					onpointercancel={release}
					onlostpointercapture={release}
					onclickcapture={swallow}
					onselectstart={hold}
					ondragstart={hold}
					role="region"
					aria-label="Racks by room. Scrolls sideways: arrow keys, or drag a rack."
					tabindex={edge.before || edge.after ? 0 : undefined}
				>
					<div class="strip" bind:clientWidth={content}>
						{#each groups as g (g.label)}
							<section class="group" aria-label={g.label} data-group={g.label}>
								<h2>{g.label}</h2>
								<div class="strip">
									{#each g.racks as r (r.item.id)}
										<RackFaces {projects} rack={r.item} contents={contentsOf(index, r.item.id)} lit={scope.items} {breathing} {milestones} {today}
											{phoneFace} {phone} requestSpace tipId="item-tip" onhover={hover}
											proposed={pendingSlots(requests, r.item.id)}
											ongap={slotReserveHref('rack', r.item, fileable) ? (u, rail) => {
												const href = slotReserveHref('rack', r.item, fileable, { u, rail });
												if (href) void goto(withReturn(href));
											} : undefined} />
									{/each}
								</div>
							</section>
						{:else}
							<p>No rack in scope.</p>
						{/each}
					</div>
				</div>
			</div>{/if}
			{#if outside.length}<section class="card" aria-labelledby="outside-title">
				<h2 id="outside-title">Objects outside racks</h2>
				<ul class="list">
					{#each outside as e (e.kind + e.item.id)}
						{@const l = locate(e, entries, places, index)}
						<li data-scope={e.kind}>
							{KIND_LABELS[e.kind]} <a class="mono" href={objectHref(e)} aria-describedby="item-tip" onmouseenter={(ev) => hover(e, ev)} onmouseleave={(ev) => hover(null, ev)} onfocus={(ev) => hover(e, ev)} onblur={(ev) => hover(null, ev)} onclick={(ev) => {
								if (!(ev instanceof PointerEvent) || ev.pointerType !== 'touch') return;
								ev.preventDefault();
								hover(e, ev);
							}}>{e.item.name}</a>, in {e.item.parent_type}
							{#if l.holder && placeHref(l)}<a href={placeHref(l)}>{l.holder.name}</a>{:else}{l.holder?.name ?? ''}{/if}{l.room ? `, ${l.room.name}` : ''}
						</li>
					{/each}
				</ul>
			</section>{/if}
		{/if}
		<Tip id="item-tip" bind:this={tip} interactive bottomSheet={phone}>
			{#snippet children(entry: Entry)}
				{@const reserve = reserveItem(entry, locate(entry, entries, places, index).rack)}
				<div data-hover>
					<div class="row"><a class="button" href={objectHref(entry)}>Open <span class="mono">{entry.item.name}</span></a>
						{#if reserve}<a class="button" href={reserve} data-reserve>Reserve</a>{/if}
						{#if phone}<button onclick={() => tip.close()}>Close</button>{/if}
					</div>
					<ItemInfo {entry} {projects} {today} {milestones} rack={entry.kind === 'rack' ? '' : locate(entry, entries, places, index).rack?.name} />
					<p class="hint fine">Press ↓ to focus the actions, then Tab to move between them. Escape closes details.</p>
				</div>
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
		padding: var(--space-2);
		border-inline: 1px solid transparent;
	}
	.racks.clipped-before { border-inline-start-color: var(--border-strong); }
	.racks.clipped-after { border-inline-end-color: var(--border-strong); }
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
	.coarse { display: none; }
	@media (pointer: coarse) {
		.fine { display: none; }
		.coarse { display: inline; }
	}
	.racks :global(.jumped) { outline: 2px solid var(--accent-text); }
	.rack-card { padding-top: var(--space-3); }
	.project-key { display: flex; flex-wrap: wrap; gap: var(--space-2) var(--space-4); padding: 0; list-style: none; }
	.more { justify-content: flex-end; }
	.face-toggle { display: none; }
	@media (max-width: 45rem) {
		.face-toggle { display: flex; }
		.rack-card { padding-inline: var(--space-3); }
	}
</style>
