<script lang="ts">
	// A rack's front and rear views (SPEC §7, §10), shared by rack-view and the
	// global-visual hover preview: what columns() puts on each rail, at its U position, filled
	// with its project's color (the neutral grey with none), its name centered in semibold sized to
	// its height. Objects out of scope (`lit` given) are hatched with paper. A U ruler runs between the faces;
	// a half-depth item shows as a dashed ghost on the face it leaves free (not on 2-posts, which
	// have no rear rails). During a milestone the project's items carry a
	// static ring, and the caption names it.
	import type { Proposal } from '#lib/requests';
	import { columns, heightU, itemLabel, railsOf, type Placed, type Rail } from '#lib/rack';
	import type { Project } from '#lib/ownership';
	import { freeU, freeRuns, largestRun, reservationStatus, gridRow, keyOf, objectHref, projectColor, projectFill, type Entry, type Obj } from '#lib/scope';
	import { isPan } from '#lib/viewport';
	import { breathes, type Milestone } from '#lib/milestones';
	import { formatURange, pendingAt } from '#lib/rack-planning';
	import { formatDate, utcDay } from '#lib/dates';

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
		requestPreview = false,
		compact = false,
		subject,
		openRuns = [],
		onrun,
		offProposed = [],
		tipId,
		phoneFace,
		phone = false,
		currentRack = false,
		railSummary = false,
		today = utcDay(),
		requestSpace = false,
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
		requestPreview?: boolean;
		compact?: boolean;
		subject?: string;
		openRuns?: { run: import('./scope').Run; rail: Rail }[];
		onrun?: (u: number, rail: Rail) => void;
		offProposed?: string[];
		tipId?: string;
		phoneFace?: Rail;
		phone?: boolean;
		currentRack?: boolean;
		railSummary?: boolean;
		today?: string;
		requestSpace?: boolean;
		ongap?: (u: number, rail: Rail, box?: DOMRect) => void; // a click on an empty face
		onhover?: (e: Entry | null, ev: Event) => void; // ev: where, for a tooltip
	} = $props();

	const height = $derived(rack.height as number);
	const twoPost = $derived(rack.shape === '2-posts');
	const claims = $derived(proposed.filter((p) => p.label.startsWith('#')));
	const largest = $derived(largestRun(height, contents, claims));
	const asked = $derived(freeRuns(height, contents, claims).reduce((sum, run) => sum + run.pendingU, 0));
	// Split only at claim boundaries, so partial overlaps keep their exact footprint.
	function markings(face: Rail) {
		const slots = proposed.filter(p => p.rails.includes(face) && p.u >= 1 && p.u + p.size <= height + 1);
		const borders = [...new Set(slots.flatMap(p => [p.u, p.u + p.size]))].sort((a, b) => a - b);
		return borders.slice(1).flatMap((end, i) => {
			const u = borders[i];
			const active = slots.filter(p => p.u <= u && p.u + p.size >= end);
			const picked = active.find(p => !p.label.startsWith('#'));
			const ids = pendingAt(claims, u, face);
			const label = picked?.label ?? (active.length === 1 ? active[0].label : ids.join(', '));
			return active.length ? [{ u, size: end - u, label, ids, picked: !!picked }] : [];
		});
	}
	const positions = $derived(requestSpace && ongap ? (['front', 'rear'] as const).flatMap(rail =>
		twoPost && rail === 'rear' ? [] : freeRuns(height, contents, [], rail).flatMap(run =>
			Array.from({ length: run.size * 2 }, (_, i) => ({ rail, u: run.from + i / 2 })))) : []);
	let choice = $state('');
	const chosen = $derived(positions.find(p => choice === p.rail + ':' + p.u) ?? positions[0]);
	const endSoon = $derived(new Date(Date.parse(today) + 7 * 86400000).toISOString().slice(0, 10));
	const cols = $derived(columns(contents));
	// A full-depth item has two drawings but only one destination in the list.
	const mounted = $derived(preview ? [] : contents.filter((p) => p.item.u_position != null && subject !== keyOf(p))
		.sort((a, b) => b.item.u_position! - a.item.u_position!));
	const all = $derived<Entry[]>([{ kind: 'rack', item: rack }, ...contents]);
	const named = $derived(milestones.filter((m) => all.some((e) => e.item.project_id === m.project_id)));
	const ghosts = (face: 'front' | 'rear') => (face === 'rear' && rack.shape === '2-posts' ? [] : contents.filter((p) => railsOf(p).length && !railsOf(p).includes(face)));
	let ready: Rail | null = null;
	let pressed: { id: number; x: number; y: number } | null = null;
	// The U under the pointer. Touch uses a whole row, with the position picker for half-U adjustment.
	const release = (ev: PointerEvent, face: Rail) => {
		const start = pressed;
		pressed = null;
		if (start?.id !== ev.pointerId || isPan(ev.clientX - start.x, ev.clientY - start.y)) return;
		if (ev.target === ev.currentTarget) ready = face;
	};
	// Scrolling the controls on pointerup would put another target under the ensuing click.
	const gap = (ev: MouseEvent, face: Rail) => {
		const released = ready;
		ready = null;
		if (released !== face || !ongap || ev.target !== ev.currentTarget || (face === 'rear' && rack.shape === '2-posts')) return;
		const slot = pointed(ev, face);
		highlight = null;
		ongap(slot.u, face, slot.box);
	};
	let highlight = $state<{ face: Rail; u: number; size: number } | null>(null);
	function pointed(ev: MouseEvent, face: Rail) {
		const box = (ev.currentTarget as HTMLElement).getBoundingClientRect();
		const unit = (box.height - 4) / height;
		const row = Math.min(height - 1, Math.max(0, Math.floor((ev.clientY - box.top - 2) / unit)));
		const base = height - row;
		const taken = (u: number) => cols[face].some(p =>
			p.item.u_position! <= u && p.item.u_position! + heightU(p) > u);
		const u = taken(base) ? base + 0.5 : base;
		const size = u !== base || taken(base + 0.5) ? 0.5 : 1;
		return { face, u, size, box: new DOMRect(box.left, box.top + 2 + (height + 1 - u - size) * unit, box.width, size * unit) };
	}
	let touch = false;
	const hover = (e: Entry | null) => (ev: Event) => onhover?.(e, ev);
