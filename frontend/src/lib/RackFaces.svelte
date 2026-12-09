<script lang="ts">
	// A rack's front and rear views (SPEC §7, §10), shared by rack-view and the
	// global-visual hover preview: what columns() puts on each rail, at its U position, filled
	// with its project's color (the neutral grey with none), its name centered in bold sized to
	// its height. Objects out of scope (`lit` given) are dimmed. A U ruler runs between the faces;
	// a half-depth item shows as a dashed ghost on the face it leaves free (not on 2-posts, which
	// have no rear rails). A milestone today: the rack's frame breathes, its project's items carry a
	// static ring, and the caption names it.
	import type { Proposal } from '#lib/requests';
	import { columns, heightU, railsOf, type Placed, type Rail } from '#lib/rack';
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
		ongap?: (u: number, rail: Rail) => void; // a click on an empty face
		onhover?: (e: Entry | null, ev: Event) => void; // ev: where, for a tooltip
	} = $props();

	const height = $derived(rack.height as number);
	const cols = $derived(columns(contents));
	const all = $derived<Entry[]>([{ kind: 'rack', item: rack }, ...contents]);
	const lead = $derived(all.find((e) => breathes(e, breathing)));
	const named = $derived(milestones.filter((m) => all.some((e) => e.item.project_id === m.project_id)));
	const ghosts = (face: 'front' | 'rear') => (face === 'rear' && rack.shape === '2-posts' ? [] : contents.filter((p) => railsOf(p).length && !railsOf(p).includes(face)));
	// The U under a click on the face itself (not on an item): 12px a U, under the face's 2px top border.
	const gap = (ev: MouseEvent, face: Rail) => {
		if (!ongap || ev.target !== ev.currentTarget || (face === 'rear' && rack.shape === '2-posts')) return;
		const top = (ev.currentTarget as HTMLElement).getBoundingClientRect().top + 2;
		ongap(Math.min(height, Math.max(1, height - Math.floor((ev.clientY - top) / 12))), face);
	};
	const hover = (e: Entry | null) => (ev: Event) => onhover?.(e, ev);
</script>

