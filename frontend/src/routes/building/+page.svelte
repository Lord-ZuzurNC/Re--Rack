<script lang="ts">
	// Building plan editor, /building/?id=<building>&floor=<floor>.
	// The plan fills the page; everything else floats over it (SPEC §6, Editor layout): a
	// ribbon on top (title, template, floors, tools), the tool's hints at the bottom left, any
	// error at the top centre (app.css, as on every page), and on the right the details of the
	// room and of the selected rack-space, a panel that opens on a selection and folds down to
	// its title otherwise.
	// Every coordinate is in millimetres. Walls and room corners are on one plan shared by
	// the building and its floors; whatever sits in a room is stored relative to the room's
	// origin (see roomOrigin) and drawn in a Group placed there, so it moves with the room.
	// Saving: walls on the explicit "Save walls" button (a plan is only valid from 2
	// points on); everything else is saved as soon as it is created, dragged or rotated.
	import { untrack } from 'svelte';
	import { afterNavigate, goto } from '$app/navigation';
	import { page } from '$app/state';
	import type { KonvaEventObject } from 'konva/lib/Node';
	import type Konva from 'konva';
	import { api, ApiError, type ContainerBlocker } from '#lib/api';
	import Back from '#lib/Back.svelte';
	import { returnTo } from '#lib/nav';
	import Icon from '#lib/Icon.svelte';
	import type { IconName } from '#lib/icons';
	import { snapAll, snapToGrid, type Point } from '#lib/geometry/grid';
	import { addPoint, closesLoop, isClosed, validatePlan } from '#lib/geometry/wall';
	import { closerThan, overlaps } from '#lib/geometry/overlap';
	import { dragCorner, insertCorner, midpoints, type Polygon } from '#lib/geometry/deformableQuad';
	import { distributePoints } from '#lib/geometry/lineDistribute';
	import { bbox, clampCorners, clampMove, clampPoint, extent, holdAround, type Box } from '#lib/geometry/containment';
	import { normalizeAngleDeg } from '#lib/geometry/orientation';
	import { clearance, drawFrame, inFrame, isRect, modifierOf, moveTo, offset, rackQuad, rectQuad, resized, roomAt, roomBox, roomOrigin, spanQuad, stockDrop, stockIn, toRoom, type Frame, type InRoom, type RackSpace, type Room, type Shaped, type Socket, type StockArea } from '#lib/plan';
	import Plan from '#lib/Plan.svelte';
	import { MAX_SCALE, MIN_SCALE, SCALE } from '#lib/viewport';
	import type { Owned, Project } from '#lib/ownership';
	import Ownership from '#lib/Ownership.svelte';
	import Cables from '#lib/Cables.svelte';
	import { powerLinks, type Cable, type PowerItem } from '#lib/power';
	import { canWriteTemplates, type Me } from '#lib/roles';
	import { captureLayout, contentsText, type BuildingTemplate, type Rack, type Supply } from '#lib/templates';
	import { OBJ_PATHS, objectHref, rackColors, type ObjKind } from '#lib/scope';
	import { errorText } from '#lib/text';
	import Callout from '#lib/Callout.svelte';
	import { ask, say } from '#lib/notice.svelte';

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
	const TOOL_ICONS: Record<Mode, IconName> = { walls: 'walls', edit: 'move', room: 'room', table: 'table', 'stock-area': 'box', 'rack-space': 'rack', sockets: 'plug' };

	const id = $derived(Number(page.url.searchParams.get('id')));
	// The page this one was opened from, where deleting its object returns (nav.ts returnTo).
	let origin: URL | undefined;
	afterNavigate(({ from }) => (origin ??= from?.url ?? page.url));
	let building = $state<Building | null>(null);
	let walls = $state<readonly Point[]>([]);
	let floors = $state<Floor[]>([]);
	let rooms = $state<Room[]>([]);
	let tables = $state<Shaped[]>([]);
	let stockAreas = $state<StockArea[]>([]);
	let rackSpaces = $state<RackSpace[]>([]);
	let sockets = $state<Socket[]>([]);
	let racks = $state<Rack[]>([]);
	let projects = $state<Project[]>([]);
	let supplies = $state<Supply[]>([]); // for a template's 0U power-supplies
	let cables = $state<Cable[]>([]); // for the powered-rack line to its socket

	let mode = $state<Mode>('walls');
	let roomId = $state<number | null>(null);
	let floorName = $state('');
	let socketCount = $state(3);
	let socketType = $state(SOCKET_TYPES[0]);
	let lineStart = $state<{ room: Room & { corners: Polygon }; at: Point } | null>(null); // where a socket line's press landed, in its room's frame
	let rectStart = $state<{ frame: Frame; at: Point } | null>(null); // where a room/table/stock-area drag's press landed, in its frame
	let cursor = $state<Point | null>(null); // the pointer on the plan, tracked while drawing walls, a socket line or a shape
	let selectedRack = $state<number | null>(null);
	let selectedSocket = $state<number | null>(null);
	let selectedShape = $state<{ path: 'tables' | 'stock-areas'; id: number } | null>(null); // picked from the details panel
	let error = $state('');
	let deleteIssue = $state<{ title: string; blockers: ContainerBlocker[] } | null>(null);
	let templateName = $state('');
	let templateWriter = $state(false);
	let landed = $state(''); // reached from home's New building on a template (?from=): what it created, until dismissed
	let admin = $state(false); // only an admin deletes a container (SPEC §5)
	let ribbonHeight = $state(0); // px: the plan starts below the ribbon
	let plan: Plan | undefined = $state();
	let zoom = $state(SCALE); // the plan's, px per mm: 100% is SCALE
	const ZOOM_STEP = 1.25; // per click of a zoom button
	const pct = $derived(`${Math.round((zoom / SCALE) * 100)}%`);
	let details = $state(false); // the details panel is open
	let howTo = $state(false); // a phone shows the hint bar's instructions (always shown elsewhere)

	const floorId = $derived(Number(page.url.searchParams.get('floor')) || floors[0]?.id);
	const floorRooms = $derived(rooms.filter((r) => r.floor_id === floorId));
	// Rooms without corners have no origin, so their contents cannot be drawn yet.
	const placedRooms = $derived(
		floorRooms.filter((r): r is Room & { corners: Polygon } => r.corners !== null)
	);
	const sharedSockets = $derived(sockets.filter((s) => s.shared_socket && floorRooms.some((r) => r.id === s.room_id)));
	const inRoom = <T extends InRoom>(list: T[], r: Room) => list.filter((x) => x.room_id === r.id);
	const currentRoom = $derived(placedRooms.find((r) => r.id === roomId));
	const roomTables = $derived(currentRoom ? inRoom(tables, currentRoom) : []);
	const wallIssues = $derived(validatePlan(walls));
	const wallsClosed = $derived(isClosed(walls));
	// Where a click would put the next wall point: the first one when it closes the loop.
	const wallPreview = $derived(
		mode === 'walls' && cursor && walls.length && !wallsClosed ? (closesLoop(walls, cursor) ? walls[0] : snapToGrid(cursor)) : null
	);
	// The shape a drag in progress would place, closed, on the plan: null until it has an area.
	const rectPreview = $derived.by(() => {
		const q = rectStart && cursor && spanQuad(rectStart.at, inFrame(rectStart.frame, cursor));
		return q ? [...q, q[0]].map((p) => offset(p, rectStart!.frame.origin)) : null;
	});
	// The dashed line shown while drawing: from the last wall point, along the socket line held
	// down, or around the shape being dragged out.
	const preview = $derived(
		wallPreview ? [walls.at(-1)!, wallPreview] : lineStart && cursor ? [lineStart.at, lineEnd(lineStart.room, cursor)].map((p) => offset(p, roomOrigin(lineStart!.room.corners))) : rectPreview
	);
	const wallsDirty = $derived(JSON.stringify(walls) !== JSON.stringify(building?.walls ?? []));
	const wallRoomIssue = $derived.by(() => {
		if (!wallsDirty || wallIssues.length) return '';
		const footprint = bbox(walls);
		if (!footprint) return '';
		for (const room of rooms) {
			const floor = floors.find((f) => f.id === room.floor_id);
			if (floor && room.corners?.some(({ x, y }) => x < footprint.minX || x > footprint.maxX || y < footprint.minY || y > footprint.maxY)) {
				return `The walls would leave room “${room.name}” on floor “${floor.name}” outside their footprint. Extend the walls around the room, or move the room before saving.`;
			}
		}
		return '';
	});
	const rack = $derived(rackSpaces.find((r) => r.id === selectedRack));
	const socket = $derived(sockets.find((s) => s.id === selectedSocket));
	const rackIn = $derived(rack && racks.find((r) => r.parent_type === 'rack-space' && r.parent_id === rack.id));
	const floorStock = $derived(admin ? stockIn(stockAreas, 'floor', floorId) : []);
	const shape = $derived(selectedShape && (selectedShape.path === 'tables' ? tables : stockAreas).find((x) => x.id === selectedShape!.id));
	// Selecting a rack-space, power-socket, table or stock-area opens the details, deselecting folds them.
	function select(s: { rack?: number; socket?: number; shape?: typeof selectedShape } = {}) {
		[selectedRack, selectedSocket, selectedShape] = [s.rack ?? null, s.socket ?? null, s.shape ?? null];
		details = selectedRack !== null || selectedSocket !== null || selectedShape !== null;
	}

	// What the details panel edits (SPEC §6, Details): the selection, else the room.
	type Target = { path: string; kind: string; item: Entity };
	const target = $derived<Target | null>(
		rack ? { path: 'rack-spaces', kind: 'rack-space', item: rack }
		: socket ? { path: 'power-sockets', kind: 'power-socket', item: socket }
		: shape ? { path: selectedShape!.path, kind: selectedShape!.path === 'tables' ? 'table' : 'stock-area', item: shape }
		: currentRoom ? { path: 'rooms', kind: 'room', item: currentRoom } : null
	);
	// Every shape on this floor, for the details panel's picker (B7): "kind:id" values.
	const roomName = (id: number) => floorRooms.find((r) => r.id === id)?.name;
	const pickable = $derived([
		{ label: 'Rooms', kind: 'room', items: floorRooms.map((r) => ({ id: r.id, name: r.name })) },
		{ label: 'Tables', kind: 'table', items: tables.filter((t) => roomName(t.room_id)).map((t) => ({ id: t.id, name: `${t.name} (${roomName(t.room_id)})` })) },
		{
			label: 'Stock-areas',
			kind: 'stock-area',
			items: stockAreas
				.filter((a) => (a.parent_type === 'floor' ? a.parent_id === floorId : roomName(a.parent_id)))
				.map((a) => ({ id: a.id, name: `${a.name} (${a.parent_type === 'floor' ? 'on the floor' : roomName(a.parent_id)})` }))
		},
		{ label: 'Rack-spaces', kind: 'rack-space', items: rackSpaces.filter((r) => roomName(r.room_id)).map((r) => ({ id: r.id, name: `${r.name} (${roomName(r.room_id)})` })) },
		{ label: 'Power-sockets', kind: 'power-socket', items: sockets.filter((x) => roomName(x.room_id)).map((x) => ({ id: x.id, name: `${x.name} (${roomName(x.room_id)})` })) }
	]);
	const picked = $derived(target ? `${target.kind}:${target.item.id}` : '');
	function pick(v: string) {
		const [kind, n] = v.split(':');
		const id = Number(n);
		if (kind === 'room') {
			select();
			[roomId, details] = [id, true];
		} else if (kind === 'rack-space') {
			select({ rack: id });
			roomId = rackSpaces.find((r) => r.id === id)!.room_id;
		} else if (kind === 'power-socket') {
			select({ socket: id });
			roomId = sockets.find((x) => x.id === id)!.room_id;
		} else {
			const path = kind === 'table' ? 'tables' : 'stock-areas';
			select({ shape: { path, id } });
			const t = tables.find((x) => x.id === id);
			const a = stockAreas.find((x) => x.id === id);
			const room = path === 'tables' ? t!.room_id : a!.parent_type === 'room' ? a!.parent_id : null;
			if (room !== null) roomId = room;
		}
	}

	async function run(fn: () => Promise<void>) {
		try {
			error = '';
			await fn();
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return goto('/login/');
			error = errorText(err);
		}
	}

	// ponytail: list endpoints have no parent filter, so the page loads every row and
	// filters here. Add ?floor_id= style filters when the tables grow.
	// Reloading keeps unsaved walls: it also runs after a project/tag change, as that can
	// change what everything below the changed item inherits.
	async function load() {
		const all = <T,>(path: string) => api<T[]>('GET', path);
		const [first, want] = [building === null, id];
		const got = await Promise.all([
			api<Building>('GET', `buildings/${id}`),
			all<Floor>('floors').then((l) => l.filter((f) => f.building_id === id)),
			all<Room>('rooms'),
			all<Shaped>('tables'),
			all<StockArea>('stock-areas'),
			all<RackSpace>('rack-spaces'),
			all<Socket>('power-sockets'),
			all<Rack>('racks'),
			all<Project>('projects'),
			all<Supply>('power-supplies'),
			all<Cable>('power-cables')
		]);
		if (want !== id) return; // the page moved on to another building meanwhile: its own load fills it
		[building, floors, rooms, tables, stockAreas, rackSpaces, sockets, racks, projects, supplies, cables] = got;
		if (first) {
			walls = building.walls ?? [];
			// ?room= (a link from device-list) picks the room; otherwise the floor's first.
			roomId = Number(page.url.searchParams.get('room')) || roomId;
			if (page.url.searchParams.has('room')) details = true; // the link is to that room: show it
		}
	}

	// Another building's page is this same component with another ?id= (a floor switch keeps
	// the id, so it does not rerun this): drop the previous building's walls, selection, tool
	// and any draw or drag in progress, then load the new one. Only id is tracked.
	$effect(() => {
		void id;
		untrack(() => {
			[building, walls, floors, rooms, tables, stockAreas, rackSpaces, sockets] = [null, [], [], [], [], [], [], []];
			[roomId, selectedRack, selectedSocket, selectedShape, details, mode] = [null, null, null, null, false, 'walls'];
			[lineStart, rectStart, cursor, dragStart, bodyDrag, floorName, templateName, landed] = [null, null, null, null, false, '', '', ''];
			templateWriter = false;
			deleteIssue = null;
			const from = Number(page.url.searchParams.get('from'));
			run(async () => {
				const [, me] = await Promise.all([load(), api<Me>('GET', 'me')]);
				templateWriter = canWriteTemplates(me.global_role);
				if (from) landed = await api<BuildingTemplate>('GET', `building-templates/${from}`).then((t) => `Created from template ${t.name}: ${contentsText(t.layout)}.`, () => '');
				admin = (await api<{ global_role: string }>('GET', 'me')).global_role === 'admin';
			});
		});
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
			say('Walls saved.');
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

	// Deletes a container, then `after` drops it from the page.
	async function remove(path: string, kind: string, item: Entity, after: () => void) {
		const title = `${kind} ${item.name}`;
		if (!(await ask(`Delete ${title}?`, ''))) return;
		deleteIssue = null;
		run(async () => {
			try {
				await api('DELETE', `${path}/${item.id}`);
			} catch (err) {
				if (!(err instanceof ApiError) || !err.details?.blockers?.length) throw err;
				deleteIssue = { title, blockers: err.details.blockers };
				return;
			}
			after();
			say(`${title.charAt(0).toUpperCase() + title.slice(1)} deleted.`);
		});
	}

	function inspectBlocker(blocker: ContainerBlocker) {
		run(async () => {
			await load();
			if (pickable.some((group) => group.kind === blocker.kind && group.items.some((item) => item.id === blocker.id))) {
				pick(`${blocker.kind}:${blocker.id}`);
			} else {
				error = `${blocker.name} is no longer on this floor.`;
			}
		});
	}
	const without = <T extends Entity>(list: T[], item: Entity) => list.filter((x) => x.id !== item.id);

	// The box an item is kept inside, snapped first then clamped (SPEC §6, Containment): a
	// room, or a stock-area on the floor outside any room, in the building's walls; a table,
	// stock-area, rack-space or socket in its room, in the room's frame. No box (walls or room
	// not drawn yet) keeps nothing in.
	function boxOf(item: object): Box | null {
		const room = 'room_id' in item ? item.room_id : 'parent_type' in item && item.parent_type === 'room' ? (item as StockArea).parent_id : null;
		if (room === null) return bbox(walls);
		const r = rooms.find((r) => r.id === room);
		return r?.corners ? roomBox(r.corners) : null;
	}

	// A stock-area's body drag is kept in the building, in its own frame, rather than in its
	// room: dropped outside it or in another room, it moves there (onCornerEnd, stockDrop).
	function dragBoxOf(item: object): Box | null {
		if (!('parent_type' in item)) return boxOf(item);
		const b = bbox(walls);
		const sa = item as StockArea;
		const r = sa.parent_type === 'room' ? rooms.find((r) => r.id === sa.parent_id)?.corners : null;
		if (!b || !r) return b;
		const o = roomOrigin(r);
		return { minX: b.minX - o.x, minY: b.minY - o.y, maxX: b.maxX - o.x, maxY: b.maxY - o.y };
	}

	// What a shape must keep clear of (SPEC §6): on a floor, its rooms and the stock-areas
	// outside them (plan coordinates); in a room, its tables, stock-areas and rack-spaces (the
	// room's frame). `kind` picks the clearance. Never a power-socket: a mount point for a
	// plug, it blocks nothing and nothing blocks it, nor holds a room's resize.
	type Where = 'floor' | number; // a room id
	function shapesIn(where: Where): { item: object; kind: string; name: string; quad: readonly Point[] }[] {
		const shaped = <T extends Entity & { corners: Polygon | null }>(kind: string, list: T[]) =>
			list.flatMap((item) => (item.corners ? [{ item, kind, name: item.name, quad: item.corners }] : []));
		if (where === 'floor') return [...shaped('room', floorRooms), ...shaped('stock-area', stockIn(stockAreas, 'floor', floorId))];
		return [
			...shaped('table', tables.filter((t) => t.room_id === where)),
			...shaped('stock-area', stockIn(stockAreas, 'room', where)),
			...rackSpaces
				.filter((r): r is RackSpace & { x: number; y: number } => r.room_id === where && r.x !== null && r.y !== null)
				.map((r) => ({ item: r, kind: 'rack-space', name: r.name, quad: rackQuad(r) }))
		];
	}
	const whereOf = (item: object): Where =>
		'floor_id' in item ? 'floor' : 'parent_type' in item ? ((item as StockArea).parent_type === 'floor' ? 'floor' : (item as StockArea).parent_id) : (item as InRoom).room_id;
	// "Overlaps <name>." or "Too close to <name>." when `quad`, a `kind` shape, would come
	// closer than its clearance to a shape in `where` other than `self`, else ''.
	function clash(where: Where, quad: readonly Point[], kind: string, self?: object): string {
		const hit = shapesIn(where).find((s) => s.item !== self && closerThan(s.quad, quad, clearance(kind, s.kind)));
		if (!hit) return '';
		return overlaps(hit.quad, quad) ? `Overlaps ${hit.name}.` : `Too close to ${hit.name}.`;
	}

	// Saves this building's layout as a reusable template (SPEC §15), its walls as saved.
	const saveTemplate = (e: SubmitEvent) => {
		e.preventDefault();
		const layout = captureLayout(building?.walls ?? [], floors, rooms, tables, stockAreas, rackSpaces, racks, supplies);
		run(async () => {
			await create('building-templates', { name: templateName, layout });
			templateName = '';
		});
	};

	// The hints name the gesture of the device at hand: a finger taps, a mouse clicks.
	const [click, Click] = matchMedia('(pointer: coarse)').matches ? ['tap', 'Tap'] : ['click', 'Click'];
	function onStageClick(e: KonvaEventObject<MouseEvent>) {
		const raw = (e.target.getStage() as Konva.Stage).getRelativePointerPosition();
		if (!raw) return;
		if (mode === 'walls') {
			// A closed loop ends drawing: Undo point reopens it.
			if (!wallsClosed) walls = closesLoop(walls, raw) ? [...walls, walls[0]] : addPoint(walls, raw);
			return;
		}
		if (mode === 'edit') return void select();
		if (mode === 'sockets' || drawsAnywhere) return; // pressed, dragged and released: onLineDown/Up, onRectDown/Up
		// The room clicked in, not the one picked in the room panel. A table is drawn by
		// onRectDown/Up: a click lands here only when no pan swallowed it, so outside a room
		// it says where to press.
		const room = roomAt(placedRooms, raw);
		if (!room) return void (error = floorRooms.length ? `${Click} inside a room.` : 'Add a room first.');
		if (mode !== 'rack-space') return;
		roomId = room.id;
		const room_id = room.id;
		// A rack-space is a fixed footprint (RACK_FOOTPRINT), placed by its centre: snapped
		// to the grid of its room frame and kept inside the room.
		const at = clampPoint(snapToGrid(toRoom(raw, roomOrigin(room.corners))), roomBox(room.corners));
		const hit = clash(room_id, rackQuad({ ...at, orientation: 0 }), mode);
		if (hit) return void (error = hit);
		// A second click before the first rack-space is back (a double-click) would place a
		// twin where the plan does not show the first yet: it is ignored.
		if (placing) return;
		placing = true;
		run(async () => {
			const r = await create<RackSpace>('rack-spaces', { name: `RS ${rackSpaces.length + 1}`, room_id, ...at, orientation: 0 });
			rackSpaces.push(r);
			select({ rack: r.id });
		}).finally(() => (placing = false));
	}
	let placing = false;

	// A room, table or stock-area is drawn in one gesture: pressed at one corner, dragged (the
	// dashed outline follows), released at the opposite one, both snapped to the grid of its
	// frame and kept in it. A drag with no area (a plain click) places today's default size
	// with its first corner there. Either way it is checked like any placed shape (clash).
	// Where it goes is picked from the press (drawFrame): a room on the floor, a table in the
	// room the press landed in, a stock-area in the room the press landed in or, pressed
	// outside every room, on the floor.
	const DRAWN: readonly string[] = ['room', 'table', 'stock-area'];
	const drawsAnywhere = $derived(mode === 'room' || mode === 'stock-area'); // every press draws, none pans
	const DEFAULT_SIZE: Record<string, [number, number]> = { room: [3000, 2000], table: [1600, 800], 'stock-area': [2000, 1000] };
	function onRectDown(e: KonvaEventObject<MouseEvent>) {
		const raw = pointer(e);
		if (!DRAWN.includes(mode) || e.evt.button !== 0 || !raw) return;
		const frame = drawFrame(mode, placedRooms, raw, bbox(walls));
		// A table pressed outside a room pans the plan, the click then says where to press (onStageClick).
		if (!frame) return;
		if (frame.room) roomId = frame.room.id;
		else if (!floorId) return void (error = 'Add a floor first.');
		rectStart = { frame, at: inFrame(frame, raw) };
		error = '';
		cursor = raw;
	}
	function onRectUp(e: KonvaEventObject<MouseEvent>) {
		const raw = pointer(e);
		const start = rectStart;
		rectStart = null;
		if (!start || !raw) return;
		const { room } = start.frame;
		const corners = spanQuad(start.at, inFrame(start.frame, raw)) ?? clampMove(rectQuad(start.at, ...DEFAULT_SIZE[mode]), start.frame.box);
		const hit = clash(room ? room.id : 'floor', corners, mode);
		if (hit) return void (error = hit);
		const floor_id = floorId;
		run(async () => {
			if (mode === 'room') {
				const r = await create<Room>('rooms', { name: `Room ${floorRooms.length + 1}`, floor_id, corners });
				rooms.push(r);
				roomId = r.id;
			} else if (mode === 'table') {
				tables.push(await create('tables', { name: `Table ${tables.length + 1}`, room_id: room!.id, corners }));
			} else {
				const parent = room ? { parent_type: 'room', parent_id: room.id } : { parent_type: 'floor', parent_id: floor_id };
				stockAreas.push(await create('stock-areas', { name: `Stock ${stockAreas.length + 1}`, ...parent, corners }));
			}
		});
	}

	// A power-socket line is one gesture: pressed inside a room (its start), dragged (the
	// dashed preview follows), released (its end, kept in the room it started in); then
	// `socketCount` sockets go evenly along it. Released off the plan, it is dropped.
	const pointer = (e: KonvaEventObject<MouseEvent>) => (e.target.getStage() as Konva.Stage).getRelativePointerPosition();
	// Where a pointer at `raw` (on the plan) ends a line in `room`: snapped in its frame and kept in it.
	const lineEnd = (room: Room & { corners: Polygon }, raw: Point) => clampPoint(snapToGrid(toRoom(raw, roomOrigin(room.corners))), roomBox(room.corners));
	function onLineDown(e: KonvaEventObject<MouseEvent>) {
		const raw = pointer(e);
		if (mode !== 'sockets' || e.evt.button !== 0 || !raw) return;
		const room = roomAt(placedRooms, raw);
		if (!room) return void (error = floorRooms.length ? 'Press inside a room.' : 'Add a room first.');
		error = '';
		roomId = room.id;
		lineStart = { room, at: lineEnd(room, raw) };
		cursor = raw;
	}
	function onLineUp(e: KonvaEventObject<MouseEvent>) {
		const raw = pointer(e);
		const start = lineStart;
		lineStart = null;
		if (!start || !raw) return;
		const end = lineEnd(start.room, raw);
		if (socketCount > 1 && end.x === start.at.x && end.y === start.at.y) {
			return void (error = `Drag to draw the line: ${socketCount} sockets need some length.`);
		}
		const line = snapAll(distributePoints(start.at, end, socketCount));
		const room_id = start.room.id;
		run(async () => {
			const first = sockets.length + 1;
			// One POST per socket, in order, so names follow the line.
			for (const [i, p] of line.entries()) {
				sockets.push(await create('power-sockets', { name: `PS ${first + i}`, room_id, type: socketType, ...p }));
			}
		});
	}

	// The drag is computed from the shape as it was when the drag started, so Ctrl-scaling
	// projects the pointer onto the original diagonal and Shift picks the face it moves.
	// Every corner of the result is snapped to the grid, live, so the saved shape is too.
	let dragStart: Polygon | null = null;
	let bodyDrag = false; // the drag in progress is a body drag (onBodyMove)
	// `to`, a reshape of `from`, held so a room cannot shrink past what sits in it (SPEC §6):
	// the box of its contents, in its frame, which rides its corner 0. Tables and stock-areas
	// hold nothing with a position, so nothing holds them.
	const held = (item: object, from: Polygon, to: Polygon): Polygon =>
		'floor_id' in item ? holdAround(from, to, extent(shapesIn((item as Room).id).flatMap((s) => s.quad)), true) : to;
	function onCornerMove(item: { corners: Polygon | null }, i: number, e: KonvaEventObject<DragEvent>) {
		dragStart ??= item.corners!.map((p) => ({ ...p }));
		item.corners = held(item, dragStart, clampCorners(snapAll(dragCorner(dragStart, i, e.target.position(), modifierOf(e.evt))), boxOf(item)));
		e.target.position(item.corners[i]);
	}
	// Dragging a side's midpoint handle adds a corner on that side and drags it, freely
	// (SPEC §6). dragStart keeps the shape without it, so a refused drop takes it back out.
	// The handle stays on the middle of the new side, the new corner's own handle follows the pointer.
	function onSideMove(item: { corners: Polygon | null }, side: number, e: KonvaEventObject<DragEvent>) {
		dragStart ??= item.corners!.map((p) => ({ ...p }));
		// The new corner starts on the middle of its side, where its handle was.
		const from = insertCorner(dragStart, side, midpoints(dragStart)[side]);
		item.corners = held(item, from, clampCorners(snapAll(insertCorner(dragStart, side, e.target.position())), boxOf(item)));
		e.target.position(midpoints(item.corners)[side]);
	}
	// On drop, a shape that would overlap a neighbour goes back to where the drag started.
	// A stock-area dragged by its body first moves to the room its centre landed in, or out
	// on the floor, its corners re-expressed in that frame and kept in it; a corner or side
	// drag keeps it in its parent (SPEC §6).
	function onCornerEnd(path: string, item: Entity) {
		const start = dragStart;
		dragStart = null;
		const moved = bodyDrag;
		bodyDrag = false;
		const shape = item as Entity & { corners: Polygon };
		const was = moved && 'parent_type' in item ? { parent_type: (item as StockArea).parent_type, parent_id: (item as StockArea).parent_id } : null;
		if (was) {
			Object.assign(item, stockDrop(was, shape.corners, placedRooms, floorId!));
			shape.corners = clampMove(shape.corners, boxOf(item));
		}
		const hit = clash(whereOf(item), shape.corners, path.slice(0, -1), item); // 'tables' -> 'table'
		if (hit) {
			if (start) shape.corners = start;
			if (was) Object.assign(item, was);
			return void (error = hit);
		}
		save(path, item);
	}

	// Dragging a shape's body moves the whole shape by a grid-snapped delta. The Line is
	// put back at 0,0 each step, its points carry the move; Konva keeps reporting the
	// position as the total delta since the drag started.
	function onBodyMove(item: { corners: Polygon | null }, e: KonvaEventObject<DragEvent>) {
		dragStart ??= item.corners!.map((p) => ({ ...p }));
		bodyDrag = true;
		const d = snapToGrid(e.target.position());
		item.corners = clampMove(dragStart.map((p) => offset(p, d)), dragBoxOf(item));
		e.target.position({ x: 0, y: 0 });
	}

	// A rack-space or power-socket snaps to the grid of its room frame and stays in its room,
	// while dragged and where it lands.
	function onPointMove(r: InRoom, e: KonvaEventObject<DragEvent>) {
		e.target.position(clampPoint(snapToGrid(e.target.position()), boxOf(r)));
	}
	function onRackEnd(r: RackSpace, e: KonvaEventObject<DragEvent>) {
		const p = clampPoint(snapToGrid(e.target.position()), boxOf(r));
		const hit = clash(r.room_id, rackQuad({ ...p, orientation: r.orientation }), 'rack-space', r);
		if (hit) {
			e.target.position({ x: r.x!, y: r.y! });
			return void (error = hit);
		}
		e.target.position(p);
		r.x = p.x;
		r.y = p.y;
		save('rack-spaces', r);
	}
	function onSocketEnd(s: Socket, e: KonvaEventObject<DragEvent>) {
		const p = clampPoint(snapToGrid(e.target.position()), boxOf(s));
		e.target.position(p);
		s.x = p.x;
		s.y = p.y;
		save('power-sockets', s);
	}

	const rotate = (by: number) => rack && placeRack(rack, { x: rack.x, y: rack.y }, rack.orientation + by);
	// A rack-space at a typed or rotated place: snapped, kept in its room, refused if it clashes.
	function placeRack(r: RackSpace, at: { x: number | null; y: number | null }, angle: number) {
		const orientation = normalizeAngleDeg(angle);
		const p = at.x !== null && at.y !== null ? clampPoint(snapToGrid({ x: at.x, y: at.y }), boxOf(r)) : null;
		const hit = p ? clash(r.room_id, rackQuad({ ...p, orientation }), 'rack-space', r) : '';
		if (hit) return void (error = hit);
		if (p) [r.x, r.y] = [p.x, p.y];
		r.orientation = orientation;
		save('rack-spaces', r);
	}
	function placeSocket(s: Socket, at: Point) {
		const p = clampPoint(snapToGrid(at), boxOf(s));
		[s.x, s.y] = [p.x, p.y];
		save('power-sockets', s);
	}
	// A room, table or stock-area moved or resized by typing: snapped, kept in its box, a
	// room held around what it holds, refused if it clashes (as a drag, onCornerEnd).
	function reshape(t: Target, to: Polygon, moved: boolean) {
		const s = t.item as Entity & { corners: Polygon };
		const kept = moved ? clampMove(snapAll(to), boxOf(s)) : clampCorners(snapAll(to), boxOf(s));
		const next = held(s, s.corners, kept);
		const hit = clash(whereOf(s), next, t.kind, s);
		if (hit) return void (error = hit);
		s.corners = next;
		save(t.path, s);
	}
	function rename(t: Target, name: string) {
		name = name.trim();
		if (!name || name === t.item.name) return;
		t.item.name = name;
		save(t.path, t.item);
	}
	// A typed number, applied, then the field shows what was kept (snapped, clamped or refused).
	const typed = (fn: (n: number) => void, shown: () => number | null) => (e: Event & { currentTarget: HTMLInputElement }) => {
		const n = e.currentTarget.valueAsNumber;
		if (Number.isFinite(n)) fn(n);
		e.currentTarget.value = String(shown() ?? '');
	};
</script>

<!-- A socket line or a shape released off the plan (over a panel, outside the window) is dropped. -->
<svelte:window onmouseup={() => (lineStart = rectStart = null)} />

<svelte:head><title>{building?.name ?? 'Building'} - Re::Rack</title></svelte:head>

<main>
	{#snippet del(path: string, kind: string, item: Entity, after: () => void)}
		{#if admin}<button class="danger small" onclick={() => remove(path, kind, item, after)}>Delete {kind}</button>{/if}
	{/snippet}
	{#snippet owned(path: string, item: unknown)}
		<Ownership {path} item={item as Owned} {projects} {run} reload={load} />
	{/snippet}

	<div class="canvas">
		<Plan
			bind:this={plan}
			bind:scale={zoom}
			inset={{ x: 16, y: ribbonHeight + 32 }}
			{walls}
			{floorId}
			rooms={floorRooms}
			{tables}
			{stockAreas}
			{rackSpaces}
			{sockets}
			rackColors={rackColors(racks, projects)}
			powerLinks={powerLinks(racks, supplies, cables)}
			editable={mode === 'edit'}
			selected={selectedRack}
			{selectedSocket}
			marker={lineStart ? offset(lineStart.at, roomOrigin(lineStart.room.corners)) : null}
			{preview}
			closable={mode === 'walls' && walls.length >= 3 && !wallsClosed}
			drawing={drawsAnywhere}
			onstageclick={onStageClick}
			onstagedown={(e) => {
				onLineDown(e);
				onRectDown(e);
			}}
			onstageup={(e) => {
				onLineUp(e);
				onRectUp(e);
			}}
			onstagemove={(e) => (cursor = e && (mode === 'walls' || lineStart || rectStart) ? pointer(e) : null)}
			oncornermove={onCornerMove}
			onsidemove={onSideMove}
			onshapeend={onCornerEnd}
			onbodymove={onBodyMove}
			onrackmove={onPointMove}
			onrackend={onRackEnd}
			onsocketmove={onPointMove}
			onsocketend={onSocketEnd}
			onrackclick={mode === 'edit' ? (r) => select({ rack: r.id }) : undefined}
			onsocketclick={(s) => select({ socket: s.id })}
		/>
	</div>

	<header class="ribbon card" bind:clientHeight={ribbonHeight}>
		<!-- Two bands: the building (name, tags, template) over the toolbar (floors and zoom,
		     then the tools on their own row), each a group of controls of one height. -->
		<div class="bar title">
			<Back />
			<h1>{building?.name ?? ''}</h1>
			{#if building}<span class="meta">{@render owned('buildings', building)} {@render del('buildings', 'building', building, () => goto(returnTo(origin, page.url), { replaceState: true }))}</span>{/if}
			{#if building && templateWriter}<form onsubmit={saveTemplate} aria-label="Save as template" class="template">
				<label>Template name <input required placeholder="name" bind:value={templateName} /></label>
				<button><Icon name="template" size={16} /> Save as template</button>
			</form>{/if}
		</div>
		{#if landed}
			<p class="landed" role="status" data-landed>
				<span>{landed} Its racks are <code>internal</code> until handed to a project, on each rack's page.</span>
				<button type="button" class="small" onclick={() => {
					landed = '';
					const u = new URL(page.url);
					u.searchParams.delete('from');
					goto(u, { replaceState: true, keepFocus: true, noScroll: true });
				}}>Dismiss</button>
			</p>
		{/if}
		{#if deleteIssue}
			<div class="delete-issue">
				<p role="alert">Cannot delete {deleteIssue.title}. Move or delete its contents first.</p>
				<ul>
					{#each deleteIssue.blockers as child (`${child.kind}:${child.id}`)}
						<li>
							{#if child.kind === 'floor'}
								<a href="?id={id}&floor={child.id}">{child.kind} {child.name}</a>
							{:else if child.kind in OBJ_PATHS}
								<a href={objectHref({ kind: child.kind as ObjKind, item: child })}>{child.kind} {child.name}</a>
							{:else}
								<button type="button" class="small" onclick={() => inspectBlocker(child)}>{child.kind} {child.name}</button>
							{/if}
						</li>
					{/each}
				</ul>
				<button type="button" class="small" onclick={() => (deleteIssue = null)}>Dismiss</button>
			</div>
		{/if}
		<div class="toolbar">
			<div class="bar">
			<nav aria-label="Floors" class="floors">
				<span class="tabs">
				{#each floors as f (f.id)}
					<button aria-current={f.id === floorId ? 'page' : undefined} onclick={() => selectFloor(f.id)}>
						{f.name}
					</button>
				{/each}
				</span>
				<form onsubmit={addFloor} class="add-floor">
					<input required placeholder="New floor" aria-label="New floor" bind:value={floorName} />
					<button><Icon name="plus" size={16} /> Add floor</button>
				</form>
				{#each floors.filter((f) => f.id === floorId) as f (f.id)}
					{@render del('floors', 'floor', f, () => {
						floors = without(floors, f);
						if (floors.length) selectFloor(floors[0].id);
						else goto(`?id=${id}`, { keepFocus: true, noScroll: true });
					})}
				{/each}
			</nav>
			<!-- Ctrl+wheel zooms too, around the pointer; these around the plan's middle. -->
			<div class="tabs zoom" role="group" aria-label="Zoom">
				<button aria-label="Zoom out" title="Zoom out" disabled={zoom <= MIN_SCALE} onclick={() => plan?.zoomTo(zoom / ZOOM_STEP)}><Icon name="minus" size={16} /></button>
				<button class="tabular" title="Reset zoom to 100%" aria-label="Zoom {pct}, reset to 100%" onclick={() => plan?.zoomTo(SCALE)}>{pct}</button>
				<button aria-label="Zoom in" title="Zoom in" disabled={zoom >= MAX_SCALE} onclick={() => plan?.zoomTo(zoom * ZOOM_STEP)}><Icon name="plus" size={16} /></button>
			</div>
			</div>
			<div class="bar">
			<fieldset class="tools">
				<legend>Tool</legend>
				{#each Object.entries(MODES) as [m, label] (m)}
					<label title={label}><input type="radio" bind:group={mode} value={m} onchange={() => (lineStart = null)} /><Icon name={TOOL_ICONS[m as Mode]} size={24} /><span class="name">{label}</span></label>
				{/each}
			</fieldset>
			</div>
		</div>
	</header>

	{#snippet howToButton()}
		<button type="button" class="small how-to" aria-expanded={howTo} onclick={() => (howTo = !howTo)}>{howTo ? 'Hide help' : 'How to'}</button>
	{/snippet}
	<div class="status" class:how-to-open={howTo}>
		{#if sharedSockets.length}
			<p class="warn" data-shared-sockets>
				Shared power-sockets (2+ cables on it, from objects or power-supplies; a warning, nothing blocked): {sharedSockets.map((s) => s.name).join(', ')}.
			</p>
		{/if}

		{#if mode === 'walls'}
			{#if wallRoomIssue}
				<p class="warn" id="wall-room-issue" role="status">{wallRoomIssue}</p>
			{/if}
			<p class="hintbar">
				{@render howToButton()}
				<span class="say">
				{#if wallsClosed}
					Loop closed. Save the walls, or Undo point to keep drawing.
				{:else if walls.length >= 3}
					{Click} to add grid points; {click} the ringed first point to close the loop.
				{:else}
					{Click} to add grid points.
				{/if}
				</span>
				<button onclick={() => (walls = walls.slice(0, -1))} disabled={!walls.length}>Undo point</button>
				<button onclick={() => (walls = [])} disabled={!walls.length}>Clear</button>
				<button class="primary" onclick={saveWalls} aria-describedby={wallRoomIssue ? 'wall-room-issue' : undefined} disabled={!wallsDirty || !!wallRoomIssue || (walls.length > 0 && wallIssues.length > 0)}>
					Save walls
				</button>
				{#if walls.length && wallIssues.length}<span>{wallIssues.join(', ')}</span>{/if}
				{#if wallsDirty}<span class="badge accent">unsaved</span>{/if}
			</p>
		{:else if mode === 'edit'}
			<p class="hintbar">
				{@render howToButton()}
				<span class="say">Drag a corner to deform, Ctrl+drag to resize keeping the ratio, Shift+drag a corner to
				move the side through it that the drag pushes most. Drag the small handle mid-side to add a corner there. Drag a stock-area out of its room onto the floor, or into a room, to move it there. Drag a rack-space or a power-socket to move it, {click} one to select it (a power-socket's details can delete it), {click} elsewhere to deselect.</span>
			</p>
		{:else}
			<p class="hintbar">
				{@render howToButton()}
				<span class="say">
				{#if mode === 'room'}Press at one corner of the room, drag to the opposite corner and release. A {click} places a 3 × 2 m room.{/if}
				{#if mode === 'table'}Inside a room, press at one corner of the table, drag to the opposite corner and release. A {click} places a 1.6 × 0.8 m table.{/if}
				{#if mode === 'stock-area'}Press at one corner of the stock area, inside a room to put it in that room or outside every room to put it on the floor, drag to the opposite corner and release. A {click} places a 2 × 1 m one.{/if}
				{#if mode === 'rack-space'}{Click} inside a room to place it there.{/if}
				</span>
				{#if mode === 'sockets'}
					<label>Sockets <input type="number" min="1" step="1" bind:value={socketCount} /></label>
					<label>
						Type
						<select bind:value={socketType}>
							{#each SOCKET_TYPES as t (t)}<option>{t}</option>{/each}
						</select>
					</label>
					<span class="say">{lineStart ? `Release at the end of the line, in ${lineStart.room.name}.` : 'Press inside a room at the start of the line, drag to its end and release.'}</span>
				{/if}
			</p>
		{/if}

	</div>

	{#if rack || socket || currentRoom || floorStock.length}
		<aside class="details card" class:open={details} aria-label="Details">
			<div class="bar">
				<h2>{target ? `${target.kind[0].toUpperCase()}${target.kind.slice(1)} ${target.item.name}` : 'This floor'}</h2>
				<button type="button" class="small" aria-expanded={details} aria-controls="details" onclick={() => (details = !details)}>
					{details ? 'Hide' : 'Details'}
				</button>
			</div>
			<div id="details" class="body" hidden={!details}>
				{#if pickable.some((g) => g.items.length)}
				<section>
				<form class="fields" onsubmit={(e) => e.preventDefault()} aria-label="Selected shape">
					<label class="wide">Select
						<select value={picked} onchange={(e) => pick(e.currentTarget.value)} data-pick>
							{#if !picked}<option value="" disabled>Pick a shape</option>{/if}
							{#each pickable as g (g.kind)}
								{#if g.items.length}
									<optgroup label={g.label}>
										{#each g.items as it (it.id)}<option value="{g.kind}:{it.id}">{it.name}</option>{/each}
									</optgroup>
								{/if}
							{/each}
						</select>
					</label>
					{#if target}
						{@const t = target}
						{#key picked}
							<label class="wide">Name
								<input value={t.item.name} required data-name onchange={(e) => {
									rename(t, e.currentTarget.value);
									e.currentTarget.value = t.item.name;
								}} />
							</label>
							{#if rack}
								{@const r = rack}
								<label>X (mm) <input type="number" step="100" value={r.x} data-x onchange={typed((n) => placeRack(r, { x: n, y: r.y }, r.orientation), () => r.x)} /></label>
								<label>Y (mm) <input type="number" step="100" value={r.y} data-y onchange={typed((n) => placeRack(r, { x: r.x, y: n }, r.orientation), () => r.y)} /></label>
								<label>Angle (&deg;) <input type="number" step="15" value={r.orientation} data-angle onchange={typed((n) => placeRack(r, r, n), () => r.orientation)} /></label>
							{:else if socket}
								{@const ps = socket}
								<label>X (mm) <input type="number" step="100" value={ps.x} data-x onchange={typed((n) => placeSocket(ps, { x: n, y: ps.y ?? 0 }), () => ps.x)} /></label>
								<label>Y (mm) <input type="number" step="100" value={ps.y} data-y onchange={typed((n) => placeSocket(ps, { x: ps.x ?? 0, y: n }), () => ps.y)} /></label>
							{:else}
								{@const c = (t.item as Entity & { corners: Polygon | null }).corners}
								{#if c}
									{@const b = extent(c)}
									<label>X (mm) <input type="number" step="100" value={b.minX} data-x onchange={typed((n) => reshape(t, moveTo(c, { x: n, y: b.minY }), true), () => extent((t.item as Entity & { corners: Polygon }).corners).minX)} /></label>
									<label>Y (mm) <input type="number" step="100" value={b.minY} data-y onchange={typed((n) => reshape(t, moveTo(c, { x: b.minX, y: n }), true), () => extent((t.item as Entity & { corners: Polygon }).corners).minY)} /></label>
									{#if isRect(c)}
										<label>Width (mm) <input type="number" step="100" min="100" value={b.maxX - b.minX} data-w onchange={typed((n) => n > 0 && reshape(t, resized(c, n, b.maxY - b.minY), false), () => { const e = extent((t.item as Entity & { corners: Polygon }).corners); return e.maxX - e.minX; })} /></label>
										<label>Depth (mm) <input type="number" step="100" min="100" value={b.maxY - b.minY} data-d onchange={typed((n) => n > 0 && reshape(t, resized(c, b.maxX - b.minX, n), false), () => { const e = extent((t.item as Entity & { corners: Polygon }).corners); return e.maxY - e.minY; })} /></label>
									{:else}
										<p class="hint" data-dims>{b.maxX - b.minX} &times; {b.maxY - b.minY} mm overall; drag its corners to reshape.</p>
									{/if}
								{/if}
							{/if}
						{/key}
					{/if}
				</form>
				</section>
				{/if}
				{#if socket}
				{@const ps = socket}
				<section>
				<p>Power-socket {ps.name}, {ps.type}. {@render del('power-sockets', 'power-socket', ps, () => {
					sockets = without(sockets, ps);
					select();
				})}</p>
				</section>
				{/if}
				{#if rack}
				{@const space = rack}
				<section>
				<p>Rack-space {rack.name}: {@render owned('rack-spaces', rack)} {@render del('rack-spaces', 'rack-space', space, () => {
					rackSpaces = without(rackSpaces, space);
					if (selectedRack === space.id) select();
				})}</p>
				<p class="row">
					<button onclick={() => rotate(-15)}>Rotate -15&deg;</button>
					<button onclick={() => rotate(15)}>Rotate +15&deg;</button>
					<button onclick={() => rotate(90)}>Rotate +90&deg;</button>
				</p>
				{#if rackIn}
					<p>Holds <a href="/rack/?id={rackIn.id}">rack {rackIn.name}</a>.</p>
				{:else}
					<p class="hint">Empty: create a rack from Objects → <a href="/device-list/?kind=rack">Racks</a>, picking this rack-space.</p>
				{/if}
				</section>
				{/if}
				{#if currentRoom}
				{@const room = currentRoom}
				<section>
				<p>
					Room {room.name}: {@render owned('rooms', currentRoom)} {@render del('rooms', 'room', room, () => (rooms = without(rooms, room)))}</p>
				{#if admin}
					<ul class="list" aria-label="Tables and stock-areas in {currentRoom.name}">
						{#each roomTables as t (t.id)}
							<li>table {t.name} {@render del('tables', 'table', t, () => (tables = without(tables, t)))}</li>
						{/each}
						{#each stockIn(stockAreas, 'room', currentRoom.id) as sa (sa.id)}
							<li>stock-area {sa.name} {@render del('stock-areas', 'stock-area', sa, () => (stockAreas = without(stockAreas, sa)))}</li>
						{/each}
					</ul>
				{/if}
				</section>
				{/if}
				{#if floorStock.length}
					<section>
						<ul class="list" aria-label="Stock-areas on this floor, outside any room">
							{#each floorStock as sa (sa.id)}
								<li>stock-area {sa.name} (on the floor) {@render del('stock-areas', 'stock-area', sa, () => (stockAreas = without(stockAreas, sa)))}</li>
							{/each}
						</ul>
					</section>
				{/if}
			</div>
		</aside>
	{/if}

	<Callout bind:text={error} />
</main>

<style>
	.delete-issue {
		padding: 0 var(--space-3) var(--space-2);
	}
	.delete-issue ul {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-1) var(--space-3);
		max-height: 7rem;
		overflow: auto;
		margin: var(--space-2) 0;
		padding: 0;
		list-style: none;
	}
	/* The plan is the page: main is the viewport, and a grid laid over the plan that lets
	   the pointer through wherever nothing floats. The error stays main's last child, as on
	   every page (alerts.test.ts), fixed at the top centre by app.css. */
	main {
		display: grid;
		grid-template:
			'ribbon ribbon' auto
			'. details' minmax(0, 1fr)
			'status details' auto
			/ minmax(0, 1fr) auto;
		column-gap: var(--space-3);
		max-width: none;
		height: calc(100dvh - var(--bar-h, 0px)); /* under the phone's top bar */
		padding: var(--space-3);
		overflow: hidden;
		pointer-events: none;
	}
	main > * {
		position: relative;
		z-index: 1;
		min-width: 0;
		pointer-events: auto;
	}
	main > .canvas {
		position: absolute;
		inset: 0;
		z-index: 0;
	}
	main > .card {
		margin: 0;
		padding: var(--space-3);
		box-shadow: var(--shadow-lg);
	}
	main form {
		margin: 0;
	}
	.bar {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2) var(--space-4);
	}

	/* After a template is used: what it made, in the info hue, until dismissed. */
	.landed {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-3);
		margin: var(--space-2) 0;
		padding: var(--space-2) var(--space-3);
		border-left: 3px solid var(--info);
		border-radius: var(--radius);
		background: var(--surface-2);
	}
	.ribbon {
		grid-area: ribbon;
		display: flex;
		flex-direction: column;
		max-height: 50dvh;
		overflow-y: auto;
		/* Every control in it is one height: a field, a button, a segmented group. */
		--control: 2.25rem;
	}
	main > .ribbon {
		margin-bottom: var(--space-3);
		padding: 0;
	}
	.ribbon > * {
		padding: var(--space-3) var(--space-4);
	}
	/* The building band over the toolbar band, a hairline between them. */
	.toolbar {
		display: flex;
		flex-direction: column;
		gap: var(--space-2);
		border-top: 1px solid var(--border);
		background: color-mix(in srgb, var(--surface-2) 40%, var(--surface));
	}
	.ribbon h1 {
		margin: 0;
		font-size: 1.15rem;
	}
	.meta {
		display: inline-flex;
		align-items: center;
		gap: var(--space-2);
		color: var(--muted);
	}
	.ribbon :is(input:not([type='checkbox'], [type='radio']), form button) {
		height: var(--control);
	}
	.template {
		margin-left: auto;
		align-items: center;
		gap: var(--space-2);
	}
	.template label {
		flex-direction: row;
		align-items: center;
		gap: var(--space-2);
	}
	.template input {
		width: 14rem;
	}
	.floors {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2);
	}
	.floors .tabs:empty {
		display: none;
	}
	.add-floor {
		display: inline-flex;
		gap: var(--space-2);
	}
	.add-floor input {
		width: 9rem;
	}
	/* A segmented group: app.css's .tabs (the floors, the zoom) and the tool picker in its
	   look, one height. Floors are places, their current one raised as on every tab row;
	   the tool is a mode, filled in the accent. */
	.ribbon .tabs,
	.tools {
		align-items: center;
		gap: 2px;
		margin: 0;
		padding: 3px;
		min-height: var(--control);
		border: 1px solid var(--border);
		border-radius: var(--radius);
		background: var(--surface-2);
		width: fit-content;
	}
	.ribbon .tabs > button,
	.tools label {
		display: inline-flex;
		align-items: center;
		gap: var(--space-2);
		height: calc(var(--control) - 8px); /* inside the group's padding and border */
		padding: 0 0.75rem;
	}
	/* The tool picker: each radio covers its label, invisible. */
	.tools legend {
		position: absolute;
		width: 1px;
		height: 1px;
		overflow: hidden;
		clip-path: inset(50%);
	}
	.tools label {
		position: relative;
		border: 1px solid transparent;
		border-radius: var(--radius-sm);
		color: var(--muted);
		font-size: 0.9rem;
		font-weight: 550;
		white-space: nowrap;
		cursor: pointer;
	}
	.tools label:hover {
		color: var(--text);
		background: var(--surface);
	}
	.tools label:has(:checked) {
		background: var(--accent);
		color: var(--on-accent);
		box-shadow: var(--shadow-sm);
	}
	.tools label:has(:focus-visible) {
		box-shadow: var(--ring);
	}
	.tools label :global(svg) {
		flex: none;
	}
	.tools input[type='radio'] {
		position: absolute;
		inset: 0;
		width: 100%;
		height: 100%;
		opacity: 0;
		cursor: pointer;
	}
	/* The tools: a big icon over its label. */
	.tools label {
		flex-direction: column;
		justify-content: center;
		gap: 2px;
		height: auto;
		padding: var(--space-1) 0.75rem;
		font-size: 0.8rem;
	}

	/* Beside the floors, at the far right: one place whatever the tool. */
	.ribbon .zoom {
		margin-left: auto;
	}
	.zoom > button {
		justify-content: center;
		min-width: 2rem;
		padding: 0 0.5rem;
	}
	.zoom > button.tabular {
		min-width: 3.5rem;
		font-size: 0.85rem;
	}
	.zoom > button:hover:not(:disabled) {
		background: var(--surface);
	}

	.status {
		grid-area: status;
		justify-self: start;
		display: flex;
		flex-direction: column;
		gap: var(--space-2);
		max-width: 60rem;
	}
	.status > p {
		margin: 0;
		box-shadow: var(--shadow-lg);
	}
	.hintbar,
	.warn {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2) var(--space-3);
		padding: var(--space-3) var(--space-4);
		border: 1px solid var(--border);
		border-radius: var(--radius);
		background: var(--surface);
		color: var(--muted);
	}
	.warn {
		background: var(--warning-soft);
		border-color: var(--warning-line);
		color: var(--warning);
	}

	/* Folded, the panel is its title bar alone. */
	.details {
		grid-area: details;
		align-self: start;
		display: flex;
		flex-direction: column;
		max-height: 100%;
	}
	.details.open {
		width: 24rem;
	}
	.details .bar {
		justify-content: space-between;
		flex-wrap: nowrap;
	}
	.details h2 {
		margin: 0;
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	.details .body {
		margin-top: var(--space-3);
		overflow-y: auto;
	}
	.details .body > section + section {
		margin-top: var(--space-4);
		padding-top: var(--space-4);
		border-top: 1px solid var(--border);
	}
	.details h3 {
		margin-top: var(--space-5);
	}
	/* The selected shape's name, position and size, two numbers a row. */
	.details .fields {
		display: grid;
		grid-template-columns: repeat(2, minmax(0, 1fr));
		gap: var(--space-3);
	}
	.details .fields > .wide,
	.details .fields > p {
		grid-column: 1 / -1;
	}
	.details .fields :where(input, select) {
		width: 100%;
	}
	.details .fields input[type='number'] {
		font-variant-numeric: tabular-nums;
	}

	/* A phone, upright or on its side: the tools first, the building band scrolled to under
	   them, so drawing needs no scroll and the plan keeps most of the height. */
	@media (max-width: 720px), (max-height: 30rem) {
		/* About the tools and floors rows: the building band peeks under them, a scroll away. */
		.ribbon {
			max-height: min(11rem, 40dvh);
		}
		.toolbar {
			order: -1;
			border-top: none;
			border-bottom: 1px solid var(--border);
		}
		/* Within it the drawing tools lead, in one row that scrolls sideways. */
		.toolbar > .bar:last-child {
			order: -1;
		}
		.tools,
		.toolbar > .bar:first-child,
		.floors {
			display: flex;
			flex-wrap: nowrap;
			max-width: 100%;
			overflow-x: auto;
		}
		/* The floors and the zoom: one row too, scrolled sideways, rather than three. */
		.toolbar > .bar:first-child > *,
		.floors > * {
			flex: none;
		}
		/* The instructions fold behind "How to"; the controls beside them stay. */
		.status:not(.how-to-open) .say {
			display: none;
		}
	}
	.how-to {
		display: none;
	}
	@media (max-width: 720px), (max-height: 30rem) {
		.how-to {
			display: inline-flex;
		}
	}
	/* On its side a phone has no height to spare: the tools are their icons, named for
	   screen readers and on hover. */
	@media (max-height: 30rem) {
		.tools .name {
			position: absolute;
			width: 1px;
			height: 1px;
			overflow: hidden;
			clip-path: inset(50%);
		}
	}

	/* Narrow: the panel is a sheet along the bottom, under the hints. */
	@media (max-width: 720px) {
		main {
			grid-template: 'ribbon' auto '.' minmax(0, 1fr) 'status' auto 'details' auto / minmax(0, 1fr);
		}
		.ribbon {
			max-height: min(11rem, 35dvh);
		}
		.details,
		.details.open {
			width: auto;
			max-height: 40dvh;
			margin-top: var(--space-2);
		}
	}
</style>
