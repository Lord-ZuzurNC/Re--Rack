<script lang="ts">
	// Building plan editor, /building/?id=<building>&floor=<floor>.
	// Every coordinate is in millimetres. Walls and room corners are on one plan shared by
	// the building and its floors; whatever sits in a room is stored relative to the room's
	// origin (see roomOrigin) and drawn in a Group placed there, so it moves with the room.
	// Saving: walls on the explicit "Save walls" button (a plan is only valid from 2
	// points on); everything else is saved as soon as it is created, dragged or rotated.
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { Stage, Layer, Line, Circle, Group, Rect, Text } from 'svelte-konva';
	import type { KonvaEventObject } from 'konva/lib/Node';
	import type Konva from 'konva';
	import { api, ApiError, getToken } from '#lib/api';
	import { GRID_SIZE_MM, snapToGrid, type Point } from '#lib/geometry/grid';
	import { addPoint, validatePlan } from '#lib/geometry/wall';
	import { dragCorner, type CornerIndex, type Quad } from '#lib/geometry/deformableQuad';
	import { distributePoints } from '#lib/geometry/lineDistribute';
	import { normalizeAngleDeg } from '#lib/geometry/orientation';
	import { flat, modifierOf, offset, rectQuad, roomOrigin, toRoom } from '#lib/plan';
	import { ownerFields, type Owned, type Project } from '#lib/ownership';
	import Ownership from '#lib/Ownership.svelte';
	import Cables from '#lib/Cables.svelte';
	import { POWER_UNITS, powerFields, type Cable, type PowerItem, type Unit } from '#lib/power';

	interface Entity {
		id: number;
		name: string;
	}
	interface Building extends Entity {
		walls: Point[] | null;
	}
	interface Floor extends Entity {
		building_id: number;
	}
	interface Room extends Entity {
		floor_id: number;
		corners: Quad | null;
	}
	interface InRoom extends Entity {
		room_id: number;
	}
	interface Shaped extends InRoom {
		corners: Quad | null;
	}
	interface RackSpace extends InRoom {
		x: number | null;
		y: number | null;
		orientation: number;
	}
	interface Socket extends InRoom {
		x: number | null;
		y: number | null;
		type: string;
		shared_socket: boolean; // 2+ cables on it, any kind (DESIGN §8)
	}
	interface NonRack extends PowerItem {
		parent_type: string;
		parent_id: number;
	}

	// ponytail: fixed zoom and plan size (10 px per 100 mm cell, 12 x 7 m). Add pan/zoom
	// when a real building does not fit.
	const SCALE = 0.1;
	const WIDTH = 1200;
	const HEIGHT = 700;
	const PLAN_W = WIDTH / SCALE;
	const PLAN_H = HEIGHT / SCALE;
	const HANDLE = 6 / SCALE;
	// Same list as models.SocketTypes on the server.
	const SOCKET_TYPES = [
		'IEC 60320 C13',
		'IEC 60320 C19',
		'CEE 7/5 Type E+F',
		'IEC 60309 32/30 3+E',
		'IEC 60309 32/30 4+E'
	];
	const MODES = {
		walls: 'Draw walls',
		edit: 'Move / deform',
		room: 'Add room',
		table: 'Add table',
		'stock-area': 'Add stock area',
		'rack-space': 'Add rack-space',
		sockets: 'Power-socket line'
	};
	type Mode = keyof typeof MODES;

	const id = Number(page.url.searchParams.get('id'));
	let building = $state<Building | null>(null);
	let walls = $state<readonly Point[]>([]);
	let floors = $state<Floor[]>([]);
	let rooms = $state<Room[]>([]);
	let tables = $state<Shaped[]>([]);
	let stockAreas = $state<Shaped[]>([]);
	let rackSpaces = $state<RackSpace[]>([]);
	let sockets = $state<Socket[]>([]);
	let racks = $state<(Entity & { parent_type: string; parent_id: number })[]>([]);
	let projects = $state<Project[]>([]);
	let nonRack = $state<NonRack[]>([]);
	let supplies = $state<PowerItem[]>([]);
	let cables = $state<Cable[]>([]);
	// Non-rack equipment form: it sits on a table and needs its own project.
	let nre = $state({ table: null as number | null, name: '', owner: '', mode: 'single', value: null as number | null, unit: 'W' as Unit });

	let mode = $state<Mode>('walls');
	let roomId = $state<number | null>(null);
	let floorName = $state('');
	let socketCount = $state(3);
	let socketType = $state(SOCKET_TYPES[0]);
	let lineStart = $state<Point | null>(null);
	let selectedRack = $state<number | null>(null);
	let newRack = $state({ name: '', height: 42, shape: '4-posts' });
	let newRackOwner = $state(''); // a project id, or 'internal' (see ownerFields)
	let error = $state('');

	const floorId = $derived(Number(page.url.searchParams.get('floor')) || floors[0]?.id);
	const floorRooms = $derived(rooms.filter((r) => r.floor_id === floorId));
	// Rooms without corners have no origin, so their contents cannot be drawn yet.
	const placedRooms = $derived(
		floorRooms.filter((r): r is Room & { corners: Quad } => r.corners !== null)
	);
	const ROOM_COLOR = '#3b6ea5';
	const sharedSockets = $derived(sockets.filter((s) => s.shared_socket && floorRooms.some((r) => r.id === s.room_id)));
	const inRoom = <T extends InRoom>(list: T[], r: Room) => list.filter((x) => x.room_id === r.id);
	const roomShapes = (r: Room) => [
		...inRoom(tables, r).map((item) => ({ path: 'tables', item, color: '#2e8b57' })),
		...inRoom(stockAreas, r).map((item) => ({ path: 'stock-areas', item, color: '#b8860b' }))
	];
	const currentRoom = $derived(placedRooms.find((r) => r.id === roomId));
	const roomTables = $derived(currentRoom ? inRoom(tables, currentRoom) : []);
	const tableName = (id: number) => tables.find((t) => t.id === id)?.name ?? `#${id}`;
	const roomNonRack = $derived(nonRack.filter((n) => n.parent_type === 'table' && roomTables.some((t) => t.id === n.parent_id)));
	const wallIssues = $derived(validatePlan(walls));
	const wallsDirty = $derived(JSON.stringify(walls) !== JSON.stringify(building?.walls ?? []));
	const rack = $derived(rackSpaces.find((r) => r.id === selectedRack));
	const rackIn = $derived(rack && racks.find((r) => r.parent_type === 'rack-space' && r.parent_id === rack.id));
	const gridLines = [
		...Array.from({ length: PLAN_W / GRID_SIZE_MM + 1 }, (_, i) => [i * GRID_SIZE_MM, 0, i * GRID_SIZE_MM, PLAN_H]),
		...Array.from({ length: PLAN_H / GRID_SIZE_MM + 1 }, (_, i) => [0, i * GRID_SIZE_MM, PLAN_W, i * GRID_SIZE_MM])
	];

	async function run(fn: () => Promise<void>) {
		try {
			error = '';
			await fn();
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return goto('/login/');
			error = String(err);
		}
	}

	// ponytail: list endpoints have no parent filter, so the page loads every row and
	// filters here. Add ?floor_id= style filters when the tables grow.
	// Reloading keeps unsaved walls: it also runs after a project/tag change, as that can
	// change what everything below the changed item inherits.
	async function load() {
		const all = <T,>(path: string) => api<T[]>('GET', path);
		const first = building === null;
		[building, floors, rooms, tables, stockAreas, rackSpaces, sockets, racks, projects, nonRack, supplies, cables] = await Promise.all([
			api<Building>('GET', `buildings/${id}`),
			all<Floor>('floors').then((l) => l.filter((f) => f.building_id === id)),
			all<Room>('rooms'),
			all<Shaped>('tables'),
			all<Shaped>('stock-areas'),
			all<RackSpace>('rack-spaces'),
			all<Socket>('power-sockets'),
			all<Entity & { parent_type: string; parent_id: number }>('racks'),
			all<Project>('projects'),
			all<NonRack>('non-rack-equipment'),
			all<PowerItem>('power-supplies'),
			all<Cable>('power-cables')
		]);
		if (first) walls = building.walls ?? [];
	}

	onMount(() => {
		if (!getToken()) return void goto('/login/');
		run(load);
	});

	$effect(() => {
		if (!floorRooms.some((r) => r.id === roomId)) roomId = floorRooms[0]?.id ?? null;
	});

	const save = (path: string, item: Entity) => run(() => api('PUT', `${path}/${item.id}`, item));
	const create = <T,>(path: string, body: object) => api<T>('POST', path, body);

	const saveWalls = () =>
		run(async () => {
			building = await api<Building>('PUT', `buildings/${id}`, {
				...building,
				walls: walls.length ? walls : null
			});
		});

	const addFloor = (e: SubmitEvent) => {
		e.preventDefault();
		run(async () => {
			const f = await create<Floor>('floors', { name: floorName, building_id: id });
			floors.push(f);
			floorName = '';
			selectFloor(f.id);
		});
	};

	const selectFloor = (f: number) =>
		goto(`?id=${id}&floor=${f}`, { keepFocus: true, noScroll: true });

	function onStageClick(e: KonvaEventObject<MouseEvent>) {
		const raw = (e.target.getStage() as Konva.Stage).getRelativePointerPosition();
		if (!raw) return;
		if (mode === 'walls') return void (walls = addPoint(walls, raw));
		if (mode === 'edit') return void (selectedRack = null);
		if (mode === 'room') {
			if (!floorId) return void (error = 'Add a floor first.');
			return void run(async () => {
				const name = `Room ${floorRooms.length + 1}`;
				const r = await create<Room>('rooms', { name, floor_id: floorId, corners: rectQuad(snapToGrid(raw), 3000, 2000) });
				rooms.push(r);
				roomId = r.id;
			});
		}
		if (!roomId) return void (error = 'Add a room first.');
		if (!currentRoom) return void (error = 'This room has no shape yet.');
		const room_id = roomId;
		// Contents snap to the grid of their own room frame.
		const at = snapToGrid(toRoom(raw, roomOrigin(currentRoom.corners)));
		run(async () => {
			if (mode === 'table') {
				tables.push(await create('tables', { name: `Table ${tables.length + 1}`, room_id, corners: rectQuad(at, 1600, 800) }));
			} else if (mode === 'stock-area') {
				const name = `Stock ${stockAreas.length + 1}`;
				stockAreas.push(await create('stock-areas', { name, room_id, corners: rectQuad(at, 2000, 1000) }));
			} else if (mode === 'rack-space') {
				const r = await create<RackSpace>('rack-spaces', { name: `RS ${rackSpaces.length + 1}`, room_id, ...at, orientation: 0 });
				rackSpaces.push(r);
				selectedRack = r.id;
			} else if (!lineStart) {
				lineStart = at;
			} else {
				const points = distributePoints(lineStart, at, socketCount);
				lineStart = null;
				const first = sockets.length + 1;
				// One POST per socket, in order, so names follow the line.
				for (const [i, p] of points.entries()) {
					sockets.push(await create('power-sockets', { name: `PS ${first + i}`, room_id, type: socketType, ...p }));
				}
			}
		});
	}

	// The drag is computed from the quad as it was when the drag started, so Ctrl-scaling
	// projects the pointer onto the original diagonal and Shift picks one axis from it.
	let dragStart: Quad | null = null;
	function onCornerMove(item: { corners: Quad | null }, i: number, e: KonvaEventObject<DragEvent>) {
		dragStart ??= item.corners!.map((p) => ({ ...p })) as Quad;
		item.corners = dragCorner(dragStart, i as CornerIndex, e.target.position(), modifierOf(e.evt));
		e.target.position(item.corners[i]);
	}
	function onCornerEnd(path: string, item: Entity) {
		dragStart = null;
		save(path, item);
	}

	// Dragging a shape's body moves the whole quad by a grid-snapped delta. The Line is
	// put back at 0,0 each step, its points carry the move; Konva keeps reporting the
	// position as the total delta since the drag started.
	function onBodyMove(item: { corners: Quad | null }, e: KonvaEventObject<DragEvent>) {
		dragStart ??= item.corners!.map((p) => ({ ...p })) as Quad;
		const d = snapToGrid(e.target.position());
		item.corners = dragStart.map((p) => offset(p, d)) as unknown as Quad;
		e.target.position({ x: 0, y: 0 });
	}

	function onRackEnd(r: RackSpace, e: KonvaEventObject<DragEvent>) {
		r.x = e.target.x();
		r.y = e.target.y();
		save('rack-spaces', r);
	}

	const addRack = (e: SubmitEvent) => {
		e.preventDefault();
		if (!rack) return;
		const parent_id = rack.id;
		run(async () => {
			racks.push(await create('racks', { ...newRack, ...ownerFields(newRackOwner), parent_type: 'rack-space', parent_id }));
			newRack.name = '';
		});
	};

	function placeNonRack(e: SubmitEvent) {
		e.preventDefault();
		const body = { name: nre.name, parent_type: 'table', parent_id: nre.table, ...ownerFields(nre.owner), ...powerFields('non-rack-equipment', nre.mode, nre.value, nre.unit) };
		run(async () => {
			await create('non-rack-equipment', body);
			nre.name = '';
			nre.value = null;
			await load();
		});
	}

	function rotate(by: number) {
		if (!rack) return;
		rack.orientation = normalizeAngleDeg(rack.orientation + by);
		save('rack-spaces', rack);
	}
