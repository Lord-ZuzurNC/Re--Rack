<script lang="ts">
	import Load from '#lib/Load.svelte';
	import { loadTask } from '#lib/load.svelte';
	const task = <T,>(get: () => Promise<T>, apply: (data: T) => void) => loadTask(get, apply, () => { void goto('/login/'); });
	// Rack detail (SPEC §7): rack faces, contents, and move and reservation shortcuts.
	import { onMount, tick } from 'svelte';
	import { afterNavigate, goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError } from '#lib/api';
	import PageHead from '#lib/PageHead.svelte';
	import { returnTo } from '#lib/nav';
	import { columns, defaultStockArea, fitsSlot, heightU, mountFormOf, nearestSlot, newMountForm, PATHS, placeFields, railsOf, slotBlocker, type Item, type Kind, type Placed, type Rail, type RackSlot } from '#lib/rack';
	import MountFields from '#lib/MountFields.svelte';
	import { COLORS, KIND_LABELS, locate, objectHref, placeHref, type Obj, type Place } from '#lib/scope';
	import RackFaces from '#lib/RackFaces.svelte';
	import { breathing, covers, type Milestone } from '#lib/milestones';
	import { formatDate } from '#lib/dates';
	import { OBJECT_KINDS } from '#lib/nav';
	import { vmHosts, type Owned, type Project } from '#lib/ownership';
	import Ownership from '#lib/Ownership.svelte';
	import { rackPower, type Cable } from '#lib/power';
	import Cables from '#lib/Cables.svelte';
	import { pendingSlots, slotReserveHref, type Request } from '#lib/requests';
	import { errorText, named, plural } from '#lib/text';
	import Callout from '#lib/Callout.svelte';
	import { ask, say } from '#lib/notice.svelte';
	import { canMove, type Me, type Membership } from '#lib/roles';
	import Panel from '#lib/Panel.svelte';
	import { moveStakes } from '#lib/move';

	interface Entity {
		id: number;
		name: string;
	}
	interface Rack extends Entity {
		project_id: number | null;
		tags: string[];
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
	// In a room, or on a floor outside any room (SPEC §3).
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
	const contents = $derived(inventory.filter((p) => p.item.parent_type === 'rack' && p.item.parent_id === id));
	let rackSpaces = $state<InRoom[]>([]);
	let stockAreas = $state<StockArea[]>([]);
	let sockets = $state<Socket[]>([]);
	let supplies = $state<Item[]>([]); // every power-supply, wherever it sits
	let cables = $state<Cable[]>([]);
	let loose = $state<Item[]>([]); // non-rack-equipment: a power-supply may feed some
	let upward = $state<Record<string, Place[]>>({}); // rooms, floors, buildings: where the rack's place is on a plan
	let projects = $state<Project[]>([]);
	let fileable = $state<Project[]>([]);
	let requests = $state<Request[]>([]);
	let events = $state<Milestone[]>([]);
	let error = $state('');
	// The faces (SPEC §7, free U in their caption): today's milestones, pending requests dashed, a click on a gap offers to mount there.
	const today = new Date().toISOString().slice(0, 10);
	const live = $derived(events.filter((ev) => covers(ev, today)));
	const on = $derived(breathing(events, today));
	const pending = $derived(pendingSlots(requests, id));
	let gap = $state<RackSlot | null>(null);
	let gapRail = $state<Rail>('front');
	const freePositions = $derived.by(() => {
		const height = rack?.height ?? 0;
		return Array.from({ length: height }, (_, i) => height - i)
			.filter((u) => fitsSlot({ u, size: 1, rails: [gapRail] }, height, contents));
	});
	const reserveSlot = $derived(rack && slotReserveHref('rack', rack, fileable, gap ?? undefined));
	function pickGap(u: number, rail: Rail) {
		gapRail = rail;
		gap = rack && fitsSlot({ u, size: 1, rails: [rail] }, rack.height, contents) ? { u, rail } : null;
	}
	const reservedTo = (p: Placed) => (p.item as unknown as { reservation_to?: string | null }).reservation_to;

	// Move forms: an item (selected by key), the rack.
	let moving = $state<string | null>(null);
	// Who reads the page: Move and Delete only for whoever may use them (lib/roles.ts).
	let me = $state<Me | null>(null);
	let memberships = $state<Membership[]>([]);
	const may = (projectId: number | null | undefined) => !!me && canMove(me, memberships, projectId);
	let moveTo = $state('');
	let mv = $state(newMountForm());
	let rackTo = $state('');

	// The head's Move (the rack's) or Delete form, open under it.
	let open = $state<'move' | 'delete' | null>(null);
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
		rack && named(rack.parent_type, (rack.parent_type === 'rack-space' ? rackSpaces : stockAreas).find((c) => c.id === rack!.parent_id)?.name ?? String(rack.parent_id))
	);
	// The plan its rack-space or stock-area is drawn on ('' when on none).
	const whereHref = $derived(
		rack ? placeHref(locate({ kind: 'rack', item: rack as unknown as Obj }, [], { ...upward, 'rack-space': rackSpaces, 'stock-area': stockAreas } as unknown as Record<string, Place[]>)) : ''
	);
	// The rack's power at a glance (K8): its power-supplies' load together, and which are over.
	const feeders = $derived(contents.filter((p) => p.kind === 'power-supply').map((p) => p.item));
	const power = $derived(rackPower(feeders));
	const fedObjects = $derived([...inventory, ...loose.map((item) => ({ kind: 'non-rack-equipment', item }))]);
	const key = (p: Placed) => `${p.kind}:${p.item.id}`;
	const selected = $derived(contents.find((p) => key(p) === moving));
	const moveRack = $derived(moveTo.startsWith('rack:') ? racks.find((r) => `rack:${r.id}` === moveTo) : undefined);
	const atDestination = $derived(inventory.filter((p) => p.item.parent_type === 'rack' && p.item.parent_id === moveRack?.id && key(p) !== moving));

	function moveSlot(p: Placed, u: number, rail: Rail) {
		const item = { ...p.item, u_position: u, rail };
		return { u, size: heightU(p), rails: railsOf({ kind: p.kind, item }) };
	}

	const proposedMove = $derived(selected && !(selected.kind === 'power-supply' && mv.mountMode === '0u') ? moveSlot(selected, mv.uPosition, mv.rail as Rail) : null);
	const slotFits = (slot: NonNullable<typeof proposedMove>) =>
		!!moveRack && !(moveRack.shape === '2-posts' && slot.rails.includes('rear')) && fitsSlot(slot, moveRack.height, atDestination);
	const missingRail = $derived(moveRack?.shape === '2-posts' && proposedMove?.rails.includes('rear'));
	const blocked = $derived(!!moveRack && !!proposedMove && !slotFits(proposedMove));
	const blocker = $derived(blocked && proposedMove ? slotBlocker(proposedMove, atDestination) : undefined);
	const suggestedU = $derived(blocked && moveRack && proposedMove && !missingRail ? nearestSlot(proposedMove, moveRack.height, atDestination) : undefined);
	let gapError = $state('');
	let itemMoveError = $state('');
	let rackMoveError = $state('');
	let moveSubmit = $state<HTMLButtonElement>();
	let moveForm = $state<HTMLFormElement>();

	function pickMoveSlot(u: number, rail: Rail) {
		if (!selected) return;
		const slot = moveSlot(selected, u, rail);
		if (!slot.rails.includes(rail)) {
			gapError = 'A U-mounted power supply needs the rear rail. Choose a rear position.';
			return;
		}
		[mv.uPosition, mv.rail, mv.mountMode, gapError, itemMoveError] = [u, rail, 'rack-u', '', ''];
	}

	async function useSuggestedU(u: number) {
		mv.uPosition = u;
		gapError = itemMoveError = '';
		await tick();
		moveSubmit?.focus();
	}

	function pickMoveTarget(target: string) {
		moveTo = target;
		gapError = itemMoveError = '';
		if (moveRack?.shape === '2-posts') mv.rail = 'front';
	}
	const freeRackSpaces = $derived(rackSpaces.filter((s) => !racks.some((r) => r.parent_type === 'rack-space' && r.parent_id === s.id)));

	async function run(fn: () => Promise<void>, fail = (msg: string) => (error = msg)) {
		try {
			fail('');
			await fn();
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return goto('/login/');
			fail(errorText(err));
		}
	}

	const all = <T,>(path: string) => api<T[]>('GET', path);
	const rackLoad = task(() => api<Rack>('GET', `racks/${id}`), (value) => { rack = value; });
	const racksLoad = task(() => all<Rack>('racks'), (value) => { racks = value; });
	let servers = $state<Item[]>([]);
	let equipment = $state<Item[]>([]);
	const inventory = $derived([
		...servers.map((item) => ({ kind: 'server' as const, item })),
		...equipment.map((item) => ({ kind: 'equipment' as const, item })),
		...supplies.map((item) => ({ kind: 'power-supply' as const, item }))
	]);
	const serverLoad = task(() => all<Item>('servers'), (value) => { servers = value; });
	const equipmentLoad = task(() => all<Item>('equipment'), (value) => { equipment = value; });
	const supplyLoad = task(() => all<Item>('power-supplies'), (value) => { supplies = value; });
	const spaceLoad = task(() => all<InRoom>('rack-spaces'), (value) => { rackSpaces = value; });
	const stockLoad = task(() => all<StockArea>('stock-areas'), (value) => { stockAreas = value; });
	const socketLoad = task(() => all<Socket>('power-sockets'), (value) => { sockets = value; });
	const projectLoad = task(() => all<Project>('projects'), (value) => { projects = value; });
	const cableLoad = task(() => all<Cable>('power-cables'), (value) => { cables = value; });
	const looseLoad = task(() => all<Item>('non-rack-equipment'), (value) => { loose = value; });
	const roomLoad = task(() => all<Place>('rooms'), (value) => { upward.room = value; });
	const floorLoad = task(() => all<Place>('floors'), (value) => { upward.floor = value; });
	const buildingLoad = task(() => all<Place>('buildings'), (value) => { upward.building = value; });
	const memberLoad = task(() => all<Membership>('project-memberships'), (value) => { memberships = value; });
	const requestLoad = task(() => all<Request>('requests'), (value) => { requests = value; });
	const eventLoad = task(() => all<Milestone>('milestone-events'), (value) => { events = value; });
	const filingLoad = task(() => all<Project>('me/projects'), (value) => { fileable = value; });
	const meLoad = task(() => api<Me>('GET', 'me'), (value) => { me = value; });
	async function load() {
		await Promise.allSettled([rackLoad.run(), racksLoad.run(), serverLoad.run(), equipmentLoad.run(), supplyLoad.run(), spaceLoad.run(), stockLoad.run(), socketLoad.run(), projectLoad.run(), cableLoad.run(), looseLoad.run(), roomLoad.run(), floorLoad.run(), buildingLoad.run(), memberLoad.run(), requestLoad.run(), eventLoad.run(), filingLoad.run(), meLoad.run()]);
		gap = null;
	}

	onMount(() => {
		run(load);
	});

	// The form opens under the contents, below the fold: bring it up (its first field takes the focus, Panel).
	async function startMove(p: Placed) {
		moving = key(p);
		moveTo = '';
		gapError = itemMoveError = '';
		mv = mountFormOf(p);
		await tick();
		moveForm?.scrollIntoView({ block: 'start' });
	}

	async function saveMove<T>(path: string, fields: object) {
		try {
			return await api<T>('PUT', path, fields);
		} catch (err) {
			// A conflict can mean the destination changed after this form loaded.
			if (err instanceof ApiError && err.status === 409) await load().catch(() => undefined);
			throw err;
		}
	}

	async function moveItem(e: SubmitEvent) {
		e.preventDefault();
		const item = selected;
		if (!item || !moveTo || blocked) return;
		const [parent_type, pid] = moveTo.split(':');
		const mount = placeFields(item.kind, parent_type === 'rack' ? mv : null);
		const moved = item.item.name;
		const stakes = moveStakes(item.kind, item.item, requests, events, projects.find((p) => p.id === item.item.project_id)?.project_name ?? 'Its project', today);
		if (stakes.length && !(await ask(`Move ${moved}?`, stakes.join(' '), 'Move anyway', 'default'))) return;
		run(async () => {
			await saveMove(`${PATHS[item.kind]}/${item.item.id}`, { ...item.item, parent_type, parent_id: Number(pid), ...mount });
			moving = null;
			await load();
			say(`${moved} moved.`);
		}, (msg) => (itemMoveError = msg));
	}

	function moveRackTo(e: SubmitEvent) {
		e.preventDefault();
		const [parent_type, pid] = rackTo.split(':');
		run(async () => {
			rack = await saveMove<Rack>(`racks/${id}`, { ...rack, parent_type, parent_id: Number(pid) });
			[rackTo, open] = ['', null];
			await load();
			say(`${named('Rack', rack.name)} moved.`);
		}, (msg) => (rackMoveError = msg));
	}

	function startDelete() {
		if (open === 'delete') return void (open = null);
		open = 'delete';
		deleteMode = 'stock';
		deleteTo = defaultStockArea(stockAreas, roomId);
	}

	function deleteRack(e: SubmitEvent) {
		e.preventDefault();
		const query = !contents.length ? '' : deleteMode === 'cascade' ? '?cascade=true' : `?to_stock_area=${deleteTo}`;
		run(async () => {
			await api('DELETE', `racks/${id}${query}`);
			say(`${named('Rack', rack?.name ?? '')} deleted${!contents.length ? '' : deleteMode === 'cascade' ? ', with everything in it' : ': its items went to stock'}.`);
			goto(returnTo(origin, page.url), { replace: true });
		});
	}
