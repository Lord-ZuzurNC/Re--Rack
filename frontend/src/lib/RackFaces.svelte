<script lang="ts">
	// A rack's front and rear views (DESIGN §7, §10), shared by rack-view and the
	// global-visual hover preview: what columns() puts on each rail, at its U position, filled
	// with its project's color, its name centered in bold sized to its height (a neutral body
	// and a grey stripe with no project). Objects out of scope (`lit` given) are dimmed.
	import { columns, heightU, type Placed } from '#lib/rack';
	import type { Project } from '#lib/ownership';
	import { freeU, gridRow, keyOf, objectHref, projectColor, projectFill, type Entry, type Obj } from '#lib/scope';
	import { breathes } from '#lib/milestones';

	let {
		rack,
		contents,
		projects,
		lit = null,
		breathing = new Set(),
		onhover
	}: {
		rack: Obj;
		contents: Placed[];
		projects: Project[];
		lit?: Set<string> | null; // keyOf of the objects in scope
		breathing?: Set<number>; // projects in a milestone window: their objects pulse
		onhover?: (e: Entry | null, ev: Event) => void; // ev: where, for a tooltip
	} = $props();

	const height = $derived(rack.height as number);
	const cols = $derived(columns(contents));
	const hover = (e: Entry | null) => (ev: Event) => onhover?.(e, ev);
</script>

{#snippet thing(e: Entry, style: string)}
	{@const owned = projectFill(e.item.project_id, projects)}
	<a
		href={objectHref(e)}
		class="item"
		class:owned
		class:out={lit && !lit.has(keyOf(e))}
		class:breathing={breathes(e, breathing)}
		data-breathing={breathes(e, breathing)}
		data-item={e.item.name}
		data-in-scope={!lit || lit.has(keyOf(e))}
		data-color={projectColor(e.item.project_id, projects)}
		style="{style}; border-left-color: {projectColor(e.item.project_id, projects)}; --breathe: {projectColor(e.item.project_id, projects)}{owned ? `; background: ${owned.fill}; color: ${owned.ink}` : ''}"
		onmouseenter={hover(e)}
		onfocus={hover(e)}
		onmouseleave={hover(null)}
		onblur={hover(null)}><span>{e.item.name}</span></a
	>
{/snippet}

<figure
	data-rack={rack.name}
	class:breathing={breathes({ kind: 'rack', item: rack }, breathing)}
	data-breathing={breathes({ kind: 'rack', item: rack }, breathing)}
	style="--breathe: {projectColor(rack.project_id, projects)}"
>
	<figcaption>
		<a href="/rack/?id={rack.id}" onmouseenter={hover({ kind: 'rack', item: rack })} onfocus={hover({ kind: 'rack', item: rack })} onmouseleave={hover(null)} onblur={hover(null)}>{rack.name}</a>
		<span class="tabular">{height}U</span>, {rack.shape}, <span class="tabular" data-free-u>{freeU(height, contents)}</span> U free
	</figcaption>
	<div class="faces">
		{#each ['front', 'rear'] as const as face (face)}
			<div>
				<div class="side">{face === 'front' ? 'Front' : 'Rear'}</div>
				<div class="face" data-face={face} style="grid-template-rows: repeat({height * 2}, 6px)">
					{#if face === 'rear' && rack.shape === '2-posts'}<span class="note">2-posts: no rear rails</span>{/if}
					{#each cols[face] as p (keyOf(p))}
						{@render thing(p, `grid-row: ${gridRow(height, p.item.u_position as number, heightU(p))}`)}
					{/each}
				</div>
			</div>
		{/each}
	</div>
	{#if cols.off.length}
		<div class="off">0U: {#each cols.off as p (keyOf(p))}{@render thing(p, 'display: inline-block')}{' '}{/each}</div>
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
		gap: var(--space-3);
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
	.item {
		grid-column: 1;
		overflow: hidden;
		font-size: 10px;
		line-height: 1;
		padding: 0 2px;
		background: #f2f2f2;
		border: 1px solid #888;
		border-left: 6px solid;
		color: #111;
		text-decoration: none;
		white-space: nowrap;
	}
	/* Owned by a project: filled with its color (inline), the name centered in bold; on a
	   rail, sized to the item's drawn height (12px a U), from 9px at 1U up to 22px from 4U. */
	.item.owned {
		display: flex;
		align-items: center;
		justify-content: center;
		font-weight: 700;
		border-color: rgb(0 0 0 / 0.35);
	}
	.face .item.owned {
		container-type: size;
	}
	.face .item.owned span {
		font-size: clamp(9px, 45cqh, 22px);
	}
	.item span {
		overflow: hidden;
		text-overflow: ellipsis;
	}
	.item.out {
		opacity: 0.3;
	}
	/* DESIGN §10 "breathing": a slow pulse of the project's color around the object. */
	.breathing {
		outline: 3px solid transparent;
		outline-offset: 1px;
		animation: breathe 2.4s ease-in-out infinite;
	}
	@keyframes breathe {
		50% {
			outline-color: var(--breathe);
		}
	}
	@media (prefers-reduced-motion: reduce) {
		.breathing {
			animation: none;
			outline-color: var(--breathe);
		}
	}
	.note {
		position: absolute;
		inset: 40% 0 auto;
		text-align: center;
		font-size: 10px;
		color: #666;
	}
</style>
