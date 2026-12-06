<script lang="ts">
	// A consumer's power (DESIGN §8): its power_mode and declared power, on a power-supply
	// its load and outlets, its cables, and a picker to plug one more. An object plugs into
	// a power-supply with a free outlet or straight into a power-socket; a power-supply into
	// a power-socket. The server holds the caps; the picker only offers what it would take.
	import { api } from '#lib/api';
	import { label, maxCables, outletsFull, pluggedInto, POWER_UNITS, powerFields, preview, providers, type Cable, type PowerItem, type Unit } from '#lib/power';

	let {
		kind,
		item,
		cables,
		supplies,
		sockets,
		run,
		reload
	}: {
		kind: string; // consumer kind, e.g. 'server'
		item: PowerItem;
		cables: Cable[]; // every cable
		supplies: PowerItem[]; // every power-supply
		sockets: { id: number; name: string; shared_socket: boolean }[];
		run: (fn: () => Promise<void>) => Promise<void>; // the page's error handling
		reload: () => Promise<void>; // after a plug or an unplug
	} = $props();

	let plugTo = $state(''); // "<provider kind>:<id>"
	const mine = $derived(cables.filter((c) => c.consumer_kind === kind && c.consumer_id === item.id));
	const taken = $derived(mine.map((c) => `${c.provider_kind}:${c.provider_id}`));
	const offers = $derived(providers(kind));
	const supplyName = (sid: number) => supplies.find((s) => s.id === sid)?.name ?? `#${sid}`;
	const socketOf = (sid: number) => sockets.find((s) => s.id === sid);
	const onSocket = (sid: number) => pluggedInto(cables, 'power-socket', sid);
	const target = $derived(supplies.find((s) => `power-supply:${s.id}` === plugTo));

	function plug() {
		const [provider_kind, pid] = plugTo.split(':');
		run(async () => {
			await api('POST', 'power-cables', { consumer_kind: kind, consumer_id: item.id, provider_kind, provider_id: Number(pid) });
			plugTo = '';
			await reload();
		});
	}

	// A power-supply's maximum_draw, set or cleared (empty) after it was placed.
	let draw = $state<number | null>(item.maximum_draw?.value ?? null);
	let drawUnit = $state<Unit>(item.maximum_draw?.unit ?? 'W');
	function setDraw(e: SubmitEvent) {
		e.preventDefault();
		run(async () => {
			await api('PUT', `power-supplies/${item.id}`, { ...item, ...powerFields('power-supply', item.power_mode ?? 'single', draw, drawUnit) });
			await reload();
		});
	}

	function unplug(c: Cable) {
		run(async () => {
			await api('DELETE', `power-cables/${c.id}`);
			await reload();
		});
	}
</script>

<!-- One fact per line (spans shown as blocks, so it still sits in a <p>): power input,
     on a power-supply its draw, load and outlets, then the cables and the plug picker. -->
