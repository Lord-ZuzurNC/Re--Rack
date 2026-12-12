<script lang="ts">
	// A rack's front and rear views (SPEC §7, §10), shared by rack-view and the
	// global-visual hover preview: what columns() puts on each rail, at its U position, filled
	// with its project's color (the neutral grey with none), its name centered in bold sized to
	// its height. Objects out of scope (`lit` given) are hatched with paper. A U ruler runs between the faces;
	// a half-depth item shows as a dashed ghost on the face it leaves free (not on 2-posts, which
	// have no rear rails). A milestone today: the rack's frame breathes, its project's items carry a
	// static ring, and the caption names it.
	import type { Proposal } from '#lib/requests';
	import { columns, heightU, itemLabel, railsOf, type Placed, type Rail } from '#lib/rack';
	import type { Project } from '#lib/ownership';
	import { freeU, gridRow, keyOf, objectHref, projectColor, projectFill, type Entry, type Obj } from '#lib/scope';
	import { breathes, type Milestone } from '#lib/milestones';
	import { formatDate } from '#lib/dates';

	let {
		rack,
		contents,
		projects,
		lit = null,
		breathing = new Set(),
		milestones = [],
		proposed = [],
		level = 3,
		preview = false,
		tipId,
		ongap,
		onhover
	}: {
		rack: Obj;
		contents: Placed[];
		projects: Project[];
		lit?: Set<string> | null; // keyOf of the objects in scope
		breathing?: Set<number>; // projects in a milestone window: the rack breathes, their items are ringed
		milestones?: Milestone[]; // those windows, named in the caption when the rack or an item is theirs
		proposed?: Proposal[]; // slots being asked for: a dashed outline on their rails
		level?: 0 | 2 | 3;
		preview?: boolean;
		tipId?: string;
		ongap?: (u: number, rail: Rail) => void; // a click on an empty face
		onhover?: (e: Entry | null, ev: Event) => void; // ev: where, for a tooltip
	} = $props();

	const height = $derived(rack.height as number);
	const cols = $derived(columns(contents));
	const all = $derived<Entry[]>([{ kind: 'rack', item: rack }, ...contents]);
	const lead = $derived(all.find((e) => breathes(e, breathing)));
	const named = $derived(milestones.filter((m) => all.some((e) => e.item.project_id === m.project_id)));
	const ghosts = (face: 'front' | 'rear') => (face === 'rear' && rack.shape === '2-posts' ? [] : contents.filter((p) => railsOf(p).length && !railsOf(p).includes(face)));
	let pressed: { id: number; x: number; y: number } | null = null;
	// The U under a click on the face itself (not on an item): 12px a U, under the face's 2px top border.
	const gap = (ev: PointerEvent, face: Rail) => {
		const start = pressed;
		pressed = null;
		if (start?.id !== ev.pointerId || Math.hypot(ev.clientX - start.x, ev.clientY - start.y) > 5) return;
		if (!ongap || ev.target !== ev.currentTarget || (face === 'rear' && rack.shape === '2-posts')) return;
		const top = (ev.currentTarget as HTMLElement).getBoundingClientRect().top + 2;
		ongap(Math.min(height, Math.max(1, height - Math.floor((ev.clientY - top) / 12))), face);
	};
	const hover = (e: Entry | null) => (ev: Event) => onhover?.(e, ev);
</script>

