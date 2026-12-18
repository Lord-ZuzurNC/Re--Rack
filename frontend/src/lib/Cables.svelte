<script lang="ts">
	import { putFresh } from '#lib/put-fresh';
	// A consumer's power (SPEC §8), one fact a row: its input and declared draw, on a
	// power-supply its maximum draw (Edit opens its form), load, outlets and what it feeds,
	// then its cables and a plug icon opening a picker to plug one more. An object plugs into
	// a power-supply with a free outlet or straight into a power-socket; a power-supply into
	// a power-socket. The server holds the caps; the picker only offers what it would take.
	// `brief` (a rack's item cards) leaves out the rows that say the default.
	import { tick } from 'svelte';
	import { api } from '#lib/api';
	import { goto } from '$app/navigation';
	import { loadTask } from '#lib/load.svelte';
	import Icon from '#lib/Icon.svelte';
	import { drawText, feeds, inputText, maxCables, outletsFull, pluggedInto, POWER_UNITS, preview, providers, supplyGroups, type Cable, type Power, type PowerItem, type Unit } from '#lib/power';
	import { objectHref, type ObjKind } from '#lib/scope';
	import { say } from './notice.svelte';
	import Panel from './Panel.svelte';
	import { named, plural } from './text';

	let {
		kind,
		item,
		cables,
		supplies,
		loadSupplies,
		sockets,
		racks = [],
		rooms = [],
		roomId,
		nearRacks,
		objects = [],
		brief = false,
		cardPower = false,
		capacityUnknown = false,
		editable = true,
		run,
		reload
	}: {
		kind: string; // consumer kind, e.g. 'server'
		item: PowerItem;
		cables: Cable[]; // every cable
		supplies: PowerItem[]; // connected supplies, and picker choices when loaded in advance
		loadSupplies?: () => Promise<PowerItem[]>;
		sockets: { id: number; name: string; shared_socket: boolean; room_id?: number }[];
		rooms?: { id: number; name: string }[];
		roomId?: number;
		nearRacks?: number[]; // the racks of the consumer's room: the rest wait behind "Other racks…"
		racks?: { id: number; name: string }[]; // every rack: where the picker's power-supplies are
		objects?: { kind: string; item: { id: number; name: string; power_usage?: Power | null } }[]; // what a power-supply's Feeds row names
		brief?: boolean;
		cardPower?: boolean;
		capacityUnknown?: boolean;
		editable?: boolean;
		run: (fn: () => Promise<void>) => Promise<void>; // the page's error handling
		reload: () => Promise<void>; // after a plug or an unplug
	} = $props();

	// The plug icon opens the picker: every provider as a button, what plugging it would mean
	// in its label; one click plugs. Escape or the icon again closes it.
	let picking = $state(false);
	let toggle = $state<HTMLButtonElement>();
	let cableCount = $state<HTMLElement>();

	const mine = $derived(cables.filter((c) => c.consumer_kind === kind && c.consumer_id === item.id));
	const taken = $derived(mine.map((c) => `${c.provider_kind}:${c.provider_id}`));
	const offers = $derived(providers(kind));
	let pickerSupplies = $state<PowerItem[]>([]);
	const pickerLoad = loadTask(() => loadSupplies!(), (value) => { pickerSupplies = value; }, () => { void goto('/login/'); });
	const groups = $derived(supplyGroups(loadSupplies ? pickerSupplies : supplies, racks, item.parent_type === 'rack' ? item.parent_id : undefined, nearRacks));
	let otherRacks = $state(false);
	let otherRooms = $state(false);
	const ownRoom = $derived(rooms.length > 0 && roomId !== undefined && sockets.some((socket) => socket.room_id === roomId));
	const socketGroups = $derived.by(() => {
		const grouped = Map.groupBy(sockets, (socket) => rooms.length ? socket.room_id : undefined);
		return [...grouped].map(([id, sockets]) => ({
			id, label: rooms.find((room) => room.id === id)?.name ?? (id ? `Room #${id}` : 'Room unspecified'), sockets
		})).sort((a, b) => Number(b.id === roomId) - Number(a.id === roomId) || a.label.localeCompare(b.label));
	});
	const fed = $derived(kind === 'power-supply' ? feeds(cables, item.id, objects) : []);
	const supplyName = (sid: number) => supplies.find((s) => s.id === sid)?.name ?? `#${sid}`;
	const socketOf = (sid: number) => sockets.find((s) => s.id === sid);
	const onSocket = (sid: number) => pluggedInto(cables, 'power-socket', sid);
	const pickerId = $derived(`plug-${kind}-${item.id}`);
	const me = $derived(named(kind, item.name));

	/** What a supply's load becomes with this item on it, as a label suffix. */
	function after(s: PowerItem): string {
		if (s.load_watts === undefined) return '';
		const a = preview(s as Parameters<typeof preview>[0], item.power_usage);
		const max = s.maximum_watts !== null && s.maximum_watts !== undefined ? ` of ${s.maximum_watts} W` : '';
		return `, load would be ${a.watts} W${max}${a.alert ? ', over its maximum draw' : ''}`;
	}
	// Why this item adds nothing to any supply's load: said once, over the list.
	const skipped = $derived(preview({ power_alert: false, load_watts: 0, maximum_watts: null, load_uncomputed: '', incomparable_loads: [] }, item.power_usage).skipped);
	const cableOf = (c: Cable) => ({ consumer_kind: c.consumer_kind, consumer_id: c.consumer_id, provider_kind: c.provider_kind, provider_id: c.provider_id });
	const providerName = (c: Pick<Cable, 'provider_kind' | 'provider_id'>) => c.provider_kind === 'power-supply' ? named('power-supply', supplyName(c.provider_id)) : named('power-socket', socketOf(c.provider_id)?.name ?? `#${c.provider_id}`);

	function plug(provider_kind: string, provider_id: number) {
		run(async () => {
			const cable = await api<Cable>('POST', 'power-cables', { consumer_kind: kind, consumer_id: item.id, provider_kind, provider_id });
			const to = providerName({ provider_kind: provider_kind as Cable['provider_kind'], provider_id });
			const returnFocus = document.activeElement?.closest(`[id="${pickerId}"]`) != null;
			picking = false;
			if (returnFocus) cableCount?.focus();
			await reload();
			await tick();
			if (returnFocus && document.activeElement === cableCount) {
				toggle?.focus();
			}
			say(`${item.name} plugged into ${to}.`, () => run(async () => {
				await api('DELETE', `power-cables/${cable.id}`);
				await reload();
				say(`${item.name} unplugged from ${to} again.`);
			}));
		});
	}
	function togglePicker() {
		picking = !picking;
		if (picking && loadSupplies && offers.includes('power-supply')) void pickerLoad.run();
	}
	function close(e: KeyboardEvent) {
		if (e.key !== 'Escape' || !picking) return;
		e.stopPropagation(); // not also the form this card may sit in
		picking = false;
		toggle?.focus();
	}

	// A power-supply's maximum_draw, set or cleared (empty) after it was placed.
	let drawing = $state(false);
	let draw = $state<number | null>(null);
	let drawUnit = $state<Unit>('W');
	function editDraw() {
		[draw, drawUnit, drawing] = [item.maximum_draw?.value ?? null, item.maximum_draw?.unit ?? 'W', true];
	}
	function setDraw(e: SubmitEvent) {
		e.preventDefault();
		run(async () => {
			await putFresh<PowerItem>(`power-supplies/${item.id}`, { maximum_draw: draw ? { value: draw, unit: drawUnit } : null });
			drawing = false;
			await reload();
			say(`Maximum draw of ${item.name} saved.`);
		});
	}

	// No question first: the toast's Undo plugs it back in.
	function unplug(c: Cable, to: string) {
		run(async () => {
			await api('DELETE', `power-cables/${c.id}`);
			await reload();
			say(`${item.name} unplugged from ${to}.`, () => run(async () => {
				await api('POST', 'power-cables', cableOf(c));
				await reload();
				say(`${item.name} plugged back into ${to}.`);
			}));
		});
	}