</script>

<svelte:head><title>{building?.name ?? 'Building'} - Re::Rack</title></svelte:head>

<main>
	<p><a href="/">Buildings</a></p>
	<h1>{building?.name ?? ''}</h1>
	{#snippet owned(path: string, item: unknown)}
		<Ownership {path} item={item as Owned} {projects} {run} reload={load} />
	{/snippet}
	{#if building}<p>Building: {@render owned('buildings', building)}</p>{/if}

	<nav aria-label="Floors">
		{#each floors as f (f.id)}
			<button aria-current={f.id === floorId ? 'page' : undefined} onclick={() => selectFloor(f.id)}>
				{f.name}
			</button>
		{/each}
		<form onsubmit={addFloor} style="display: inline">
			<input required placeholder="New floor" bind:value={floorName} />
			<button>Add floor</button>
		</form>
	</nav>

	<fieldset>
		<legend>Tool</legend>
		{#each Object.entries(MODES) as [m, label] (m)}
			<label><input type="radio" bind:group={mode} value={m} onchange={() => (lineStart = null)} /> {label}</label>
		{/each}
	</fieldset>

	<div style="border: 1px solid #888; width: {WIDTH}px">
		<Stage width={WIDTH} height={HEIGHT} scaleX={SCALE} scaleY={SCALE} onclick={onStageClick}>
			<Layer listening={false}>
				<Rect width={PLAN_W} height={PLAN_H} fill="#fff" />
				{#each gridLines as points, i (i)}
					<Line {points} stroke="#e4e4e4" strokeWidth={1} strokeScaleEnabled={false} />
				{/each}
				<Line points={flat(walls)} stroke="#222" strokeWidth={4} strokeScaleEnabled={false} />
				{#each walls as p, i (i)}
					<Circle x={p.x} y={p.y} radius={3 / SCALE} fill="#222" />
				{/each}
				{#if lineStart && currentRoom}<Circle {...offset(lineStart, roomOrigin(currentRoom.corners))} radius={HANDLE} stroke="#c00" strokeWidth={2} strokeScaleEnabled={false} />{/if}
			</Layer>
			<Layer>
				{#snippet quad(path: string, item: { id: number; name: string; corners: Quad | null }, color: string)}
					{#if item.corners}
						<Line
							points={flat(item.corners)}
							closed
							fill={color + '33'}
							stroke={color}
							strokeWidth={2}
							strokeScaleEnabled={false}
							draggable={mode === 'edit'}
							ondragmove={(e) => onBodyMove(item, e)}
							ondragend={() => onCornerEnd(path, item)}
						/>
						<Text x={item.corners[0].x + 50} y={item.corners[0].y + 50} text={item.name} fontSize={14 / SCALE} fill={color} listening={false} />
						{#if mode === 'edit'}
							{#each item.corners as c, i (i)}
								<Circle
									x={c.x}
									y={c.y}
									radius={HANDLE}
									fill={color}
									draggable
									ondragmove={(e) => onCornerMove(item, i, e)}
									ondragend={() => onCornerEnd(path, item)}
								/>
							{/each}
						{/if}
					{/if}
				{/snippet}
				<!-- Every room first, so no room is drawn over another room's contents. -->
				{#each floorRooms as r (r.id)}{@render quad('rooms', r, ROOM_COLOR)}{/each}
				{#each placedRooms as room (room.id)}
					{@const o = roomOrigin(room.corners)}
					<Group x={o.x} y={o.y}>
						{#each roomShapes(room) as { path, item, color } (path + item.id)}{@render quad(path, item, color)}{/each}
						{#each inRoom(rackSpaces, room).filter((r) => r.x !== null && r.y !== null) as r (r.id)}
							<Group
								x={r.x!}
								y={r.y!}
								rotation={r.orientation}
								draggable={mode === 'edit'}
								ondragend={(e) => onRackEnd(r, e)}
								onclick={(e) => {
									if (mode !== 'edit') return;
									e.cancelBubble = true;
									selectedRack = r.id;
								}}
							>
								<Rect x={-300} y={-500} width={600} height={1000} fill="#eee" stroke={r.id === selectedRack ? '#c00' : '#555'} strokeWidth={2} strokeScaleEnabled={false} />
								<!-- Thick edge = front of the rack-space. -->
								<Line points={[-300, -500, 300, -500]} stroke="#c00" strokeWidth={5} strokeScaleEnabled={false} />
								<Text x={-250} y={-420} text={r.name} fontSize={12 / SCALE} fill="#333" />
							</Group>
						{/each}
						{#each inRoom(sockets, room).filter((s) => s.x !== null && s.y !== null) as s (s.id)}
							<Circle x={s.x!} y={s.y!} radius={HANDLE} fill="#c60" stroke={s.shared_socket ? '#c00' : '#000'} strokeWidth={s.shared_socket ? 4 : 1} strokeScaleEnabled={false} />
							{#if s.shared_socket}<Text x={s.x! + HANDLE} y={s.y! - 2 * HANDLE} text="Y" fontSize={12 / SCALE} fill="#c00" listening={false} />{/if}
						{/each}
					</Group>
				{/each}
			</Layer>
		</Stage>
	</div>

	{#if sharedSockets.length}
		<p data-shared-sockets>
			Shared power-sockets (2+ cables on it, from objects or power-supplies; a warning, nothing blocked): {sharedSockets.map((s) => s.name).join(', ')}.
		</p>
	{/if}

	<!-- Below the canvas so switching tools never moves it. -->
	{#if mode === 'walls'}
		<p>
			Click to add grid points.
			<button onclick={() => (walls = walls.slice(0, -1))} disabled={!walls.length}>Undo point</button>
			<button onclick={() => (walls = [])} disabled={!walls.length}>Clear</button>
			<button onclick={saveWalls} disabled={!wallsDirty || (walls.length > 0 && wallIssues.length > 0)}>
				Save walls
			</button>
			{#if walls.length && wallIssues.length}<span>{wallIssues.join(', ')}</span>{/if}
			{#if wallsDirty}<span>unsaved</span>{/if}
		</p>
	{:else if mode === 'edit'}
		<p>
			Drag a corner to deform, Ctrl+drag to resize keeping the ratio, Shift+drag to move one
			face. Drag a rack-space to move it, click it to select it, click elsewhere to deselect.
		</p>
	{:else if mode !== 'room'}
		<p>
			<label>
				Room
				<select bind:value={roomId} onchange={() => (lineStart = null)}>
					{#each floorRooms as r (r.id)}<option value={r.id}>{r.name}</option>{/each}
				</select>
			</label>
			{#if mode === 'sockets'}
				<label>Sockets <input type="number" min="1" step="1" bind:value={socketCount} /></label>
				<label>
					Type
					<select bind:value={socketType}>
						{#each SOCKET_TYPES as t (t)}<option>{t}</option>{/each}
					</select>
				</label>
				{lineStart ? 'Click the end of the line.' : 'Click the start of the line.'}
			{/if}
		</p>
	{/if}

	{#if currentRoom}
		<p>Room {currentRoom.name}: {@render owned('rooms', currentRoom)}</p>
		<section aria-label="Non-rack equipment">
			<h2>Non-rack equipment in {currentRoom.name}</h2>
			<ul>
				{#each roomNonRack as n (n.id)}
					<li>
						non-rack-equipment {n.name} on table {tableName(n.parent_id)}
						<br />{@render owned('non-rack-equipment', n)}
						<br /><Cables kind="non-rack-equipment" item={n} {cables} {supplies} {sockets} {run} reload={load} />
					</li>
				{:else}
					<li>none</li>
				{/each}
			</ul>
			{#if roomTables.length}
				<form onsubmit={placeNonRack} aria-label="Place non-rack equipment">
					<label>
						Table
						<select required bind:value={nre.table}>
							<option value={null} disabled>pick a table</option>
							{#each roomTables as t (t.id)}<option value={t.id}>{t.name}</option>{/each}
						</select>
					</label>
					<label>Name <input required bind:value={nre.name} /></label>
					<label>
						Project
						<select required bind:value={nre.owner}>
							<option value="" disabled>pick a project</option>
							{#each projects as p (p.id)}<option value={String(p.id)}>{p.project_name} ({p.tag})</option>{/each}
						</select>
					</label>
					<label>Power input <select bind:value={nre.mode}><option value="single">single (1 cable)</option><option value="redundant">redundant (1-2 cables)</option></select></label>
					<label>Power usage <input type="number" min="0" step="any" placeholder="optional" bind:value={nre.value} /></label>
					<label>Unit <select bind:value={nre.unit}>{#each POWER_UNITS as u (u)}<option>{u}</option>{/each}</select></label>
					{#if nre.unit === 'V' && nre.value}<span role="status">A value in V alone does not convert to watts (no current): it is left out of any load sum.</span>{/if}
					<button>Place</button>
				</form>
			{:else}
				<p>Add a table to this room to place non-rack equipment on it.</p>
			{/if}
		</section>
	{/if}
	{#if rack}
		<p>Rack-space {rack.name}: {@render owned('rack-spaces', rack)}</p>
		<p>
			{rack.name}: {rack.orientation}&deg;
			<button onclick={() => rotate(-15)}>Rotate -15&deg;</button>
			<button onclick={() => rotate(15)}>Rotate +15&deg;</button>
			<button onclick={() => rotate(90)}>Rotate +90&deg;</button>
		</p>
		{#if rackIn}
			<p>Holds <a href="/rack/?id={rackIn.id}">rack {rackIn.name}</a>.</p>
		{:else}
			<form onsubmit={addRack} aria-label="Add a rack">
				<label>Rack <input required placeholder="name" bind:value={newRack.name} /></label>
				<label>Height (U) <input type="number" required min="6" max="48" bind:value={newRack.height} /></label>
				<label>Shape <select bind:value={newRack.shape}><option>2-posts</option><option>4-posts</option></select></label>
				<label>
					Project
					<select required bind:value={newRackOwner}>
						<option value="" disabled>pick a project</option>
						{#each projects as p (p.id)}<option value={String(p.id)}>{p.project_name} ({p.tag})</option>{/each}
						<option value="internal">none, internal (admin only)</option>
					</select>
				</label>
				<button>Add rack</button>
			</form>
		{/if}
	{/if}

	{#if error}<p role="alert">{error}</p>{/if}
</main>
