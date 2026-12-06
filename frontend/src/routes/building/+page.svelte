<script lang="ts">
	// Building plan editor, /building/?id=<building>&floor=<floor>.
	// The plan fills the page; everything else floats over it (DESIGN §6, Editor layout): a
	// ribbon on top (title, template, floors, tools), the tool's hints and any error at the
	// bottom left, and on the right the details of the room and of the selected rack-space,
	// a panel that opens on a selection and folds down to its title otherwise.
	// Every coordinate is in millimetres. Walls and room corners are on one plan shared by
	// the building and its floors; whatever sits in a room is stored relative to the room's
	// origin (see roomOrigin) and drawn in a Group placed there, so it moves with the room.
	// Saving: walls on the explicit "Save walls" button (a plan is only valid from 2
	// points on); everything else is saved as soon as it is created, dragged or rotated.
	import { onMount } from 'svelte';
	import { afterNavigate, goto } from '$app/navigation';
	import { page } from '$app/state';
	import type { KonvaEventObject } from 'konva/lib/Node';
	import type Konva from 'konva';
	import { api, ApiError, getToken } from '#lib/api';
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
	import { clearance, modifierOf, offset, rackQuad, rectQuad, roomAt, roomBox, roomOrigin, spanQuad, stockDrop, stockIn, toRoom, type InRoom, type RackSpace, type Room, type Shaped, type Socket, type StockArea } from '#lib/plan';
	import Plan from '#lib/Plan.svelte';
	import { MAX_SCALE, MIN_SCALE, SCALE } from '#lib/viewport';
	import { ownerFields, type Owned, type Project } from '#lib/ownership';
	import Ownership from '#lib/Ownership.svelte';
	import Cables from '#lib/Cables.svelte';
	import { POWER_UNITS, powerFields, type Cable, type PowerItem, type Unit } from '#lib/power';
	import { captureLayout, type Rack, type Supply } from '#lib/templates';
	import { rackColors } from '#lib/scope';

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
	interface NonRack extends PowerItem {
		parent_type: string;
		parent_id: number;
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

	const id = Number(page.url.searchParams.get('id'));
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
	let nonRack = $state<NonRack[]>([]);
	let supplies = $state<PowerItem[]>([]);
	let cables = $state<Cable[]>([]);
	// Non-rack equipment form: it sits on a table and needs its own project.
	let nre = $state({ table: null as number | null, name: '', owner: '', mode: 'single', value: null as number | null, unit: 'W' as Unit });

	let mode = $state<Mode>('walls');
	let roomId = $state<number | null>(null);
	let floorName = $state('');
	let stockOnFloor = $state(false); // a new stock-area goes on the floor, outside any room
	let socketCount = $state(3);
	let socketType = $state(SOCKET_TYPES[0]);
	let lineStart = $state<{ room: Room & { corners: Polygon }; at: Point } | null>(null); // where a socket line's press landed, in its room's frame
	let rectStart = $state<{ frame: Frame; at: Point } | null>(null); // where a room/table/stock-area drag's press landed, in its frame
	let cursor = $state<Point | null>(null); // the pointer on the plan, tracked while drawing walls, a socket line or a shape
	let selectedRack = $state<number | null>(null);
	let selectedSocket = $state<number | null>(null);
	let newRack = $state({ name: '', height: 42, shape: '4-posts' });
	let newRackOwner = $state(''); // a project id, or 'internal' (see ownerFields)
	let error = $state('');
	let templateName = $state('');
	let admin = $state(false); // only an admin deletes a container (DESIGN §5)
	let ribbonHeight = $state(0); // px: the plan starts below the ribbon
	let plan: Plan | undefined = $state();
	let zoom = $state(SCALE); // the plan's, px per mm: 100% is SCALE
	const ZOOM_STEP = 1.25; // per click of a zoom button
	const pct = $derived(`${Math.round((zoom / SCALE) * 100)}%`);
	let details = $state(false); // the details panel is open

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
	const tableName = (id: number) => tables.find((t) => t.id === id)?.name ?? `#${id}`;
	const roomNonRack = $derived(nonRack.filter((n) => n.parent_type === 'table' && roomTables.some((t) => t.id === n.parent_id)));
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
	const rack = $derived(rackSpaces.find((r) => r.id === selectedRack));
	const socket = $derived(sockets.find((s) => s.id === selectedSocket));
	const rackIn = $derived(rack && racks.find((r) => r.parent_type === 'rack-space' && r.parent_id === rack.id));
	const floorStock = $derived(admin ? stockIn(stockAreas, 'floor', floorId) : []);
	// Selecting a rack-space or a power-socket opens the details, deselecting it folds them.
	$effect(() => {
		details = selectedRack !== null || selectedSocket !== null;
	});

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
			all<StockArea>('stock-areas'),
			all<RackSpace>('rack-spaces'),
			all<Socket>('power-sockets'),
			all<Rack>('racks'),
			all<Project>('projects'),
			all<NonRack>('non-rack-equipment'),
			all<PowerItem>('power-supplies'),
			all<Cable>('power-cables')
		]);
		if (first) {
			walls = building.walls ?? [];
			// ?room= (a link from device-list) picks the room; otherwise the floor's first.
			roomId = Number(page.url.searchParams.get('room')) || roomId;
			if (page.url.searchParams.has('room')) details = true; // the link is to that room: show it
		}
	}

	onMount(() => {
		if (!getToken()) return void goto('/login/');
		run(async () => {
			await load();
			admin = (await api<{ global_role: string }>('GET', 'me')).global_role === 'admin';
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

	// Deletes a container, then `after` drops it from the page. The server
	// refuses one that still holds anything and says what: run shows that as the error.
	function remove(path: string, item: Entity, after: () => void) {
		run(async () => {
			await api('DELETE', `${path}/${item.id}`);
			after();
		});
	}
	const without = <T extends Entity>(list: T[], item: Entity) => list.filter((x) => x.id !== item.id);

	// The box an item is kept inside, snapped first then clamped (DESIGN §6, Containment): a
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

	// What a shape must keep clear of (DESIGN §6): on a floor, its rooms and the stock-areas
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

	// Saves this building's layout as a reusable template (DESIGN §15), its walls as saved.
	const saveTemplate = (e: SubmitEvent) => {
		e.preventDefault();
		// The power-supplies list is loaded for cables, but the API sends every field.
		const layout = captureLayout(building?.walls ?? [], floors, rooms, tables, stockAreas, rackSpaces, racks, supplies as unknown as Supply[]);
		run(async () => {
			await create('building-templates', { name: templateName, layout });
			templateName = '';
		});
	};

	function onStageClick(e: KonvaEventObject<MouseEvent>) {
		const raw = (e.target.getStage() as Konva.Stage).getRelativePointerPosition();
		if (!raw) return;
		if (mode === 'walls') {
			// A closed loop ends drawing: Undo point reopens it.
			if (!wallsClosed) walls = closesLoop(walls, raw) ? [...walls, walls[0]] : addPoint(walls, raw);
			return;
		}
		if (mode === 'edit') return void (selectedRack = selectedSocket = null);
		if (mode === 'sockets' || onFloor) return; // pressed, dragged and released: onLineDown/Up, onRectDown/Up
		// The room clicked in, not the one picked in the room panel. A table or stock-area is
		// drawn by onRectDown/Up: a click lands here only when no pan swallowed it, so outside
		// a room it says where to press.
		const room = roomAt(placedRooms, raw);
		if (!room) return void (error = floorRooms.length ? 'Click inside a room.' : 'Add a room first.');
		if (mode !== 'rack-space') return;
		roomId = room.id;
		const room_id = room.id;
		// A rack-space is a fixed footprint (RACK_FOOTPRINT), placed by its centre: snapped
		// to the grid of its room frame and kept inside the room.
		const at = clampPoint(snapToGrid(toRoom(raw, roomOrigin(room.corners))), roomBox(room.corners));
		const hit = clash(room_id, rackQuad({ ...at, orientation: 0 }), mode);
		if (hit) return void (error = hit);
		run(async () => {
			const r = await create<RackSpace>('rack-spaces', { name: `RS ${rackSpaces.length + 1}`, room_id, ...at, orientation: 0 });
			rackSpaces.push(r);
			[selectedRack, selectedSocket] = [r.id, null];
		});
	}

	// A room, table or stock-area is drawn in one gesture: pressed at one corner, dragged (the
	// dashed outline follows), released at the opposite one, both snapped to the grid of its
	// frame and kept in it. A drag with no area (a plain click) places today's default size
	// with its first corner there. Either way it is checked like any placed shape (clash).
	// A room, or a stock-area outside any room, goes on the floor: the plan's frame, kept in
	// the walls; a table or a stock-area in a room, in the room the press landed in, its frame.
	type Frame = { room: (Room & { corners: Polygon }) | null; origin: Point; box: Box | null };
	const DRAWN: readonly string[] = ['room', 'table', 'stock-area'];
	const onFloor = $derived(mode === 'room' || (mode === 'stock-area' && stockOnFloor));
	const DEFAULT_SIZE: Record<string, [number, number]> = { room: [3000, 2000], table: [1600, 800], 'stock-area': [2000, 1000] };
	const inFrame = (f: Frame, raw: Point) => clampPoint(snapToGrid(toRoom(raw, f.origin)), f.box);
	function onRectDown(e: KonvaEventObject<MouseEvent>) {
		const raw = pointer(e);
		if (!DRAWN.includes(mode) || e.evt.button !== 0 || !raw) return;
		if (onFloor) {
			if (!floorId) return void (error = 'Add a floor first.');
			const frame = { room: null, origin: { x: 0, y: 0 }, box: bbox(walls) };
			rectStart = { frame, at: inFrame(frame, raw) };
		} else {
			// Outside a room the press pans the plan, the click then says where to press (onStageClick).
			const room = roomAt(placedRooms, raw);
			if (!room) return;
			roomId = room.id;
			const frame = { room, origin: roomOrigin(room.corners), box: roomBox(room.corners) };
			rectStart = { frame, at: inFrame(frame, raw) };
		}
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
	// `to`, a reshape of `from`, held so a room cannot shrink past what sits in it (DESIGN §6):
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
	// (DESIGN §6). dragStart keeps the shape without it, so a refused drop takes it back out.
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
	// drag keeps it in its parent (DESIGN §6).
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
		const orientation = normalizeAngleDeg(rack.orientation + by);
		const hit = rack.x !== null && rack.y !== null ? clash(rack.room_id, rackQuad({ x: rack.x, y: rack.y, orientation }), 'rack-space', rack) : '';
		if (hit) return void (error = hit);
		rack.orientation = orientation;
		save('rack-spaces', rack);
	}
</script>

<!-- A socket line or a shape released off the plan (over a panel, outside the window) is dropped. -->
<svelte:window onmouseup={() => (lineStart = rectStart = null)} />

<svelte:head><title>{building?.name ?? 'Building'} - Re::Rack</title></svelte:head>

<main>
	{#snippet del(path: string, kind: string, item: Entity, after: () => void)}
		{#if admin}<button class="danger small" onclick={() => remove(path, item, after)}>Delete {kind}</button>{/if}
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
			editable={mode === 'edit'}
			selected={selectedRack}
			{selectedSocket}
			marker={lineStart ? offset(lineStart.at, roomOrigin(lineStart.room.corners)) : null}
			{preview}
			closable={mode === 'walls' && walls.length >= 3 && !wallsClosed}
			drawing={onFloor}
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
			onrackclick={(r) => ([selectedRack, selectedSocket] = [r.id, null])}
			onsocketclick={(s) => ([selectedRack, selectedSocket] = [null, s.id])}
		/>
	</div>

	<header class="ribbon card" bind:clientHeight={ribbonHeight}>
		<!-- Two bands: the building (name, tags, template) over the toolbar (floors and zoom,
		     then the tools on their own row), each a group of controls of one height. -->
		<div class="bar title">
			<Back />
			<h1>{building?.name ?? ''}</h1>
			{#if building}<span class="meta">{@render owned('buildings', building)} {@render del('buildings', 'building', building, () => goto(returnTo(origin, page.url), { replaceState: true }))}</span>{/if}
			<form onsubmit={saveTemplate} aria-label="Save as template" class="template">
				<label>Template name <input required placeholder="name" bind:value={templateName} /></label>
				<button><Icon name="template" size={16} /> Save as template</button>
			</form>
		</div>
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
					<label><input type="radio" bind:group={mode} value={m} onchange={() => (lineStart = null)} /><Icon name={TOOL_ICONS[m as Mode]} size={16} /> {label}</label>
				{/each}
			</fieldset>
			{#if mode === 'stock-area'}
				<!-- The tool's one option, in the tool picker's frame but a visible checkbox: a
				     switch, not another tool. Tinted in the accent when on. -->
				<fieldset class="tools option">
					<legend>Stock area</legend>
					<label><input type="checkbox" bind:checked={stockOnFloor} /> Outside any room, on the floor</label>
				</fieldset>
			{/if}
			</div>
		</div>
	</header>

	<div class="status">
		{#if sharedSockets.length}
			<p class="warn" data-shared-sockets>
				Shared power-sockets (2+ cables on it, from objects or power-supplies; a warning, nothing blocked): {sharedSockets.map((s) => s.name).join(', ')}.
			</p>
		{/if}

		{#if mode === 'walls'}
			<p class="hintbar">
				{#if wallsClosed}
					Loop closed. Save the walls, or Undo point to keep drawing.
				{:else if walls.length >= 3}
					Click to add grid points; click the ringed first point to close the loop.
				{:else}
					Click to add grid points.
				{/if}
				<button onclick={() => (walls = walls.slice(0, -1))} disabled={!walls.length}>Undo point</button>
				<button onclick={() => (walls = [])} disabled={!walls.length}>Clear</button>
				<button class="primary" onclick={saveWalls} disabled={!wallsDirty || (walls.length > 0 && wallIssues.length > 0)}>
					Save walls
				</button>
				{#if walls.length && wallIssues.length}<span>{wallIssues.join(', ')}</span>{/if}
				{#if wallsDirty}<span class="badge accent">unsaved</span>{/if}
			</p>
		{:else if mode === 'edit'}
			<p class="hintbar">
				Drag a corner to deform, Ctrl+drag to resize keeping the ratio, Shift+drag a corner to
				move the side through it that the drag pushes most. Drag the small handle mid-side to add a corner there. Drag a stock-area out of its room onto the floor, or into a room, to move it there. Drag a rack-space or a power-socket to move it, click one to select it (a power-socket's details can delete it), click elsewhere to deselect.
			</p>
		{:else}
			<p class="hintbar">
				{#if mode === 'room'}Press at one corner of the room, drag to the opposite corner and release. A click places a 3 × 2 m room.{/if}
				{#if mode === 'table'}Inside a room, press at one corner of the table, drag to the opposite corner and release. A click places a 1.6 × 0.8 m table.{/if}
				{#if mode === 'stock-area' && !stockOnFloor}Inside a room, press at one corner of the stock area, drag to the opposite corner and release. A click places a 2 × 1 m one.{/if}
				{#if mode === 'stock-area' && stockOnFloor}On the floor, outside any room, press at one corner of the stock area, drag to the opposite corner and release. A click places a 2 × 1 m one.{/if}
				{#if mode === 'rack-space'}Click inside a room to place it there.{/if}
				{#if mode === 'sockets'}
					<label>Sockets <input type="number" min="1" step="1" bind:value={socketCount} /></label>
					<label>
						Type
						<select bind:value={socketType}>
							{#each SOCKET_TYPES as t (t)}<option>{t}</option>{/each}
						</select>
					</label>
					{lineStart ? `Release at the end of the line, in ${lineStart.room.name}.` : 'Press inside a room at the start of the line, drag to its end and release.'}
				{/if}
			</p>
		{/if}

	</div>

	{#if rack || socket || currentRoom || floorStock.length}
		<aside class="details card" class:open={details} aria-label="Details">
			<div class="bar">
				<h2>{rack ? `Rack-space ${rack.name}` : socket ? `Power-socket ${socket.name}` : currentRoom ? `Room ${currentRoom.name}` : 'This floor'}</h2>
				<button type="button" class="small" aria-expanded={details} aria-controls="details" onclick={() => (details = !details)}>
					{details ? 'Hide' : 'Details'}
				</button>
			</div>
			<div id="details" class="body" hidden={!details}>
				{#if socket}
				{@const ps = socket}
				<section>
				<p>Power-socket {ps.name}, {ps.type}. {@render del('power-sockets', 'power-socket', ps, () => {
					sockets = without(sockets, ps);
					selectedSocket = null;
				})}</p>
				</section>
				{/if}
				{#if rack}
				{@const space = rack}
				<section>
				<p>Rack-space {rack.name}: {@render owned('rack-spaces', rack)} {@render del('rack-spaces', 'rack-space', space, () => {
					rackSpaces = without(rackSpaces, space);
					if (selectedRack === space.id) selectedRack = null;
				})}</p>
				<p class="row">
					{rack.name}: <span class="badge tabular">{rack.orientation}&deg;</span>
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
				</section>
				{/if}
				{#if currentRoom}
				{@const room = currentRoom}
				<section>
				<p>
					<label>Room <select bind:value={roomId}>{#each floorRooms as r (r.id)}<option value={r.id}>{r.name}</option>{/each}</select></label>
					{@render owned('rooms', currentRoom)} {@render del('rooms', 'room', room, () => (rooms = without(rooms, room)))}</p>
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
				<section aria-label="Non-rack equipment">
					<h3>Non-rack equipment in {currentRoom.name}</h3>
					<ul class="list">
						{#each roomNonRack as n (n.id)}
							<li>
								non-rack-equipment <a href="/object/?kind=non-rack-equipment&id={n.id}">{n.name}</a> on table {tableName(n.parent_id)}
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
									<option value="internal">none, internal (admin only)</option>
								</select>
							</label>
							<label>Power input <select bind:value={nre.mode}><option value="single">single (1 cable)</option><option value="redundant">redundant (1-2 cables)</option></select></label>
							<label>Power usage <input type="number" min="0" step="any" placeholder="optional" bind:value={nre.value} /></label>
							<label>Unit <select bind:value={nre.unit}>{#each POWER_UNITS as u (u)}<option>{u}</option>{/each}</select></label>
							{#if nre.unit === 'V' && nre.value}<span role="status">A value in V alone does not convert to watts (no current): it is left out of any load sum.</span>{/if}
							<button>Place</button>
						</form>
					{:else}
						<p class="hint">Add a table to this room to place non-rack equipment on it.</p>
					{/if}
				</section>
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

	{#if error}<p role="alert">{error}</p>{/if}
</main>

<style>
	/* The plan is the page: main is the viewport, and a grid laid over the plan that lets
	   the pointer through wherever nothing floats. The error stays main's last child, as on
	   every page (alerts.test.ts): here it floats under the hints. */
	main {
		display: grid;
		grid-template:
			'ribbon ribbon' auto
			'. details' minmax(0, 1fr)
			'status details' auto
			'alert details' auto
			/ minmax(0, 1fr) auto;
		column-gap: var(--space-3);
		max-width: none;
		height: 100dvh;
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
	main > p[role='alert'] {
		grid-area: alert;
		justify-self: start;
		position: relative; /* not app.css's sticky pin: nothing scrolls here */
		bottom: auto;
		margin: var(--space-2) 0 0;
		box-shadow: var(--shadow-lg);
	}
	.bar {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2) var(--space-4);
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
	/* The stock-area toggle: its checkbox shows, the label tints when it is on. */
	.option label:has(:checked) {
		background: var(--accent-soft);
		color: var(--accent-text);
		border-color: var(--accent-line);
		box-shadow: none;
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

	/* Narrow: the panel is a sheet along the bottom, under the hints. */
	@media (max-width: 720px) {
		main {
			grid-template: 'ribbon' auto '.' minmax(0, 1fr) 'status' auto 'alert' auto 'details' auto / minmax(0, 1fr);
		}
		.ribbon {
			max-height: 35dvh;
		}
		.details,
		.details.open {
			width: auto;
			max-height: 40dvh;
			margin-top: var(--space-2);
		}
	}
</style>