</script>

<!-- `twin`: the rear copy of an item on both rails, drawn but one link only for keyboard and screen reader. -->
{#snippet thing(e: Placed, style: string, twin = false)}
	{@const fill = projectFill(e.item.project_id, projects)}
	{@const item = e.item as unknown as Obj}
	{@const status = reservationStatus(item, today)}
	{@const near = status === 'active' && item.reservation_to != null && item.reservation_to.slice(0, 10) <= endSoon}
	{@const project = projects.find((p) => p.id === item.project_id)}
	{@const reservation = near ? 'reservation ending soon' : status === 'active' ? 'reserved' : status === 'upcoming' ? 'upcoming reservation' : status === 'expired' ? 'expired reservation' : 'no reservation'}
	<svelte:element this={preview || subject === keyOf(e) ? 'span' : 'a'}
		href={preview || subject === keyOf(e) ? undefined : objectHref(e)}
		aria-label={preview ? undefined : `${itemLabel(e, rack.name)}, ${project?.project_name ?? 'no project'}, ${reservation}${item.reservation_to ? ` until ${formatDate(item.reservation_to)}` : ''}`}
		aria-describedby={!twin && !preview ? tipId : undefined}
		aria-hidden={twin ? 'true' : undefined}
		tabindex={twin ? -1 : undefined}
		class="item"
		class:tall={style !== '' && heightU(e) >= 2}
		class:roomy={style !== '' && heightU(e) > 1}
		class:out={lit && !lit.has(keyOf(e))}
		class:ringed={!preview && breathes(e, breathing)}
		class:subject={subject === keyOf(e)}
		data-breathing={breathes(e, breathing)}
		title={e.item.name}
		data-key={keyOf(e)}
		data-item={e.item.name}
		data-in-scope={!lit || lit.has(keyOf(e))}
		data-color={fill.fill}
		style="{style}; --breathe: {fill.fill}; background-color: {fill.fill}; color: {fill.ink}"
		onpointerdown={(ev: PointerEvent) => (touch = ev.pointerType === 'touch')}
		onclick={(ev: MouseEvent) => {
			if (!onhover || !touch || ev.detail === 0) return;
			ev.preventDefault();
			onhover(e, ev);
			touch = false;
		}}
		onmouseenter={hover(e)}
		onfocus={hover(e)}
		onmouseleave={hover(null)}
		onblur={hover(null)}><span class="mono">{e.item.name}</span>{#if status === 'active' || status === 'upcoming'}<b aria-hidden="true" class="reservation-mark">{near ? '◆!' : '◆'}</b>{/if}</svelte:element
	>
{/snippet}

<figure
	data-rack={rack.name}
	data-rack-id={rack.id}
	class:requestPreview
	class:compact
	class:coarse-rows={railSummary || phone}
	data-breathing={named.length > 0}
>
	<figcaption>
		{#if !currentRack}<svelte:element this={level && !preview ? `h${level}` : 'div'} class="rack-name">
			{#if preview}
				<span class="mono">{rack.name}</span>
			{:else}
				<a class="mono" href="/rack/?id={rack.id}" aria-describedby={tipId} onmouseenter={hover({ kind: 'rack', item: rack })} onfocus={hover({ kind: 'rack', item: rack })} onmouseleave={hover(null)} onblur={hover(null)}>{rack.name}</a>
			{/if}
		</svelte:element>{/if}
		{#if !currentRack}<span class="tabular">{height}U</span>, {rack.shape?.replace('posts', 'post')}{' · '}{/if}
		<span class="free tabular"><span data-free-u>{freeU(height, contents)}</span>U free on {twoPost ? 'the front rail' : 'both rails'} · {asked}U asked for
			· largest unclaimed {#if largest}<span class="mono">{formatURange(largest)}</span> ({largest.size}U){:else}0U{/if}</span>
		{#if chosen}
			<details>
				<summary>Request space</summary>
				<select aria-label="Position in {rack.name}" value={chosen.rail + ':' + chosen.u} onchange={e => choice = e.currentTarget.value}>
					{#each positions as pos (pos.rail + ':' + pos.u)}
						<option value={pos.rail + ':' + pos.u}>U{pos.u} · {pos.rail} {pendingAt(claims, pos.u, pos.rail).join(', ')}</option>
					{/each}
				</select>
				<button type="button" data-request-space onclick={() => ongap?.(chosen.u, chosen.rail)}>Request U{chosen.u} · {chosen.rail}</button>
			</details>
		{/if}
		{#if subject}<span class="subject-legend">Outlined: this object</span>{/if}
		{#each named as m (m.id)}
			{@const count = all.filter(e => e.item.project_id === m.project_id).length}
			<span class="milestone" data-milestone style="--swatch: {projectColor(m.project_id, projects)}"><span class="swatch" style="background: var(--swatch)"></span>
				Frozen for {m.name} until <span class="tabular">{formatDate(m.to)}</span> · {count} {count === 1 ? 'item' : 'items'}</span>
		{/each}
	</figcaption>
	<div>
		<div class="faces" data-phone-face={twoPost ? 'front' : phoneFace}>
			{#each ['front', 'rear'] as const as face (face)}
				{#if face === 'rear'}
					<div class="scale" aria-hidden="true">
						<div class="side">U</div>
						<div class="ruler tabular" style="grid-template-rows: repeat({height * 2}, calc(var(--u-height) / 2))">
							{#each { length: height } as _, i (i)}<span data-unit={preview ? height - i : undefined} class:major={(height - i) % 5 === 0} style="grid-row: span 2">{height - i}</span>{/each}
						</div>
					</div>
				{/if}
				{#if !twoPost || face === 'front'}
				<div class="rail" data-rail={face} role="group" aria-label={face === 'front' ? 'Front' : 'Rear'}>
					<div class="side" aria-hidden="true">{face === 'front' ? 'Front' : 'Rear'}</div>
					<div class="face" role="presentation" class:picking={ongap} data-face={face} style="grid-template-rows: repeat({height * 2}, calc(var(--u-height) / 2))"
						onpointerdown={(ev) => {
							ready = null;
							pressed = null;
							if (ongap && ev.isPrimary && ev.button === 0 && ev.target === ev.currentTarget)
								pressed = { id: ev.pointerId, x: ev.clientX, y: ev.clientY };
						}}
						onpointermove={ev => highlight = requestSpace && ongap && !ev.buttons && ev.pointerType !== 'touch' && ev.target === ev.currentTarget ? pointed(ev, face) : null}
						onpointerleave={() => highlight = null}
						onpointercancel={() => { pressed = null; ready = null; }}
						onpointerup={(ev) => release(ev, face)}
						onclick={(ev) => gap(ev, face)}>
						{#if highlight?.face === face}
							<span class="highlight" style="grid-row: {gridRow(height, highlight.u, highlight.size)}">Request U{highlight.u} · {face}</span>
						{/if}
						{#each ghosts(face) as p (keyOf(p))}
							<span class="ghost" title="{p.item.name} · {railsOf(p)[0]}" data-ghost={p.item.name} style="grid-row: {gridRow(height, p.item.u_position as number, heightU(p))}"><span class="mono">{p.item.name} · {railsOf(p)[0]}</span></span>
						{/each}
						{#each cols[face] as p (keyOf(p))}
							{@render thing(p, `grid-row: ${gridRow(height, p.item.u_position as number, heightU(p))}`, face === 'rear' && railsOf(p).includes('front') && !phone)}
						{/each}
						{#each openRuns.filter((slot) => !requestPreview && slot.rail === face) as { run, rail } (run.from)}
							<button type="button" class="free-run mono" style="grid-row: {gridRow(height, run.from, run.size)}" aria-label="Pick {formatURange(run)} on the {rail} rail" onclick={() => onrun?.(run.from, rail)}>{formatURange(run)}</button>
						{/each}
						{#each markings(face) as p (p.u)}
							{@const overlaps = cols[face].some((item) => {
								const u = item.item.u_position as number;
								return u < p.u + p.size && p.u < u + heightU(item);
							})}
							<span class="proposed" class:overlaps class:picked={p.picked} class:claimed={p.ids.length > 0} title={p.ids.join(', ') || p.label} data-proposed={p.label} style="grid-row: {gridRow(height, p.u, p.size)}"><span class="mono">{p.label}{#if p.picked && p.ids.length}{' · '}{p.ids.join(', ')}{/if}{#if requestPreview && overlaps} · Occupied{/if}</span></span>
						{/each}
					</div>
				</div>
				{/if}
			{/each}
		</div>
		{#if cols.off.length || offProposed.length}
			<div class="off" role="group" aria-label="0U">
				<div class="side" aria-hidden="true">0U</div>
				<div class="strip">
					{#each cols.off as p (keyOf(p))}{@render thing(p, '')}{/each}
					{#each offProposed as label (label)}<span class="proposed off-proposed" data-proposed={label}>{label}</span>{/each}
				</div>
			</div>
		{/if}
	</div>
	{#if mounted.length}
		<details class="mounted">
			<summary>Mounted items ({mounted.length})</summary>
			<ul>
				{#each mounted as p (keyOf(p))}
					<li><a href={objectHref(p)}><span class="mono">{p.item.name}</span>
						<span><span class="mono">U{p.item.u_position}</span> · {railsOf(p).join(' and ')}</span></a></li>
				{/each}
			</ul>
		</details>
	{/if}
	{#if openRuns.length}
		<details class="mounted">
			<summary>Available positions ({openRuns.length})</summary>
			<ul>
				{#each openRuns as { run, rail } (rail + run.from)}
					<li><button type="button" onclick={() => onrun?.(run.from, rail)}>Pick {formatURange(run)} on the {rail} rail</button></li>
				{/each}
			</ul>
		</details>
	{/if}
</figure>

<style>
	/* As wide as its faces: a long name or milestone wraps instead of pushing the next rack away. */
	figure {
		--u-height: 12px;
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
		padding: var(--space-1) var(--space-2);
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
		line-height: var(--u-height);
		text-align: center;
		color: var(--muted);
		min-width: 2.2em;
	}
	.ruler .major { color: var(--text); font-weight: 600; }
	.face .item:focus-visible { outline-color: var(--focus-on-paper); }
	.side {
		font-size: max(11px, 0.78em);
		font-weight: 650;
		text-transform: uppercase;
		letter-spacing: 0.04em;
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
		border-radius: var(--radius-xs);
		background: var(--paper);
	}
	.face {
		display: grid;
		width: 11em;
		border: 2px solid var(--paper-frame);
		border-radius: var(--radius-xs);
		background: repeating-linear-gradient(var(--paper) 0 calc(var(--u-height) - 1px), var(--paper-u-line) calc(var(--u-height) - 1px) var(--u-height));
		position: relative;
	}
	/* Every item, whatever its kind: filled with its project's color or the neutral grey
	   (inline), the name centered in semibold; on a rail, sized to the item's drawn height (12px a
	   U) and to its width, from 11px at 1U up to 22px, on two lines from 2U. */
	.item {
		grid-column: 1;
		display: flex;
		align-items: center;
		justify-content: center;
		overflow: hidden;
		font-size: 11px;
		font-weight: 700;
		line-height: 1;
		padding: 0 2px;
		text-decoration: none;
		white-space: nowrap;
	}
	.face .item {
		container-type: size;
	}
	.face .item span {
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
		border: 1px solid var(--paper-item-border);
		min-height: 24px;
		min-width: 24px;
		max-width: 100%;
		font-size: 11px;
		padding: 0 var(--space-2);
	}
	.item span {
		overflow: hidden;
		text-overflow: ellipsis;
	}
	/* Its project is in a milestone window: a static ring in its ink. */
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
		margin: 0 1px;
		background: var(--paper-ghost-fill);
		color: var(--paper-ghost-ink);
		font-size: 11px;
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
		z-index: 2;
		display: flex;
		align-items: center;
		justify-content: center;
		overflow: visible;
		border: 1px dashed var(--plan-selection);
		background: var(--paper-selection-fill);
		color: var(--plan-paper-ink);
		font-size: 11px;
		font-weight: 700;
		line-height: 1;
		white-space: nowrap;
		pointer-events: none;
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
	.highlight {
		grid-column: 1;
		z-index: 4;
		background: var(--paper);
		color: var(--plan-paper-ink);
		outline: 1px solid var(--plan-selection);
		font-size: 11px;
		line-height: 1;
		text-align: center;
		pointer-events: none;
	}
	.proposed.claimed {
		border-color: var(--paper-pending);
		background: var(--paper-pending-fill);
	}
	.proposed.picked {
		outline: 2px solid var(--plan-selection);
		outline-offset: 0;
		border-style: solid;
	}
	.proposed.picked.claimed { border-style: dashed; }
	figcaption select { max-width: 100%; }
	.item.ringed:not(.roomy) {
		box-shadow: none;
		outline: 2px solid currentColor;
		outline-offset: 0;
		z-index: 1;
	}
	/* The freeze ring above would otherwise also be the focus ring: focus keeps its own colour and gap. */
	.item.ringed:not(.roomy):focus-visible {
		outline-color: var(--focus-on-paper);
		outline-offset: 2px;
	}
	/* Draw the border inside the cell so a 12px row has room for 11px type. */
	.face .item, .ghost {
		position: relative;
	}
	.face .item::before, .ghost::before {
		content: '';
		position: absolute;
		inset: 0;
		border: 1px solid var(--paper-item-border);
		pointer-events: none;
	}
	.ghost::before { border: 1px dashed var(--paper-ghost-stroke); }
	.item:focus-visible {
		position: relative;
		z-index: 4;
		overflow: visible;
	}
	.item:focus-visible:not([aria-describedby])::after {
		content: attr(title);
		position: absolute;
		bottom: 100%;
		left: 0;
		width: 100%;
		padding: var(--space-1);
		color: var(--text);
		background: var(--surface-2);
		white-space: normal;
		overflow-wrap: anywhere;
		pointer-events: none;
	}
	.mounted { margin-top: var(--space-2); }
	.mounted ul { list-style: none; margin: 0; padding: 0; }
	.mounted a {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-1);
		min-height: 24px;
		overflow-wrap: anywhere;
	}
	.mounted li + li { border-top: 1px solid var(--border); }
	.proposed[data-proposed="Picked"] { z-index: 3; }
	.proposed.overlaps {
		justify-self: end;
		width: var(--space-2);
		background: transparent;
	}
	.proposed.overlaps span { display: none; }
	.proposed.overlaps.claimed {
		width: auto;
		max-width: 55%;
		background: var(--paper-pending-fill);
	}
	.proposed.overlaps.claimed span { display: inline; }
	.compact { width: min(100%, 26rem); }
	.compact .rail { flex: 1; min-width: 0; }
	.compact .face { width: 100%; }
	/* A fixed dark ring outside the item: an item's own ink vanishes on a dark project colour. */
	.compact .item.subject { outline: 2px solid var(--paper-frame); outline-offset: 1px; z-index: 2; }
	.subject-legend { display: block; color: var(--text); }
	.free-run {
		grid-column: 1;
		z-index: 1;
		min-width: 0;
		min-height: 0;
		padding: 0;
		border: 1px dashed var(--plan-selection);
		background: var(--paper-selection-fill);
		color: var(--plan-paper-ink);
		border-radius: 0;
		overflow: hidden;
		font-size: 11px;
	}
	.requestPreview { width: min(100%, 26rem); }
	.requestPreview .off-proposed { padding: var(--space-1); white-space: normal; }
	.requestPreview .rail { flex: 1; min-width: 0; }
	.requestPreview .face { width: 100%; }
	.requestPreview .proposed.overlaps {
		width: auto;
		border: 2px solid var(--plan-socket-shared);
		background: var(--paper);
	}
	.requestPreview .proposed.overlaps span { display: inline; }
	.requestPreview .proposed[data-proposed^="Picked"] { z-index: 3; border-width: 2px; }
	.reservation-mark { flex: none; padding-inline: 2px; }
	@media (max-width: 45rem) {
		.faces[data-phone-face="front"] [data-rail="rear"],
		.faces[data-phone-face="rear"] [data-rail="front"] { display: none; }
	}
	@media (pointer: coarse) {
		.coarse-rows { --u-height: 24px; }
		.mounted a, .off .item { min-height: 44px; min-width: 44px; }
	}
</style>
