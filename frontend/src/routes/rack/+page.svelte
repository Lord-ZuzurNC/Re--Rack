<script lang="ts">
	// Rack detail, /rack/?id=<rack>: its contents per rail, placing a new item, moving an
	// item or the rack itself, and deleting the rack (DESIGN §7). The server holds the
	// placement rules: the form only keeps to what the inputs can say (U range, no rear
	// rail or front-to-rear on 2-posts) and shows the API's rejection as-is.
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError, getToken } from '#lib/api';
	import { columns, defaultStockArea, heightU, mountFields, PATHS, SOCKET_TYPES, type Item, type Kind, type Placed } from '#lib/rack';
	import { ownerFields, ownerLabel, type Owned, type Project } from '#lib/ownership';
	import Ownership from '#lib/Ownership.svelte';
	import { label, maxCables, POWER_UNITS, powerFields, preview, type Unit } from '#lib/power';

	interface Entity {
		id: number;
		name: string;
	}
	interface Rack extends Entity {
		project_id: number | null;
		parent_type: string;
		parent_id: number;
		height: number;
		shape: string;
	}
	interface InRoom extends Entity {
		room_id: number;
	}
	interface Socket extends InRoom {
		shared_socket: boolean;
	}
	interface Cable {
		id: number;
		consumer_kind: Kind;
		consumer_id: number;
		provider_kind: 'power-supply' | 'power-socket';
		provider_id: number;
	}
	// Same list as models.SocketTypes on the server.

	const id = Number(page.url.searchParams.get('id'));
	let rack = $state<Rack | null>(null);
	let racks = $state<Rack[]>([]);
	let contents = $state<Placed[]>([]);
	let rackSpaces = $state<InRoom[]>([]);
	let stockAreas = $state<InRoom[]>([]);
	let sockets = $state<Socket[]>([]);
	let supplies = $state<Item[]>([]); // every power-supply, wherever it sits
	let cables = $state<Cable[]>([]);
	let projects = $state<Project[]>([]);
	let error = $state('');

	// Place form.
	let kind = $state<Kind>('server');
	let name = $state('');
	let size = $state(1);
	let depth = $state('front');
	let outlets = $state(8);
	let socketType = $state(SOCKET_TYPES[0]);
	let mountMode = $state('rack-u');
	let uPosition = $state(1);
	let rail = $state('front');
	let owner = $state(''); // '' takes the rack's project; see ownerFields
	let powerMode = $state('single');
	let powerValue = $state<number | null>(null);
	let powerUnit = $state<Unit>('W');

	// Plug forms: the provider picked per consumer key, "<kind>:<id>".
	let plugTo = $state<Record<string, string>>({});

	// Move forms: an item (selected by key), the rack.
	let moving = $state<string | null>(null);
	let moveTo = $state('');
	let moveU = $state(1);
	let moveRail = $state('front');
	let moveMode = $state('rack-u');
	let rackTo = $state('');

	// Delete.
	let deleting = $state(false);
	let deleteMode = $state<'stock' | 'cascade'>('stock');
	let deleteTo = $state<number | null>(null);

	const twoPosts = $derived(rack?.shape === '2-posts');
	const cols = $derived(columns(contents));
	const roomId = $derived(
		rack && (rack.parent_type === 'rack-space' ? rackSpaces : stockAreas).find((c) => c.id === rack!.parent_id)?.room_id
	);
	const where = $derived(
		rack && `${rack.parent_type} ${(rack.parent_type === 'rack-space' ? rackSpaces : stockAreas).find((c) => c.id === rack!.parent_id)?.name ?? rack.parent_id}`
	);
	const key = (p: Placed) => `${p.kind}:${p.item.id}`;
	const selected = $derived(contents.find((p) => key(p) === moving));
	const moveRack = $derived(moveTo.startsWith('rack:') ? racks.find((r) => `rack:${r.id}` === moveTo) : undefined);
	const freeRackSpaces = $derived(rackSpaces.filter((s) => !racks.some((r) => r.parent_type === 'rack-space' && r.parent_id === s.id)));

	async function run(fn: () => Promise<void>) {
		try {
			error = '';
			await fn();
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return goto('/login/');
			error = String(err);
		}
	}

	async function load() {
		const all = <T,>(path: string) => api<T[]>('GET', path);
		const mine = (kind: Kind) => (l: Item[]) =>
			l.filter((i) => i.parent_type === 'rack' && i.parent_id === id).map((item) => ({ kind, item }));
		const [r, rs, s, e, ps, sp, sa, so, pr, cb] = await Promise.all([
			api<Rack>('GET', `racks/${id}`),
			all<Rack>('racks'),
			all<Item>('servers').then(mine('server')),
			all<Item>('equipment').then(mine('equipment')),
			all<Item>('power-supplies'),
			all<InRoom>('rack-spaces'),
			all<InRoom>('stock-areas'),
			all<Socket>('power-sockets'),
			all<Project>('projects'),
			all<Cable>('power-cables')
		]);
		[rack, racks, contents, rackSpaces, stockAreas, sockets, projects] = [r, rs, [...s, ...e, ...mine('power-supply')(ps)], sp, sa, so, pr];
		[supplies, cables] = [ps, cb];
	}

	onMount(() => {
		if (!getToken()) return void goto('/login/');
		run(load);
	});

	function place(e: SubmitEvent) {
		e.preventDefault();
		const body = {
			name,
			parent_type: 'rack',
			parent_id: id,
			...ownerFields(owner),
			...mountFields(kind, { size, depth, rail, outlets, socketType, mountMode, uPosition }),
			...powerFields(kind, powerMode, powerValue, powerUnit)
		};
		run(async () => {
			await api('POST', PATHS[kind], body);
			name = '';
			powerValue = null;
			await load();
		});
	}

	function startMove(p: Placed) {
		moving = key(p);
		moveTo = '';
		moveU = 1;
		moveRail = p.item.rail ?? 'front';
		moveMode = p.item.mount_mode ?? 'rack-u';
	}

	function moveItem(e: SubmitEvent) {
		e.preventDefault();
		if (!selected) return;
		const [parent_type, pid] = moveTo.split(':');
		const inRack = parent_type === 'rack';
		const mount =
			selected.kind === 'power-supply'
				? { mount_mode: inRack ? moveMode : null, u_position: inRack && moveMode === 'rack-u' ? moveU : null }
				: { u_position: inRack ? moveU : null, rail: inRack && selected.item.depth !== 'front-to-rear' ? moveRail : null };
		run(async () => {
			await api('PUT', `${PATHS[selected.kind]}/${selected.item.id}`, { ...selected.item, parent_type, parent_id: Number(pid), ...mount });
			moving = null;
			await load();
		});
	}

	function moveRackTo(e: SubmitEvent) {
		e.preventDefault();
		const [parent_type, pid] = rackTo.split(':');
		run(async () => {
			rack = await api<Rack>('PUT', `racks/${id}`, { ...rack, parent_type, parent_id: Number(pid) });
			rackTo = '';
			await load();
		});
	}

	// Power cables (DESIGN §8): what p is plugged into, and what it may still be plugged into.
	const cablesOf = (p: Placed) => cables.filter((c) => c.consumer_kind === p.kind && c.consumer_id === p.item.id);
	const supplyName = (sid: number) => supplies.find((s) => s.id === sid)?.name ?? `#${sid}`;
	const socketOf = (sid: number) => sockets.find((s) => s.id === sid);
	const othersOn = (sid: number) => cables.filter((c) => c.provider_kind === 'power-socket' && c.provider_id === sid).length;

	function plug(p: Placed) {
		const [provider_kind, pid] = plugTo[key(p)].split(':');
		run(async () => {
			await api('POST', 'power-cables', { consumer_kind: p.kind, consumer_id: p.item.id, provider_kind, provider_id: Number(pid) });
			plugTo[key(p)] = '';
			await load();
		});
	}

	function unplug(c: Cable) {
		run(async () => {
			await api('DELETE', `power-cables/${c.id}`);
			await load();
		});
	}

	function startDelete() {
		deleting = true;
		deleteMode = 'stock';
		deleteTo = defaultStockArea(stockAreas, roomId);
	}

	function deleteRack(e: SubmitEvent) {
		e.preventDefault();
		const query = !contents.length ? '' : deleteMode === 'cascade' ? '?cascade=true' : `?to_stock_area=${deleteTo}`;
		run(async () => {
			await api('DELETE', `racks/${id}${query}`);
			goto('/');
		});
	}
