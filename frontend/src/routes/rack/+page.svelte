<script lang="ts">
	// Rack detail, /rack/?id=<rack>: its contents per rail, placing a new item, moving an
	// item or the rack itself, and deleting the rack (DESIGN §7). The server holds the
	// placement rules: the form only keeps to what the inputs can say (U range, no rear
	// rail or full depth on 2-posts) and shows the API's rejection as-is.
	import { onMount } from 'svelte';
	import { afterNavigate, goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError, getToken } from '#lib/api';
	import Back from '#lib/Back.svelte';
	import Icon from '#lib/Icon.svelte';
	import { returnTo } from '#lib/nav';
	import { columns, defaultStockArea, heightU, mountFields, newMountForm, PATHS, placeFields, type Item, type Kind, type Placed } from '#lib/rack';
	import MountFields from '#lib/MountFields.svelte';
	import { COLORS, objectHref } from '#lib/scope';
	import { ownerFields, ownerLabel, vmHosts, type Owned, type Project } from '#lib/ownership';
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
	// The page this one was opened from, where deleting its object returns (nav.ts returnTo).
	let origin: URL | undefined;
	afterNavigate(({ from }) => (origin ??= from?.url ?? page.url));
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

	// Place form, in its modal, which shows its own refusal.
	let placeDialog = $state<HTMLDialogElement>();
	let placeError = $state('');
	let kind = $state<Kind>('server');
	let name = $state('');
	let m = $state(newMountForm());
	let owner = $state(''); // '' takes the rack's project; see ownerFields
	let powerMode = $state('single');
	let powerValue = $state<number | null>(null);
	let powerUnit = $state<Unit>('W');

	// Move forms: an item (selected by key), the rack.
	let moving = $state<string | null>(null);
	let moveTo = $state('');
	let mv = $state(newMountForm());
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

	async function run(fn: () => Promise<void>, fail = (msg: string) => (error = msg)) {
		try {
			fail('');
			await fn();
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return goto('/login/');
			fail(String(err));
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
			...mountFields(kind, m),
			...powerFields(kind, powerMode, powerValue, powerUnit)
		};
		run(
			async () => {
				await api('POST', PATHS[kind], body);
				name = '';
				powerValue = null;
				placeDialog?.close();
				await load();
			},
			(msg) => (placeError = msg)
		);
	}

	function startMove(p: Placed) {
		moving = key(p);
		moveTo = '';
		mv = { ...newMountForm(), size: heightU(p), depth: p.item.depth ?? 'half', rail: p.item.rail ?? 'front', mountMode: p.item.mount_mode ?? 'rack-u' };
	}

	function moveItem(e: SubmitEvent) {
		e.preventDefault();
		if (!selected) return;
		const [parent_type, pid] = moveTo.split(':');
		const mount = placeFields(selected.kind, parent_type === 'rack' ? mv : null);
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
			goto(returnTo(origin, page.url), { replaceState: true });
		});
	}
</script>

<svelte:head><title>{rack?.name ?? 'Rack'} - Re::Rack</title></svelte:head>

