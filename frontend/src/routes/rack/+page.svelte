<script lang="ts">
	import { putFresh } from '#lib/put-fresh';
	import Load from '#lib/Load.svelte';
	import { loadTask } from '#lib/load.svelte';
	const task = <T,>(get: () => Promise<T>, apply: (data: T) => void) => loadTask(get, apply, () => { void goto('/login/'); });
	// Rack detail (SPEC §7): rack faces, contents, and move and reservation shortcuts.
	import { onMount, tick, untrack } from 'svelte';
	import { afterNavigate, goto } from '$app/navigation';
	import { page, type ReadonlyURL } from '$app/state';
	import { api, ApiError } from '#lib/api';
	import { connectedSupplies, fedItems, itemsAt, projectRows } from '#lib/detail-inventory';
	import PageHead from '#lib/PageHead.svelte';
	import { returnTo } from '#lib/nav';
	import { columns, defaultStockArea, fitsSlot, heightU, mountFormOf, nearestSlot, newMountForm, PATHS, placeFields, railsOf, slotBlocker, type Item, type Kind, type MountForm, type Placed, type Rail, type RackSlot } from '#lib/rack';
	import MountFields from '#lib/MountFields.svelte';
	import { COLORS, freeRuns, KIND_LABELS, locate, objectHref, placeHref, type Obj, type ObjKind, type Entry, type Place, type Places } from '#lib/scope';
	import RackKey from '#lib/RackKey.svelte';
	import RackFaces from '#lib/RackFaces.svelte';
	import { breathing, covers, type Milestone } from '#lib/milestones';
	import { formatDate, utcDay } from '#lib/dates';
	import CreateObject from '#lib/CreateObject.svelte';
	import { formatURange, mountSlot, pendingAt, pendingWarning } from '#lib/rack-planning';
	import { vmHosts, type Owned, type Project } from '#lib/ownership';
	import Ownership from '#lib/Ownership.svelte';
	import { racksInRoom, rackPower, type Cable, type PowerItem } from '#lib/power';
	import Cables from '#lib/Cables.svelte';
	import RackTelemetry from '#lib/RackTelemetry.svelte';
	import { pendingSlots, requestWindow, slotOf, slotReserveHref, type Request } from '#lib/requests';
	import { errorText, named, plural } from '#lib/text';
	import Callout from '#lib/Callout.svelte';
	import { ask, say } from '#lib/notice.svelte';
	import { canMove, type Me, type Membership } from '#lib/roles';
	import Panel from '#lib/Panel.svelte';
	import FieldCheck from '#lib/FieldCheck.svelte';
	import { moveStakes, objectHolds, unknownStakes } from '#lib/move';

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
	let origin: ReadonlyURL | undefined;
	afterNavigate(({ from }) => (origin ??= from?.url ?? page.url));
	let rack = $state<Rack | null>(null);
	let racks = $state<Rack[]>([]);
	let contents = $state<Placed[]>([]);
	let rackSpaces = $state<InRoom[]>([]);
	let stockAreas = $state<StockArea[]>([]);
	let sockets = $state<Socket[]>([]);
	let remoteSupplies = $state<PowerItem[]>([]);
	let cables = $state<Cable[]>([]);
	let remoteFed = $state<Entry[]>([]);
	let upward = $state<Record<string, Place[]>>({}); // rooms, floors, buildings: where the rack's place is on a plan
	let projects = $state<Project[]>([]);
	let fileable = $state<Project[]>([]);
	let requests = $state<Request[]>([]);
	let events = $state<Milestone[]>([]);
	let error = $state('');
	// The faces (SPEC §7, free U in their caption): today's milestones, pending requests dashed, a click on a gap offers to mount there.
	const today = utcDay();
	const live = $derived(events.filter((ev) => covers(ev, today)));
	const on = $derived(breathing(events, today));
	const pending = $derived(pendingSlots(requests, id));
	let gap = $state<RackSlot | null>(null);
	let gapRail = $state<Rail>('front');
	let drawing = $state<HTMLDivElement>();
	let anchor = $state<{ top: number; above: boolean } | null>(null);
	let moveFace = $state<Rail>('front');
	const runs = $derived(freeRuns(rack?.height ?? 0, contents, pending, gapRail));
	const pickedRun = $derived(gap && runs.find((run) => gap!.u >= run.from && gap!.u < run.from + run.size));
	const pickedSize = $derived(gap && rack && fitsSlot({ u: gap.u, size: 1, rails: [gap.rail] }, rack.height, contents) ? 1 : 0.5);
	const pendingIds = $derived(gap ? pendingAt(pending, gap.u, gap.rail, pickedSize) : []);
	const pendingRequests = $derived(requests.filter((r) => r.status === 'pending' && r.type === 'rack-position' && r.rack_id === id));
	const reserveSlot = $derived(rack && slotReserveHref('rack', rack, fileable, gap ?? undefined));
	const mountAllowed = $derived.by(() => rack && !contentsUnavailable && !requestLoad.loading && !requestLoad.error && may(rack.project_id) && (!pendingIds.length || me?.global_role === 'admin'));
	function pickGap(u: number, rail: Rail) {
		anchor = null;
		gapRail = rail;
		gap = rack && fitsSlot({ u, size: 0.5, rails: [rail] }, rack.height, contents) ? { u, rail } : null;
	}
	function pickFace(u: number, rail: Rail, row?: DOMRect) {
		pickGap(u, rail);
		if (row && drawing) {
			const above = row.bottom + 160 > window.innerHeight;
			anchor = { top: (above ? row.top : row.bottom) - drawing.getBoundingClientRect().top, above };
		}
	}
	async function reserve(e: MouseEvent) {
		if (!pendingIds.length || !reserveSlot) return;
		e.preventDefault();
		const href = reserveSlot;
		if (await ask(pendingWarning(pendingIds), `Your request and ${pendingIds.join(', ')} will stay pending. The approver will choose which to approve.`, 'Continue to reserve', 'default')) await goto(href);
	}
	function checkPlacement(kind: Kind, mount: MountForm) {
		const slot = mountSlot(kind, mount);
		if (!rack || !slot) return { message: '', blocked: false };
		if (twoPosts && slot.rails.includes('rear')) return { message: 'This rack has no rear rail.', blocked: true };
		if (!fitsSlot(slot, rack.height, contents)) {
			const occupant = slotBlocker(slot, contents);
			return {
				message: occupant ? `This position overlaps ${occupant.item.name}.` : 'This position is outside the rack.',
				blocked: true,
				suggestedU: nearestSlot(slot, rack.height, contents)
			};
		}
		const ids = new Set(slot.rails.flatMap((rail) => pendingAt(pending, slot.u, rail, slot.size)));
		return {
			message: ids.size ? `${pendingWarning([...ids])}. Mounting here may block approval.` : '',
			blocked: ids.size > 0 && me?.global_role !== 'admin'
		};
	}
	const creationPlaces = $derived({ ...upward, 'stock-area': stockAreas, 'rack-space': rackSpaces, 'power-socket': sockets } as Places);
	async function created(kind: ObjKind, item: { id: number }) {
		await contentsLoad.run();
		gap = null;
		const mounted = contents.find((p) => p.kind === kind && p.item.id === item.id);
		if (mounted) gapRail = railsOf(mounted)[0] ?? 'front';
		await tick();
		const target = drawing?.querySelector<HTMLElement>(`[data-key="${kind}:${item.id}"]`) ?? document.getElementById(`contents-${kind}-${item.id}`);
		target?.focus({ preventScroll: true });
		target?.scrollIntoView({ block: 'center' });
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
	const fedObjects = $derived([...contents, ...remoteFed]);
	const supplies = $derived([...feeders, ...remoteSupplies]);
	const key = (p: Placed) => `${p.kind}:${p.item.id}`;
	const selected = $derived(contents.find((p) => key(p) === moving));
	const moveRack = $derived(moveTo === `rack:${id}` ? rack : racks.find((r) => `rack:${r.id}` === moveTo));
	let destination = $state<Placed[]>([]);
	const destinationBusy = $derived.by(() => moveRack?.id === id ? contentsUnavailable
		: !!moveRack && (destinationLoad.loading || !!destinationLoad.error));
	const atDestination = $derived((moveRack?.id === id ? contents : moveRack ? destination : [])
		.filter((p) => key(p) !== moving));

	function moveSlot(p: Placed, u: number, rail: Rail) {
		const item = { ...p.item, u_position: u, rail };
		return { u, size: heightU(p), rails: railsOf({ kind: p.kind, item }) };
	}

	const proposedMove = $derived(selected && !(selected.kind === 'power-supply' && mv.mountMode === '0u') ? moveSlot(selected, mv.uPosition, mv.rail as Rail) : null);
	const slotFits = (slot: NonNullable<typeof proposedMove>) =>
		!!moveRack && !(moveRack.shape === '2-posts' && slot.rails.includes('rear')) && fitsSlot(slot, moveRack.height, atDestination);
	const missingRail = $derived(moveRack?.shape === '2-posts' && proposedMove?.rails.includes('rear'));
	const blocked = $derived(!destinationBusy && !!moveRack && !!proposedMove && !slotFits(proposedMove));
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
		if (moveRack?.shape === '2-posts') mv.rail = moveFace = 'front';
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
	let missing = $state(false);
	const rackLoad = task(async () => {
		try {
			return await api<Rack>('GET', `racks/${id}`);
		} catch (err) {
			if (err instanceof ApiError && err.status === 404) return null;
			throw err;
		}
	}, (value) => { rack = value; missing = value === null; });
	const racksLoad = task(() => all<Rack>('racks'), (value) => { racks = value; });
	const rackItems = (rackID: number) => itemsAt(['server', 'equipment', 'power-supply'], { parent_type: 'rack', parent_id: rackID }) as Promise<Placed[]>;
	const contentsLoad = task(() => rackItems(id), (value) => { contents = value; });
	const destinationLoad = task(() => rackItems(moveRack!.id), (value) => { destination = value; });
	const loadSupplies = () => all<PowerItem>('power-supplies');
	const spaceLoad = task(() => all<InRoom>('rack-spaces'), (value) => { rackSpaces = value; });
	const stockLoad = task(() => all<StockArea>('stock-areas'), (value) => { stockAreas = value; });
	const socketLoad = task(() => all<Socket>('power-sockets'), (value) => { sockets = value; });
	const projectLoad = task(() => all<Project>('projects'), (value) => { projects = value; });
	const cableLoad = task(() => all<Cable>('power-cables'), (value) => { cables = value; });
	const powerLoad = task(() => {
		const supplyIDs = new Set(feeders.map((item) => item.id));
		const known = new Set(contents.map(key));
		return Promise.all([fedItems(cables, supplyIDs, known), connectedSupplies(cables, known, supplyIDs)]);
	}, ([fed, providers]) => { remoteFed = fed; remoteSupplies = providers; });
	const roomLoad = task(() => all<Place>('rooms'), (value) => { upward.room = value; });
	const floorLoad = task(() => all<Place>('floors'), (value) => { upward.floor = value; });
	const buildingLoad = task(() => all<Place>('buildings'), (value) => { upward.building = value; });
	const projectIDs = $derived([rack?.project_id, ...contents.map(({ item }) => item.project_id)]);
	const memberLoad = task(() => projectRows<Membership>('project-memberships', projectIDs), (value) => { memberships = value; });
	const requestLoad = task(() => all<Request>('requests'), (value) => { requests = value; });
	const eventLoad = task(() => projectRows<Milestone>('milestone-events', projectIDs), (value) => { events = value; });
	$effect(() => {
		if (rackLoad.loading || contentsLoad.loading) return;
		void projectIDs;
		untrack(() => {
			void eventLoad.run();
			void memberLoad.run();
		});
	});
	$effect(() => {
		if (contentsLoad.loading || cableLoad.loading) return;
		void cables;
		void contents;
		untrack(() => { void powerLoad.run(); });
	});
	const filingLoad = task(() => all<Project>('me/projects'), (value) => { fileable = value; });
	const meLoad = task(() => api<Me>('GET', 'me'), (value) => { me = value; });
	async function load() {
		await Promise.allSettled([rackLoad.run(), racksLoad.run(), contentsLoad.run(), spaceLoad.run(), stockLoad.run(), socketLoad.run(), projectLoad.run(), cableLoad.run(), roomLoad.run(), floorLoad.run(), buildingLoad.run(), requestLoad.run(), filingLoad.run(), meLoad.run()]);
		if (moving && moveRack && moveRack.id !== id) await destinationLoad.run();
		gap = null;
	}

	onMount(() => {
		run(load);
	});

	// The form opens under the contents, below the fold: bring it up (its first field takes the focus, Panel).
	async function startMove(p: Placed) {
		moving = key(p);
		gap = null;
		moveTo = `rack:${id}`;
		gapError = itemMoveError = '';
		mv = mountFormOf(p);
		moveFace = railsOf(p)[0] ?? 'front';
		await tick();
		moveForm?.scrollIntoView({ block: 'start' });
	}

	async function saveMove<T extends object>(path: string, fields: Partial<T>) {
		try {
			return await putFresh<T>(path, fields);
		} catch (err) {
			// A conflict can mean the destination changed after this form loaded.
			if (err instanceof ApiError && err.status === 409) await load().catch(() => undefined);
			throw err;
		}
	}

	async function moveItem(e: SubmitEvent) {
		e.preventDefault();
		const item = selected;
		if (!item || !moveTo || destinationBusy || blocked) return;
		const [parent_type, pid] = moveTo.split(':');
		const mount = placeFields(item.kind, parent_type === 'rack' ? mv : null);
		const moved = item.item.name;
		const stakes = moveStakes(item.kind, item.item, requests, events, projects.find((p) => p.id === item.item.project_id)?.project_name ?? 'Its project', today);
		if (stakes.length && !(await ask(`Move ${moved}?`, stakes.join(' '), 'Move anyway', 'default'))) return;
		run(async () => {
			await saveMove(`${PATHS[item.kind]}/${item.item.id}`, { parent_type, parent_id: Number(pid), ...mount });
			moving = null;
			await load();
			say(`${moved} moved.`);
		}, (msg) => (itemMoveError = msg));
	}

	function rackStakes() {
		const lines = unknownStakes(!!requestLoad.error, !!eventLoad.error, false);
		if (requestLoad.loading || eventLoad.loading) lines.push('Holds are still loading.');
		for (const { kind, item } of [{ kind: 'rack', item: rack! }, ...contents]) {
			if (kind !== 'rack') lines.push(item.name);
			for (const hold of objectHolds(kind, item, requests, events, today, vmHosts((item as Owned).tags ?? [], projects))) {
				lines.push(`${item.name} · ${hold.label} · ${hold.window}`);
			}
		}
		for (const req of pendingRequests) lines.push(`Pending: request #${req.id} · ${req.item?.name ?? slotOf(req)} · ${requestWindow(req)}`);
		return lines.join('\n');
	}

	const contentsUnavailable = $derived(contentsLoad.loading || !!contentsLoad.error);

	async function moveRackTo(e: SubmitEvent) {
		e.preventDefault();
		if (!rack || contentsUnavailable) return;
		const [parent_type, pid] = rackTo.split(':');
		const target = (parent_type === 'rack-space' ? rackSpaces : stockAreas).find((place) => place.id === Number(pid));
		if (!target || !(await ask(`Move ${named('Rack', rack.name)} to ${target.name}?`, [contents.length ? 'All mounted items move with the rack.' : '', rackStakes()].filter(Boolean).join('\n'), 'Move rack', 'default'))) return;
		run(async () => {
			rack = await saveMove<Rack>(`racks/${id}`, { parent_type, parent_id: Number(pid) });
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

	async function deleteRack(e: SubmitEvent) {
		e.preventDefault();
		if (!rack || contentsUnavailable) return;
		const effect = !contents.length ? 'The empty rack will be deleted.' : deleteMode === 'cascade'
			? 'All mounted items and their power connections will be deleted.'
			: `All mounted items will move to stock in ${stockAreas.find((area) => area.id === deleteTo)?.name}.`;
		if (!(await ask(`Delete ${named('Rack', rack.name)}?`, `${effect} This cannot be undone.\n${rackStakes()}`))) return;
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
	<Load task={contentsLoad} label="Rack contents" />
	<Load task={spaceLoad} label="Rack spaces" />
	<Load task={stockLoad} label="Stock areas" />
	<Load task={socketLoad} label="Power sockets" />
	<Load task={projectLoad} label="Projects" />
	<Load task={cableLoad} label="Power cables" />
	<Load task={powerLoad} label="Connected objects" />
	<Load task={roomLoad} label="Rooms" />
	<Load task={floorLoad} label="Floors" />
	<Load task={buildingLoad} label="Buildings" />
	<Load task={memberLoad} label="Project roles" />
	<Load task={requestLoad} label="Requests" />
	<Load task={eventLoad} label="Milestones" />
	<Load task={filingLoad} label="Available projects" />
	<Load task={meLoad} label="Rack permissions" />
	{#if rack}
		<PageHead {open} may={may(rack.project_id)} onmove={() => { rackMoveError = ''; open = open === 'move' ? null : 'move'; }} ondelete={startDelete}>
			<h1 class="mono">{rack.name}</h1>
			<p class="muted"><span class="badge" data-kind>Rack</span> <span class="tabular">{rack.height}U</span>, {rack.shape.replace('posts', 'post')} in {#if whereHref}<a href={whereHref} data-where>{where}</a>{:else}{where}{/if}.</p>
		</PageHead>
		{#if open === 'move'}
			<Panel onclose={() => (open = null)}><form class="card panel" onsubmit={moveRackTo} aria-label="Move the rack">
				<h2>Move the rack</h2>
				<select required aria-label="Move the rack to" bind:value={rackTo} onchange={() => (rackMoveError = '')}>
					<option value="" disabled>pick a target</option>
					{#if freeRackSpaces.length}<optgroup label="Empty rack-spaces">
						{#each freeRackSpaces as s (s.id)}<option value="rack-space:{s.id}">{named('rack-space', s.name)}</option>{/each}
					</optgroup>{/if}
					<optgroup label="Stock areas">
						{#each stockAreas as s (s.id)}<option value="stock-area:{s.id}">{named('stock-area', s.name)}</option>{/each}
					</optgroup>
				</select>
				{#if rackMoveError}<p class="move-refusal" role="alert">{rackMoveError}</p>{/if}
				<button disabled={contentsUnavailable}>Move rack</button>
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
				<button class="danger" disabled={contentsUnavailable}>Confirm delete</button>
				<button type="button" onclick={() => (open = null)}>Cancel</button>
			</form></Panel>
		{/if}
		{#snippet owned(path: string, item: unknown, inherited?: number | null)}
			<Ownership editable={may((item as Owned).project_id)} {path} item={item as Owned} {projects} {inherited} {run} reload={load} />
		{/snippet}
		<div class="ownership">{@render owned('racks', rack)}</div>

		{#snippet faceSwitch(face: Rail, change: (rail: Rail) => void)}
			<div class="face-switch row" role="group" aria-label="Show face">
				<button type="button" aria-pressed={face === 'front'} onclick={() => change('front')}>Front</button>
				<button type="button" aria-pressed={face === 'rear'} onclick={() => change('rear')}>Rear</button>
			</div>
		{/snippet}
		{#snippet moveEditor(selected: Placed)}
			<!-- Keyed: Move on another item opens it anew, focus in its first field. -->
			{#key moving}
			<Panel onclose={() => (moving = null)}><form bind:this={moveForm} class="card" onsubmit={moveItem} oninput={() => (gapError = itemMoveError = '')} aria-label="Move item">
				<div class="move-fields">
				<h3>Move <span class="mono">{selected.item.name}</span></h3>
				<label>
					To
					<select required aria-label="To" bind:value={() => moveTo, pickMoveTarget}>
						<option value="" disabled>pick a target</option>
						<optgroup label="Racks">
							<option value="rack:{id}">This rack ({rack?.name})</option>
							{#each racks.filter((r) => r.id !== id) as r (r.id)}<option value="rack:{r.id}">{named('rack', r.name)} ({r.height}U, {r.shape.replace('posts', 'post')})</option>{/each}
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
							{selected.kind === 'power-supply' ? 'Choose a 0U mount or a 4-post rack.' : 'Choose a 4-post rack.'}
						{:else if blocker}This position overlaps <a class="mono" href={objectHref(blocker)}>{blocker.item.name}</a>.
						{:else}This position is outside {named('rack', moveRack?.name ?? '')}.
						{/if}
						{#if suggestedU === undefined && blocked && !gapError && !missingRail}
							Choose another rack.
						{/if}
					</p>
					{#if suggestedU !== undefined}<button type="button" class="small" onclick={() => useSuggestedU(suggestedU!)}>Use U{suggestedU}</button>{/if}
				{/if}
				<button bind:this={moveSubmit} disabled={!moveTo || destinationBusy || blocked}>Move</button>
				<button type="button" onclick={() => (moving = null)}>Cancel</button>
				</div>
				{#if moveRack && moveRack.id !== id && (destinationLoad.loading || destinationLoad.error)}
					<Load task={destinationLoad} label="Destination rack contents" />
				{:else if moveRack && !destinationBusy}
					<div class="move-preview" data-move-preview>
						<p class="hint">Pick a free U on the destination rack or enter the position.</p>
						{#if moveRack.shape !== '2-posts'}{@render faceSwitch(moveFace, (rail) => (moveFace = rail))}{/if}
						<RackFaces rack={moveRack as unknown as Obj} contents={atDestination} {projects} ongap={pickMoveSlot} level={0}
							compact phoneFace={moveFace} proposed={[...pendingSlots(requests, moveRack.id), ...(proposedMove ? [{ ...proposedMove, label: 'Move' }] : [])]} />
					</div>
				{/if}
			</form></Panel>
			{/key}
		{/snippet}

		{#snippet slots(title: string, list: Placed[], stubs = false)}
			<section class="slot" aria-label={title}>
				<h3>{title}</h3>
				<!-- One row per item: its name and kind first, Move off to the side; then where it
				     sits and its size; then its project (when not the rack's), tags and power. A
				     full-depth item has its row under Front only: a line holds its place under Rear. -->
				<ul class="entries">
					{#each list as p (key(p))}
						{@const hosts = vmHosts((p.item as unknown as Owned).tags ?? [], projects)}
						{#if stubs && railsOf(p).length === 2}
						<li class="stub" data-stub><span class="mono">{p.item.name}</span> · <span class="mono tabular">U{p.item.u_position}</span> · full depth, listed under Front</li>
						{:else}
						<li class="entry">
							<div class="head">
								<a class="name mono" id="contents-{p.kind}-{p.item.id}" href={objectHref(p)}>{p.item.name}</a>
								<span class="badge">{KIND_LABELS[p.kind]}</span>
								{#if p.kind === 'power-supply' && p.item.power_alert}<span class="badge overload">Overloaded</span>{/if}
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
								<details><summary>Project and tags</summary>{@render owned(PATHS[p.kind], p.item, rack!.project_id)}</details>
								<Cables capacityUnknown={!!cableLoad.error || cableLoad.loading} brief kind={p.kind} item={p.item} {cables} {supplies} {loadSupplies} {sockets} {racks} rooms={upward.room} {roomId} nearRacks={racksInRoom(racks, rackSpaces, roomId)} objects={fedObjects} {run} reload={load} />
							</div>
							{#if moving === key(p)}{@render moveEditor(p)}{/if}
						</li>
						{/if}
					{:else}
						<li class="empty">empty</li>
					{/each}
				</ul>
			</section>
		{/snippet}
		<section class="card" aria-labelledby="rack-faces">
			<h2 id="rack-faces">Rack faces</h2>
			{#snippet actions()}
				<div class="row selection" data-gap class:claimed={pendingIds.length > 0}>
					{#if gap}
						<span role="status"><strong>U{gap.u} · {gap.rail}</strong>{#if pendingIds.length} · Claimed by pending {pendingIds.join(', ')}{/if}</span>
						{#if mountAllowed}
							<CreateObject kinds={['server', 'equipment', 'power-supply']} label="rackable object" trigger="Mount"
								racks={[rack as unknown as Obj]} places={creationPlaces} {projects} preset={{ where: `rack:${id}`, ...gap }} {checkPlacement} oncreated={created} />
						{:else if rack && !may(rack.project_id) && !reserveSlot}
							<span>You can view this rack only. Ask a project lead to mount or reserve here.</span>
						{:else if pendingIds.length && me?.global_role !== 'admin'}
							<span>Only an admin can mount here.</span>
						{/if}
					{/if}
					{#if reserveSlot}<a class="button" href={reserveSlot} onclick={reserve}>{gap ? 'Reserve' : 'Reserve a slot'}</a>{/if}
					{#if gap}<button type="button" aria-label="Clear picked position" title="Clear picked position" onclick={() => (gap = null)}>×</button>{/if}
				</div>
			{/snippet}
			<div class="faces">
				<div class="drawing" bind:this={drawing}>
					{#if !twoPosts}{@render faceSwitch(gapRail, (rail) => pickGap(gap?.u ?? 0, rail))}{/if}
					<!-- svelte-ignore a11y_no_noninteractive_tabindex (Keyboard scrolling.) -->
					<div class="rack-figure" role="region" aria-label="Rack faces" tabindex="0">
						<RackFaces rack={rack as unknown as Obj} {contents} {projects} milestones={live} breathing={on} phoneFace={gapRail}
							proposed={[...pending, ...(gap ? [{ u: gap.u, size: pickedSize, rails: [gap.rail], label: 'Picked' }] : [])]}
							ongap={pickFace} level={0} currentRack railSummary />
					</div>
					{#if gap && anchor}
						<div class="pick" class:above={anchor.above} class:rear={gap.rail === 'rear'} style:--picked-top={anchor.top + 'px'}>
							{@render actions()}
						</div>
					{/if}
				</div>
				<div class="aside">
					<h3>Free space</h3>
					<p class="hint">Pick a position on a face or choose a run free on the {gapRail} rail.</p>
					<div class="row">
						<label>Rail
							<select value={gapRail} onchange={(e) => pickGap(gap?.u ?? 0, e.currentTarget.value as Rail)}>
								<option value="front">Front</option>
								{#if !twoPosts}<option value="rear">Rear</option>{/if}
							</select>
						</label>
						<label>Free run
							<select value={pickedRun?.from ?? 0} onchange={(e) => pickGap(Number(e.currentTarget.value), gapRail)}>
								<option value={0}>{runs.length ? 'Choose a run' : 'No free runs'}</option>
								{#each runs as run (run.from)}<option value={run.from}>{formatURange(run)} · {run.size}U{run.pendingU ? ` (${run.pendingU}U pending)` : ''}</option>{/each}
							</select>
						</label>
						{#if pickedRun}
							<label>Position
								<input type="number" step="0.5" required min={pickedRun.from} max={pickedRun.from + pickedRun.size - 0.5}
									value={gap?.u} onchange={(e) => {
										const input = e.currentTarget;
										if (input.validity.valid) pickGap(input.valueAsNumber, gapRail);
										else input.value = String(gap?.u);
									}} />
							</label>
						{/if}
					</div>
					{#if !gap || !anchor}{@render actions()}{/if}
					{#if pendingRequests.length}
						<h3>Pending requests</h3>
						<ul data-pending>
							{#each pendingRequests as request (request.id)}
								{@const proposal = pending.find((p) => p.label.startsWith(`#${request.id} `))}
								{@const taken = proposal && slotBlocker({ ...proposal, rails: proposal.rails as Rail[] }, contents)}
								<li><a href="/requests/?for_rack={id}&request={request.id}">#{request.id} {request.item?.name}</a> · {slotOf(request)} · {request.requester.includes('@') ? request.requester.split('@')[0] : request.requester} · {request.reservation_from || request.reservation_to ? requestWindow(request) : 'open-ended'}{#if taken}{' · '}taken by <a class="mono" href={objectHref(taken)}>{taken.item.name}</a>{/if}</li>
							{/each}
						</ul>
						<a href="/requests/?for_rack={id}">Requests for this rack</a>
					{/if}
					<section class="power">
					<h3>Power</h3>
					<RackTelemetry rackId={id} supplies={feeders} contents={contentsLoad.loading ? 'loading' : contentsLoad.error ? 'failed' : 'ready'} />
					{#if contentsUnavailable}
						<p class="muted">{contentsLoad.loading ? 'Loading the rack contents…' : 'Power unknown: the rack contents did not load.'}</p>
					{:else if feeders.length}
						<p data-rack-power class:overload={power.over.length}>
							<span class="tabular">{power.load} W</span>{#if power.maximum !== null}{' '}of <span class="tabular">{power.maximum} W</span>{/if}{' '}across <span class="tabular">{plural(feeders.length, 'power supply', 'power supplies')}</span>{#if feeders.some((p) => p.maximum_watts == null)}{' '}(maximum draw not declared{feeders.length > 1 ? ' for all supplies' : ''}){/if}.
							{#each feeders.filter((p) => !cables.some((c) => c.consumer_kind === 'power-supply' && c.consumer_id === p.id)) as feeder (feeder.id)}
								{' '}{feeder.name} is not plugged in.
							{/each}
							{#if power.over.length}<strong data-power-alert>Overloaded: <span class="mono">{power.over.join(', ')}</span>.</strong>{/if}
						</p>
					{:else}<p>No power supplies in this rack.</p>{/if}
					</section>
					<p><a href="/rack-view/?name={encodeURIComponent(rack.name)}" data-rack-view>Show in Rack view</a></p>
				</div>
			</div>
			<RackKey />
		</section>

		<section class="card">
		<h2>Contents</h2>
		<div class="slots" class:editing={!!moving}>
			{@render slots('Front', cols.front)}
			{#if !twoPosts && cols.rear.length}{@render slots('Rear', cols.rear, true)}{/if}
			{#if cols.off.length}{@render slots('On the frame (0U)', cols.off)}{/if}
		</div>
		</section>

		{#key rack.id}<FieldCheck {rack} {contents} where={where ?? ''} ready={!contentsUnavailable} />{/key}

	{:else if missing}
		<h1>Rack not found</h1>
		<p>This rack no longer exists or the link is incorrect. <a href="/device-list/?kind=rack">Back to Racks</a></p>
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
	.ownership { margin-bottom: var(--space-4); }
	.slots.editing { grid-template-columns: minmax(0, 1fr); }
	.move-fields {
		flex: 1 1 15rem;
		display: flex;
		flex-wrap: wrap;
		align-items: end;
		gap: var(--space-3);
		align-self: flex-start;
		min-width: 0;
	}
	.move-fields h3, .move-fields p { flex-basis: 100%; margin: 0; }
	.move-fields :global(label), .move-fields :global(select) { max-width: 100%; }
	.move-preview {
		max-width: 100%;
		min-width: 0;
		max-height: 60vh;
		overflow: auto;
	}
	.face-switch { display: none; }
	.drawing { position: relative; max-width: 100%; }
	.drawing :global([data-key]:focus) { outline: 2px solid var(--focus-on-paper); outline-offset: -2px; }
	.pick {
		position: absolute;
		top: var(--picked-top);
		left: 0;
		z-index: 3;
		width: min(22rem, 100%);
		background: var(--surface);
		border: 1px solid var(--border-strong);
		border-radius: var(--radius);
		box-shadow: var(--shadow-lg);
	}
	.pick.above { transform: translateY(-100%); }
	.pick.rear { left: auto; right: 0; }
	.selection { gap: var(--space-2); padding: var(--space-2); }
	.selection.claimed { background: var(--warning-soft); color: var(--warning-text); }
	.power { border-top: 1px solid var(--border); margin-top: var(--space-4); }
	@media (max-width: 45rem) {
		.face-switch { display: flex; position: sticky; top: var(--bar-h, 0px); z-index: 2; background: var(--surface); }
		.move-preview .face-switch { top: 0; }
		.drawing { width: 100%; }
		.pick, .pick.above { position: sticky; top: auto; bottom: 0; transform: none; }
		.move-preview { width: 100%; max-height: 45vh; }
		.slot, form.card { padding: var(--space-2); }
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
	.rack-figure { max-width: 100%; overflow-x: auto; padding: var(--space-2); }
	.faces .aside {
		flex: 1 1 16rem;
		min-width: 0;
	}
	.faces .aside > :first-child {
		margin-top: 0;
	}
	.slots {
		display: grid;
		grid-template-columns: repeat(auto-fit, minmax(min(18rem, 100%), 1fr));
		gap: var(--space-4);
	}
	.slot {
		min-width: 0; /* a long cable list is cut to the column, not widening it */
		padding: var(--space-4);
		border: 1px solid var(--border);
		border-radius: var(--radius);
	}
	/* minmax(0, 1fr): a long select or cable label is cut to the card, not widening the slot. */
	.entries,
	.entry,
	.details {
		grid-template-columns: minmax(0, 1fr);
	}
	/* Rows of one list divided by a quiet border (DESIGN.md Tables): no card in the card. */
	.entries {
		display: grid;
		margin: 0;
		padding: 0;
		list-style: none;
	}
	.entries > li {
		padding-block: var(--space-3);
	}
	.entries > li + li {
		border-top: 1px solid var(--border);
	}
	.entries > li:first-child {
		padding-top: 0;
	}
	.entries > li:last-child {
		padding-bottom: 0;
	}
	.entry {
		display: grid;
		gap: var(--space-2);
		min-width: 0;
	}
	/* A full-depth item under Rear: one muted line at its place, its row is under Front. */
	.stub {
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
	/* Position, height and depth wrap with consistent spacing. */
	.meta {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-2);
		color: var(--muted);
		font-size: 0.9em;
	}
	.overload { color: var(--danger-text); background: var(--danger-soft); border-color: var(--danger-line); }
	.aside { scroll-margin-block: calc(var(--bar-h, 0px) + var(--space-3)); }
	.details {
		display: grid;
		gap: var(--space-2);
		padding-top: var(--space-2);
		border-top: 1px solid var(--border);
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