</script>

<svelte:head><title>{rack?.name ?? 'Rack'} - Re::Rack</title></svelte:head>

<main>
	<p><a href="/">Buildings</a></p>
	{#if rack}
		<h1>Rack {rack.name}</h1>
		<p>{rack.height}U, {rack.shape}, in {where}.</p>
		<!-- An item placed without a project gets the rack's, once, when it is created. -->
		{#snippet owned(path: string, item: unknown)}
			<Ownership {path} item={item as Owned} {projects} {run} reload={load} />
		{/snippet}
		<p>{@render owned('racks', rack)}</p>

		{#snippet power(p: Placed)}
			{@const mine = cablesOf(p)}
			{@const k = key(p)}
			<span data-power>
				Power: {p.item.power_mode ?? 'single'}{#if p.kind !== 'power-supply'}, usage {p.item.power_usage ? label(p.item.power_usage) : 'not declared'}{/if}.
				{#if p.kind === 'power-supply'}
					Max draw {p.item.maximum_draw ? label(p.item.maximum_draw) : 'not declared'};
					load <span class="tabular">{p.item.load_watts} W</span>{#if p.item.maximum_watts !== null && p.item.maximum_watts !== undefined}{' / '}<span class="tabular">{p.item.maximum_watts} W</span>{/if}.
					{#if p.item.power_alert}<strong data-power-alert>Power alert: {p.item.load_watts} W is over the {p.item.maximum_watts} W maximum draw.</strong>{/if}
					{#if p.item.load_uncomputed}<em>No alert computed: {p.item.load_uncomputed}.</em>{/if}
					{#if p.item.incomparable_loads?.length}
						<em data-incomparable>Left out of the load ({p.item.incomparable_loads.length}, power_usage in V, no current to convert): {p.item.incomparable_loads.map((l) => `${l.kind} ${l.name}`).join(', ')}.</em>
					{/if}
				{/if}
				Cables {mine.length}/{maxCables(p.item.power_mode)}:
				{#each mine as c (c.id)}
					{#if c.provider_kind === 'power-supply'}
						to power-supply {supplyName(c.provider_id)}
					{:else}
						to power-socket {socketOf(c.provider_id)?.name ?? c.provider_id}
						{#if socketOf(c.provider_id)?.shared_socket}<strong data-shared-socket>Shared socket: {othersOn(c.provider_id)} power-supplies on it (Y cable).</strong>{/if}
					{/if}
					<button onclick={() => unplug(c)}>Unplug</button>{' '}
				{:else}none.
				{/each}
				{#if mine.length < maxCables(p.item.power_mode)}
					{@const taken = mine.map((c) => `${c.provider_kind}:${c.provider_id}`)}
					<select aria-label="Plug {p.kind} {p.item.name} into" bind:value={plugTo[k]}>
						<option value="">plug into…</option>
						{#if p.kind === 'power-supply'}
							{#each sockets as s (s.id)}
								<option value="power-socket:{s.id}" disabled={taken.includes(`power-socket:${s.id}`)}>power-socket {s.name}{othersOn(s.id) ? ` (already feeds ${othersOn(s.id)}: Y cable)` : ''}</option>
							{/each}
						{:else}
							{#each supplies as s (s.id)}<option value="power-supply:{s.id}" disabled={taken.includes(`power-supply:${s.id}`)}>power-supply {s.name}</option>{/each}
						{/if}
					</select>
					<button disabled={!plugTo[k]} onclick={() => plug(p)}>Plug</button>
					{#if plugTo[k]?.startsWith('power-supply:')}
						{@const target = supplies.find((s) => `power-supply:${s.id}` === plugTo[k])}
						{#if target?.load_watts !== undefined}
							{@const after = preview(target as Parameters<typeof preview>[0], p.item.power_usage)}
							<span role="status">
								{target.name} after: <span class="tabular">{after.watts} W</span>{#if target.maximum_watts !== null}{' / '}<span class="tabular">{target.maximum_watts} W</span>{/if}{after.skipped ? ` (this one adds nothing: ${after.skipped})` : ''}{after.alert ? ', over its maximum draw' : ''}.
							</span>
						{/if}
					{:else if plugTo[k]?.startsWith('power-socket:') && othersOn(Number(plugTo[k].split(':')[1]))}
						<span role="status">That socket already feeds a power-supply: plugging this one too is a Y cable (allowed, warned).</span>
					{/if}
				{/if}
			</span>
		{/snippet}

		{#snippet slots(title: string, list: Placed[])}
			<section aria-label={title}>
				<h3>{title}</h3>
				<ul>
					{#each list as p (key(p))}
						<li>
							{p.item.u_position === null ? (p.item.mount_mode === '0u' ? '0U' : 'not placed') : `U${p.item.u_position}`}
							{p.kind} {p.item.name} ({heightU(p)}U{p.item.depth ? `, ${p.item.depth}` : ''})
							<button onclick={() => startMove(p)}>Move</button>
							<br />{@render owned(PATHS[p.kind], p.item)}
							<br />{@render power(p)}
						</li>
					{:else}
						<li>empty</li>
					{/each}
				</ul>
			</section>
		{/snippet}
		<h2>Contents</h2>
		<div style="display: flex; gap: 2em">
			{@render slots('Front', cols.front)}
			{#if !twoPosts}{@render slots('Rear', cols.rear)}{/if}
			{@render slots('Off the U grid', cols.off)}
		</div>

		{#if selected}
			<form onsubmit={moveItem} aria-label="Move item">
				<h3>Move {selected.kind} {selected.item.name}</h3>
				<label>
					To
					<select required bind:value={moveTo}>
						<option value="" disabled>pick a target</option>
						<optgroup label="Racks">
							{#each racks.filter((r) => r.id !== id) as r (r.id)}<option value="rack:{r.id}">rack {r.name} ({r.height}U, {r.shape})</option>{/each}
						</optgroup>
						<optgroup label="Stock areas">
							{#each stockAreas as s (s.id)}<option value="stock-area:{s.id}">stock-area {s.name}</option>{/each}
						</optgroup>
						{#if selected.kind === 'power-supply'}
							<optgroup label="Power sockets">
								{#each sockets as s (s.id)}<option value="power-socket:{s.id}">power-socket {s.name}</option>{/each}
							</optgroup>
						{/if}
					</select>
				</label>
				{#if moveRack}
					{#if selected.kind === 'power-supply'}
						<label>Mount <select bind:value={moveMode}><option value="rack-u">rear rail, at a U position</option><option value="0u">0U, on the frame</option></select></label>
					{/if}
					{#if selected.kind !== 'power-supply' || moveMode === 'rack-u'}
						<label>U position <input type="number" required min="1" max={moveRack.height - heightU(selected) + 1} step="0.5" bind:value={moveU} /></label>
					{/if}
					{#if selected.kind !== 'power-supply' && selected.item.depth !== 'front-to-rear'}
						<label>Rail <select bind:value={moveRail}><option>front</option><option disabled={moveRack.shape === '2-posts'}>rear</option></select></label>
					{/if}
				{/if}
				<button>Move</button>
				<button type="button" onclick={() => (moving = null)}>Cancel</button>
			</form>
		{/if}

		<h2>Place an item</h2>
		<form onsubmit={place} aria-label="Place an item">
			<label>
				Kind
				<select bind:value={kind}>
					<option value="server">server</option>
					<option value="equipment">equipment</option>
					<option value="power-supply">power-supply</option>
				</select>
			</label>
			<label>Name <input required bind:value={name} /></label>
			<label>
				Project
				<!-- An internal rack has no project to hand down: the item needs its own. -->
				<select required={rack.project_id === null} bind:value={owner}>
					<option value="" disabled={rack.project_id === null}>{rack.project_id === null ? 'pick a project' : `the rack's: ${ownerLabel(rack.project_id, projects)}`}</option>
					{#each projects as p (p.id)}<option value={String(p.id)}>{p.project_name} ({p.tag})</option>{/each}
					{#if kind === 'server'}<option value="internal">none, internal (admin only)</option>{/if}
				</select>
			</label>
			<label>Height (U) <input type="number" required min="1" max={kind === 'server' ? 5 : undefined} step="1" bind:value={size} /></label>
			{#if kind === 'power-supply'}
				<label>Outlets <input type="number" required min="1" bind:value={outlets} /></label>
				<label>Socket type <select bind:value={socketType}>{#each SOCKET_TYPES as t (t)}<option>{t}</option>{/each}</select></label>
				<label>Mount <select bind:value={mountMode}><option value="rack-u">rear rail, at a U position</option><option value="0u">0U, on the frame</option></select></label>
			{:else}
				<label>
					Depth
					<select bind:value={depth}>
						<option>front</option>
						<option disabled={twoPosts}>front-to-rear</option>
					</select>
				</label>
				{#if depth === 'front'}
					<label>Rail <select bind:value={rail}><option>front</option><option disabled={twoPosts}>rear</option></select></label>
				{/if}
			{/if}
			{#if kind !== 'power-supply' || mountMode === 'rack-u'}
				<label>U position <input type="number" required min="1" max={rack.height - size + 1} step="0.5" bind:value={uPosition} /></label>
			{/if}
			<label>Power input <select bind:value={powerMode}><option value="single">single (1 cable)</option><option value="redundant">redundant (1-2 cables)</option></select></label>
			<label>
				{kind === 'power-supply' ? 'Maximum draw' : 'Power usage'}
				<input type="number" min="0" step="any" placeholder="optional" bind:value={powerValue} />
			</label>
			<label>Unit <select bind:value={powerUnit}>{#each POWER_UNITS as u (u)}<option>{u}</option>{/each}</select></label>
			{#if powerUnit === 'V' && powerValue}<span role="status">A value in V alone does not convert to watts (no current): it is left out of any load sum.</span>{/if}
			<button>Place</button>
		</form>

		<h2>Move the rack</h2>
		<form onsubmit={moveRackTo} aria-label="Move the rack">
			<select required bind:value={rackTo}>
				<option value="" disabled>pick a target</option>
				<optgroup label="Empty rack-spaces">
					{#each freeRackSpaces as s (s.id)}<option value="rack-space:{s.id}">rack-space {s.name}</option>{/each}
				</optgroup>
				<optgroup label="Stock areas">
					{#each stockAreas as s (s.id)}<option value="stock-area:{s.id}">stock-area {s.name}</option>{/each}
				</optgroup>
			</select>
			<button>Move rack</button>
		</form>

		<h2>Delete</h2>
		{#if !deleting}
			<button onclick={startDelete}>Delete rack</button>
		{:else}
			<form onsubmit={deleteRack} aria-label="Delete the rack">
				{#if contents.length}
					<p>This rack holds {contents.length} item(s).</p>
					<label><input type="radio" bind:group={deleteMode} value="stock" /> Move them to stock-area</label>
					<select required={deleteMode === 'stock'} disabled={deleteMode !== 'stock'} bind:value={deleteTo}>
						<option value={null} disabled>pick a stock-area</option>
						{#each stockAreas as s (s.id)}<option value={s.id}>{s.name}</option>{/each}
					</select>
					<label><input type="radio" bind:group={deleteMode} value="cascade" /> Delete everything</label>
				{/if}
				<button>Confirm delete</button>
				<button type="button" onclick={() => (deleting = false)}>Cancel</button>
			</form>
		{/if}
	{/if}

	{#if error}<p role="alert">{error}</p>{/if}
</main>

<style>
	.tabular {
		font-variant-numeric: tabular-nums;
	}
</style>