<!-- `twin`: the rear copy of an item on both rails, drawn but one link only for keyboard and screen reader. -->
{#snippet thing(e: Placed, style: string, twin = false)}
	{@const fill = projectFill(e.item.project_id, projects)}
	<svelte:element this={preview ? 'span' : 'a'}
		href={preview ? undefined : objectHref(e)}
		aria-label={preview ? undefined : itemLabel(e, rack.name)}
		aria-describedby={!twin && !preview ? tipId : undefined}
		aria-hidden={twin || undefined}
		tabindex={twin ? -1 : undefined}
		class="item"
		class:tall={style !== '' && heightU(e) >= 2}
		class:roomy={style !== '' && heightU(e) > 1}
		class:out={lit && !lit.has(keyOf(e))}
		class:ringed={breathes(e, breathing)}
		data-breathing={breathes(e, breathing)}
		data-item={e.item.name}
		data-in-scope={!lit || lit.has(keyOf(e))}
		data-color={fill.fill}
		style="{style}; --breathe: {fill.fill}; background-color: {fill.fill}; color: {fill.ink}"
		onmouseenter={hover(e)}
		onfocus={hover(e)}
		onmouseleave={hover(null)}
		onblur={hover(null)}><span>{e.item.name}</span></svelte:element
	>
{/snippet}

<figure
	data-rack={rack.name}
	data-rack-id={rack.id}
	class:breathing={!!lead}
	data-breathing={!!lead}
	style="--breathe: {projectColor(lead?.item.project_id, projects)}"
>
	<figcaption>
		<svelte:element this={level && !preview ? `h${level}` : 'div'} class="rack-name">
			{#if preview}
				<span class="mono">{rack.name}</span>
			{:else}
				<a class="mono" href="/rack/?id={rack.id}" aria-describedby={tipId} onmouseenter={hover({ kind: 'rack', item: rack })} onfocus={hover({ kind: 'rack', item: rack })} onmouseleave={hover(null)} onblur={hover(null)}>{rack.name}</a>
			{/if}
		</svelte:element>
		<span class="tabular">{height}U</span>, {rack.shape} · <span class="free tabular"><span data-free-u>{freeU(height, contents)}</span> U free</span>
		{#each named as m (m.id)}
			<span class="milestone" data-milestone style="--swatch: {projectColor(m.project_id, projects)}">Milestone: {m.name} · until <span class="tabular">{formatDate(m.to)}</span></span>
		{/each}
	</figcaption>
	<div>
		<div class="faces">
			{#each ['front', 'rear'] as const as face (face)}
				{#if face === 'rear'}
					<div aria-hidden="true">
						<div class="side">U</div>
						<div class="ruler tabular" style="grid-template-rows: repeat({height * 2}, 6px)">
							{#each { length: height } as _, i (i)}<span class:major={(height - i) % 5 === 0} style="grid-row: span 2">{height - i}</span>{/each}
						</div>
					</div>
				{/if}
				<div role="group" aria-label={face === 'front' ? 'Front' : 'Rear'}>
					<div class="side" aria-hidden="true">{face === 'front' ? 'Front' : 'Rear'}</div>
					<div class="face" role="presentation" class:picking={ongap} data-face={face} style="grid-template-rows: repeat({height * 2}, 6px)"
						onpointerdown={(ev) => {
							if (ongap && ev.isPrimary && ev.button === 0 && ev.target === ev.currentTarget)
								pressed = { id: ev.pointerId, x: ev.clientX, y: ev.clientY };
						}}
						onpointercancel={() => (pressed = null)}
						onpointerup={(ev) => gap(ev, face)}>
						{#if face === 'rear' && rack.shape === '2-posts'}<span class="note">2-posts: no rear rails</span>{/if}
						{#each ghosts(face) as p (keyOf(p))}
							<span class="ghost" class:roomy={heightU(p) > 1} data-ghost={p.item.name} style="grid-row: {gridRow(height, p.item.u_position as number, heightU(p))}"><span>{p.item.name} · {railsOf(p)[0]}</span></span>
						{/each}
						{#each cols[face] as p (keyOf(p))}
							{@render thing(p, `grid-row: ${gridRow(height, p.item.u_position as number, heightU(p))}`, face === 'rear' && railsOf(p).includes('front'))}
						{/each}
						{#each proposed.filter((p) => p.rails.includes(face) && p.u >= 1 && p.u + p.size - 1 <= height) as p (p.label)}
							<span class="proposed" class:roomy={p.size > 1} data-proposed={p.label} style="grid-row: {gridRow(height, p.u, p.size)}"><span>{p.label}</span></span>
						{/each}
					</div>
				</div>
			{/each}
		</div>
		{#if cols.off.length}
			<div class="off" role="group" aria-label="0U">
				<div class="side" aria-hidden="true">0U</div>
				<div class="strip">{#each cols.off as p (keyOf(p))}{@render thing(p, '')}{/each}</div>
			</div>
		{/if}
	</div>
</figure>

<style>
	/* As wide as its faces: a long name or milestone wraps instead of pushing the next rack away. */
	figure {
		margin: 0;
		flex: none;
		width: min-content;
	}
	figcaption {
		margin-bottom: var(--space-2);
		color: var(--muted);
		font-size: 0.9em;
	}
	/* The rack's name, a heading to jump by; two lines at most. */
	.rack-name {
		display: -webkit-box;
		-webkit-box-orient: vertical;
		-webkit-line-clamp: 2;
		line-clamp: 2;
		overflow: hidden;
		margin: 0;
		font-weight: 650;
		font-size: 1.05em;
	}
	/* What the caption is read for; height and shape stay muted. */
	.free {
		color: var(--text);
		font-weight: 600;
	}
	.faces {
		display: flex;
		gap: var(--space-1);
	}
	.milestone {
		display: block;
		width: fit-content;
		margin-top: var(--space-1);
		padding: 0 var(--space-2);
		border: 1px solid var(--swatch);
		background: var(--surface-2);
		color: var(--text);
		font-weight: 600;
	}
	/* Between the faces, the U numbers, 1 at the bottom; the 2px top border keeps it level with a face's rows. */
	.ruler {
		display: grid;
		border-block: 2px solid transparent;
		font-size: 11px;
		line-height: 12px;
		text-align: center;
		color: var(--muted);
		min-width: 2.2em;
	}
	.ruler .major { color: var(--text); font-weight: 600; }
	.face :focus-visible { outline-color: var(--focus-on-paper); }
	.side {
		font-size: 0.85em;
		font-weight: 650;
		text-transform: uppercase;
		letter-spacing: 0.05em;
		color: var(--muted);
		margin-bottom: var(--space-1);
	}
	.off {
		margin-top: var(--space-2);
	}
	/* The items off the U grid, on a strip of the same paper under the faces. */
	.strip {
		display: flex;
		flex-wrap: wrap;
		gap: 2px;
		padding: 2px;
		border: 2px solid var(--paper-frame);
		border-radius: 4px;
		background: var(--paper);
	}
	.face {
		display: grid;
		width: 11em;
		border: 2px solid var(--paper-frame);
		border-radius: 4px;
		background: repeating-linear-gradient(var(--paper) 0 11px, var(--paper-u-line) 11px 12px);
		position: relative;
	}
	/* Every item, whatever its kind: filled with its project's color or the neutral grey
	   (inline), the name centered in bold; on a rail, sized to the item's drawn height (12px a
	   U) and to its width, from 10px at 1U up to 22px, on two lines from 2U; a 0U one, 1.5U high,
	   at 11px. */
	.item {
		grid-column: 1;
		display: flex;
		align-items: center;
		justify-content: center;
		overflow: hidden;
		font-size: 10px;
		font-weight: 700;
		line-height: 1;
		padding: 0 2px;
		border: 1px solid var(--paper-item-border);
		text-decoration: none;
		white-space: nowrap;
	}
	.face .item {
		container-type: size;
	}
	.face .item span {
		font-size: clamp(10px, min(45cqh, 11cqw), 22px);
	}
	.face .item.roomy span {
		font-size: clamp(11px, min(45cqh, 11cqw), 22px);
	}
	.face .item.tall span {
		display: -webkit-box;
		-webkit-box-orient: vertical;
		-webkit-line-clamp: 2;
		line-clamp: 2;
		white-space: normal;
		overflow-wrap: anywhere;
		text-align: center;
	}
	.off .item {
		height: 18px;
		font-size: 11px;
		padding: 0 var(--space-2);
	}
	.item span {
		overflow: hidden;
		text-overflow: ellipsis;
	}
	/* Its project is in a milestone window: a static ring in its ink (the frame does the breathing). */
	.item.ringed {
		box-shadow: inset 0 0 0 2px currentColor;
	}
	/* The rear (or front) of a half-depth item mounted on the other rail: kept free, not usable. */
	.ghost {
		grid-column: 1;
		display: flex;
		align-items: center;
		justify-content: center;
		overflow: hidden;
		margin: 0 1px; /* none above or below: a 1U ghost keeps 10px for its name */
		border: 1px dashed var(--paper-ghost-stroke);
		background: var(--paper-ghost-fill);
		color: var(--paper-ghost-ink);
		font-size: 10px;
		line-height: 1;
		white-space: nowrap;
	}
	.face.picking .ghost {
		pointer-events: none;
	}
	.ghost span {
		overflow: hidden;
		text-overflow: ellipsis;
	}
	/* The slot a request asks for: over whatever is there, so a clash shows. */
	.proposed {
		grid-column: 1;
		z-index: 1;
		display: flex;
		align-items: center;
		justify-content: center;
		overflow: hidden;
		border: 1px dashed var(--plan-selection);
		background: var(--paper-selection-fill);
		color: var(--plan-paper-ink);
		font-size: 10px;
		font-weight: 700;
		line-height: 1;
		white-space: nowrap;
		pointer-events: none;
	}
	.ghost.roomy,
	.proposed.roomy {
		font-size: 11px;
	}
	.proposed span {
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.face.picking {
		cursor: crosshair;
	}
	/* Out of scope: its color kept under a hatch of paper, its name on a patch of that color. */
	.item.out {
		background-image: var(--paper-hatch);
	}
	.item.out span {
		padding: 0 2px;
		background: var(--breathe);
	}
	.note {
		position: absolute;
		inset: 40% 0 auto;
		text-align: center;
		font-size: 10px;
		color: var(--paper-note-ink);
	}
</style>
