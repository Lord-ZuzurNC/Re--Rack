<script lang="ts">
	import Load from '#lib/Load.svelte';
	import { loadTask } from '#lib/load.svelte';

	let buildingLoads = $state<{ label: string; task: ReturnType<typeof loadTask> }[]>([]);
	// Building plan editor, /building/?id=<building>&floor=<floor>.
	// The ribbon, tool hints and details frame the plan (SPEC §6, Editor layout).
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
	import { GRID_SIZE_MM, snapAll, snapToGrid, type Point } from '#lib/geometry/grid';
	import { addPoint, closesLoop, isClosed, validatePlan } from '#lib/geometry/wall';
	import { closerThan, overlaps } from '#lib/geometry/overlap';
	import { dragCorner, insertCorner, midpoints, removeCorner, type Polygon } from '#lib/geometry/deformableQuad';
	import { distributePoints } from '#lib/geometry/lineDistribute';
	import { bbox, clampCorners, clampMove, clampPoint, extent, holdAround, type Box } from '#lib/geometry/containment';
	import { normalizeAngleDeg } from '#lib/geometry/orientation';
	import { clearance, drawFrame, editorKey, heldBy, inFrame, isRect, modifierOf, moveTo, offset, planKey, RACK_FOOTPRINT, rackQuad, samePoints, sizeText, TOOL_KEYS, rectQuad, resized, roomAt, roomBox, roomOrigin, spanQuad, stockDrop, stockIn, toRoom, type Frame, type InRoom, type RackSpace, type Room, type Shaped, type Socket, type StockArea } from '#lib/plan';
	import type PlanComponent from '#lib/Plan.svelte';
	import { MAX_SCALE, MIN_SCALE, SCALE } from '#lib/viewport';
	import type { Owned, Project } from '#lib/ownership';
	import Ownership from '#lib/Ownership.svelte';
	import Cables from '#lib/Cables.svelte';
	import { powerLinks, type Cable, type PowerItem } from '#lib/power';
	import { canWriteTemplates, type Me } from '#lib/roles';
	import { captureLayout, contentsText, type BuildingTemplate, type Rack, type Supply } from '#lib/templates';
	import { OBJ_PATHS, objectHref, rackColors, type ObjKind } from '#lib/scope';
	import { errorText, plural } from '#lib/text';
	import Callout from '#lib/Callout.svelte';
	import { ask, asking, say } from '#lib/notice.svelte';
	import { bodyOf, record, redo, undo, type Body, type History } from '#lib/history';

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
	const TOOL_KEY = Object.fromEntries(Object.entries(TOOL_KEYS).map(([k, m]) => [m, k.toUpperCase()])) as Record<Mode, string>;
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
	let editorFrame: HTMLDivElement;
	let buildingActions = $state<HTMLDetailsElement>();
	let floorAction: HTMLDetailsElement;
	let buildingEpoch = 0;
	let roomId = $state<number | null>(null);
	let floorName = $state('');
	let socketCount = $state(3);
	let socketType = $state(SOCKET_TYPES[0]);
	let lineStart = $state<{ room: Room & { corners: Polygon }; at: Point } | null>(null); // where a socket line's press landed, in its room's frame
	let rectStart = $state<{ frame: Frame; at: Point } | null>(null); // where a room/table/stock-area drag's press landed, in its frame
	let cursor = $state<Point | null>(null); // the pointer on the plan, tracked while drawing walls, a socket line or a shape
	let keyboardDraw = false;
	let kbd = $state<Point | null>(null); // the keyboard's cursor on the plan, in a drawing tool: arrows move it, Enter presses there (onPlanKey)
	let measure = $state<{ at: Point; text: string } | null>(null); // the figures beside the shape being dragged
	let stopNote = ''; // what stopped the drag in progress short of the pointer, said on its drop
	let ghost = $state<readonly Point[] | null>(null);
	let obstacle = $state<{ outline: readonly Point[]; at: Point; text: string } | null>(null); // what refused the last drop, and its refusal (clash)
	let cornerPick = $state(1);
	let wallPick = $state(0);
	// Undo (SPEC §6): each saved change of a shape, as the body before and after (history.ts).
	const NO_HISTORY: History = { past: [], future: [] };
	let history = $state.raw(NO_HISTORY);
	let writing = $state(false);
	const bodies = new Map<string, Body>(); // "<path>/<id>" -> the shape as last saved
	let selectedRack = $state<number | null>(null);
	let selectedSocket = $state<number | null>(null);
	let selectedShape = $state<{ path: 'rooms' | 'tables' | 'stock-areas'; id: number } | null>(null);
	let error = $state('');
	let deleteIssue = $state<{ title: string; blockers: ContainerBlocker[] } | null>(null);
	let templateName = $state('');
	let templateWriter = $state(false);
	let landed = $state(''); // reached from home's New building on a template (?from=): what it created, until dismissed
	let admin = $state(false); // only an admin deletes a container (SPEC §5)
	let planModule: Promise<typeof import('#lib/Plan.svelte')>;
	const loadPlan = () => (planModule ??= import('#lib/Plan.svelte'));
	let plan: PlanComponent | undefined = $state();
	let minZoom = $state(MIN_SCALE);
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
	const wallIssues = $derived(validatePlan(walls));
	const wallsClosed = $derived(isClosed(walls));
	const wallPoints = $derived(wallsClosed ? walls.slice(0, -1) : walls);
	const wallIndex = $derived(Math.min(wallPick, wallPoints.length - 1));
	// Where a click would put the next wall point: the first one when it closes the loop.
	const wallPreview = $derived(
		mode === 'walls' && cursor && walls.length && !wallsClosed ? (closesLoop(walls, cursor) ? walls[0] : snapToGrid(cursor)) : null
	);
	// The shape a drag in progress would place, closed, on the plan: null until it has an area.
	const rectPreview = $derived.by(() => {
		const q = rectStart && cursor && rectCorners(rectStart, cursor);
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
	const shape = $derived(selectedShape &&
		({ rooms, tables, 'stock-areas': stockAreas })[selectedShape.path].find((x) => x.id === selectedShape!.id));
	// Selecting a shape opens the details, and deselecting folds them.
	function select(s: { rack?: number; socket?: number; shape?: typeof selectedShape } = {}) {
		[selectedRack, selectedSocket, selectedShape, cornerPick] = [s.rack ?? null, s.socket ?? null, s.shape ?? null, 1];
		details = selectedRack !== null || selectedSocket !== null || selectedShape !== null;
	}

	// What the details panel edits (SPEC §6, Details): the selection, else the room.
	type Target = { path: string; kind: string; item: Entity };
	const target = $derived<Target | null>(
		rack ? { path: 'rack-spaces', kind: 'rack-space', item: rack }
		: socket ? { path: 'power-sockets', kind: 'power-socket', item: socket }
		: shape ? { path: selectedShape!.path, kind: selectedShape!.path.slice(0, -1), item: shape }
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
	const selectedPoint = $derived.by(() => {
		const item = target?.item;
		if (!item) return null;
		const corners = (item as Shaped).corners;
		const { x, y } = item as RackSpace | Socket;
		const room = roomOf(item)?.corners;
		const origin = room ? roomOrigin(room) : { x: 0, y: 0 };
		if (corners) {
			const b = extent(corners);
			return offset({ x: (b.minX + b.maxX) / 2, y: (b.minY + b.maxY) / 2 }, origin);
		}
		return x != null && y != null ? offset({ x, y }, origin) : null;
	});

	const picked = $derived(target ? `${target.kind}:${target.item.id}` : '');
	function pick(v: string) {
		const [kind, n] = v.split(':');
		const id = Number(n);
		if (kind === 'room') {
			select({ shape: { path: 'rooms', id } });
			roomId = id;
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

	// The tag editor and blocker lookup both reload full entities, including their geometry.
	async function withEditorLock(fn: () => Promise<void>) {
		if (writing || placing || dragStart || measure) {
			say('Finish the current edit first.');
			return;
		}
		writing = true;
		await run(fn);
		writing = false;
	}

	// ponytail: list endpoints have no parent filter, so the page loads every row and
	// filters here. Add ?floor_id= style filters when the tables grow.
	// Reloading keeps unsaved walls: it also runs after a project/tag change, as that can
	// change what everything below the changed item inherits.
	async function load() {
		const all = <T,>(path: string) => api<T[]>('GET', path);
		const [first, want, epoch] = [building === null, id, buildingEpoch];
		const task = <T,>(label: string, request: () => Promise<T>, apply: (data: T) => void) => ({
			label,
			task: loadTask(request, (data) => {
				if (epoch !== buildingEpoch) return;
				apply(data);
				if (!building || !first) return;
				if (walls.length && floors.length && mode === 'walls') mode = 'edit';
			}, () => { void goto('/login/'); })
		});
		buildingLoads = [
			task('Building', () => api<Building>('GET', `buildings/${want}`), (value) => {
				building = value;
				if (!first) return;
				walls = value.walls ?? [];
				roomId = Number(page.url.searchParams.get('room')) || roomId;
				if (page.url.searchParams.has('room')) details = true;
			}),
			task('Floors', () => all<Floor>('floors'), (value) => { floors = value.filter((f) => f.building_id === want); }),
			task('Rooms', () => all<Room>('rooms'), (value) => { rooms = value; }),
			task('Tables', () => all<Shaped>('tables'), (value) => { tables = value; }),
			task('Stock areas', () => all<StockArea>('stock-areas'), (value) => { stockAreas = value; }),
			task('Rack spaces', () => all<RackSpace>('rack-spaces'), (value) => { rackSpaces = value; }),
			task('Power sockets', () => all<Socket>('power-sockets'), (value) => { sockets = value; }),
			task('Racks', () => all<Rack>('racks'), (value) => { racks = value; }),
			task('Projects', () => all<Project>('projects'), (value) => { projects = value; }),
			task('Power supplies', () => all<Supply>('power-supplies'), (value) => { supplies = value; }),
			task('Power cables', () => all<Cable>('power-cables'), (value) => { cables = value; }),
			task('Building permissions', () => api<Me>('GET', 'me'), (value) => {
				templateWriter = canWriteTemplates(value.global_role);
				admin = value.global_role === 'admin';
			})
		];
		await Promise.allSettled(buildingLoads.map(({ task }) => task.run()));
		if (epoch !== buildingEpoch) return;
		const previous = new Map(bodies);
		bodies.clear();
		for (const path of SHAPE_PATHS) {
			for (const item of listOf(path)) bodies.set(`${path}/${item.id}`, bodyOf(item));
		}
		const current = (step: History['past'][number]) => {
			const key = `${step.path}/${step.id}`;
			return bodies.has(key) && JSON.stringify(bodies.get(key)) === JSON.stringify(previous.get(key));
		};
		history = { past: history.past.filter(current), future: history.future.filter(current) };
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
			[kbd, measure, ghost, obstacle, history, stopNote] = [null, null, null, null, NO_HISTORY, ''];
			[wallPick, wallHistory, draggedShape] = [0, NO_HISTORY, null];
			bodies.clear();
			templateWriter = false;
			deleteIssue = null;
			const from = Number(page.url.searchParams.get('from'));
			run(async () => {
				await load();
				if (from) landed = await api<BuildingTemplate>('GET', `building-templates/${from}`).then((t) => `Created from template ${t.name}: ${contentsText(t.layout)}.`, () => '');
			});
		});
	});

	$effect(() => {
		if (!floorRooms.some((r) => r.id === roomId)) roomId = floorRooms[0]?.id ?? null;
	});
	// Back and Forward change the URL without going through the floor buttons.
	let previousFloor: number | undefined;
	$effect(() => {
		const floor = floorId;
		if (previousFloor !== undefined && previousFloor !== floor) untrack(() => {
			select();
			resetDraw();
			error = '';
			obstacle = null;
		});
		previousFloor = floor;
	});

	// Every tool but the walls' works on a floor: without one, back to the walls.
	$effect(() => {
		if (building && !floors.length) mode = 'walls';
	});

	const SHAPE_PATHS = ['rooms', 'tables', 'stock-areas', 'rack-spaces', 'power-sockets'];
	const listOf = (path: string): Entity[] => (({ rooms, tables, 'stock-areas': stockAreas, 'rack-spaces': rackSpaces, 'power-sockets': sockets }) as Record<string, Entity[]>)[path];
	// One shape write at a time. Restore the last accepted geometry on a refusal and
	// advance history only after the server returns the saved shape.
	async function writeShape(path: string, item: Entity, after: Body, done: (saved: Body) => void) {
		const key = `${path}/${item.id}`;
		const before = bodies.get(key);
		const epoch = buildingEpoch;
		writing = true;
		await run(async () => {
			try {
				const saved = await api<Entity>('PUT', key, { ...item, ...after, tags: undefined, project_id: undefined });
				if (epoch !== buildingEpoch) return;
				const current = listOf(path).find((x) => x.id === item.id);
				if (current) Object.assign(current, saved);
				const body = bodyOf(saved);
				bodies.set(key, body);
				done(body);
			} catch (err) {
				if (epoch !== buildingEpoch) return;
				const current = listOf(path).find((x) => x.id === item.id);
				if (current && before) Object.assign(current, structuredClone(before));
				throw err;
			}
		});
		writing = false;
	}
	function save(path: string, item: Entity, note = '') {
		const before = bodies.get(`${path}/${item.id}`);
		void writeShape(path, item, bodyOf(item), (after) => {
			if (before) history = record(history, { path, id: item.id, before, after });
			if (note) say(note);
		});
	}
	const create = async <T,>(path: string, body: object) => {
		const epoch = buildingEpoch;
		const made = await api<T>('POST', path, body);
		if (epoch === buildingEpoch && SHAPE_PATHS.includes(path)) {
			const item = made as Entity;
			bodies.set(`${path}/${item.id}`, bodyOf(item));
			history = { ...history, future: [] };
		}
		return made;
	};
	function travel(way: 'undo' | 'redo') {
		if (writing || placing || dragStart || measure || lineStart || rectStart) return;
		const { step, history: next } = (way === 'undo' ? undo : redo)(history);
		const item = step && listOf(step.path).find((x) => x.id === step.id);
		if (!step || !item) return;
		const to = way === 'undo' ? step.before : step.after;
		const proposed = { ...item, ...to };
		const point = typeof to.x === 'number' && typeof to.y === 'number' ? { x: to.x, y: to.y } : null;
		const corners = Array.isArray(to.corners) ? to.corners as Polygon : null;
		const quad = point && step.path === 'rack-spaces' ? rackQuad({ ...point, orientation: to.orientation as number }) : corners;
		const old = bodyOf(item);
		// Renaming must also work on older shapes that no longer meet today's geometry rules.
		if (JSON.stringify({ ...old, name: to.name }) !== JSON.stringify(to)) {
			const points = corners ?? (point ? [point] : []);
			const previous = (old.corners as Polygon | null) ?? (typeof old.x === 'number' && typeof old.y === 'number' ? [{ x: old.x, y: old.y }] : []);
			if (!samePoints(previous, points) && !samePoints(points, clampCorners(points, boxOf(proposed)))) {
				return void (error = 'That position is now outside its container.');
			}
			if (corners && step.path === 'rooms' && leavesContents(item.id, corners, old.corners as Polygon | null)) {
				return void (error = 'That change would leave contents outside the room.');
			}
			const hit = quad ? clash(whereOf(proposed), quad, step.path.slice(0, -1), item, floorOf(proposed)) : '';
			if (hit) return void (error = hit);
		}
		void writeShape(step.path, item, to, () => {
			history = next;
			cornerPick = 1;
			say(`${way === 'undo' ? 'Undid' : 'Redid'} the change to ${item.name}.`);
		});
	}
	// Wall points are drafts until Save walls. Undo and redo stay in the draft while drawing.
	let wallHistory = $state.raw(NO_HISTORY);
	const activeHistory = $derived(mode === 'walls' ? wallHistory : history);
	function editWalls(next: readonly Point[]) {
		if (writing) return;
		wallHistory = record(wallHistory, { path: 'buildings', id, before: { walls }, after: { walls: next } });
		walls = next;
	}
	function command(way: 'undo' | 'redo') {
		if (writing || placing || dragStart || measure) return;
		if (mode !== 'walls') return travel(way);
		const { step, history: next } = (way === 'undo' ? undo : redo)(wallHistory);
		if (step) {
			walls = (way === 'undo' ? step.before.walls : step.after.walls) as readonly Point[];
			wallHistory = next;
		}
	}

	const saveWalls = () =>
		withEditorLock(async () => {
			const epoch = buildingEpoch;
			const saved = await api<Building>('PUT', `buildings/${id}`, { ...building, walls: walls.length ? walls : null, tags: undefined });
			if (epoch !== buildingEpoch) return;
			building = saved;
			wallHistory = NO_HISTORY;
			say('Walls saved.');
		});

	const addFloor = (e: SubmitEvent) => {
		e.preventDefault();
		withEditorLock(async () => {
			const epoch = buildingEpoch;
			const f = await create<Floor>('floors', { name: floorName, building_id: id });
			if (epoch !== buildingEpoch) return;
			floors.push(f);
			floorName = '';
			closeDisclosure(floorAction);
			selectFloor(f.id);
		});
	};

	const selectFloor = (f: number) => {
		return goto(`?id=${id}&floor=${f}`, { reset: false });
	};

	// Deletes a container, then `after` drops it from the page.
	async function remove(path: string, kind: string, item: Entity, after: () => void) {
		const title = `${kind} ${item.name}`;
		const epoch = buildingEpoch;
		if (writing || placing || !(await ask(`Delete ${title}?`, '')) || writing || placing || epoch !== buildingEpoch) return;
		deleteIssue = null;
		writing = true;
		await run(async () => {
			try {
				await api('DELETE', `${path}/${item.id}`);
			} catch (err) {
				if (epoch !== buildingEpoch) return;
				if (!(err instanceof ApiError) || !err.details?.blockers?.length) throw err;
				deleteIssue = { title, blockers: err.details.blockers };
				return;
			}
			if (epoch !== buildingEpoch) return;
			after();
			const stillExists = (step: History['past'][number]) => step.path !== path || step.id !== item.id;
			history = { past: history.past.filter(stillExists), future: history.future.filter(stillExists) };
			bodies.delete(`${path}/${item.id}`);
			say(`${title.charAt(0).toUpperCase() + title.slice(1)} deleted.`);
		});
		writing = false;
	}

	function inspectBlocker(blocker: ContainerBlocker) {
		withEditorLock(async () => {
			await load();
			if (pickable.some((group) => group.kind === blocker.kind && group.items.some((item) => item.id === blocker.id))) {
				pick(`${blocker.kind}:${blocker.id}`);
			} else {
				error = `${blocker.name} is no longer on this floor.`;
			}
		});
	}
	const without = <T extends Entity>(list: T[], item: Entity) => list.filter((x) => x.id !== item.id);
	function dropTarget(t: Target) {
		if (picked === `${t.kind}:${t.item.id}`) select();
		switch (t.path) {
			case 'rooms': rooms = without(rooms, t.item); break;
			case 'tables': tables = without(tables, t.item); break;
			case 'stock-areas': stockAreas = without(stockAreas, t.item); break;
			case 'rack-spaces': rackSpaces = without(rackSpaces, t.item); break;
			case 'power-sockets': sockets = without(sockets, t.item); break;
		}
	}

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
	function shapesIn(where: Where, floor = floorId): { item: Entity; kind: string; name: string; quad: readonly Point[] }[] {
		const shaped = <T extends Entity & { corners: Polygon | null }>(kind: string, list: T[]) =>
			list.flatMap((item) => (item.corners ? [{ item, kind, name: item.name, quad: item.corners }] : []));
		if (where === 'floor') return [...shaped('room', rooms.filter((r) => r.floor_id === floor)), ...shaped('stock-area', stockIn(stockAreas, 'floor', floor))];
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
	const floorOf = (item: object) => 'floor_id' in item ? (item as Room).floor_id
		: 'parent_type' in item && item.parent_type === 'floor' ? (item as StockArea).parent_id
		: roomOf(item)?.floor_id;
	// "Overlaps <name>." or "Too close to <name>." when `quad`, a `kind` shape, would come
	// closer than its clearance to a shape in `where` other than `self`, else ''.
	function clash(where: Where, quad: readonly Point[], kind: string, self?: object, floor = floorId): string {
		const hit = shapesIn(where, floor).find((s) => s.item !== self && closerThan(s.quad, quad, clearance(kind, s.kind)));
		const text = !hit ? '' : overlaps(hit.quad, quad) ? `Overlaps ${hit.name}.` : `Too close to ${hit.name}.`;
		obstacle = null;
		if (hit && floor === floorId) {
			const room = rooms.find((r) => r.id === where)?.corners;
			const origin = room ? roomOrigin(room) : { x: 0, y: 0 };
			const drop = extent(quad);
			obstacle = {
				outline: hit.quad.map((p) => offset(p, origin)),
				at: offset({ x: drop.minX, y: drop.maxY }, origin),
				text
			};
		}
		return text;
	}
	// The plan marks what refused the drop for as long as its refusal shows.
	const blocked = $derived(obstacle && error === obstacle.text ? obstacle : null);

	// A drag says where it stands (SPEC §6, Feedback): the size or place of what is dragged,
	// under it on the plan, and what stopped it short of the pointer, if anything.
	const roomOf = (item: object) => {
		const w = whereOf(item);
		return w === 'floor' ? undefined : rooms.find((r) => r.id === w);
	};
	const keptIn = (item: object) => `Kept inside ${whereOf(item) === 'floor' ? 'the walls' : (roomOf(item)?.name ?? 'its room')}.`;
	// `got`, where a shape asked to `wanted` ended: clamped into its container, then held by its contents.
	function stopped(item: object, wanted: readonly Point[], clamped: readonly Point[], got: readonly Point[]): string {
		if (!samePoints(clamped, got)) return `Held by ${heldBy(shapesIn((item as Room).id), clamped, got)?.name ?? 'its contents'}.`;
		return samePoints(wanted, clamped) ? '' : keptIn(item);
	}
	function measuring(item: object, points: readonly Point[], wanted: readonly Point[], text: string) {
		const b = extent(points);
		const c = roomOf(item)?.corners;
		const origin = c ? roomOrigin(c) : { x: 0, y: 0 };
		ghost = samePoints(points, wanted) ? null : wanted.map((p) => offset(p, origin));
		measure = { at: offset({ x: b.minX, y: b.maxY }, origin), text: stopNote ? `${text}\n${stopNote}` : text };
	}
	// A drag's end: its figures go, and what stopped it is handed back to be said once saved.
	function dropNote() {
		const note = stopNote;
		[stopNote, measure, ghost] = ['', null, null];
		return note;
	}

	function closeDisclosure(disclosure: HTMLDetailsElement | undefined) {
		if (!disclosure) return;
		disclosure.open = false;
		disclosure.querySelector('summary')?.focus();
	}

	// Saves this building's layout as a reusable template (SPEC §15), its walls as saved.
	const saveTemplate = (e: SubmitEvent) => {
		e.preventDefault();
		const layout = captureLayout(building?.walls ?? [], floors, rooms, tables, stockAreas, rackSpaces, racks, supplies);
		withEditorLock(async () => {
			const epoch = buildingEpoch;
			await create('building-templates', { name: templateName, layout });
			if (epoch !== buildingEpoch) return;
			templateName = '';
			closeDisclosure(buildingActions);
			say('Template saved.');
		});
	};

	// The hints name the gesture of the device at hand: a finger taps, a mouse clicks.
	const [click, Click] = matchMedia('(pointer: coarse)').matches ? ['tap', 'Tap'] : ['click', 'Click'];
	let placing = $state(false);
	function place(fn: (epoch: number) => Promise<void>) {
		if (writing || placing) return;
		const epoch = buildingEpoch;
		placing = true;
		void run(() => fn(epoch)).finally(() => (placing = false));
	}

	function onStageClick(e: KonvaEventObject<MouseEvent>) {
		const raw = pointer(e);
		if (raw && !writing && !placing) clickAt(raw);
	}
	function clickAt(raw: Point) {
		if (mode === 'walls') {
			// A closed loop ends drawing: Undo point reopens it.
			if (!wallsClosed) editWalls(closesLoop(walls, raw) ? [...walls, walls[0]] : addPoint(walls, raw));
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
		place(async (epoch) => {
			const r = await create<RackSpace>('rack-spaces', { name: `RS ${rackSpaces.length + 1}`, room_id, ...at, orientation: 0 });
			if (epoch !== buildingEpoch) return;
			rackSpaces.push(r);
			if (floorId === room.floor_id) pick(`rack-space:${r.id}`);
			say(`Added rack-space ${r.name}.`);
		});
	}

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
		if (e.evt.button === 0 && raw) rectDown(raw);
	}
	function rectDown(raw: Point) {
		if (!DRAWN.includes(mode)) return;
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
		if (raw) rectUp(raw);
		else rectStart = null;
	}
	function rectCorners(start: NonNullable<typeof rectStart>, raw: Point) {
		return spanQuad(start.at, inFrame(start.frame, raw))
			?? clampMove(rectQuad(start.at, ...DEFAULT_SIZE[mode]), start.frame.box);
	}
	function rectUp(raw: Point) {
		const start = rectStart;
		rectStart = null;
		if (!start) return;
		const { room } = start.frame;
		const corners = rectCorners(start, raw);
		const hit = clash(room ? room.id : 'floor', corners, mode);
		if (hit) return void (error = hit);
		const floor_id = floorId;
		const tool = mode;
		place(async (epoch) => {
			if (tool === 'room') {
				const r = await create<Room>('rooms', { name: `Room ${floorRooms.length + 1}`, floor_id, corners });
				if (epoch !== buildingEpoch) return;
				rooms.push(r);
				if (floorId === floor_id) pick(`room:${r.id}`);
				say(`Added ${r.name}.`);
			} else if (tool === 'table') {
				const t = await create<Shaped>('tables', { name: `Table ${tables.length + 1}`, room_id: room!.id, corners });
				if (epoch !== buildingEpoch) return;
				tables.push(t);
				if (floorId === floor_id) pick(`table:${t.id}`);
				say(`Added table ${t.name}.`);
			} else {
				const parent = room ? { parent_type: 'room', parent_id: room.id } : { parent_type: 'floor', parent_id: floor_id };
				const s = await create<StockArea>('stock-areas', { name: `Stock ${stockAreas.length + 1}`, ...parent, corners });
				if (epoch !== buildingEpoch) return;
				stockAreas.push(s);
				if (floorId === floor_id) pick(`stock-area:${s.id}`);
				say(`Added stock area ${s.name}.`);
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
		if (e.evt.button === 0 && raw) lineDown(raw);
	}
	function lineDown(raw: Point) {
		if (mode !== 'sockets') return;
		const room = roomAt(placedRooms, raw);
		if (!room) return void (error = floorRooms.length ? 'Press inside a room.' : 'Add a room first.');
		error = '';
		roomId = room.id;
		lineStart = { room, at: lineEnd(room, raw) };
		cursor = raw;
	}
	function onLineUp(e: KonvaEventObject<MouseEvent>) {
		const raw = pointer(e);
		if (raw) lineUp(raw);
		else lineStart = null;
	}
	function lineUp(raw: Point) {
		const start = lineStart;
		lineStart = null;
		if (!start) return;
		const end = lineEnd(start.room, raw);
		if (socketCount > 1 && end.x === start.at.x && end.y === start.at.y) {
			return void (error = `Drag to draw the line: ${socketCount} sockets need some length.`);
		}
		const line = snapAll(distributePoints(start.at, end, socketCount));
		const { id: room_id, name, floor_id } = start.room;
		const type = socketType;
		place(async (epoch) => {
			const first = sockets.length + 1;
			let added = 0;
			try {
				for (const [i, p] of line.entries()) {
					const socket = await create<Socket>('power-sockets', { name: `PS ${first + i}`, room_id, type, ...p });
					if (epoch !== buildingEpoch) return;
					sockets.push(socket);
					if (floorId === floor_id) pick(`power-socket:${socket.id}`);
					added++;
				}
			} catch (err) {
				if (epoch !== buildingEpoch) return;
				if (added) say(`Added ${added} of ${line.length} sockets in ${name}.`);
				throw err;
			}
			say(`Added ${plural(added, 'socket')} in ${name}.`);
		});
	}

	// The drag is computed from the shape as it was when the drag started, so Ctrl-scaling
	// projects the pointer onto the original diagonal and Shift picks the face it moves.
	// Every corner of the result is snapped to the grid, live, so the saved shape is too.
	let dragStart: Polygon | null = null;
	let draggedShape: { corners: Polygon | null } | null = null;
	let bodyDrag = false; // the drag in progress is a body drag (onBodyMove)
	// `to`, a reshape of `from`, held so a room cannot shrink past what sits in it (SPEC §6):
	// the box of its contents, in its frame, which rides its corner 0. Tables and stock-areas
	// hold nothing with a position, so nothing holds them.
	const held = (item: object, from: Polygon, to: Polygon): Polygon =>
		'floor_id' in item ? holdAround(from, to, extent(shapesIn((item as Room).id).flatMap((s) => s.quad)), true) : to;
	function onCornerMove(item: { corners: Polygon | null }, i: number, e: KonvaEventObject<DragEvent>) {
		draggedShape = item;
		dragStart ??= item.corners!.map((p) => ({ ...p }));
		const wanted = snapAll(dragCorner(dragStart, i, e.target.position(), modifierOf(e.evt)));
		const clamped = clampCorners(wanted, boxOf(item));
		item.corners = held(item, dragStart, clamped);
		stopNote = stopped(item, wanted, clamped, item.corners);
		measuring(item, item.corners, wanted, sizeText(item.corners));
		e.target.position(item.corners[i]);
	}
	// Dragging a side's midpoint handle adds a corner on that side and drags it, freely
	// (SPEC §6). dragStart keeps the shape without it, so a refused drop takes it back out.
	// The handle stays on the middle of the new side, the new corner's own handle follows the pointer.
	function onSideMove(item: { corners: Polygon | null }, side: number, e: KonvaEventObject<DragEvent>) {
		draggedShape = item;
		dragStart ??= item.corners!.map((p) => ({ ...p }));
		// The new corner starts on the middle of its side, where its handle was.
		const from = insertCorner(dragStart, side, midpoints(dragStart)[side]);
		const wanted = snapAll(insertCorner(dragStart, side, e.target.position()));
		const clamped = clampCorners(wanted, boxOf(item));
		item.corners = held(item, from, clamped);
		stopNote = stopped(item, wanted, clamped, item.corners);
		measuring(item, item.corners, wanted, sizeText(item.corners));
		e.target.position(midpoints(item.corners)[side]);
	}
	// On drop, a shape that would overlap a neighbour goes back to where the drag started.
	// A stock-area dragged by its body first moves to the room its centre landed in, or out
	// on the floor, its corners re-expressed in that frame and kept in it; a corner or side
	// drag keeps it in its parent (SPEC §6).
	function onCornerEnd(path: string, item: Entity) {
		const start = dragStart;
		const moved = bodyDrag;
		dragStart = draggedShape = null;
		bodyDrag = false;
		if (!start) return;
		commitShape(path, item as Entity & { corners: Polygon }, start, dropNote(), moved);
	}
	function commitShape(path: string, shape: Entity & { corners: Polygon }, start: Polygon, note: string, moved = false) {
		const stock = moved && 'parent_type' in shape ? (shape as StockArea) : null;
		const was = stock && { parent_type: stock.parent_type, parent_id: stock.parent_id };
		if (was) {
			Object.assign(shape, stockDrop(was, shape.corners, placedRooms, floorId!));
			const wanted = shape.corners;
			shape.corners = clampMove(wanted, boxOf(shape));
			if (!samePoints(wanted, shape.corners)) note = keptIn(shape);
		}
		const hit = clash(whereOf(shape), shape.corners, path.slice(0, -1), shape); // 'tables' -> 'table'
		if (hit) {
			shape.corners = start;
			if (was) Object.assign(shape, was);
			error = hit;
			return false;
		}
		save(path, shape, note);
		return true;
	}

	// Dragging a shape's body moves the whole shape by a grid-snapped delta. The Line is
	// put back at 0,0 each step, its points carry the move; Konva keeps reporting the
	// position as the total delta since the drag started.
	function onBodyMove(item: { corners: Polygon | null }, e: KonvaEventObject<DragEvent>) {
		draggedShape = item;
		dragStart ??= item.corners!.map((p) => ({ ...p }));
		bodyDrag = true;
		const d = snapToGrid(e.target.position());
		const wanted = dragStart.map((p) => offset(p, d));
		item.corners = clampMove(wanted, dragBoxOf(item));
		// A stock-area's body is kept in the building, whatever room it started in (dragBoxOf).
		stopNote = samePoints(wanted, item.corners) ? '' : 'parent_type' in item ? 'Kept inside the walls.' : keptIn(item);
		measuring(item, item.corners, wanted, sizeText(item.corners));
		e.target.position({ x: 0, y: 0 });
	}

	// A rack-space or power-socket snaps to the grid of its room frame and stays in its room,
	// while dragged and where it lands.
	function onPointMove(r: InRoom, e: KonvaEventObject<DragEvent>) {
		const wanted = snapToGrid(e.target.position());
		const p = clampPoint(wanted, boxOf(r));
		stopNote = samePoints([wanted], [p]) ? '' : keptIn(r);
		if ('orientation' in r) {
			const orientation = (r as RackSpace).orientation;
			const corners = rackQuad({ ...p, orientation });
			measuring(r, corners, rackQuad({ ...wanted, orientation }), `${sizeText(RACK_FOOTPRINT)} · ${p.x}, ${p.y} mm`);
		} else measuring(r, [p], [wanted], `${p.x}, ${p.y} mm`);
		e.target.position(p);
	}
	function onRackEnd(r: RackSpace, e: KonvaEventObject<DragEvent>) {
		const note = dropNote();
		const p = clampPoint(snapToGrid(e.target.position()), boxOf(r));
		const hit = clash(r.room_id, rackQuad({ ...p, orientation: r.orientation }), 'rack-space', r);
		if (hit) {
			e.target.position({ x: r.x!, y: r.y! });
			return void (error = hit);
		}
		e.target.position(p);
		r.x = p.x;
		r.y = p.y;
		save('rack-spaces', r, note);
	}
	function onSocketEnd(s: Socket, e: KonvaEventObject<DragEvent>) {
		const note = dropNote();
		const p = clampPoint(snapToGrid(e.target.position()), boxOf(s));
		e.target.position(p);
		s.x = p.x;
		s.y = p.y;
		save('power-sockets', s, note);
	}

	const rotate = (by: number) => rack && placeRack(rack, { x: rack.x, y: rack.y }, rack.orientation + by, false);
	// A rack-space at a typed or rotated place: snapped, kept in its room, refused if it clashes.
	function placeRack(r: RackSpace, at: { x: number | null; y: number | null }, angle: number, moving = true) {
		if (writing || placing || dragStart || measure) return;
		const orientation = normalizeAngleDeg(angle);
		const point = at.x !== null && at.y !== null ? { x: at.x, y: at.y } : null;
		const wanted = point && moving ? snapToGrid(point) : point;
		const p = wanted && moving ? clampPoint(wanted, boxOf(r)) : wanted;
		const hit = p ? clash(r.room_id, rackQuad({ ...p, orientation }), 'rack-space', r) : '';
		if (hit) return void (error = hit);
		if (p) [r.x, r.y] = [p.x, p.y];
		r.orientation = orientation;
		save('rack-spaces', r, p && wanted && !samePoints([wanted], [p]) ? keptIn(r) : '');
	}
	function placeSocket(s: Socket, at: Point) {
		if (writing || placing || dragStart || measure) return;
		const wanted = snapToGrid(at);
		const p = clampPoint(wanted, boxOf(s));
		[s.x, s.y] = [p.x, p.y];
		save('power-sockets', s, samePoints([wanted], [p]) ? '' : keptIn(s));
	}
	// A room, table or stock-area moved or resized by typing: snapped, kept in its box, a
	// room held around what it holds, refused if it clashes (as a drag, onCornerEnd).
	function reshape(t: Target, to: Polygon, moved: boolean, from?: Polygon) {
		if (writing || placing || dragStart || measure) return;
		const s = t.item as Entity & { corners: Polygon };
		const wanted = snapAll(to);
		const kept = moved ? clampMove(wanted, boxOf(s)) : clampCorners(wanted, boxOf(s));
		const next = held(s, from ?? s.corners, kept);
		const note = stopped(s, wanted, kept, next);
		const before = s.corners;
		if (samePoints(before, next)) return false;
		s.corners = next;
		return commitShape(t.path, s, before, note);
	}
	const cornerSubmit = (save: (at: Point) => void) => (e: SubmitEvent & { currentTarget: HTMLFormElement }) => {
		e.preventDefault();
		const data = new FormData(e.currentTarget);
		const x = data.get('corner-x');
		const y = data.get('corner-y');
		if (x && y && Number.isFinite(Number(x)) && Number.isFinite(Number(y))) save({ x: Number(x), y: Number(y) });
	};
	function editCorner(t: Target, i: number, at: Point) {
		const { corners } = t.item as Shaped;
		if (corners?.[i]) reshape(t, dragCorner(corners, i, at, 'none'), false);
	}
	function addCorner(t: Target, i: number) {
		const { corners } = t.item as Shaped;
		if (!corners) return;
		const inserted = insertCorner(corners, i, midpoints(corners)[i]);
		if (reshape(t, inserted, false, inserted)) cornerPick = i + 1;
	}
	// Allow existing overhangs in older rooms. A change must leave at least as much
	// room for the contents along each edge as the previous shape did.
	function leavesContents(id: number, next: Polygon, previous: Polygon | null) {
		const contents = shapesIn(id);
		const inner = extent(contents.flatMap((x) => x.quad));
		const box = roomBox(next);
		const from = previous && roomBox(previous);
		if (!box) return contents.length > 0;
		return box.minX > Math.max(inner.minX, from?.minX ?? -Infinity)
			|| box.minY > Math.max(inner.minY, from?.minY ?? -Infinity)
			|| box.maxX < Math.min(inner.maxX, from?.maxX ?? Infinity)
			|| box.maxY < Math.min(inner.maxY, from?.maxY ?? Infinity);
	}
	// Takes corner `i` out of a shape with more than 4 (SPEC §6): refused if a room would leave
	// what it holds outside its new outline's box, or the shape would then clash.
	function dropCorner(t: Target, i: number) {
		if (writing || placing || dragStart || measure) return;
		const s = t.item as Entity & { corners: Polygon };
		const next = removeCorner(s.corners, i);
		if (t.kind === 'room' && leavesContents(s.id, next, s.corners)) {
			return void (error = 'Its contents would be left outside. Move them first.');
		}
		const before = s.corners;
		s.corners = next;
		if (commitShape(t.path, s, before, 'Corner removed.')) cornerPick = Math.min(i, next.length - 1);
	}
	function changeWallPoints(points: readonly Point[], pick: number) {
		const next = wallsClosed ? [...points, points[0]] : points;
		const issues = next.length > 1 ? validatePlan(next) : [];
		if (issues.length) return void (error = 'Two consecutive wall corners cannot share the same position.');
		editWalls(next);
		wallPick = pick;
	}
	function editWallCorner(at: Point) {
		changeWallPoints(wallPoints.map((p, i) => i === wallIndex ? snapToGrid(at) : p), wallIndex);
	}
	function addWallCorner(i: number) {
		const from = wallPoints[i];
		const to = walls[i + 1];
		const at = to ? snapToGrid({ x: (from.x + to.x) / 2, y: (from.y + to.y) / 2 }) : { x: from.x + GRID_SIZE_MM, y: from.y };
		if (to && (samePoints([at], [from]) || samePoints([at], [to]))) {
			// A one-cell side has no grid point between its ends.
			if (from.x === to.x) at.x += GRID_SIZE_MM;
			else at.y += to.y > from.y ? GRID_SIZE_MM : -GRID_SIZE_MM;
		}
		changeWallPoints(insertCorner(wallPoints, i, at), i + 1);
	}
	function rename(t: Target, name: string) {
		if (writing || placing || dragStart || measure) return;
		name = name.trim();
		if (!name || name === t.item.name) return;
		t.item.name = name;
		save(t.path, t.item);
	}
	// A typed number, applied, then the field shows what was kept (snapped, clamped or refused).
	let invalidNumber = $state('');
	const typed = (fn: (n: number) => void, shown: () => number | null, field = '') => (e: Event & { currentTarget: HTMLInputElement }) => {
		const n = e.currentTarget.valueAsNumber;
		if (field && (!Number.isFinite(n) || n < 100)) {
			invalidNumber = field;
			e.currentTarget.focus();
			return;
		}
		invalidNumber = '';
		if (Number.isFinite(n)) fn(n);
		e.currentTarget.value = String(shown() ?? '');
	};

	// Tool letters and F are active on the focused plan. Other editor shortcuts
	// also work from the ribbon and details, outside fields and dialogs.
	function resetDraw() {
		[lineStart, rectStart, cursor, kbd] = [null, null, null, null];
		keyboardDraw = false;
	}
	function cancelDrag() {
		if (draggedShape && dragStart) draggedShape.corners = dragStart;
		dragStart = draggedShape = null;
		bodyDrag = false;
		dropNote();
		if (!keyboardDraw) resetDraw();
	}
	function onWindowKey(e: KeyboardEvent) {
		if (asking.q || (e.target as Element).closest?.('input:not([type="radio"]), select, textarea, dialog')) return;
		const k = editorKey(e);
		if (!k || e.defaultPrevented || e.isComposing || dragStart || measure) return;
		if ((typeof k === 'object' || k === 'fit') && !editorFrame?.contains(e.target as Node)) return;
		e.preventDefault();
		if (k === 'undo' || k === 'redo') command(k);
		else if (k === 'fit') plan?.fit();
		else if (k === 'cancel') {
			if (lineStart || rectStart) resetDraw();
			else {
				select();
				kbd = null;
			}
		} else if (k === 'delete') {
			const t = target;
			if (admin && t && (rack || socket || shape)) remove(t.path, t.kind, t.item, () => dropTarget(t));
		} else if (floors.length || k.tool === 'walls') {
			mode = k.tool;
			resetDraw();
		}
	}
	// On the focused plan, arrows move what is at hand by a grid cell: in Move the selected
	// shape, in a drawing tool the keyboard's cursor, where Enter presses as a click would (a
	// wall point, a rack-space, a shape's or socket line's first point then its last). With
	// nothing to move, or Shift held, they pan the plan (Plan's own keys).
	function onPlanKey(e: KeyboardEvent): boolean {
		const pan = planKey(e.key);
		const d = typeof pan === 'object' ? { x: Math.sign(pan.x) * GRID_SIZE_MM, y: Math.sign(pan.y) * GRID_SIZE_MM } : null;
		if (d ? e.shiftKey : e.key !== 'Enter') return false;
		if (asking.q || writing || placing || dragStart || measure || (e.key === 'Enter' && e.repeat)) return true;
		if (mode === 'edit') {
			if (!d || !(rack || socket || shape?.corners)) return false;
			if (rack) placeRack(rack, { x: (rack.x ?? 0) + d.x, y: (rack.y ?? 0) + d.y }, rack.orientation);
			else if (socket) placeSocket(socket, { x: (socket.x ?? 0) + d.x, y: (socket.y ?? 0) + d.y });
			else if (target && shape?.corners) reshape(target, shape.corners.map((p) => offset(p, d)), true);
			return true;
		}
		if ((lineStart || rectStart) && !keyboardDraw) return true;
		const at = kbd ?? snapToGrid(plan!.centre());
		kbd = d ? offset(at, d) : at;
		if (d) {
			if (mode === 'walls' || lineStart || rectStart) cursor = kbd;
			plan!.reveal(kbd);
		} else {
			if (mode === 'sockets') (lineStart ? lineUp : lineDown)(at);
			else if (rectStart) rectUp(at);
			else {
				rectDown(at);
				if (!rectStart) clickAt(at);
			}
			keyboardDraw = Boolean(lineStart || rectStart);
		}
		return true;
	}
	// What the plan shows beside a drawing in progress: its length or size.
	const drawn = $derived.by(() => {
		if (!preview) return null;
		const b = extent(preview);
		const start = rectStart ?? lineStart;
		const box = rectStart?.frame.box ?? (lineStart ? roomBox(lineStart.room.corners) : null);
		const origin = rectStart?.frame.origin ?? (lineStart ? roomOrigin(lineStart.room.corners) : { x: 0, y: 0 });
		const wanted = cursor && box ? snapToGrid(toRoom(cursor, origin)) : null;
		const kept = wanted && clampPoint(wanted, box);
		const note = wanted && kept && !samePoints([wanted], [kept])
			? `Kept inside ${rectStart?.frame.room?.name ?? lineStart?.room.name ?? 'the walls'}.` : '';
		const outline = start && note && wanted ? (rectStart ? spanQuad(start.at, wanted) ?? [start.at, wanted] : [start.at, wanted]) : null;
		return {
			at: { x: b.minX, y: b.maxY },
			text: note ? `${sizeText(preview)}\n${note}` : sizeText(preview),
			ghost: outline?.map((p) => offset(p, origin))
		};
	});
	// Ring the corner selected in Details.
	const pickedCorner = $derived.by(() => {
		if (!details) return null;
		if (mode === 'walls') return wallPoints[wallIndex];
		if (mode !== 'edit' || !target) return null;
		const corners = (target.item as Shaped).corners;
		const point = corners?.[Math.min(cornerPick, corners.length - 1)];
		const room = roomOf(target.item)?.corners;
		return point ? offset(point, room ? roomOrigin(room) : { x: 0, y: 0 }) : null;
	});
</script>

<!-- A socket line or a shape released off the plan (over a panel, outside the window) is dropped. -->
<svelte:window onpointerup={() => { if (!keyboardDraw) lineStart = rectStart = null; }} onpointercancel={cancelDrag} onkeydown={onWindowKey} />

<svelte:head><title>{building?.name ?? 'Building'} - Re::Rack</title></svelte:head>

<main>
	{#each buildingLoads as { label, task } (label)}<Load {task} {label} />{/each}
	{#snippet del(path: string, kind: string, item: Entity, after: () => void)}
		{#if admin}<button type="button" class="danger small" onclick={() => remove(path, kind, item, after)}>Delete {kind}</button>{/if}
	{/snippet}
	{#snippet cornerCoordinates(p: Point)}
		<label>Corner X (mm) <input name="corner-x" type="number" step="any" required value={p.x} /></label>
		<label>Corner Y (mm) <input name="corner-y" type="number" step="any" required value={p.y} /></label>
		<button class="end" type="submit" disabled={writing || placing}>Move corner</button>
	{/snippet}
	{#snippet owned(path: string, item: unknown)}
		<Ownership {path} item={item as Owned} {projects} run={withEditorLock} reload={load} />
	{/snippet}

	<header class="ribbon card">
		<!-- Two bands: the building (name, tags, template) over the toolbar (floors and zoom,
		     then the tools on their own row), each a group of controls of one height. -->
		<div class="bar title">
			<Back />
			<h1>{building?.name ?? 'Building'}</h1>
			{#if building}
				<details class="building-actions" bind:this={buildingActions}>
					<summary>Building actions</summary>
					<div class="bar">
						<span class="meta">{@render owned('buildings', building)} {@render del('buildings', 'building', building, () => goto(returnTo(origin, page.url), { replace: true }))}</span>
						{#if templateWriter}
							<form onsubmit={saveTemplate} aria-label="Save as template" class="template">
								<label>Template name <input required bind:value={templateName} /></label>
								<button disabled={writing || placing}><Icon name="template" size={16} /> Save as template</button>
							</form>
						{/if}
					</div>
				</details>
			{/if}
		</div>
		{#if landed}
			<p class="landed" role="status" data-landed>
				<span>{landed} Its racks are <code>internal</code> until handed to a project, on each rack's page.</span>
				<button type="button" class="small" onclick={() => {
					landed = '';
					const u = new URL(page.url);
					u.searchParams.delete('from');
					goto(u, { replace: true, reset: false });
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
				<details class="floor-action" bind:this={floorAction}>
					<summary aria-label="Add floor" title="Add floor"><Icon name="plus" size={16} /></summary>
					<form onsubmit={addFloor} class="add-floor">
						<input required placeholder="New floor" aria-label="New floor" bind:value={floorName} />
						<button disabled={writing || placing}>Add floor</button>
					</form>
				</details>
				{#each floors.filter((f) => f.id === floorId) as f (f.id)}
					{@render del('floors', 'floor', f, () => {
						floors = without(floors, f);
						if (floors.length) selectFloor(floors[0].id);
						else goto(`?id=${id}`, { reset: false });
					})}
				{/each}
			</nav>
			<div class="tabs history" role="group" aria-label="History">
				<button title="Undo (Ctrl+Z)" aria-keyshortcuts="Control+Z" disabled={writing || placing || !activeHistory.past.length} onclick={() => command('undo')}>Undo</button>
				<button title="Redo (Ctrl+Shift+Z)" aria-keyshortcuts="Control+Shift+Z" disabled={writing || placing || !activeHistory.future.length} onclick={() => command('redo')}>Redo</button>
			</div>
			<!-- Ctrl+wheel zooms too, around the pointer; these around the plan's middle. -->
			<div class="tabs zoom" role="group" aria-label="Zoom">
				<button aria-label="Zoom out" title="Zoom out" disabled={zoom <= minZoom} onclick={() => plan?.zoomTo(zoom / ZOOM_STEP)}><Icon name="minus" size={16} /></button>
				<button class="tabular" title="Reset zoom to 100%" aria-label="Zoom {pct}, reset to 100%" onclick={() => plan?.zoomTo(SCALE)}>{pct}</button>
				<button aria-label="Zoom in" title="Zoom in" disabled={zoom >= MAX_SCALE} onclick={() => plan?.zoomTo(zoom * ZOOM_STEP)}><Icon name="plus" size={16} /></button>
				<button title="Fit the whole plan in the window (F)" aria-keyshortcuts="F" onclick={() => plan?.fit()}>Fit</button>
			</div>
			</div>
			<div class="bar">
			<fieldset class="tools" aria-describedby={building && !floors.length ? 'first-steps' : undefined}>
				<legend>Tool</legend>
				{#each Object.entries(MODES) as [m, label] (m)}
					{@const off = !floors.length && m !== 'walls'}
					<label title="{label} ({TOOL_KEY[m as Mode]}){off ? ': add a floor first' : ''}"><input type="radio" name="tool" bind:group={mode} value={m} disabled={off} aria-keyshortcuts={TOOL_KEY[m as Mode]} onchange={resetDraw} /><Icon name={TOOL_ICONS[m as Mode]} size={24} /><span class="name">{label}</span></label>
				{/each}
			</fieldset>
			</div>
		</div>
	</header>

	<div class="canvas" bind:this={editorFrame}>
		{#if building && (floorId || walls.length || mode === 'walls')}
			{#await loadPlan() then { default: Plan }}
		<Plan
			bind:this={plan}
			bind:scale={zoom}
			bind:minScale={minZoom}
			label="Building editor plan"
			summary="{building?.name ?? 'Building'}{floorId ? `, ${floors.find((f) => f.id === floorId)?.name ?? 'floor'}` : ''}. Use Select in Details to choose and edit floor contents."
			inset={{ x: 16, y: 16 }}
			fitOn={building ? `${building.id}:${floorId ?? ''}` : null}
			keepVisible={details ? selectedPoint : null}
			{walls}
			{floorId}
			rooms={floorRooms}
			{tables}
			{stockAreas}
			{rackSpaces}
			{sockets}
			rackColors={rackColors(racks, projects)}
			powerLinks={powerLinks(racks, supplies, cables)}
			editable={mode === 'edit' && !writing && !placing}
			selected={picked && (rack || socket || shape || details) ? picked : null}
			marker={kbd ?? pickedCorner ?? (lineStart && offset(lineStart.at, roomOrigin(lineStart.room.corners)))}
			{preview}
			measure={measure ?? drawn}
			{blocked}
			ghost={ghost ?? drawn?.ghost}
			cursor={mode === 'edit' ? 'grab' : 'crosshair'}
			keys="Arrow keys move the selected shape in Move, or the drawing cursor in a drawing tool. Enter places a point. Shift+arrows pan. V W R T S K P select tools. F fits the floor, plus and minus zoom, and 0 resets zoom."
			onkey={onPlanKey}
			closable={mode === 'walls' && walls.length >= 3 && !wallsClosed}
			drawing={drawsAnywhere}
			onstageclick={onStageClick}
			onstagedown={(e) => {
				if (writing || placing) return;
				if (kbd) resetDraw();
				onLineDown(e);
				onRectDown(e);
			}}
			onstageup={(e) => {
				if (keyboardDraw || writing || placing) return;
				onLineUp(e);
				onRectUp(e);
			}}
			onstagemove={(e) => {
				if (!kbd) cursor = e && (mode === 'walls' || lineStart || rectStart) ? pointer(e) : null;
			}}
			oncornermove={onCornerMove}
			onsidemove={onSideMove}
			ongesturecancel={cancelDrag}
			onshapeend={onCornerEnd}
			onshapeclick={(kind, id) => pick(`${kind}:${id}`)}
			onbodymove={onBodyMove}
			onrackmove={onPointMove}
			onrackend={onRackEnd}
			onrackrotate={(r, angle) => placeRack(r, r, angle, false)}
			onsocketmove={onPointMove}
			onsocketend={onSocketEnd}
			onrackclick={mode === 'edit' ? (r) => pick(`rack-space:${r.id}`) : undefined}
			onsocketclick={(s) => pick(`power-socket:${s.id}`)}
		/>
			{/await}
		{/if}
	</div>

	{#snippet howToButton(always = false)}
		<button type="button" class="small how-to" class:always aria-expanded={howTo} onclick={() => (howTo = !howTo)}>{howTo ? 'Hide help' : 'How to'}</button>
	{/snippet}
	{#snippet byKeys()}On the focused plan, arrow keys move a cursor and Enter presses there; Shift+arrows pan.{/snippet}
	<div class="status" class:how-to-open={howTo}>
		{#if sharedSockets.length}
			<p class="warn" data-shared-sockets>
				Shared power-sockets (2+ cables on it, from objects or power-supplies; a warning, nothing blocked): {sharedSockets.map((s) => s.name).join(', ')}.
			</p>
		{/if}

		{#if building && !floors.length}
			<ol class="steps" id="first-steps" data-first-steps>
				<li>{building.walls?.length ? 'Walls saved.' : 'Draw the walls, then Save walls.'}</li>
				<li>Add a floor: open Add floor (+) in the bar above and enter its name.</li>
				<li>Add its rooms, then what goes in them. The other tools open with the first floor.</li>
			</ol>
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
				{@render byKeys()}
				</span>
				<button onclick={() => editWalls(walls.slice(0, -1))} disabled={writing || !walls.length}>Undo point</button>
				<button onclick={() => editWalls([])} disabled={writing || !walls.length}>Clear</button>
				<button class="primary" onclick={saveWalls} aria-describedby={wallRoomIssue ? 'wall-room-issue' : undefined} disabled={writing || !wallsDirty || !!wallRoomIssue || (walls.length > 0 && wallIssues.length > 0)}>
					Save walls
				</button>
				{#if walls.length && wallIssues.length}<span>{wallIssues.join(', ')}</span>{/if}
				{#if wallsDirty}<span class="badge accent">unsaved</span>{/if}
			</p>
		{:else if mode === 'edit'}
			<p class="hintbar">
				<span class="keys"><kbd>Drag</kbd> move or deform <kbd>Ctrl</kbd> keep the ratio <kbd>Shift</kbd> move a side <kbd>Arrows</kbd> nudge <kbd>Del</kbd> delete <kbd>Esc</kbd> deselect <kbd>Ctrl+Z</kbd> undo</span>
				{@render howToButton(true)}
				<span class="say long">Drag a shape to move it, a corner to deform it: Ctrl+drag resizes keeping the ratio, Shift+drag moves the side through the corner that the drag pushes most. Drag the small handle mid-side to add a corner there. You can also move, add or remove a corner in Details. Drag a stock-area out of its room onto the floor, or into a room, to move it there. {Click} any shape or use Select in Details to edit it; {click} empty plan or press Esc to deselect. On the focused plan, arrow keys move the selected shape a grid cell at a time, and pan the plan when nothing is selected or with Shift. Del deletes the selection, Ctrl+Z undoes and Ctrl+Shift+Z redoes a move, reshape or rename. With the plan focused, V W R T S K P pick a tool and F fits the plan.</span>
			</p>
		{:else}
			<p class="hintbar">
				{@render howToButton()}
				<span class="say">
				{#if mode === 'room'}Press at one corner of the room, drag to the opposite corner and release. A {click} places a 3 × 2 m room.{/if}
				{#if mode === 'table'}Inside a room, press at one corner of the table, drag to the opposite corner and release. A {click} places a 1.6 × 0.8 m table.{/if}
				{#if mode === 'stock-area'}Press at one corner of the stock area, inside a room to put it in that room or outside every room to put it on the floor, drag to the opposite corner and release. A {click} places a 2 × 1 m one.{/if}
				{#if mode === 'rack-space'}{Click} inside a room to place it there.{/if}
				{@render byKeys()}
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

	<div class="sr-only" aria-live="polite" aria-atomic="true">{details && target ? `Selected ${target.kind} ${target.item.name}.` : ''}</div>
	<div class="sr-only" aria-live="polite" aria-atomic="true" data-kbd>{kbd ? `Cursor at ${kbd.x}, ${kbd.y} mm${roomAt(placedRooms, kbd) ? `, in ${roomAt(placedRooms, kbd)!.name}` : ''}. ${drawn?.text ?? ''}` : ''}</div>
	{#if pickable.some((g) => g.items.length) || (mode === 'walls' && walls.length)}
		<aside class="details card" class:open={details} aria-label="Details">
			<div class="bar">
				<!-- One heading, the name; its kind a line above it. -->
				<h2>
					{#if mode === 'walls' && walls.length}
						Walls
					{:else if target}
						<span class="kind">{target.kind}</span>
						<span class:mono={target.kind === 'rack-space'}>{target.item.name}</span>
					{:else}
						This floor
					{/if}
				</h2>
				<button type="button" class="small" aria-expanded={details} aria-controls="details" onclick={() => (details = !details)}>
					{details ? 'Hide details' : 'Show details'}
				</button>
			</div>
			<div id="details" class="body" hidden={!details}>
				{#if mode === 'walls' && wallPoints.length}
					{@const p = wallPoints[wallIndex]}
					<section>
						<form class="fields" aria-label="Wall corners" onsubmit={cornerSubmit(editWallCorner)}>
							<label class="wide">Wall corner
								<select value={wallIndex} onchange={(e) => (wallPick = Number(e.currentTarget.value))}>
									{#each wallPoints as point, i (i)}<option value={i}>{i + 1}: {point.x}, {point.y}</option>{/each}
								</select>
							</label>
							{#key wallIndex}{@render cornerCoordinates(p)}{/key}
							<button type="button" class="end" disabled={writing} onclick={() => addWallCorner(wallIndex)}>Add corner after</button>
							<button type="button" class="end" disabled={writing || wallPoints.length <= (wallsClosed ? 3 : 2)}
								onclick={() => changeWallPoints(wallPoints.filter((_, i) => i !== wallIndex), wallIndex)}>Remove corner</button>
						</form>
					</section>
				{:else if pickable.some((g) => g.items.length)}
				<section>
				<form class="fields" novalidate onsubmit={(e) => e.preventDefault()} aria-label="Selected shape">
					<label class="wide">Select
						<select aria-label="Select from floor contents" value={picked} onchange={(e) => pick(e.currentTarget.value)} data-pick>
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
								<label>Angle (&deg;) <input type="number" step="1" value={r.orientation} data-angle onchange={typed((n) => placeRack(r, r, n, false), () => r.orientation)} /></label>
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
										<label>Width (mm) <input type="number" step="100" min="100" value={b.maxX - b.minX} data-w aria-invalid={invalidNumber === 'width'} aria-describedby={invalidNumber === 'width' ? 'plan-width-error' : undefined} onchange={typed((n) => n > 0 && reshape(t, resized(c, n, b.maxY - b.minY), false), () => { const e = extent((t.item as Entity & { corners: Polygon }).corners); return e.maxX - e.minX; }, 'width')} />{#if invalidNumber === 'width'}<span class="field-error" id="plan-width-error">Enter at least 100 mm.</span>{/if}</label>
										<label>Depth (mm) <input type="number" step="100" min="100" value={b.maxY - b.minY} data-d aria-invalid={invalidNumber === 'depth'} aria-describedby={invalidNumber === 'depth' ? 'plan-depth-error' : undefined} onchange={typed((n) => n > 0 && reshape(t, resized(c, b.maxX - b.minX, n), false), () => { const e = extent((t.item as Entity & { corners: Polygon }).corners); return e.maxY - e.minY; }, 'depth')} />{#if invalidNumber === 'depth'}<span class="field-error" id="plan-depth-error">Enter at least 100 mm.</span>{/if}</label>
									{:else}
										<p class="hint tabular" data-dims>{b.maxX - b.minX} &times; {b.maxY - b.minY} mm overall.</p>
									{/if}
								{/if}
							{/if}
						{/key}
						<div class="wide">{@render del(t.path, t.kind, t.item, () => dropTarget(t))}</div>
					{/if}
				</form>
				</section>
				{#if target && (target.item as Shaped).corners?.length}
					{@const t = target}
					{@const c = (t.item as Entity & { corners: Polygon }).corners}
					{@const i = Math.min(cornerPick, c.length - 1)}
					<section>
						<form class="fields" aria-label="Shape corners" onsubmit={cornerSubmit((at) => editCorner(t, i, at))}>
							<label class="wide">Corner
								<select class="tabular" value={i} onchange={(e) => (cornerPick = Number(e.currentTarget.value))} data-corner>
									{#each c as p, j (j)}<option value={j}>{j + 1}: {p.x}, {p.y}</option>{/each}
								</select>
							</label>
							{#key `${t.path}/${t.item.id}/${i}`}{@render cornerCoordinates(c[i])}{/key}
							<button type="button" class="end" disabled={writing || placing} onclick={() => addCorner(t, i)}>Add corner after</button>
							<!-- A room's first corner is the origin of its contents. -->
							<button type="button" class="end" disabled={writing || placing || c.length <= 4 || (i === 0 && t.kind === 'room')} onclick={() => dropCorner(t, i)}>Remove corner</button>
						</form>
					</section>
				{/if}
				{/if}
				{#if socket}
				<section>
				<p>Type {socket.type}.</p>
				</section>
				{/if}
				{#if rack}
				<section>
				<p>{@render owned('rack-spaces', rack)}</p>
				<p class="row">
					<button onclick={() => rotate(-15)}>Rotate -15&deg;</button>
					<button onclick={() => rotate(15)}>Rotate +15&deg;</button>
					<button onclick={() => rotate(90)}>Rotate +90&deg;</button>
				</p>
				{#if rackIn}
					<p>Holds rack <a class="mono" href="/rack/?id={rackIn.id}">{rackIn.name}</a>.</p>
				{:else}
					<p class="hint">Empty: create a rack from Objects → <a href="/device-list/?kind=rack">Racks</a>, picking this rack-space.</p>
				{/if}
				</section>
				{/if}
				{#if currentRoom}
				<section>
				<p>{#if target?.kind !== 'room' || target.item.id !== currentRoom.id}<span>{currentRoom.name}</span> {/if}{@render owned('rooms', currentRoom)}</p>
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
	/* Keep the usable canvas clear of the ribbon, status bar and open details. */
	main {
		display: grid;
		grid-template:
			'ribbon ribbon' auto
			'canvas details' minmax(0, 1fr)
			'status details' auto
			/ minmax(0, 1fr) auto;
		gap: var(--space-3);
		max-width: none;
		height: calc(100dvh - var(--bar-h, 0px));
		padding: var(--space-3);
		overflow: hidden;
	}
	main > * {
		position: relative;
		min-width: 0;
	}
	.canvas {
		grid-area: canvas;
		min-height: 0;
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
	.building-actions {
		margin-left: auto;
	}
	.building-actions[open] {
		flex-basis: 100%;
	}
	.building-actions > .bar {
		margin-top: var(--space-2);
	}
	.floor-action {
		display: flex;
		align-items: center;
		gap: var(--space-2);
	}
	.floor-action summary {
		display: inline-grid;
		place-items: center;
		width: var(--control);
		height: var(--control);
		border: 1px solid var(--border-strong);
		border-radius: var(--radius-sm);
	}
	summary {
		cursor: pointer;
	}
	summary:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: -2px;
	}
	.template {
		display: inline-flex;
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
	/* Neither is what this page is for, the plan is: both wear the neutral face, not a form's accent. */
	:is(.template, .add-floor) button {
		background: var(--surface);
		border-color: var(--border-strong);
		color: var(--text);
	}
	:is(.template, .add-floor) button:hover:not(:disabled) {
		background: var(--surface-2);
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
	.tools label:has(:disabled) {
		color: var(--text);
		border-style: dashed;
	}
	.tools label:has(:disabled),
	.tools input[type='radio']:disabled {
		cursor: not-allowed;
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
	.ribbon .history {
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
	:is(.zoom, .history) > button:hover:not(:disabled) {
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
	/* A new building's first steps, in order. */
	.steps {
		margin: 0;
		padding: var(--space-3) var(--space-4) var(--space-3) calc(var(--space-4) + 1.5rem);
		border: 1px solid var(--border);
		border-radius: var(--radius);
		background: var(--surface);
	}
	/* Move's gestures as one line of key chips; the full instructions fold behind How to. */
	.keys {
		display: inline-flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-1) var(--space-2);
	}
	.keys kbd {
		padding: 0 var(--space-2);
		border: 1px solid var(--border-strong);
		border-radius: var(--radius-sm);
		background: var(--surface-2);
		color: var(--text);
		font: inherit;
		font-size: 0.85em;
	}
	.keys kbd:not(:first-child) {
		margin-left: var(--space-2);
	}
	.status:not(.how-to-open) .say.long {
		display: none;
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
		width: min(24rem, 34vw);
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
	.details h2 .kind {
		display: block;
		font-size: 0.75rem;
		font-weight: 550;
	}
	.details .fields > .end {
		align-self: end;
		justify-content: center;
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
		.status {
			max-height: 22dvh;
			overflow-y: auto;
		}
		/* The instructions fold behind "How to"; the controls beside them stay. */
		.status:not(.how-to-open) .say,
		.keys {
			display: none;
		}
	}
	.how-to:not(.always) {
		display: none;
	}
	@media (max-width: 720px), (max-height: 30rem) {
		.how-to:not(.always) {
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
			grid-template: 'ribbon' auto 'canvas' minmax(6rem, 1fr) 'status' auto 'details' auto / minmax(0, 1fr);
			overflow-y: auto;
		}
		.ribbon {
			max-height: min(11rem, 30dvh);
		}
		.details,
		.details.open {
			width: auto;
			max-height: 30dvh;
			margin-top: var(--space-2);
		}
	}
</style>
