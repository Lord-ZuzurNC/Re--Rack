<script lang="ts">
	// A pending request's capacity plan (SPEC §9): what a 7-day delay would newly conflict
	// with, and where else it would fit. Advisory: it reads what the page loaded and writes nothing.
	import { alternatives, delayed, newConflicts, periodOf } from '#lib/capacity';
	import { formatURange } from '#lib/rack-planning';
	import type { Placed } from '#lib/rack';
	import { requestTarget, requestWindow, slotOf, type Request } from '#lib/requests';
	import { plural } from '#lib/text';
	import { statuses } from './RequestDecision.svelte';

	let { r, requests, racks, contents, error, watts = $bindable(null) }: {
		r: Request;
		requests: Request[];
		racks: { id: number; name: string; height?: number; shape?: string }[]; // those its project may file on
		contents: Placed[] | null; // everything mounted, null while loading
		error: string | undefined;
		watts: number | null;
	} = $props();

	const SHOWN = 12;
	let when = $state<'filed' | 'delayed'>('filed');
	const later = $derived(delayed(r));
	const hasWindow = $derived(!!(r.reservation_from || r.reservation_to));
	const fresh = $derived(newConflicts(r, requests));
	const movable = $derived(r.type === 'rack-position' && r.item?.u_position != null);
	const need = $derived(typeof watts === 'number' && watts > 0 ? watts : null);
	const options = $derived(contents && alternatives(r, racks, contents, requests, periodOf(when === 'delayed' ? later : r), need));
</script>

<section class="plan" id="plan-for-{r.id}" aria-label="Capacity plan for #{r.id}">
	<h3>Delay by 7 days</h3>
	<div aria-live="polite">
		{#if !hasWindow}
			<p class="muted">This request has no window to delay.</p>
		{:else}
			<p class="tabular">{requestWindow(r)} <span aria-hidden="true">→</span><span class="sr-only">becomes</span> {requestWindow(later)}</p>
			{#if fresh.length}
				<p class="clash">New {fresh.length === 1 ? 'conflict' : 'conflicts'} after the delay:</p>
				<ul>
					{#each fresh as o (o.id)}
						<li><a href="/requests/?request={o.id}">#{o.id}</a> <span class="badge" data-status={o.status}>{statuses[o.status]}</span> {[requestTarget(o).name, slotOf(o)].filter(Boolean).join(' · ')} · <span class="tabular">{requestWindow(o)}</span></li>
					{/each}
				</ul>
			{:else}
				<p>No new conflicts after the delay.</p>
			{/if}
		{/if}
	</div>

	{#if movable}
		<h3>Alternative placements</h3>
		<div class="fields">
			<label>Window
				<select bind:value={when}>
					<option value="filed">As filed</option>
					<option value="delayed" disabled={!hasWindow}>Delayed 7 days</option>
				</select>
			</label>
			<label title="Compared with an estimate: the maximum draw of the rack's power supplies minus the larger of the load declared by its mounted items and the load cabled to its supplies, other racks included. Does not check that cabling is possible.">Power needed (W) <input type="number" min="0" step="any" bind:value={watts} /></label>
		</div>
		<div aria-live="polite">
			{#if error}
				<p class="row-error">{error}</p>
			{:else if !options}
				<p class="muted">Loading racks…</p>
			{:else}
				{#if options.fits.length}
					<p>{plural(options.fits.length, 'placement')} for {r.item?.size ?? r.item?.size_u}U{need === null ? '' : ` and ${need} W`}, lowest position of each free run:</p>
					<ul>
						{#each options.fits.slice(0, SHOWN) as fit (`${fit.rack}:${fit.from}`)}
							<li><a class="mono" href="/rack/?id={fit.rack}">{fit.name}</a> <span class="mono tabular">{formatURange(fit)}</span> <span class="muted tabular">in {fit.free}U free</span></li>
						{/each}
					</ul>
					{#if options.fits.length > SHOWN}<p class="muted">And {options.fits.length - SHOWN} more.</p>{/if}
				{:else}
					<p>No alternative placement fits this window{need === null ? '' : ' and power'}.</p>
				{/if}
				{#if options.unknown.length}
					<p class="muted"><strong>Unknown, left out:</strong> {options.unknown.map((u) => `${u.name} (${u.why.join(', ')})`).join('; ')}.</p>
				{/if}
			{/if}
		</div>
	{/if}
	<p class="hint">Advisory only: nothing is reserved or changed, and approval still checks live occupancy. Power is an estimate and cabling is not checked.</p>
</section>

<style>
	.plan {
		grid-column: 1 / -1;
		padding: var(--space-3);
		border-radius: var(--radius);
		background: var(--surface-2);
	}
	h3 {
		margin: 0 0 var(--space-1);
		font-size: 0.95rem;
	}
	.plan > div + h3 {
		margin-block-start: var(--space-3);
	}
	p {
		margin: 0;
	}
	ul {
		margin: var(--space-1) 0 0;
		padding-inline-start: var(--space-4);
	}
	.fields {
		display: flex;
		flex-wrap: wrap;
		align-items: flex-end;
		gap: var(--space-2) var(--space-4);
		margin-block-end: var(--space-2);
	}
	.hint {
		margin-block-start: var(--space-3);
	}
	.clash {
		color: var(--warning-text);
		font-weight: 600;
	}
	.row-error {
		color: var(--danger-text);
	}
	strong {
		color: var(--warning-text);
	}
</style>