</script>

{#if capacityUnknown}
	<p>Power capacity unknown. Load cables before plugging in.</p>
{:else}
<dl class="power" data-power>
	{#if !brief || item.power_mode === 'redundant'}
		<dt>Input</dt>
		<dd>{inputText(item.power_mode)}</dd>
	{/if}
	{#if kind !== 'power-supply'}
		{#if !brief || item.power_usage}
			<dt>Draw</dt>
			<dd class="tabular">{drawText(item.power_usage)}</dd>
		{/if}
	{:else}
		<dt>Maximum draw</dt>
		<dd>
			<span class="tabular">{drawText(item.maximum_draw)}</span>
			<!-- Stays in place while its form is open: closing gives it the focus back. -->
			{#if editable && !cardPower}<button type="button" class="small" aria-label="Edit maximum draw of {item.name}" aria-expanded={drawing} onclick={() => (drawing ? (drawing = false) : editDraw())}>Edit</button>{/if}
			{#if drawing}
				<Panel onclose={() => (drawing = false)}><form class="draw" onsubmit={setDraw} aria-label="Maximum draw of {item.name}">
					<input type="number" min="0" step="any" placeholder="none" aria-label="Maximum draw" bind:value={draw} />
					<select aria-label="Unit" bind:value={drawUnit}>{#each POWER_UNITS as u (u)}<option>{u}</option>{/each}</select>
					<button class="primary small">Save</button>
					<button type="button" class="small" onclick={() => (drawing = false)}>Cancel</button>
				</form></Panel>
			{/if}
		</dd>
		<dt>Load</dt>
		<dd class="tabular">
			{item.load_watts} W{#if item.maximum_watts !== null && item.maximum_watts !== undefined}{' '}of {item.maximum_watts} W{/if}
			{#if item.power_alert}<strong class="line" data-power-alert>Over its maximum draw: {item.load_watts} W on a {item.maximum_watts} W limit.</strong>{/if}
			{#if item.load_uncomputed}<em class="line">No overload alert: {item.load_uncomputed.replaceAll('_', ' ')}.</em>{/if}
			{#if item.incomparable_loads?.length}
				<em class="line" data-incomparable>Not counted, their draw is declared in volts: {item.incomparable_loads.map((l) => named(l.kind, l.name)).join(', ')}.</em>
			{/if}
		</dd>
		<dt>Outlets</dt>
		<dd class="tabular">{pluggedInto(cables, 'power-supply', item.id)} of {item.outlet_count} used</dd>
		<dt>Feeds</dt>
		<dd data-feeds>
			{#each fed as f (`${f.kind}:${f.id}`)}
				<span class="line"><a class="mono" href={objectHref({ kind: f.kind as ObjKind, item: f })}>{f.name}</a> <span class="tabular">{f.usage ? drawText(f.usage) : 'draw not declared'}</span></span>
			{:else}
				nothing yet
			{/each}
		</dd>
	{/if}
	<dt>Cables</dt>
	<dd>
		<span class="row">
			<span class="tabular" bind:this={cableCount} tabindex="-1" aria-label="{mine.length} of {maxCables(item.power_mode)} cables connected">{mine.length} of {maxCables(item.power_mode)}</span>
			{#if editable && mine.length < maxCables(item.power_mode)}
				<button bind:this={toggle} class="icon" aria-label="Plug {me} into…" title="Plug into…" aria-expanded={picking} aria-controls={pickerId} onclick={togglePicker} onkeydown={close}>
					<Icon name="cord" />
				</button>
			{/if}
		</span>
		{#if picking && mine.length < maxCables(item.power_mode)}
			<!-- Escape from any of its buttons closes it. -->
			<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
			<span class="picker" id={pickerId} role="group" aria-label="Plug {me} into" onkeydown={close}>
				<span class="picker-top"><span class="head">Plug into</span><button type="button" class="small" onclick={() => { picking = false; toggle?.focus(); }}>Cancel</button></span>
				{#if offers.includes('power-supply')}
					<span class="head">Power supplies</span>
					{#if skipped}<span class="note">{skipped === 'no declared draw' ? 'This item declares no draw' : 'This item declares its draw in volts'}: it adds nothing to a supply's load.</span>{/if}
					{#if loadSupplies && pickerLoad.loading}
						<span role="status">Loading power supplies…</span>
					{:else if loadSupplies && pickerLoad.error}
						<span role="alert">{pickerLoad.error}</span>
						<button type="button" class="small" onclick={pickerLoad.run}>Retry power supplies</button>
					{:else}
						{#each groups.filter((g) => otherRacks || !g.far) as g (g.label)}
							<span class="where">{g.label}</span>
							{#each g.supplies as s (s.id)}
								{@const full = outletsFull(cables, s)}
								<button class="small" disabled={full || taken.includes(`power-supply:${s.id}`)} onclick={() => plug('power-supply', s.id)}>
									{s.name}{full ? ` (all ${s.outlet_count} outlets taken)` : after(s)}
								</button>
							{/each}
						{:else}
							<span>{groups.length ? 'none in this room' : 'none'}</span>
						{/each}
						{#if !otherRacks && groups.some((g) => g.far)}<button type="button" class="small" onclick={() => (otherRacks = true)} data-other-racks>Other racks…</button>{/if}
					{/if}
				{/if}
				<span class="head">Power sockets</span>
				{#if kind !== 'power-supply'}<span class="note">Straight into the wall, counted in no power supply's load.</span>{/if}
				{#if sockets.some((s) => onSocket(s.id))}<span class="note">A socket already in use becomes a shared socket.</span>{/if}
				{#each socketGroups.filter((group) => otherRooms || !ownRoom || group.id === roomId) as group (group.id)}
					{#if rooms.length}<span class="where">{group.label}</span>{/if}
					{#each group.sockets as s (s.id)}
						<button class="small" disabled={taken.includes(`power-socket:${s.id}`)} onclick={() => plug('power-socket', s.id)}>
							{s.name}{onSocket(s.id) ? ` (${plural(onSocket(s.id), 'cable')} on it)` : ''}
						</button>
					{/each}
				{:else}
					<span>none</span>
				{/each}
				{#if ownRoom && !otherRooms && socketGroups.length > 1}<button type="button" class="small" onclick={() => (otherRooms = true)}>Other rooms…</button>{/if}
			</span>
		{/if}
		<!-- One cable per line, wrapping the target and warning. -->
		{#each mine as c (c.id)}
			{@const to = providerName(c)}
			{@const shared = c.provider_kind === 'power-socket' && socketOf(c.provider_id)?.shared_socket}
			<span class="cable">
				<span class="to" title="to {to}{shared ? `, shared socket: ${plural(onSocket(c.provider_id), 'cable')} on it` : ''}">
					to {#if c.provider_kind === 'power-supply'}<a href={objectHref({ kind: 'power-supply', item: { id: c.provider_id } })}>{to}</a>{:else}{to}{/if}
					{#if shared}<strong data-shared-socket>Shared socket: {plural(onSocket(c.provider_id), 'cable')} on it.</strong>{/if}
				</span>
				{#if editable}<button class="small" data-unplug={c.id} onclick={() => unplug(c, to)} aria-label="Unplug from {to}">Unplug</button>{/if}
			</span>
		{/each}
	</dd>
</dl>
{/if}

<style>
	/* The same two columns as an object's Details (ItemInfo). */
	.power {
		display: grid;
		grid-template-columns: auto minmax(0, 1fr);
		align-items: baseline;
		gap: var(--space-1) var(--space-4);
		margin: 0;
		font-size: 0.92em;
	}
	dt {
		color: var(--muted);
	}
	dd {
		min-width: 0;
		margin: 0;
	}
	.power strong {
		color: var(--danger);
	}
	.line {
		display: block;
	}
	.row {
		display: inline-flex;
		align-items: center;
		gap: var(--space-2);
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
	.picker-top {
		position: sticky;
		top: calc(-1 * var(--space-2));
		z-index: 1;
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-2);
		align-self: stretch;
		margin: calc(-1 * var(--space-2)) calc(-1 * var(--space-2)) 0;
		padding: var(--space-2);
		background: var(--surface);
		border-bottom: 1px solid var(--border);
	}
	/* The list reads at the card's own size, not a small button's. */
	.picker,
	.picker button {
		font-size: 1em;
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
	.note,
	.where {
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
		margin-top: var(--space-1);
	}
	.to {
		min-width: 0;
		overflow-wrap: anywhere;
	}
	[data-shared-socket] { display: block; }
	.cable button {
		flex: none;
	}
	.draw {
		display: inline-flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-1);
		margin: 0;
	}
	.draw input {
		width: 6rem;
	}
	.draw input,
	.draw select {
		min-height: 1.9rem;
		padding: 0.2rem 0.5rem;
		font-size: 0.92em;
	}
	@media (pointer: coarse) {
		.draw input,
		.draw select {
			min-height: 44px;
		}
	}
</style>