<span class="power" data-power>
	<span class="line"><b>Power:</b> {item.power_mode ?? 'single'}{#if kind !== 'power-supply'}, usage {item.power_usage ? label(item.power_usage) : 'not declared'}{/if}.</span>
	{#if kind === 'power-supply'}
		<span class="line row">
			<b>Max draw</b> {item.maximum_draw ? label(item.maximum_draw) : 'not declared'}
			<form class="draw" onsubmit={setDraw} aria-label="Maximum draw of {item.name}">
				<input type="number" min="0" step="any" placeholder="none" aria-label="Maximum draw" bind:value={draw} />
				<select aria-label="Unit" bind:value={drawUnit}>{#each POWER_UNITS as u (u)}<option>{u}</option>{/each}</select>
				<button class="small">Set</button>
			</form>
		</span>
		<span class="line">
			<b>Load</b> <span class="tabular">{item.load_watts} W</span>{#if item.maximum_watts !== null && item.maximum_watts !== undefined}{' / '}<span class="tabular">{item.maximum_watts} W</span>{/if}.
			<b>Outlets</b> <span class="tabular">{pluggedInto(cables, 'power-supply', item.id)}/{item.outlet_count}</span>.
		</span>
		{#if item.power_alert}<strong class="line" data-power-alert>Power alert: {item.load_watts} W is over the {item.maximum_watts} W maximum draw.</strong>{/if}
		{#if item.load_uncomputed}<em class="line">No alert computed: {item.load_uncomputed}.</em>{/if}
		{#if item.incomparable_loads?.length}
			<em class="line" data-incomparable>Left out of the load ({item.incomparable_loads.length}, power_usage in V, no current to convert): {item.incomparable_loads.map((l) => `${l.kind} ${l.name}`).join(', ')}.</em>
		{/if}
	{/if}
	<span class="line"><b>Cables</b> <span class="tabular">{mine.length}/{maxCables(item.power_mode)}</span>:{#if !mine.length}{' '}none.{/if}</span>
	<!-- One cable per line, its label cut with an ellipsis when long, whole on hover. -->
	{#each mine as c (c.id)}
		{@const to = c.provider_kind === 'power-supply' ? `power-supply ${supplyName(c.provider_id)}` : `power-socket ${socketOf(c.provider_id)?.name ?? c.provider_id}`}
		{@const shared = c.provider_kind === 'power-socket' && socketOf(c.provider_id)?.shared_socket}
		<span class="cable">
			<span class="to" title="to {to}{shared ? `, shared socket: ${onSocket(c.provider_id)} cables on it` : ''}">
				to {to}
				{#if shared}<strong data-shared-socket>Shared socket: {onSocket(c.provider_id)} cables on it.</strong>{/if}
			</span>
			<button class="small" onclick={() => unplug(c)}>Unplug</button>
		</span>
	{/each}
	{#if mine.length < maxCables(item.power_mode)}
		<span class="line row">
			<select aria-label="Plug {kind} {item.name} into" bind:value={plugTo}>
				<option value="">plug into…</option>
				{#if offers.includes('power-supply')}
					<optgroup label="Power-supplies">
						{#each supplies as s (s.id)}
							{@const full = outletsFull(cables, s)}
							<option value="power-supply:{s.id}" disabled={full || taken.includes(`power-supply:${s.id}`)}>power-supply {s.name}{full ? ` (all ${s.outlet_count} outlets taken)` : ''}</option>
						{/each}
					</optgroup>
				{/if}
				<optgroup label="Power-sockets">
					{#each sockets as s (s.id)}
						<option value="power-socket:{s.id}" disabled={taken.includes(`power-socket:${s.id}`)}>power-socket {s.name}{onSocket(s.id) ? ` (already has ${onSocket(s.id)} cable(s): shared)` : ''}</option>
					{/each}
				</optgroup>
			</select>
			<button class="small primary" disabled={!plugTo} onclick={plug}>Plug</button>
			{#if target?.load_watts !== undefined}
				{@const after = preview(target as Parameters<typeof preview>[0], item.power_usage)}
				<span role="status">
					{target.name} after: <span class="tabular">{after.watts} W</span>{#if target.maximum_watts !== null}{' / '}<span class="tabular">{target.maximum_watts} W</span>{/if}{after.skipped ? ` (this one adds nothing: ${after.skipped})` : ''}{after.alert ? ', over its maximum draw' : ''}.
				</span>
			{:else if plugTo.startsWith('power-socket:') && onSocket(Number(plugTo.split(':')[1]))}
				<span role="status">That socket already has {onSocket(Number(plugTo.split(':')[1]))} cable(s): plugging this one too shares it (allowed, warned).</span>
			{:else if plugTo.startsWith('power-socket:') && kind !== 'power-supply'}
				<span role="status">Straight into the wall: counted in no power-supply's load.</span>
			{/if}
		</span>
	{/if}
</span>

<style>
	.power {
		color: var(--muted);
		font-size: 0.92em;
	}
	.power strong {
		color: var(--danger);
	}
	.power b {
		color: var(--text);
		font-weight: 600;
	}
	.line {
		display: block;
	}
	.line + .line,
	.line + .cable,
	.cable + .cable,
	.cable + .line {
		margin-top: var(--space-1);
	}
	.line.row {
		display: flex;
	}
	.row > [role='status'] {
		flex-basis: 100%;
	}
	.cable {
		display: flex;
		align-items: center;
		gap: var(--space-2);
		max-width: 100%;
	}
	.to {
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.cable button {
		flex: none;
	}
	.draw {
		display: inline-flex;
		align-items: center;
		gap: var(--space-1);
		margin: 0;
	}
	.draw input {
		width: 6rem;
		min-height: 1.9rem;
		padding: 0.2rem 0.5rem;
		font-size: 0.92em;
	}
	select {
		max-width: 100%;
		min-height: 1.9rem;
		padding: 0.2rem 0.5rem;
		font-size: 0.92em;
	}
</style>
