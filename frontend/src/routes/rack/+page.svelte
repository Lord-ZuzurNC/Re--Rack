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
	import { POWER_UNITS, powerFields, type Cable, type Unit } from '#lib/power';
	import Cables from '#lib/Cables.svelte';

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
	// In a room, or on a floor outside any room (DESIGN §3).
	interface StockArea extends Entity {
		parent_type: string;
		parent_id: number;
	}
	// Same list as models.SocketTypes on the server.

	const id = Number(page.url.searchParams.get('id'));
	let rack = $state<Rack | null>(null);
	let racks = $state<Rack[]>([]);
	let contents = $state<Placed[]>([]);
	let rackSpaces = $state<InRoom[]>([]);
	let stockAreas = $state<StockArea[]>([]);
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
	// The room the rack sits in: its rack-space's, or its stock-area's when that one is in a room.
	const roomId = $derived.by(() => {
		if (rack?.parent_type === 'rack-space') return rackSpaces.find((c) => c.id === rack!.parent_id)?.room_id;
		const s = stockAreas.find((c) => c.id === rack?.parent_id);
		return s?.parent_type === 'room' ? s.parent_id : undefined;
	});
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
			all<StockArea>('stock-areas'),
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
	{#if rack}
		<h1>Rack {rack.name}</h1>
		<p class="muted"><span class="badge tabular">{rack.height}U</span> <span class="badge">{rack.shape}</span> in {where}.</p>
		<!-- An item placed without a project gets the rack's, once, when it is created. -->
		{#snippet owned(path: string, item: unknown)}
			<Ownership {path} item={item as Owned} {projects} {run} reload={load} />
		{/snippet}
		<p>{@render owned('racks', rack)}</p>

		{#snippet slots(title: string, list: Placed[])}
			<section class="slot" aria-label={title}>
				<h3>{title}</h3>
				<ul class="list">
					{#each list as p (key(p))}
						<li>
							{p.item.u_position === null ? (p.item.mount_mode === '0u' ? '0U' : 'not placed') : `U${p.item.u_position}`}
							{p.kind} {p.item.name} ({heightU(p)}U{p.item.depth ? `, ${p.item.depth}` : ''})
							<button class="small" onclick={() => startMove(p)}>Move</button>
							<br />{@render owned(PATHS[p.kind], p.item)}
							<br /><Cables kind={p.kind} item={p.item} {cables} {supplies} {sockets} {run} reload={load} />
						</li>
					{:else}
						<li>empty</li>
					{/each}
				</ul>
			</section>
		{/snippet}
		<section class="card">
		<h2>Contents</h2>
		<div class="slots">
			{@render slots('Front', cols.front)}
			{#if !twoPosts}{@render slots('Rear', cols.rear)}{/if}
			{@render slots('Off the U grid', cols.off)}
		</div>
		</section>

		{#if selected}
			<form class="card" onsubmit={moveItem} aria-label="Move item">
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

		<div class="grid">
		<section class="card">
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
					<option value="internal">none, internal (admin only)</option>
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
		</section>

		<div>
		<section class="card">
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
		</section>

		<section class="card">
		<h2>Delete</h2>
		{#if !deleting}
			<button class="danger" onclick={startDelete}>Delete rack</button>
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
				<button class="danger">Confirm delete</button>
				<button type="button" onclick={() => (deleting = false)}>Cancel</button>
			</form>
		{/if}
		</section>
		</div>
		</div>
	{/if}

	{#if error}<p role="alert">{error}</p>{/if}
</main>

<style>
	.card > h2,
	.slot > h3 {
		margin-top: 0;
	}
	.slots {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(18rem, 1fr));
		gap: var(--space-4);
	}
	.slot {
		padding: var(--space-4);
		border: 1px solid var(--border);
		border-radius: var(--radius);
		background: var(--surface-2);
	}
	/* Each item's lines (ownership, power) stack, so the rows stay plain blocks. */
	.slot .list > li {
		display: block;
		line-height: 1.9;
	}
	form.card {
		padding: var(--space-5);
	}
</style>