{#snippet thing(e: Entry, style: string)}
	{@const fill = projectFill(e.item.project_id, projects)}
	<a
		href={objectHref(e)}
		class="item"
		class:out={lit && !lit.has(keyOf(e))}
		class:ringed={breathes(e, breathing)}
		data-breathing={breathes(e, breathing)}
		data-item={e.item.name}
		data-in-scope={!lit || lit.has(keyOf(e))}
		data-color={fill.fill}
		style="{style}; --breathe: {fill.fill}; background: {fill.fill}; color: {fill.ink}"
		onmouseenter={hover(e)}
		onfocus={hover(e)}
		onmouseleave={hover(null)}
		onblur={hover(null)}><span>{e.item.name}</span></a
	>
{/snippet}

<figure
	data-rack={rack.name}
	class:breathing={!!lead}
	data-breathing={!!lead}
	style="--breathe: {projectColor(lead?.item.project_id, projects)}"
>
	<figcaption>
		<a class="mono" href="/rack/?id={rack.id}" onmouseenter={hover({ kind: 'rack', item: rack })} onfocus={hover({ kind: 'rack', item: rack })} onmouseleave={hover(null)} onblur={hover(null)}>{rack.name}</a>
		<span class="tabular">{height}U</span>, {rack.shape}, <span class="tabular" data-free-u>{freeU(height, contents)}</span> U free
		{#each named as m (m.id)}
			<span class="milestone" data-milestone style="--swatch: {projectColor(m.project_id, projects)}">Milestone: {m.name} · until {formatDate(m.to)}</span>
		{/each}
	</figcaption>
	<div class="faces">
		{#each ['front', 'rear'] as const as face (face)}
			{#if face === 'rear'}
				<div aria-hidden="true">
					<div class="side">U</div>
					<div class="ruler" style="grid-template-rows: repeat({height * 2}, 6px)">
						{#each { length: height } as _, i (i)}<span style="grid-row: span 2">{height - i}</span>{/each}
					</div>
				</div>
			{/if}
			<div>
				<div class="side">{face === 'front' ? 'Front' : 'Rear'}</div>
				<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions: a mouse shortcut; the form's Position field is the keyboard path -->
				<div class="face" class:picking={ongap} data-face={face} style="grid-template-rows: repeat({height * 2}, 6px)" onclick={(ev) => gap(ev, face)}>
					{#if face === 'rear' && rack.shape === '2-posts'}<span class="note">2-posts: no rear rails</span>{/if}
					{#each ghosts(face) as p (keyOf(p))}
						<span class="ghost" data-ghost={p.item.name} style="grid-row: {gridRow(height, p.item.u_position as number, heightU(p))}"><span>{p.item.name} · {railsOf(p)[0]}</span></span>
					{/each}
					{#each cols[face] as p (keyOf(p))}
						{@render thing(p, `grid-row: ${gridRow(height, p.item.u_position as number, heightU(p))}`)}
					{/each}
					{#each proposed.filter((p) => p.rails.includes(face) && p.u >= 1 && p.u + p.size - 1 <= height) as p (p.label)}
						<span class="proposed" data-proposed={p.label} style="grid-row: {gridRow(height, p.u, p.size)}"><span>{p.label}</span></span>
					{/each}
				</div>
			</div>
		{/each}
	</div>
	{#if cols.off.length}
		<div class="off">0U: {#each cols.off as p (keyOf(p))}{@render thing(p, '')}{' '}{/each}</div>
	{/if}
</figure>

<style>
	figure {
		margin: 0;
		flex: none;
	}
	figcaption {
		margin-bottom: var(--space-2);
		color: var(--muted);
		font-size: 0.9em;
	}
	figcaption > a {
		font-weight: 650;
		font-size: 1.05em;
		margin-right: var(--space-1);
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
		border-left: 4px solid var(--swatch);
		background: var(--surface-2);
		color: var(--text);
		font-weight: 600;
	}
	/* Between the faces, the U numbers, 1 at the bottom; the 2px top border keeps it level with a face's rows. */
	.ruler {
		display: grid;
		border-block: 2px solid transparent;
		font-size: 9px;
		line-height: 12px;
		text-align: center;
		color: var(--muted);
		min-width: 2.2em;
	}
	.side,
	.off {
		font-size: 0.75em;
		font-weight: 650;
		text-transform: uppercase;
		letter-spacing: 0.05em;
		color: var(--muted);
		margin-bottom: var(--space-1);
	}
	.off {
		margin-top: var(--space-2);
	}
	.face {
		display: grid;
		width: 9em;
		border: 2px solid #4a5063;
		border-radius: 4px;
		background: repeating-linear-gradient(#fff 0 11px, #ddd 11px 12px);
		position: relative;
	}
	/* Every item, whatever its kind: filled with its project's color or the neutral grey
	   (inline), the name centered in bold; on a rail, sized to the item's drawn height (12px a
	   U), from 9px at 1U up to 22px from 4U; a 0U one, 1.5U high, at the 9px floor. */
	.item {
		grid-column: 1;
		display: flex;
		align-items: center;
		justify-content: center;
		overflow: hidden;
		font-size: 9px;
		font-weight: 700;
		line-height: 1;
		padding: 0 2px;
		border: 1px solid rgb(0 0 0 / 0.35);
		text-decoration: none;
		white-space: nowrap;
	}
	.face .item {
		container-type: size;
	}
	.face .item span {
		font-size: clamp(9px, 45cqh, 22px);
	}
	.off .item {
		display: inline-flex;
		height: 18px;
		padding: 0 var(--space-2);
		vertical-align: middle;
		text-transform: none;
		letter-spacing: normal;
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
		margin: 1px;
		border: 1px dashed #888;
		background: #ececec;
		color: #555;
		font-size: 9px;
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
		border: 2px dashed var(--accent);
		background: color-mix(in srgb, var(--accent) 20%, transparent);
		color: #000;
		font-size: 9px;
		font-weight: 700;
		white-space: nowrap;
		pointer-events: none;
	}
	.face.picking {
		cursor: crosshair;
	}
	.item.out {
		opacity: 0.3;
	}
	.note {
		position: absolute;
		inset: 40% 0 auto;
		text-align: center;
		font-size: 10px;
		color: #666;
	}
</style>