</script>

<svelte:head><title>{rack?.name ?? 'Rack'} - Re::Rack</title></svelte:head>

<main>
	<Load task={rackLoad} label="Rack" />
	<Load task={racksLoad} label="Racks" />
	<Load task={serverLoad} label="Servers" />
	<Load task={equipmentLoad} label="Equipment" />
	<Load task={supplyLoad} label="Power supplies" />
	<Load task={spaceLoad} label="Rack spaces" />
	<Load task={stockLoad} label="Stock areas" />
	<Load task={socketLoad} label="Power sockets" />
	<Load task={projectLoad} label="Projects" />
	<Load task={cableLoad} label="Power cables" />
	<Load task={looseLoad} label="Non-rack equipment" />
	<Load task={roomLoad} label="Rooms" />
	<Load task={floorLoad} label="Floors" />
	<Load task={buildingLoad} label="Buildings" />
	<Load task={memberLoad} label="Project roles" />
	<Load task={requestLoad} label="Requests" />
	<Load task={eventLoad} label="Milestones" />
	<Load task={filingLoad} label="Available projects" />
	<Load task={meLoad} label="Rack permissions" />
	{#if rack}
		<PageHead {open} may={may(rack.project_id)} onmove={() => { rackMoveError = ''; open = open === 'move' ? null : 'move'; }} ondelete={startDelete} reserve={reserveSlot} reserveLabel="Server position reservation">
			<h1 class="mono">{rack.name}</h1>
			<p class="muted"><span class="badge" data-kind>Rack</span> <span class="badge tabular">{rack.height}U</span> <span class="badge">{rack.shape}</span> in {#if whereHref}<a href={whereHref} data-where>{where}</a>{:else}{where}{/if}.</p>
		</PageHead>
		{#if open === 'move'}
			<Panel onclose={() => (open = null)}><form class="card panel" onsubmit={moveRackTo} aria-label="Move the rack">
				<h2>Move the rack</h2>
				<select required aria-label="Move the rack to" bind:value={rackTo} onchange={() => (rackMoveError = '')}>
					<option value="" disabled>pick a target</option>
					<optgroup label="Empty rack-spaces">
						{#each freeRackSpaces as s (s.id)}<option value="rack-space:{s.id}">{named('rack-space', s.name)}</option>{/each}
					</optgroup>
					<optgroup label="Stock areas">
						{#each stockAreas as s (s.id)}<option value="stock-area:{s.id}">{named('stock-area', s.name)}</option>{/each}
					</optgroup>
				</select>
				{#if rackMoveError}<p class="move-refusal" role="alert">{rackMoveError}</p>{/if}
				<button>Move rack</button>
				<button type="button" onclick={() => (open = null)}>Cancel</button>
			</form></Panel>
		{:else if open === 'delete'}
			<Panel onclose={() => (open = null)}><form class="card panel" onsubmit={deleteRack} aria-label="Delete the rack">
				<h2>Delete the rack</h2>
				{#if contents.length}
					<p>This rack holds <span class="tabular">{plural(contents.length, 'item')}</span>.</p>
					<label><input type="radio" bind:group={deleteMode} value="stock" /> Move them to a stock area</label>
					<select aria-label="Stock area" required={deleteMode === 'stock'} disabled={deleteMode !== 'stock'} bind:value={deleteTo}>
						<option value={null} disabled>pick a stock-area</option>
						{#each stockAreas as s (s.id)}<option value={s.id}>{s.name}</option>{/each}
					</select>
					<label><input type="radio" bind:group={deleteMode} value="cascade" /> Delete everything</label>
				{/if}
				<button class="danger">Confirm delete</button>
				<button type="button" onclick={() => (open = null)}>Cancel</button>
			</form></Panel>
		{/if}
		{#snippet owned(path: string, item: unknown, inherited?: number | null)}
			<Ownership {path} item={item as Owned} {projects} {inherited} {run} reload={load} />
		{/snippet}
		<p>{@render owned('racks', rack)}</p>

		{#snippet slots(title: string, list: Placed[], stubs = false)}
			<section class="slot" aria-label={title}>
				<h3>{title}</h3>
				<!-- One card per item: its name and kind first, Move off to the side; then where it
				     sits and its size; then its project (when not the rack's), tags and power. A
				     full-depth item has its card under Front only: a line holds its place under Rear. -->
				<ul class="entries">
					{#each list as p (key(p))}
						{@const hosts = vmHosts((p.item as unknown as Owned).tags ?? [], projects)}
						{#if stubs && railsOf(p).length === 2}
						<li class="stub" data-stub><span class="mono">{p.item.name}</span> · <span class="mono tabular">U{p.item.u_position}</span> · full depth, listed under Front</li>
						{:else}
						<li class="entry">
							<div class="head">
								<a class="name mono" href={objectHref(p)}>{p.item.name}</a>
								<span class="badge">{KIND_LABELS[p.kind]}</span>
								{#if hosts.length}
									{@const names = hosts.map((h) => h.project_name).join(', ')}
									<span class="badge vm" data-vm-host title="Hosting VMs for: {names}">
										VM host{#each hosts as h (h.id)}<span class="swatch" role="img" aria-label=" for {h.project_name}" style="background: {COLORS[h.color]}"></span>{/each}
									</span>
								{/if}
								{#if may(p.item.project_id)}<button class="small move" onclick={() => startMove(p)}>Move</button>{/if}
							</div>
							<div class="meta">
								<!-- On the frame, an item takes no U: its height is left out. -->
								{#if p.item.u_position !== null}<span class="mono tabular">U{p.item.u_position}</span><span class="tabular">{heightU(p)}U</span>
								{:else if p.item.mount_mode === '0u'}<span>on the frame</span>
								{:else}<span>not placed</span><span class="tabular">{heightU(p)}U</span>{/if}
								{#if p.item.depth}<span>{p.item.depth} depth</span>{/if}
								{#if reservedTo(p)}<span class="tabular" data-window>reserved until {formatDate(reservedTo(p)!)}</span>{/if}
							</div>
							<div class="details">
								<div class="row">{@render owned(PATHS[p.kind], p.item, rack!.project_id)}</div>
								<Cables brief kind={p.kind} item={p.item} {cables} {supplies} {sockets} {racks} objects={fedObjects} {run} reload={load} />
							</div>
						</li>
						{/if}
					{:else}
						<li class="empty">empty</li>
					{/each}
				</ul>
			</section>
		{/snippet}
		<section class="card faces" aria-label="Faces">
			<RackFaces rack={rack as unknown as Obj} {contents} {projects} milestones={live} breathing={on} proposed={pending} ongap={pickGap} level={0} />
			<div class="aside">
				<h2>Faces</h2>
				<p><a href="/rack-view/?name={encodeURIComponent(rack.name)}" data-rack-view>Show in Rack view</a></p>
				{#if feeders.length}
					<p data-rack-power>
						Power: <span class="tabular">{power.load} W</span>{#if power.maximum !== null}{' '}of <span class="tabular">{power.maximum} W</span>{/if} across <span class="tabular">{plural(feeders.length, 'power supply', 'power supplies')}</span>.
						{#if power.over.length}<strong data-power-alert>Over {power.over.length === 1 ? 'its' : 'their'} maximum draw: <span class="mono">{power.over.join(', ')}</span>.</strong>{/if}
					</p>
				{/if}
				<p class="hint">Click an empty U on either available face to pick a slot.</p>
				<div class="row">
					<label>Rail
						<select value={gapRail} onchange={(e) => pickGap(0, e.currentTarget.value as Rail)}>
							<option value="front">Front</option>
							{#if rack.shape !== '2-posts'}<option value="rear">Rear</option>{/if}
						</select>
					</label>
					<label>Free U
						<select value={gap?.u ?? 0} onchange={(e) => pickGap(Number(e.currentTarget.value), gapRail)}>
							<option value={0}>{freePositions.length ? 'Choose a position' : 'No free positions'}</option>
							{#each freePositions as u (u)}<option value={u}>U{u}</option>{/each}
						</select>
					</label>
				</div>
				<div role="status">{gap ? `U${gap.u} on the ${gap.rail} rail is free.` : freePositions.length ? '' : `No free positions on the ${gapRail} rail.`}</div>
				{#if gap}
					<p class="row" data-gap>
						{#if may(rack.project_id)}<a class="button primary" href="/device-list/?kind={OBJECT_KINDS.rackable}&new=rack:{rack.id}&u={gap.u}&rail={gap.rail}" data-mount>Mount here</a>{/if}
						{#if reserveSlot}<a class="button" href={reserveSlot}>Reserve this slot</a>{/if}
					</p>
				{/if}
				{#if !reserveSlot}
					<p class="hint">To reserve a slot, you need a project role for this rack's project or a project role on any project for an internal rack.</p>
				{/if}
				{#if pending.length}
					<p data-pending>Dashed: <span class="tabular">{plural(pending.length, 'pending request')}</span> for this rack, see <a href="/requests/">Requests</a>.</p>
				{/if}
			</div>
		</section>

		<section class="card">
		<h2>Contents</h2>
		<div class="slots">
			{@render slots('Front', cols.front)}
			{#if !twoPosts}{@render slots('Rear', cols.rear, true)}{/if}
			{@render slots('On the frame (0U)', cols.off)}
		</div>
		</section>

		{#if selected}
			<!-- Keyed: Move on another item opens it anew, focus in its first field. -->
			{#key moving}
			<Panel onclose={() => (moving = null)}><form bind:this={moveForm} class="card" onsubmit={moveItem} oninput={() => (gapError = itemMoveError = '')} aria-label="Move item">
				<h3>Move <span class="mono">{selected.item.name}</span></h3>
				<label>
					To
					<select required aria-label="To" bind:value={() => moveTo, pickMoveTarget}>
						<option value="" disabled>pick a target</option>
						<optgroup label="Racks">
							<option value="rack:{id}">This rack ({rack.name})</option>
							{#each racks.filter((r) => r.id !== id) as r (r.id)}<option value="rack:{r.id}">{named('rack', r.name)} ({r.height}U, {r.shape})</option>{/each}
						</optgroup>
						<optgroup label="Stock areas">
							{#each stockAreas as s (s.id)}<option value="stock-area:{s.id}">{named('stock-area', s.name)}</option>{/each}
						</optgroup>
						{#if selected.kind === 'power-supply'}
							<optgroup label="Power sockets">
								{#each sockets as s (s.id)}<option value="power-socket:{s.id}">{named('power-socket', s.name)}</option>{/each}
							</optgroup>
						{/if}
					</select>
				</label>
				{#if moveRack}<MountFields kind={selected.kind} bind:form={mv} rack={moveRack} placeOnly />{/if}
				{#if itemMoveError}<p class="move-refusal" role="alert">{itemMoveError}</p>{/if}
				{#if gapError || blocked}
					<p class="move-refusal" role="status">
						{#if gapError}{gapError}
						{:else if missingRail}
							{named('Rack', moveRack?.name ?? '')} has no rear rail.
							{selected.kind === 'power-supply' ? 'Choose a 0U mount or a 4-posts rack.' : 'Choose a 4-posts rack.'}
						{:else if blocker}This position overlaps <a class="mono" href={objectHref(blocker)}>{blocker.item.name}</a>.
						{:else}This position is outside {named('rack', moveRack?.name ?? '')}.
						{/if}
						{#if suggestedU === undefined && blocked && !gapError && !missingRail}
							Choose another rack.
						{/if}
					</p>
					{#if suggestedU !== undefined}<button type="button" class="small" onclick={() => useSuggestedU(suggestedU!)}>Use U{suggestedU}</button>{/if}
				{/if}
				<button bind:this={moveSubmit} disabled={!moveTo || blocked}>Move</button>
				<button type="button" onclick={() => (moving = null)}>Cancel</button>
				{#if moveRack}
					<div class="move-preview" data-move-preview>
						<p class="hint">Click a free U on the destination rack, or enter the position above.</p>
						<RackFaces rack={moveRack as unknown as Obj} contents={atDestination} {projects} ongap={pickMoveSlot} level={0}
							proposed={proposedMove ? [{ ...proposedMove, label: selected.item.name }] : []} />
					</div>
				{/if}
			</form></Panel>
			{/key}
		{/if}

	{:else}
		<h1>Rack</h1>
	{/if}

	<Callout bind:text={error} />
</main>

<style>
	.move-refusal {
		flex-basis: 100%;
		margin: 0;
	}
	.move-preview {
		flex-basis: 100%;
		min-width: 0;
		overflow-x: auto;
	}

	.card > h2,
	.slot > h3 {
		margin-top: 0;
	}
	/* The faces at their drawn size, what they say beside them; under them on a narrow screen. */
	.faces {
		display: flex;
		flex-wrap: wrap;
		align-items: flex-start;
		gap: var(--space-5);
	}
	.faces .aside {
		flex: 1 1 16rem;
		min-width: 0;
	}
	.faces .aside > :first-child {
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
		border-radius: var(--radius);
		background: var(--surface);
		box-shadow: var(--shadow-sm);
	}
	/* A full-depth item under Rear: one muted line at its place, its card is under Front. */
	.stub {
		padding: var(--space-2) var(--space-4);
		border: 1px dashed var(--border-strong);
		border-radius: var(--radius);
		color: var(--muted);
		font-size: 0.9em;
		overflow-wrap: anywhere;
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
		scroll-margin-top: calc(var(--bar-h, 0px) + var(--space-3)); /* clear of the phone's top bar when brought into view */
	}
	.panel {
		margin-top: var(--space-3);
	}
</style>
