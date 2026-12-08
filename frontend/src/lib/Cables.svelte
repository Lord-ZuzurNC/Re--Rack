<script lang="ts">
	// A consumer's power (SPEC §8): its power_mode and declared power, on a power-supply
	// its load and outlets, its cables, and a plug icon opening a picker to plug one more. An object plugs into
	// a power-supply with a free outlet or straight into a power-socket; a power-supply into
	// a power-socket. The server holds the caps; the picker only offers what it would take.
	import { api } from '#lib/api';
	import Icon from '#lib/Icon.svelte';
	import { label, maxCables, outletsFull, pluggedInto, POWER_UNITS, powerFields, preview, providers, type Cable, type PowerItem, type Unit } from '#lib/power';
	import { ask, say } from './notice.svelte';
	import { plural } from './text';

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

	// The plug icon opens the picker: every provider as a button, what plugging it would mean
	// in its label; one click plugs. Escape or the icon again closes it.
	let picking = $state(false);
	let toggle = $state<HTMLButtonElement>();
	const mine = $derived(cables.filter((c) => c.consumer_kind === kind && c.consumer_id === item.id));
	const taken = $derived(mine.map((c) => `${c.provider_kind}:${c.provider_id}`));
	const offers = $derived(providers(kind));
	const supplyName = (sid: number) => supplies.find((s) => s.id === sid)?.name ?? `#${sid}`;
	const socketOf = (sid: number) => sockets.find((s) => s.id === sid);
	const onSocket = (sid: number) => pluggedInto(cables, 'power-socket', sid);
	const pickerId = $derived(`plug-${kind}-${item.id}`);

	/** What a supply's load becomes with this item on it, as a label suffix. */
	function after(s: PowerItem): string {
		if (s.load_watts === undefined) return '';
		const a = preview(s as Parameters<typeof preview>[0], item.power_usage);
		const max = s.maximum_watts !== null && s.maximum_watts !== undefined ? ` / ${s.maximum_watts} W` : '';
		return `, then ${a.watts} W${max}${a.skipped ? ` (this one adds nothing: ${a.skipped})` : ''}${a.alert ? ', over its maximum draw' : ''}`;
	}

	function plug(provider_kind: string, provider_id: number) {
		run(async () => {
			await api('POST', 'power-cables', { consumer_kind: kind, consumer_id: item.id, provider_kind, provider_id });
			picking = false;
			await reload();
			say(`${item.name} plugged in.`);
		});
	}
	function close(e: KeyboardEvent) {
		if (e.key !== 'Escape') return;
		picking = false;
		toggle?.focus();
	}

	// A power-supply's maximum_draw, set or cleared (empty) after it was placed.
	let draw = $state<number | null>(item.maximum_draw?.value ?? null);
	let drawUnit = $state<Unit>(item.maximum_draw?.unit ?? 'W');
	function setDraw(e: SubmitEvent) {
		e.preventDefault();
		run(async () => {
			await api('PUT', `power-supplies/${item.id}`, { ...item, ...powerFields('power-supply', item.power_mode ?? 'single', draw, drawUnit) });
			await reload();
			say(`Maximum draw of ${item.name} saved.`);
		});
	}

	async function unplug(c: Cable, to: string) {
		if (!(await ask(`Unplug ${item.name} from ${to}?`, 'The cable goes; plugging it back in is a new cable.', 'Unplug'))) return;
		run(async () => {
			await api('DELETE', `power-cables/${c.id}`);
			await reload();
			say(`${item.name} unplugged from ${to}.`);
		});
	}
</script>

<!-- One fact per line (spans shown as blocks, so it still sits in a <p>): power input,
     on a power-supply its draw, load and outlets, then the cables, the plug icon and its picker. -->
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
	<span class="line row">
		<span><b>Cables</b> <span class="tabular">{mine.length}/{maxCables(item.power_mode)}</span>:{#if !mine.length}{' '}none.{/if}</span>
		{#if mine.length < maxCables(item.power_mode)}
			<button bind:this={toggle} class="icon" aria-label="Plug {kind} {item.name} into…" title="Plug into…" aria-expanded={picking} aria-controls={pickerId} onclick={() => (picking = !picking)}>
				<Icon name="cord" />
			</button>
		{/if}
	</span>
	{#if picking && mine.length < maxCables(item.power_mode)}
		<!-- Escape from any of its buttons closes it. -->
		<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
		<span class="picker" id={pickerId} role="group" aria-label="Plug {kind} {item.name} into" onkeydown={close}>
			{#if offers.includes('power-supply')}
				<span class="head">Power-supplies</span>
				{#each supplies as s (s.id)}
					{@const full = outletsFull(cables, s)}
					<button class="small" disabled={full || taken.includes(`power-supply:${s.id}`)} onclick={() => plug('power-supply', s.id)}>
						power-supply {s.name}{full ? ` (all ${s.outlet_count} outlets taken)` : after(s)}
					</button>
				{:else}
					<span>none</span>
				{/each}
			{/if}
			<span class="head">Power-sockets{#if kind !== 'power-supply'}<span class="note">: straight into the wall, in no power-supply's load</span>{/if}</span>
			{#each sockets as s (s.id)}
				<button class="small" disabled={taken.includes(`power-socket:${s.id}`)} onclick={() => plug('power-socket', s.id)}>
					power-socket {s.name}{onSocket(s.id) ? ` (${plural(onSocket(s.id), 'cable')} on it already: shared, a warning)` : ''}
				</button>
			{:else}
				<span>none</span>
			{/each}
		</span>
	{/if}
	<!-- One cable per line, its label cut with an ellipsis when long, whole on hover. -->
	{#each mine as c (c.id)}
		{@const to = c.provider_kind === 'power-supply' ? `power-supply ${supplyName(c.provider_id)}` : `power-socket ${socketOf(c.provider_id)?.name ?? c.provider_id}`}
		{@const shared = c.provider_kind === 'power-socket' && socketOf(c.provider_id)?.shared_socket}
		<span class="cable">
			<span class="to" title="to {to}{shared ? `, shared socket: ${onSocket(c.provider_id)} cables on it` : ''}">
				to {to}
				{#if shared}<strong data-shared-socket>Shared socket: {onSocket(c.provider_id)} cables on it.</strong>{/if}
			</span>
			<button class="small" onclick={() => unplug(c, to)} aria-label="Unplug from {to}">Unplug</button>
		</span>
	{/each}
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
	.picker + .cable {
		margin-top: var(--space-1);
	}
	.line.row {
		display: flex;
		align-items: center;
		gap: var(--space-1);
	}
	/* The plug icon's targets, one button a line, scrolling past a dozen. */
	.picker {
		display: flex;
		flex-direction: column;
		align-items: flex-start;
		gap: var(--space-1);
		max-height: 16rem;
		overflow-y: auto;
		margin-top: var(--space-1);
		padding: var(--space-2);
		border: 1px solid var(--border);
		border-radius: var(--radius-sm);
		background: var(--surface);
	}
	.picker button {
		max-width: 100%;
		text-align: start;
		white-space: normal;
		text-wrap: pretty;
	}
	.head {
		color: var(--text);
		font-weight: 600;
	}
	.note {
		color: var(--muted);
		font-weight: 400;
	}
	.head:not(:first-child) {
		margin-top: var(--space-1);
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
	.draw select {
		min-height: 1.9rem;
		padding: 0.2rem 0.5rem;
		font-size: 0.92em;
	}
</style>