<main>
	{#if rack}
		<Back />
		<h1>Rack <span class="mono">{rack.name}</span></h1>
		<p class="muted"><span class="badge tabular">{rack.height}U</span> <span class="badge">{rack.shape}</span> in {where}.</p>
		<!-- An item placed without a project gets the rack's, once, when it is created. -->
		{#snippet owned(path: string, item: unknown)}
			<Ownership {path} item={item as Owned} {projects} {run} reload={load} />
		{/snippet}
		<p>{@render owned('racks', rack)}</p>

		{#snippet slots(title: string, list: Placed[])}
			<section class="slot" aria-label={title}>
				<h3>{title}</h3>
				<!-- One card per item: its name and kind first, Move off to the side; then where it
				     sits and its size; then its project/tags and its power, one block each. -->
				<ul class="entries">
					{#each list as p (key(p))}
						{@const hosts = vmHosts((p.item as unknown as Owned).tags ?? [], projects)}
						<li class="entry" class:vm={hosts.length}>
							<div class="head">
								<a class="name" href={objectHref(p)}>{p.item.name}</a>
								<span class="badge">{p.kind}</span>
								{#if hosts.length}
									{@const names = hosts.map((h) => h.project_name).join(', ')}
									<span class="badge vm" data-vm-host title="Hosting VMs for: {names}">
										VM host{#each hosts as h (h.id)}<span class="swatch" role="img" aria-label=" for {h.project_name}" style="background: {COLORS[h.color]}"></span>{/each}
									</span>
								{/if}
								<button class="small move" onclick={() => startMove(p)}>Move</button>
							</div>
							<div class="meta">
								{#if p.item.u_position !== null}<span class="mono">U{p.item.u_position}</span>{:else}<span>{p.item.mount_mode === '0u' ? '0U' : 'not placed'}</span>{/if}
								<span class="tabular">{heightU(p)}U</span>
								{#if p.item.depth}<span>{p.item.depth} depth</span>{/if}
							</div>
							<div class="details">
								<div class="row">{@render owned(PATHS[p.kind], p.item)}</div>
								<Cables kind={p.kind} item={p.item} {cables} {supplies} {sockets} {run} reload={load} />
							</div>
						</li>
					{:else}
						<li class="empty">empty</li>
					{/each}
				</ul>
			</section>
		{/snippet}
		<section class="card">
		<h2>Contents</h2>
		<p><button type="button" class="primary" data-new onclick={() => placeDialog?.showModal()}><Icon name="plus" size={16} /> Place an item</button></p>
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
				{#if moveRack}<MountFields kind={selected.kind} bind:form={mv} rack={moveRack} placeOnly />{/if}
				<button>Move</button>
				<button type="button" onclick={() => (moving = null)}>Cancel</button>
			</form>
		{/if}

		<div class="grid">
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
		<dialog bind:this={placeDialog} aria-labelledby="place-title">
			<form onsubmit={place} aria-label="Place an item">
				<h2 id="place-title">Place an item</h2>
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
				<MountFields {kind} bind:form={m} {rack} />
				<label>Power input <select bind:value={powerMode}><option value="single">single (1 cable)</option><option value="redundant">redundant (1-2 cables)</option></select></label>
				<label>
					{kind === 'power-supply' ? 'Maximum draw' : 'Power usage'}
					<input type="number" min="0" step="any" placeholder="optional" bind:value={powerValue} />
				</label>
				<label>Unit <select bind:value={powerUnit}>{#each POWER_UNITS as u (u)}<option>{u}</option>{/each}</select></label>
				{#if powerUnit === 'V' && powerValue}<span role="status">A value in V alone does not convert to watts (no current): it is left out of any load sum.</span>{/if}
				{#if placeError}<p role="alert">{placeError}</p>{/if}
				<p class="row actions">
					<button>Place</button>
					<button type="button" onclick={() => placeDialog?.close()}>Cancel</button>
				</p>
			</form>
		</dialog>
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
		min-width: 0; /* a long cable list is cut to the column, not widening it */
		padding: var(--space-4);
		border: 1px solid var(--border);
		border-radius: var(--radius);
		background: var(--surface-2);
	}
	/* minmax(0, 1fr): a long select or cable label is cut to the card, not widening the slot. */
	.entries,
	.entry,
	.details {
		grid-template-columns: minmax(0, 1fr);
	}
	.entries {
		display: grid;
		gap: var(--space-3);
		margin: 0;
		padding: 0;
		list-style: none;
	}
	.entry {
		display: grid;
		gap: var(--space-2);
		min-width: 0;
		padding: var(--space-3) var(--space-4);
		border: 1px solid var(--border);
		border-left: 3px solid var(--accent-line);
		border-radius: var(--radius);
		background: var(--surface);
		box-shadow: var(--shadow-sm);
	}
	/* A VM host (DESIGN §4): its edge in the VM badge's hue, findable down the column. */
	.entry.vm {
		border-left-color: var(--info);
	}
	/* Wraps rather than squeezing the name when the badges fill a narrow card. */
	.head {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2);
		min-width: 0;
	}
	.name {
		min-width: 0;
		font-weight: 650;
		font-size: 1.05em;
		overflow-wrap: anywhere;
	}
	.move {
		margin-left: auto;
	}
	/* Position, height, depth: one muted line, dot-separated. */
	.meta {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-2);
		color: var(--muted);
		font-size: 0.9em;
	}
	.meta > * + *::before {
		content: '·';
		margin-right: var(--space-2);
	}
	.details {
		display: grid;
		gap: var(--space-2);
		padding-top: var(--space-2);
		border-top: 1px solid var(--border);
	}
	.details > .row {
		font-size: 0.92em; /* as the power block under it */
	}
	/* Nothing on that rail: an outline only, as the plan's dashed preview of what is not there yet. */
	.empty {
		padding: var(--space-3) var(--space-4);
		border: 1px dashed var(--border-strong);
		border-radius: var(--radius);
		color: var(--muted);
		text-align: center;
	}
	form.card {
		padding: var(--space-5);
	}
</style>
