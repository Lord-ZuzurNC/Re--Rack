<script lang="ts">
	// The rack's planned load beside the last measurement the server received for it, with
	// its freshness. Its own state only: a failed reading stays here, never a page notice.
	import { untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { api, ApiError } from '#lib/api';
	import { formatUTC } from '#lib/dates';
	import type { PowerItem } from '#lib/power';
	import { isStale, parseReading, planned, readingError, type Reading } from '#lib/telemetry';

	// `contents`: whether the rack's contents, so its supplies, loaded; a failed load is no zero.
	let { rackId, supplies, contents }: { rackId: number; supplies: PowerItem[]; contents: 'loading' | 'failed' | 'ready' } = $props();
	const plan = $derived(planned(supplies));

	let reading = $state<Reading | null | undefined>(); // undefined: none loaded for this rack
	let error = $state('');
	let busy = $state(false);
	let now = $state(Date.now());
	let seq = 0; // only the latest request may write

	async function refresh() {
		const mine = ++seq;
		busy = true;
		error = '';
		try {
			const r = parseReading(await api<unknown>('GET', `racks/${rackId}/power`));
			if (mine === seq) reading = r;
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return void goto('/login/');
			if (mine === seq) {
				reading = undefined;
				error = readingError(err);
			}
		} finally {
			if (mine === seq) {
				busy = false;
				now = Date.now();
			}
		}
	}

	// A new rack drops the old one's reading at once, then loads its own.
	$effect(() => {
		void rackId;
		untrack(() => {
			reading = undefined;
			void refresh();
		});
	});

	// Re-evaluates staleness while the page stays open.
	$effect(() => {
		const timer = setInterval(() => (now = Date.now()), 30_000);
		return () => clearInterval(timer);
	});
</script>

<dl class="telemetry" data-telemetry>
	<div>
		<dt>Planned power</dt>
		<dd data-planned={plan.state}>
			{#if contents === 'loading'}
				Loading the rack contents…
			{:else if contents === 'failed'}
				Unknown: the rack contents did not load.
			{:else if plan.state === 'unavailable'}
				Unavailable: no power supply in this rack.
			{:else}
				<span class="tabular">{plan.load} W</span>
				{#if plan.state === 'partial'}<span class="badge">Partial</span> some loads cannot be counted.{/if}
			{/if}
		</dd>
	</div>
	<div>
		<dt>Last received measurement</dt>
		<dd>
			<p aria-live="polite" data-reading>
				{#if error}
					<span class="error">{error}</span>
				{:else if reading}
					{@const stale = isStale(reading.measured_at, now)}
					<span class="tabular">{reading.watts} W</span> from <span class="mono">{reading.source}</span>,
					<time class="tabular" datetime={reading.measured_at}>{formatUTC(reading.measured_at)}</time>
					<span class="badge" data-stale={stale}>{stale ? 'Stale: older than 15 minutes' : 'Fresh'}</span>
				{:else if reading === null}
					No measurement received yet.
				{:else}
					Loading reading…
				{/if}
			</p>
			<button type="button" class="small" aria-disabled={busy} aria-busy={busy} onclick={() => busy || refresh()}>Refresh reading</button>
		</dd>
	</div>
</dl>

<style>
	.telemetry {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(14rem, 1fr));
		gap: var(--space-3) var(--space-4);
		margin-bottom: var(--space-3);
	}
	dd {
		margin: 0;
	}
	p {
		margin: 0 0 var(--space-2);
	}
	.error {
		color: var(--danger-text);
	}
	.badge[data-stale='true'] {
		background: var(--warning-soft);
		color: var(--warning-text);
		border-color: var(--warning-line);
	}
</style>
