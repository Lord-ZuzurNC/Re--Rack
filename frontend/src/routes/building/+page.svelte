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
	import { tick, untrack } from 'svelte';
	import { restoreFocus } from '#lib/focus';
	import { beforeNavigate, goto } from '$app/navigation';
	import { page } from '$app/state';
	import type { KonvaEventObject } from 'konva/lib/Node';
	import type Konva from 'konva';
	import { api, ApiError, type ContainerBlocker } from '#lib/api';
	import Back from '#lib/Back.svelte';
		import Icon from '#lib/Icon.svelte';
	import type { IconName } from '#lib/icons';
	import { GRID_SIZE_MM, snapAll, snapToGrid, type Point } from '#lib/geometry/grid';
	import { addPoint, closesLoop, isClosed, validatePlan } from '#lib/geometry/wall';
	import { closerThan, overlaps } from '#lib/geometry/overlap';
	import { dragCorner, insertCorner, midpoints, removeCorner, type Polygon } from '#lib/geometry/deformableQuad';
	import { distributePoints } from '#lib/geometry/lineDistribute';
	import { bbox, clampCorners, clampMove, clampPoint, extent, holdAround, type Box } from '#lib/geometry/containment';
	import { normalizeAngleDeg } from '#lib/geometry/orientation';
	import { clearance, drawFrame, editorKey, heldBy, inFrame, isRect, modifierOf, moveTo, offset, planKey, rackQuad, samePoints, sizeText, TOOL_KEYS, rectQuad, resized, roomBox, roomOrigin, spanQuad, stockDrop, stockIn, toRoom, type Frame, type InRoom, type RackSpace, type Room, type Shaped, type Socket, type StockArea } from '#lib/plan';
	import type PlanComponent from '#lib/Plan.svelte';
	import { MAX_SCALE, MIN_SCALE, SCALE } from '#lib/viewport';
	import type { Owned, Project } from '#lib/ownership';
	import Ownership from '#lib/Ownership.svelte';
	import Cables from '#lib/Cables.svelte';
	import { powerLinks, type Cable, type PowerItem } from '#lib/power';
	import { canWriteTemplates, type Me } from '#lib/roles';
	import { captureLayout, contentsText, TEMPLATE_NAME_MAX, type BuildingTemplate, type Rack, type Supply } from '#lib/templates';
	import { OBJ_PATHS, objectHref, rackColors, type ObjKind } from '#lib/scope';
	import { errorText, plural } from '#lib/text';
	import Callout from '#lib/Callout.svelte';
	import { ask, asking, notice, say } from '#lib/notice.svelte';
	import { editLabel, bodyOf, lifecycle, record, redo, restores, undo, type Body, type History, type Step } from '#lib/history';

	import { clampPolygon, clampPolygonPoint, clampShape, containsPoint, containsPolygon, wallOutline } from '#lib/geometry/polygon';
	import { type Attempt, fieldFeedback, numberIssue, occupants, cornerName, nextName, resizeWallSide, segmentLength, translateOrigin } from '#lib/building-editor';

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

	const routeId = $derived(Number(page.url.searchParams.get('id')));
	let restoredBuilding = $state<number | null>(null);
	const id = $derived(restoredBuilding ?? routeId);
	let deletedBuilding = $state('');

	let building = $state<Building | null>(null);
	let walls = $state<readonly Point[]>([]);
	let floors = $state<Floor[]>([]);
	let rooms = $state<Room[]>([]);
	let tables = $state<Shaped[]>([]);
	let stockAreas = $state<StockArea[]>([]);
	let rackSpaces = $state<RackSpace[]>([]);
	let sockets = $state<Socket[]>([]);
	let racks = $state<Rack[]>([]);
	let racksReady = $state(false);
	let projects = $state<Project[]>([]);
	let supplies = $state<Supply[]>([]); // for a template's 0U power-supplies
	let cables = $state<Cable[]>([]); // for the powered-rack line to its socket

	let mode = $state<Mode>('walls');
	let editorFrame: HTMLDivElement;
	let buildingActions = $state<HTMLDetailsElement>();
	let floorAction = $state<HTMLDetailsElement>();
	let floorMenu = $state<HTMLDetailsElement>();
	let buildingEpoch = 0;
	let roomId = $state<number | null>(null);
	let floorName = $state('');
	let socketCount = $state<number | undefined>(3);
	const validSocketCount = $derived(socketCount !== undefined && Number.isSafeInteger(socketCount) && socketCount > 0);
	let socketType = $state(SOCKET_TYPES[0]);
	let lineStart = $state<{ room: Room & { corners: Polygon }; at: Point } | null>(null); // where a socket line's press landed, in its room's frame
	let rectStart = $state<{ frame: Frame; at: Point } | null>(null); // where a room/table/stock-area drag's press landed, in its frame
	let cursor = $state<Point | null>(null); // the pointer on the plan, tracked while drawing walls, a socket line or a shape
	let keyboardDraw = false;
	const drawAnchor = $derived(mode === 'walls' ? walls.at(-1) : undefined);
	function positionCursor(e: SubmitEvent & { currentTarget: HTMLFormElement }) {
		e.preventDefault();
		const data = new FormData(e.currentTarget);
		const at = { x: Number(data.get('corner-x')), y: Number(data.get('corner-y')) };
		const text = data.get('length');
		const length = Number(text);
		const anchor = drawAnchor;
		if (anchor && text) {
			if (samePoints([anchor], [at])) {
				error = 'Enter X or Y away from the segment start to specify its direction.';
				return;
			}
			kbd = resizeWallSide([anchor, at], 0, length, false)[1];
		} else kbd = snapToGrid(at);
		cursor = kbd;
		plan?.showPoint(kbd);
	}
	let kbd = $state<Point | null>(null); // the keyboard's cursor on the plan, in a drawing tool: arrows move it, Enter presses there (onPlanKey)
	let measure = $state<{ at: Point; text: string } | null>(null); // the figures beside the shape being dragged
	let stopNote = ''; // what stopped the drag in progress short of the pointer, said on its drop
	let ghost = $state<readonly Point[] | null>(null);
	let obstacle = $state<{ outline: readonly Point[]; at: Point; text: string } | null>(null); // what refused the last drop, and its refusal (clash)
	let cornerPick = $state(0);
	let wallPick = $state(0);
	// Undo (SPEC §6): each saved change of a shape, as the body before and after (history.ts).
	const NO_HISTORY: History = { past: [], future: [] };
	let history = $state.raw(NO_HISTORY);
	let writing = $state(false);
	let undoControl = $state<HTMLButtonElement>();
	const bodies = new Map<string, Body>(); // "<path>/<id>" -> the shape as last saved
	let selectedRack = $state<number | null>(null);
	let selectedSocket = $state<number | null>(null);
	let selectedShape = $state<{ path: 'rooms' | 'tables' | 'stock-areas'; id: number } | null>(null);
	let error = $state('');
	let deleteIssue = $state<{ title: string; blockers: ContainerBlocker[] } | null>(null);
	let templateName = $state('');
	let savedTemplate = $state<BuildingTemplate>();
	let templateInput = $state<HTMLInputElement>();
	$effect(() => {
		if (!page.url.searchParams.has('saveTemplate') || !templateInput || !buildingActions) return;
		buildingActions.open = true;
		templateInput.focus();
	});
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
	// Bring the plan up under the app bar while keeping the ribbon reachable on close.
	let ribbon = $state<HTMLElement>();
	function closeSheet() {
		details = false;
		ribbon?.scrollIntoView({ block: 'start' });
	}
	$effect(() => {
		if (details && compact && editorFrame) {
			editorFrame.scrollIntoView({ block: 'start' });
		}
	});
	let howTo = $state(false);

	const floorId = $derived(Number(page.url.searchParams.get('floor')) || floors[0]?.id);
	const floorRooms = $derived(rooms.filter((r) => r.floor_id === floorId));
	// Rooms without corners have no origin, so their contents cannot be drawn yet.
	const placedRooms = $derived(
		floorRooms.filter((r): r is Room & { corners: Polygon } => r.corners !== null)
	);
	const sharedSockets = $derived(sockets.filter((s) => s.shared_socket && floorRooms.some((r) => r.id === s.room_id)));
	const inRoom = <T extends InRoom>(list: T[], r: Room) => list.filter((x) => x.room_id === r.id);
	const currentRoom = $derived(placedRooms.find((r) => r.id === roomId));
	const wallIssues = $derived(validatePlan(walls, true));
	const wallsClosed = $derived(isClosed(walls));
	const wallPoints = $derived(wallsClosed ? walls.slice(0, -1) : walls);
	const wallIndex = $derived(Math.min(wallPick, wallPoints.length - 1));
	function socketLinePoints(start: Point, end: Point) {
		if (!validSocketCount) return [];
		const points = snapAll(distributePoints(start, end, socketCount!));
		if (points.length > 1) {
			points[0] = start;
			points[points.length - 1] = end;
		}
		return points;
	}
	const socketGhosts = $derived(lineStart && cursor ? socketLinePoints(lineStart.at, lineEnd(lineStart.room, cursor)).map((p) => offset(p, roomOrigin(lineStart!.room.corners))) : []);
	// Where a click would put the next wall point: the first one when it closes the loop.
	const wallPreview = $derived(
		mode === 'walls' && cursor && walls.length && !wallsClosed ? (closesLoop(walls, cursor) ? walls[0] : kbd ?? snapToGrid(cursor)) : null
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
	const roomUnder = (raw: Point) => placedRooms.find((r) => containsPoint(r.corners, raw));
	const outline = $derived(wallOutline(walls));
	const buildingRooms = $derived(rooms.filter((room) => floors.some((f) => f.id === room.floor_id)));
	const belongs = (item: object) => floors.some((f) => f.id === floorOf(item));
	const wallRoomIssue = $derived.by(() => {
		if (!wallsDirty || wallIssues.length || !outline) return '';
		const room = buildingRooms.find((r) => r.corners && !containsPolygon(outline, r.corners));
		return room ? 'Room ' + room.name + ' crosses a wall.' : '';
	});
	let fieldDirty = $state(false);
	let dirtyTags = $state<string[]>([]);
	const unsaved = $derived(wallsDirty || fieldDirty || !!dirtyTags.length || !!floorName.trim() || !!templateName.trim() ||
		!!lineStart || !!rectStart || !!measure || writing || placing);
	let leaving = false;
	beforeNavigate((navigation) => {
		if (leaving || !unsaved) return;
		if (navigation.to?.route.id === '/building' && [routeId, id].some((value) => navigation.to?.url.searchParams.get('id') === String(value))) return;
		if (navigation.willUnload || !navigation.to) return;
		navigation.cancel();
		const destination = navigation.to.url;
		if (asking.q) return;
		void ask('Leave the building editor?', 'Unsaved changes will be discarded.', 'Leave').then(async (yes) => {
			if (!yes) return;
			leaving = true;
			try { await goto(destination); }
			finally { leaving = false; }
		});
	});
	function guardUnload(e: BeforeUnloadEvent) {
		if (!unsaved) return;
		e.preventDefault();
		e.returnValue = true;
	}
	const rack = $derived(rackSpaces.find((r) => r.id === selectedRack));
	const socket = $derived(sockets.find((s) => s.id === selectedSocket));
	const occupied = $derived(occupants(racks));
	const rackIn = $derived(rack && occupied.get(rack.id));
	const rackNames = $derived(new Map(rackSpaces.map(space => [
		space.id, racksReady ? occupied.get(space.id)?.name ?? 'Free' : 'Unknown'
	] as const)));
	const shape = $derived(selectedShape &&
		({ rooms, tables, 'stock-areas': stockAreas })[selectedShape.path].find((x) => x.id === selectedShape!.id));
	// Selecting a shape opens the details, and deselecting folds them.
	function select(s: { rack?: number; socket?: number; shape?: typeof selectedShape } = {}) {
		[selectedRack, selectedSocket, selectedShape, cornerPick] = [s.rack ?? null, s.socket ?? null, s.shape ?? null, 0];
		clearFeedback();
		fieldDirty = false;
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
		{ label: 'Rack-spaces', kind: 'rack-space', items: rackSpaces.filter((r) => roomName(r.room_id)).map((r) => ({ id: r.id, name: `${r.name} · ${rackNames.get(r.id)} (${roomName(r.room_id)})` })) },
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

	const picked = $derived(target && (rack || socket || shape) ? `${target.kind}:${target.item.id}` : '');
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
		clearFeedback();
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
			task('Racks', () => all<Rack>('racks'), (value) => { racks = value; racksReady = true; }),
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
		bodies.clear();
		for (const path of [...SHAPE_PATHS, 'floors']) {
			for (const item of listOf(path)) bodies.set(path + '/' + item.id, bodyOf(item));
		}
	}

	// Another building's page is this same component with another ?id= (a floor switch keeps
	// the id, so it does not rerun this): drop the previous building's walls, selection, tool
	// and any draw or drag in progress, then load the new one. Only id is tracked.
	$effect(() => {
		const requested = routeId;
		untrack(() => {
			if (restoredBuilding === requested) {
				restoredBuilding = null;
				return;
			}
			restoredBuilding = null;
			deletedBuilding = '';
			fieldDirty = false;
			dirtyTags = [];
			[building, walls, floors, rooms, tables, stockAreas, rackSpaces, sockets] = [null, [], [], [], [], [], [], []];
			[roomId, selectedRack, selectedSocket, selectedShape, details, mode] = [null, null, null, null, false, 'walls'];
			[lineStart, rectStart, cursor, dragStart, bodyDrag, floorName, templateName, landed] = [null, null, null, null, false, '', '', ''];
			[kbd, measure, ghost, obstacle, history, stopNote] = [null, null, null, null, NO_HISTORY, ''];
			[wallPick, draggedShape] = [0, null];
			buildingEpoch++;
			bodies.clear();
			restoredIds.clear();
			creationTokens.clear();
			templateWriter = false;
			racksReady = false;
			racks = [];
			savedTemplate = undefined;
			clearFeedback();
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

	const restoredIds = new Map<string, number>();
	const creationTokens = new Map<string, string>();
	const replayId = (path: string, id: number) => restoredIds.get(path + "/" + id) ?? id;
	const SHAPE_PATHS = ['rooms', 'tables', 'stock-areas', 'rack-spaces', 'power-sockets'];
	const listOf = (path: string): Entity[] => (({ rooms, tables, 'stock-areas': stockAreas, 'rack-spaces': rackSpaces, 'power-sockets': sockets, floors }) as Record<string, Entity[]>)[path];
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
		const field = applyingField;
		if (!field) clearFeedback();
		void writeShape(path, item, bodyOf(item), (after) => {
			if (before) history = record(history, { path, id: item.id, before, after, label: editLabel(before, after) });
			if (note) say(note);
		}).then(() => {
			if (field && field === pendingField) finishField(field);
		});
	}
	const create = async <T,>(path: string, body: object, log = true) => {
		const epoch = buildingEpoch;
		const response = await api<{ item: T; undo_token: string }>('POST', path + '?editor_history=create', body);
		const made = response.item;
		if (epoch === buildingEpoch) {
			const item = made as Entity;
			creationTokens.set(path + '/' + item.id, response.undo_token);
			bodies.set(path + '/' + item.id, bodyOf(item));
			if (log) history = record(history, lifecycle(path, 'create', 'add ' + item.name, [item]));
		}
		return made;
	};

	function replayBody(body: Body): Body {
		const next = { ...body };
		if (typeof next.building_id === 'number') next.building_id = replayId('buildings', next.building_id);
		if (typeof next.floor_id === 'number') next.floor_id = replayId('floors', next.floor_id);
		if (typeof next.room_id === 'number') next.room_id = replayId('rooms', next.room_id);
		if (typeof next.parent_id === 'number') next.parent_id = replayId(next.parent_type + 's', next.parent_id);
		return next;
	}
	function restoreId(path: string, id: number, replacement: number) {
		const old = replayId(path, id);
		for (const [key, value] of restoredIds) {
			if (key.startsWith(path + '/') && value === old) restoredIds.set(key, replacement);
		}
		restoredIds.set(path + '/' + old, replacement);
	}
	function showDeletedBuilding(name: string) {
		deletedBuilding = name;
		building = null;
		walls = [];
		select();
	}

	function replayLifecycle(step: Step, way: 'undo' | 'redo', next: History) {
		void withEditorLock(async () => {
			if (step.refusal) throw new Error(step.refusal);
			const epoch = buildingEpoch;
			const entries = step.entries!;
			const ids = entries.map((entry) => replayId(step.path, entry.id));
			const socketLine = step.path === 'power-sockets' && entries.length > 1;
			const restoring = restores(step, way);
			if (restoring) {
				const payload = entries.map((entry) => replayBody(entry.body));
				const made = socketLine
					? await api<Entity[]>('POST', 'power-sockets/batch', { sockets: payload })
					: [await create<Entity>(step.path, payload[0], false)];
				if (epoch !== buildingEpoch) return;
				for (const [i, item] of made.entries()) restoreId(step.path, entries[i].id, item.id);
				if (step.path === 'buildings') {
					restoredBuilding = made[0].id;
					deletedBuilding = '';
					await goto('?id=' + made[0].id, { replaceState: true, reset: false });
				}
			} else if (socketLine) {
				await api('POST', 'power-sockets/batch', { remove: ids });
			} else {
				const key = step.path + '/' + ids[0];
				const token = creationTokens.get(key);
				await api('DELETE', key + '?editor_history=protect', undefined, token ? { 'X-Editor-Undo': token } : undefined);
				creationTokens.delete(key);
			}
			if (epoch !== buildingEpoch) return;
			history = next;
			if (step.path === 'building-templates') savedTemplate = undefined;
			select();
			if (step.path === 'buildings' && !restoring) {
				showDeletedBuilding(String(entries[0].body.name));
			} else {
				if (step.path === 'floors' && !restoring && ids.includes(floorId!)) {
					await goto('?id=' + id, { reset: false });
				}
				await load();
			}
			say((way === 'undo' ? 'Undid: ' : 'Redid: ') + step.label + '.');
		});
	}
	function travel(way: 'undo' | 'redo') {
		if (writing || placing || dragStart || measure || lineStart || rectStart) return;
		fieldDirty = false;
		clearFeedback();
		const { step, history: next } = (way === 'undo' ? undo : redo)(history);
		if (!step) return;
		const completed = () => {
			history = next;
			say((way === 'undo' ? 'Undid: ' : 'Redid: ') + step.label + '.');
		};
		if (step.operation === 'draft') {
			walls = (way === 'undo' ? step.before.walls : step.after.walls) as Point[];
			completed();
			return;
		}
		if (step.entries) return replayLifecycle(step, way, next);
		if (step.operation === 'tags') {
			void withEditorLock(async () => {
				const epoch = buildingEpoch;
				const key = step.path + '/' + replayId(step.path, step.id);
				const live = await api<Entity>('GET', key);
				await api('PUT', key, { ...live, ...(way === 'undo' ? step.before : step.after) });
				if (epoch !== buildingEpoch) return;
				completed();
				await load();
			});
			return;
		}
		if (step.path === 'buildings') {
			void withEditorLock(async () => {
				const to = way === 'undo' ? step.before : step.after;
				if (step.operation === 'origin') {
					const from = (way === 'undo' ? step.after : step.before).point as Point;
					const source = way === 'undo' ? step.after : step.before;
					if (!(await shiftOrigin(from, to.point as Point, source.draft as Point[] | undefined))) return;
				} else if (!(await persistWalls(to.walls as Point[]))) return;
				completed();
			});
			return;
		}
		const item = listOf(step.path)?.find((x) => x.id === replayId(step.path, step.id));
		if (!item) return void (error = 'That object is no longer available.');
		const to = replayBody(way === 'undo' ? step.before : step.after);
		if (step.path === 'floors') {
			void writeShape(step.path, item, to, completed);
			return;
		}
		const proposed = { ...item, ...to };
		const point = typeof to.x === 'number' && typeof to.y === 'number' ? { x: to.x, y: to.y } : null;
		const corners = Array.isArray(to.corners) ? to.corners as Polygon : null;
		const quad = point && step.path === 'rack-spaces' ? rackQuad({ ...point, orientation: to.orientation as number }) : corners;
		const old = bodyOf(item);
		// Renaming must also work on older shapes that no longer meet today's geometry rules.
		if (JSON.stringify({ ...old, name: to.name }) !== JSON.stringify(to)) {
			const points = corners ?? (point ? [point] : []);
			const previous = (old.corners as Polygon | null) ?? (typeof old.x === 'number' && typeof old.y === 'number' ? [{ x: old.x, y: old.y }] : []);
			const boundary = outlineOf(proposed);
			if (!samePoints(previous, points) && boundary && !containsPolygon(boundary, quad ?? points)) {
				return void (error = 'That position is now outside its container.');
			}
			if (corners && step.path === 'rooms' && leavesContents(item.id, corners, old.corners as Polygon | null)) {
				return void (error = 'That change would leave contents outside the room.');
			}
			const hit = quad ? clash(whereOf(proposed), quad, step.path.slice(0, -1), item, floorOf(proposed)) : '';
			if (hit) return void (error = hit);
		}
		void writeShape(step.path, item, to, () => {
			completed();
			cornerPick = 0;
		});
	}
	function editWalls(next: readonly Point[]) {
		if (!applyingField) clearFeedback();
		if (writing) return;
		history = record(history, { path: 'buildings', id, operation: 'draft', label: 'edit wall draft', before: { walls }, after: { walls: next } });
		walls = next;
	}
	const command = travel;

	async function persistWalls(points: readonly Point[]) {
		const epoch = buildingEpoch;
		const saved = await api<Building>('PUT', 'buildings/' + id, { ...building, walls: points.length ? points : null, tags: undefined });
		if (epoch !== buildingEpoch) return false;
		building = saved;
		walls = saved.walls ?? [];
		return true;
	}

	const saveWalls = () => withEditorLock(async () => {
		const before = building?.walls ?? [];
		if (!(await persistWalls(walls))) return;
		const past = history.past.filter((step) => step.operation !== 'draft');
		history = record({ past, future: [] }, { path: 'buildings', id, label: 'save walls', before: { walls: before }, after: { walls } });
		say('Walls saved.');
	});

	async function shiftOrigin(from: Point, to: Point, reference?: readonly Point[]) {
		const epoch = buildingEpoch;
		const draft = wallsDirty ? walls : undefined;
		const result = await api<{ walls: Point[] | null; rooms: Room[]; stock_areas: StockArea[] }>('POST', 'buildings/' + id + '/origin', {
			walls: building?.walls, draft: reference ?? draft, from, to
		});
		if (epoch !== buildingEpoch) return false;
		walls = draft ? draft.map((point) => translateOrigin(point, from, to)) : result.walls ?? [];
		if (building) building.walls = result.walls;
		for (const [path, items] of [['rooms', result.rooms], ['stock-areas', result.stock_areas]] as const) {
			for (const item of items) {
				const local = listOf(path).find(({ id }) => id === item.id);
				if (local) {
					Object.assign(local, { corners: item.corners });
					bodies.set(path + '/' + item.id, bodyOf(local));
				}
			}
		}
		const centre = plan?.centre();
		if (centre) plan?.showPoint(translateOrigin(centre, from, to), false);
		if (kbd) kbd = translateOrigin(kbd, from, to);
		cursor = null;
		return true;
	}
	const setOrigin = () => withEditorLock(async () => {
		const point = wallPoints[wallIndex];
		if (!point || (!point.x && !point.y)) return;
		const draft = wallsDirty ? walls : undefined;
		const zero = { x: 0, y: 0 };
		if (!(await shiftOrigin(point, zero))) return;
		history = record(history, { path: 'buildings', id, operation: 'origin', label: 'set building origin',
			before: { point, draft }, after: { point: zero, draft: draft ? walls : undefined } });
		say('Origin set at this corner.');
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
			mode = 'room';
		});
	};

	const selectFloor = (f: number) => {
		closeMenus();
		return goto(`?id=${id}&floor=${f}`, { reset: false });
	};

	// Deletes a container, then `after` drops it from the page.
	async function remove(path: string, kind: string, item: Entity, after: () => void) {
		if (path === 'rack-spaces' && !racksReady) {
			clearFeedback();
			error = 'Rack occupancy is unavailable. Load racks before deleting a rack-space.';
			return;
		}
		if (path === 'rack-spaces' && occupied.has(item.id)) {
			pick('rack-space:' + item.id);
			await tick();
			document.getElementById('occupied-rack')?.focus();
			return;
		}
		const title = kind + ' ' + item.name;
		const epoch = buildingEpoch;
		let removed = false;
		const consequences = path === 'power-sockets' && cables.some((c) => c.provider_kind === 'power-socket' && c.provider_id === item.id)
			? 'Cannot be undone. Cables plugged in are removed.'
			: 'You can undo this deletion in this editor session unless it removes related requests or alerts.';
		if (writing || placing || !(await ask('Delete ' + title + '?', consequences, 'Delete', 'danger')) ||
			writing || placing || epoch !== buildingEpoch) return;
		deleteIssue = null;
		writing = true;
		await run(async () => {
			let deleted: { item: Entity; effects: { cables: boolean; related: boolean } };
			try {
				deleted = await api('DELETE', path + '/' + item.id + '?editor_history=report');
			} catch (err) {
				if (epoch !== buildingEpoch) return;
				if (!(err instanceof ApiError) || !err.details?.blockers?.length) throw err;
				deleteIssue = { title, blockers: err.details.blockers };
				return;
			}
			if (epoch !== buildingEpoch) return;
			after();
			const { effects } = deleted;
			const refusal = effects.cables ? 'Cannot undo this deletion because it removed connected cables.'
				: effects.related ? 'Cannot undo this deletion because it removed related requests or alerts.' : undefined;
			history = record(history, lifecycle(path, 'delete', 'delete ' + item.name, [deleted.item], refusal));
			if (effects.cables) cables = cables.filter((c) => c.provider_kind !== 'power-socket' || c.provider_id !== item.id);
			bodies.delete(path + '/' + item.id);
			say(item.name + ' deleted.');
			removed = true;
		});
		writing = false;
		if (removed) {
			await tick();
			restoreFocus(null, undoControl ?? null);
		}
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
	function previewClash(item: object, corners: Polygon) {
		const kind = 'floor_id' in item ? 'room' : 'parent_type' in item ? 'stock-area' : 'table';
		clash(whereOf(item), corners, kind, item);
	}
	const blocked = $derived(obstacle && (measure || error === obstacle.text) ? obstacle : null);

	// A drag says where it stands (SPEC §6, Feedback): the size or place of what is dragged,
	// under it on the plan, and what stopped it short of the pointer, if anything.
	const roomOf = (item: object) => {
		const w = whereOf(item);
		return w === 'floor' ? undefined : rooms.find((r) => r.id === w);
	};
	const localOutline = (corners: Polygon) => corners.map((p) => toRoom(p, roomOrigin(corners)));
	const outlineOf = (item: object) => {
		const corners = roomOf(item)?.corners;
		return corners ? localOutline(corners) : outline;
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

	function closeMenus(except?: EventTarget | null) {
		for (const menu of document.querySelectorAll<HTMLDetailsElement>('.ribbon details[open]')) {
			if (!(except instanceof Node && menu.contains(except))) menu.open = false;
		}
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
			const saved = await create<BuildingTemplate>('building-templates', { name: templateName.trim(), layout });
			if (epoch !== buildingEpoch) return;
			templateName = '';
			closeDisclosure(buildingActions);
			savedTemplate = saved;
		});
	};

	// The hints name the gesture of the device at hand: a finger taps, a mouse clicks.
	const touch = matchMedia('(pointer: coarse)').matches;
	const orientationQuery = matchMedia('(orientation: landscape)');
	let landscape = $state(orientationQuery.matches);
	const compactQuery = matchMedia('(max-width: 720px), (max-height: 30rem)');
	let compact = $state(compactQuery.matches);
	$effect(() => {
		const update = (e: MediaQueryListEvent) => { compact = e.matches; };
		const rotateViewport = (e: MediaQueryListEvent) => { landscape = e.matches; };
		compactQuery.addEventListener('change', update);
		orientationQuery.addEventListener('change', rotateViewport);
		return () => {
			compactQuery.removeEventListener('change', update);
			orientationQuery.removeEventListener('change', rotateViewport);
		};
	});
	const [click, Click] = touch ? ['tap', 'Tap'] : ['click', 'Click'];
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
			// A closed loop ends drawing: Remove last point reopens it.
			if (!wallsClosed) editWalls(closesLoop(walls, raw) ? [...walls, walls[0]] : addPoint(walls, walls.length ? raw : { x: 0, y: 0 }));
			return;
		}
		if (mode === 'edit') return void select();
		if (mode === 'sockets' || drawsAnywhere) return; // pressed, dragged and released: onLineDown/Up, onRectDown/Up
		// The room clicked in, not the one picked in the room panel. A table is drawn by
		// onRectDown/Up: a click lands here only when no pan swallowed it, so outside a room
		// it says where to press.
		const room = roomUnder(raw);
		if (!room) return void (error = floorRooms.length ? `${Click} inside a room.` : 'Add a room first.');
		if (mode !== 'rack-space') return;
		roomId = room.id;
		const room_id = room.id;
		// A rack-space is a fixed footprint (RACK_FOOTPRINT), placed by its centre: snapped
		// to the grid of its room frame and kept inside the room.
		const at = clampPoint(snapToGrid(toRoom(raw, roomOrigin(room.corners))), roomBox(room.corners));
		if (!containsPolygon(localOutline(room.corners), rackQuad({ ...at, orientation: 0 }))) return void (error = 'Keep the rack-space inside ' + room.name + '.');
		const hit = clash(room_id, rackQuad({ ...at, orientation: 0 }), mode);
		if (hit) return void (error = hit);
		place(async (epoch) => {
			const r = await create<RackSpace>('rack-spaces', { name: nextName('RS', rackSpaces.filter(belongs)), room_id, ...at, orientation: 0 });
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
		const room = roomUnder(raw);
		const frame = drawFrame(mode, room ? [room] : [], raw, bbox(walls));
		// A table pressed outside a room pans the plan, the click then says where to press (onStageClick).
		if (!frame) return;
		if (frame.room) roomId = frame.room.id;
		else if (!floorId) return void (error = 'Add a floor first.');
		const boundary = frame.room ? localOutline(frame.room.corners) : outline;
		rectStart = { frame, at: clampPolygonPoint(boundary, inFrame(frame, raw)) };
		error = '';
		cursor = raw;
	}
	function onRectUp(e: KonvaEventObject<MouseEvent>) {
		const raw = pointer(e);
		if (raw) rectUp(raw);
		else rectStart = null;
	}
	function rectCorners(start: NonNullable<typeof rectStart>, raw: Point) {
		const drawn = spanQuad(start.at, inFrame(start.frame, raw));
		if (!drawn) return clampMove(rectQuad(start.at, ...DEFAULT_SIZE[mode]), start.frame.box);
		const boundary = start.frame.room ? localOutline(start.frame.room.corners) : outline;
		return clampPolygon(boundary, rectQuad(start.at, 0, 0), drawn);
	}
	function rectUp(raw: Point) {
		const start = rectStart;
		rectStart = null;
		if (!start) return;
		const { room } = start.frame;
		const corners = rectCorners(start, raw);
		if (!bbox(corners)) return void (error = 'Draw the whole shape inside ' + (room?.name ?? 'the walls') + '.');
		const boundary = room ? localOutline(room.corners) : outline;
		if (boundary && !containsPolygon(boundary, corners)) return void (error = 'Draw the whole shape inside ' + (room?.name ?? 'the walls') + '.');
		const hit = clash(room ? room.id : 'floor', corners, mode);
		if (hit) return void (error = hit);
		const floor_id = floorId;
		const tool = mode;
		place(async (epoch) => {
			if (tool === 'room') {
				const r = await create<Room>('rooms', { name: nextName('Room', buildingRooms), floor_id, corners });
				if (epoch !== buildingEpoch) return;
				rooms.push(r);
				if (floorId === floor_id) pick(`room:${r.id}`);
				say(`Added ${r.name}.`);
			} else if (tool === 'table') {
				const t = await create<Shaped>('tables', { name: nextName('Table', tables.filter(belongs)), room_id: room!.id, corners });
				if (epoch !== buildingEpoch) return;
				tables.push(t);
				if (floorId === floor_id) pick(`table:${t.id}`);
				say(`Added table ${t.name}.`);
			} else {
				const parent = room ? { parent_type: 'room', parent_id: room.id } : { parent_type: 'floor', parent_id: floor_id };
				const s = await create<StockArea>('stock-areas', { name: nextName('Stock', stockAreas.filter(belongs)), ...parent, corners });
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
	const lineEnd = (room: Room & { corners: Polygon }, raw: Point) =>
		clampPolygonPoint(localOutline(room.corners), snapToGrid(toRoom(raw, roomOrigin(room.corners))));
	function onLineDown(e: KonvaEventObject<MouseEvent>) {
		const raw = pointer(e);
		if (e.evt.button === 0 && raw) lineDown(raw);
	}
	function lineDown(raw: Point) {
		if (mode !== 'sockets' || !validSocketCount) return;
		const room = roomUnder(raw);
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
		if (!validSocketCount) return;
		const end = lineEnd(start.room, raw);
		if (socketCount! > 1 && end.x === start.at.x && end.y === start.at.y) {
			return void (error = `Drag to draw the line: ${socketCount} sockets need some length.`);
		}
		const line = socketLinePoints(start.at, end);
		if (!containsPolygon(localOutline(start.room.corners), line)) return void (error = 'Keep the socket line inside ' + start.room.name + '.');
		const { id: room_id, name, floor_id } = start.room;
		const type = socketType;
		place(async (epoch) => {
			const named: { name: string }[] = sockets.filter(belongs);
			const payload = line.map((p) => {
				const name = nextName('PS', named);
				named.push({ name });
				return { name, room_id, type, ...p };
			});
			const made = await api<Socket[]>('POST', 'power-sockets/batch', { sockets: payload });
			if (epoch !== buildingEpoch) return;
			for (const socket of made) bodies.set('power-sockets/' + socket.id, bodyOf(socket));
			sockets.push(...made);
			if (floorId === floor_id) pick('power-socket:' + made.at(-1)!.id);
			history = record(history, lifecycle('power-sockets', 'create', 'add ' + plural(made.length, 'socket'), made));
			say('Added ' + plural(made.length, 'socket') + ' in ' + name + '.');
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
	function held(item: object, from: Polygon, to: Polygon): Polygon {
		if (!('floor_id' in item)) return to;
		const { id } = item as Room;
		const bounded = holdAround(from, to, extent(shapesIn(id).flatMap((shape) => shape.quad)), true);
		return clampShape(from, bounded, (shape) => !leavesContents(id, shape, from));
	}
	function onCornerMove(item: { corners: Polygon | null }, i: number, e: KonvaEventObject<DragEvent>) {
		draggedShape = item;
		dragStart ??= item.corners!.map((p) => ({ ...p }));
		const wanted = snapAll(dragCorner(dragStart, i, e.target.position(), modifierOf(e.evt)));
		const clamped = clampPolygon(outlineOf(item), dragStart, clampCorners(wanted, boxOf(item)));
		item.corners = held(item, dragStart, clamped);
		stopNote = stopped(item, wanted, clamped, item.corners);
		measuring(item, item.corners, wanted, sizeText(item.corners));
		previewClash(item, item.corners);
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
		const clamped = clampPolygon(outlineOf(item), from, clampCorners(wanted, boxOf(item)));
		item.corners = held(item, from, clamped);
		stopNote = stopped(item, wanted, clamped, item.corners);
		measuring(item, item.corners, wanted, sizeText(item.corners));
		previewClash(item, item.corners);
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
		const boundary = outlineOf(shape);
		const outside = boundary && !containsPolygon(boundary, shape.corners);
		const contentsOutside = path === 'rooms' && leavesContents(shape.id, shape.corners, start);
		const hit = outside ? keptIn(shape) : contentsOutside ? 'Its contents would be left outside. Move them first.'
			: clash(whereOf(shape), shape.corners, path.slice(0, -1), shape); // 'tables' -> 'table'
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
		const corners = roomOf(item)?.corners;
		const boundary = 'parent_type' in item && corners ? outline?.map((p) => toRoom(p, roomOrigin(corners))) ?? null : outlineOf(item);
		item.corners = clampPolygon(boundary, dragStart, clampMove(wanted, dragBoxOf(item)));
		// A stock-area's body is kept in the building, whatever room it started in (dragBoxOf).
		stopNote = samePoints(wanted, item.corners) ? '' : 'parent_type' in item ? 'Kept inside the walls.' : keptIn(item);
		measuring(item, item.corners, wanted, sizeText(item.corners));
		previewClash(item, item.corners);
		e.target.position({ x: 0, y: 0 });
	}

	// A rack-space or power-socket snaps to the grid of its room frame and stays in its room,
	// while dragged and where it lands.
	function onPointMove(r: InRoom, e: KonvaEventObject<DragEvent>) {
		const wanted = snapToGrid(e.target.position());
		const bounded = clampPoint(wanted, boxOf(r));
		const original = r as RackSpace | Socket;
		const from = { x: original.x ?? bounded.x, y: original.y ?? bounded.y };
		const boundary = outlineOf(r);
		const orientation = 'orientation' in r ? (r as RackSpace).orientation : null;
		const before = orientation === null ? [from] : rackQuad({ ...from, orientation });
		const after = orientation === null ? [bounded] : rackQuad({ ...bounded, orientation });
		const kept = clampPolygon(boundary, before, after);
		const p = kept === after ? bounded : offset(from, toRoom(kept[0], before[0]));
		stopNote = samePoints([wanted], [p]) ? '' : keptIn(r);
		if (orientation !== null) {
			const corners = rackQuad({ ...p, orientation });
			measuring(r, corners, rackQuad({ ...wanted, orientation }), `${Math.round(p.x)}, ${Math.round(p.y)} mm · ${roomOf(r)?.name ?? 'Room'}`);
			clash(r.room_id, corners, 'rack-space', r);
		} else measuring(r, [p], [wanted], `${Math.round(p.x)}, ${Math.round(p.y)} mm`);
		e.target.position(p);
	}
	function onRackEnd(r: RackSpace, e: KonvaEventObject<DragEvent>) {
		const note = dropNote();
		const p = e.target.position();
		const quad = rackQuad({ ...p, orientation: r.orientation });
		const boundary = outlineOf(r);
		const hit = boundary && !containsPolygon(boundary, quad) ? 'Keep the rack-space inside its room.' : clash(r.room_id, quad, 'rack-space', r);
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
		const p = e.target.position();
		const boundary = outlineOf(s);
		if (boundary && !containsPolygon(boundary, [p])) {
			e.target.position({ x: s.x!, y: s.y! });
			return void (error = 'Keep the socket inside its room.');
		}
		e.target.position(p);
		s.x = p.x;
		s.y = p.y;
		save('power-sockets', s, note);
	}

	const rotate = (by: number) => rack && placeRack(rack, { x: rack.x, y: rack.y }, rack.orientation + by, false);
	// A rack-space at a typed or rotated place: snapped, kept in its room, refused if it clashes.
	function placeRack(r: RackSpace, at: { x: number | null; y: number | null }, angle: number, moving = true) {
		if (writing || placing || dragStart || measure) return;
		if (!applyingField) clearFeedback();
		const orientation = normalizeAngleDeg(angle);
		const point = at.x !== null && at.y !== null ? { x: at.x, y: at.y } : null;
		const wanted = point && moving ? snapToGrid(point) : point;
		const p = wanted && moving ? clampPoint(wanted, boxOf(r)) : wanted;
		const quad = p && rackQuad({ ...p, orientation });
		const boundary = outlineOf(r);
		const hit = quad && boundary && !containsPolygon(boundary, quad) ? 'Keep the rack-space inside its room.' : quad ? clash(r.room_id, quad, 'rack-space', r) : '';
		if (hit) return void (error = hit);
		if (p) [r.x, r.y] = [p.x, p.y];
		r.orientation = orientation;
		save('rack-spaces', r, p && wanted && !samePoints([wanted], [p]) ? keptIn(r) : '');
	}
	function placeSocket(s: Socket, at: Point) {
		if (writing || placing || dragStart || measure) return;
		const wanted = snapToGrid(at);
		const p = clampPoint(wanted, boxOf(s));
		const boundary = outlineOf(s);
		if (boundary && !containsPolygon(boundary, [p])) return void (error = 'Keep the socket inside its room.');
		[s.x, s.y] = [p.x, p.y];
		save('power-sockets', s, samePoints([wanted], [p]) ? '' : keptIn(s));
	}
	// A room, table or stock-area moved or resized by typing: snapped, kept in its box, a
	// room held around what it holds, refused if it clashes (as a drag, onCornerEnd).
	function reshape(t: Target, to: Polygon, moved: boolean, from?: Polygon) {
		if (writing || placing || dragStart || measure) return;
		const s = t.item as Entity & { corners: Polygon };
		const wanted = snapAll(to);
		const start = from ?? s.corners;
		const kept = clampPolygon(outlineOf(s), start, moved ? clampMove(wanted, boxOf(s)) : clampCorners(wanted, boxOf(s)));
		const next = held(s, from ?? s.corners, kept);
		const note = stopped(s, wanted, kept, next);
		const before = s.corners;
		if (samePoints(before, next)) {
			if (!samePoints(before, wanted)) error = keptIn(s);
			return false;
		}
		s.corners = next;
		return commitShape(t.path, s, before, note);
	}
	const cornerSubmit = (save: (at: Point) => void) => (e: SubmitEvent & { currentTarget: HTMLFormElement }) => {
		e.preventDefault();
		const data = new FormData(e.currentTarget);
		const x = data.get('corner-x');
		const y = data.get('corner-y');
		applyField('corner', { 'corner-x': String(x), 'corner-y': String(y) }, () => {
			if (x && y && Number.isFinite(Number(x)) && Number.isFinite(Number(y))) save({ x: Number(x), y: Number(y) });
			else error = 'Enter both coordinates.';
		});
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
		const points = [
			...shapesIn(id).map((s) => s.quad),
			...sockets.filter((s) => s.room_id === id && s.x !== null && s.y !== null).map((s) => [{ x: s.x!, y: s.y! }])
		];
		if (points.some((shape) => !containsPolygon(localOutline(next), shape) &&
			(!previous || containsPolygon(localOutline(previous), shape)))) return true;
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
		const issues = next.length > 1 ? validatePlan(next, true) : [];
		if (issues.length) return void (error = 'Two consecutive wall corners cannot share the same position.');
		editWalls(next);
		wallPick = pick;
	}
	function editWallCorner(at: Point, index = wallIndex) {
		changeWallPoints(wallPoints.map((p, i) => i === index ? at : p), index);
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
	// Keep the attempted text through optimistic updates and server rollbacks.
	let pendingField = $state.raw<Attempt>();
	let applyingField: Attempt | undefined;
	let savedField = $state('');
	const refusedField = $derived(pendingField?.key ?? '');
	const shown = (key: string, value: number | string | null) => pendingField?.values[key] ?? value;
	function clearFeedback() {
		if (untrack(() => pendingField)) fieldDirty = false;
		pendingField = undefined;
		savedField = error = '';
		if (!untrack(() => notice.undo)) notice.text = '';
		obstacle = null;
	}
	function finishField(field: Attempt) {
		const result = fieldFeedback(field, error);
		pendingField = result.pending;
		savedField = result.saved;
		fieldDirty = result.dirty;
	}
	function applyField(key: string, values: Attempt['values'], apply: () => void) {
		clearFeedback();
		fieldDirty = false;
		const field = { key, values };
		pendingField = applyingField = field;
		try {
			if (writing || placing || dragStart || measure) error = 'Finish the current edit first.';
			else apply();
		} finally {
			applyingField = undefined;
		}
		if (error || !writing) finishField(field);
	}
	const typed = (fn: (n: number) => void) => (e: Event & { currentTarget: HTMLInputElement }) => {
		const input = e.currentTarget;
		const key = input.dataset.field!;
		const n = input.valueAsNumber;
		applyField(key, { [key]: input.value }, () => {
			error = numberIssue(n, input.min);
			if (!error) fn(n);
		});
	};
	const invalid = (key: string) => refusedField === key && !!error;
	const description = (key: string) => invalid(key) ? 'refusal-' + key : undefined;

	// Tool letters and F are active on the focused plan. Other editor shortcuts
	// also work from the ribbon and details, outside fields and dialogs.
	function resetDraw() {
		clearFeedback();
		fieldDirty = false;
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
		if (e.key === 'Escape' && !asking.q) {
			const menu = document.querySelector<HTMLDetailsElement>('.ribbon details[open]');
			if (menu) {
				e.preventDefault();
				closeMenus();
				menu.querySelector('summary')?.focus();
				return;
			}
		}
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
		const stepSize = e.ctrlKey || e.altKey ? 1000 : GRID_SIZE_MM;
		const d = typeof pan === 'object' ? { x: Math.sign(pan.x) * stepSize, y: Math.sign(pan.y) * stepSize } : null;
		if (d ? e.shiftKey || e.metaKey : e.key !== 'Enter' || e.ctrlKey || e.altKey || e.metaKey) return false;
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
				if (!rectStart) {
					if (mode === 'walls' && walls.length && !wallsClosed && !closesLoop(walls, at) && !samePoints([walls.at(-1)!], [at])) {
						editWalls([...walls, at]);
					} else clickAt(at);
				}
			}
			keyboardDraw = Boolean(lineStart || rectStart);
		}
		return true;
	}
	// What the plan shows beside a drawing in progress: its length or size.
	const drawn = $derived.by(() => {
		if (!preview) return null;
		if (socketGhosts.length) return { at: socketGhosts.at(-1)!, text: plural(socketGhosts.length, 'socket') + (socketGhosts.length > 1 ? ' · ' + Math.round(segmentLength(preview[0], preview[1]) / (socketGhosts.length - 1)) + ' mm apart' : ''), ghost: undefined };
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
		if (mode !== 'edit' || !shape || !target) return null;
		const corners = (target.item as Shaped).corners;
		const point = corners?.[Math.min(cornerPick, corners.length - 1)];
		const room = roomOf(target.item)?.corners;
		return point ? offset(point, room ? roomOrigin(room) : { x: 0, y: 0 }) : null;
	});
</script>

<!-- A socket line or a shape released off the plan (over a panel, outside the window) is dropped. -->
<svelte:window onpointerdowncapture={(e) => closeMenus(e.target)} onclickcapture={(e) => closeMenus(e.target)} onpointerup={() => { if (!keyboardDraw) lineStart = rectStart = null; }} onpointercancel={cancelDrag} onkeydown={onWindowKey} onbeforeunload={guardUnload} />

<svelte:head><title>{building?.name ?? 'Building'} - Re::Rack</title></svelte:head>

<main>
	{#each buildingLoads as { label, task } (label)}<Load {task} {label} />{/each}
	{#snippet del(path: string, kind: string, item: Entity, after: () => void)}
		{#if admin}<button type="button" class="danger small" onclick={() => remove(path, kind, item, after)}>Delete {kind}</button>{/if}
	{/snippet}
	{#snippet feedback(key: string)}
		{#if invalid(key)}
			<span class="field-error" role="alert" id={'refusal-' + key}>{error}</span>
		{:else if savedField === key}
			<span class="hint" role="status">{mode === 'walls' ? 'Draft updated' : '✓ Saved'}</span>
		{/if}
	{/snippet}
	{#snippet cornerCoordinates(p: Point)}
		<label>Corner X (mm) <input name="corner-x" type="number" step="any" required value={shown('corner-x', p.x)} oninput={() => (fieldDirty = true)}
			aria-invalid={invalid('corner')} aria-describedby={description('corner')} /></label>
		<label>Corner Y (mm) <input name="corner-y" type="number" step="any" required value={shown('corner-y', p.y)} oninput={() => (fieldDirty = true)}
			aria-invalid={invalid('corner')} aria-describedby={description('corner')} /></label>
		<button class="end" type="submit" disabled={writing || placing}>Move corner</button>
		{@render feedback('corner')}
	{/snippet}
	{#snippet owned(path: string, item: unknown)}
		<Ownership editName={(item as Entity).name} {path} item={item as Owned} {projects} run={withEditorLock} reload={load} onDirty={(dirty) => {
			const key = path + '/' + (item as Owned).id;
			if (dirty && !dirtyTags.includes(key)) dirtyTags = [...dirtyTags, key];
			else if (!dirty && dirtyTags.includes(key)) dirtyTags = dirtyTags.filter((entry) => entry !== key);
		}} onSaved={(before, after) => {
			history = record(history, { path, id: after.id, operation: 'tags', label: 'edit tags on ' + (item as Entity).name,
				before: { tags: before.tags }, after: { tags: after.tags } });
		}} />
	{/snippet}

	{#snippet floorNavigation()}
		<nav aria-label="Floors" class="floors">
				<span class="tabs">
				{#each floors as f (f.id)}
					<button aria-current={f.id === floorId ? 'page' : undefined} onclick={() => selectFloor(f.id)}>
						{f.name}
					</button>
				{/each}
				</span>
				{#if building}<details class="floor-action" bind:this={floorAction}>
					<summary aria-label="Add floor" title="Add floor"><Icon name="plus" size={16} /></summary>
					<form onsubmit={addFloor} class="add-floor">
						<input required placeholder="New floor" aria-label="New floor" bind:value={floorName} />
						<button disabled={writing || placing}>Add floor</button>
					</form>
				</details>{/if}
				{#each floors.filter((f) => f.id === floorId) as f (f.id)}
					<details class="floor-action" bind:this={floorMenu}>
						<summary aria-label={'Actions for ' + f.name}>Floor actions</summary>
						<form class="add-floor" onsubmit={(e) => {
							e.preventDefault();
							const name = String(new FormData(e.currentTarget).get('name') ?? '').trim();
							if (name && name !== f.name) rename({ path: 'floors', kind: 'floor', item: f }, name);
							closeDisclosure(floorMenu);
						}}>
							<input required name="name" aria-label="Floor name" value={f.name} />
							<button disabled={writing || placing}>Rename</button>
							{@render del('floors', 'floor', f, () => {
								floors = without(floors, f);
								if (floors.length) selectFloor(floors[0].id);
								else goto('?id=' + id, { reset: false });
							})}
						</form>
					</details>
				{/each}
			</nav>
	{/snippet}

	<header class="ribbon card" bind:this={ribbon}>
		<!-- Two bands: the building (name, tags, template) over the toolbar (floors and zoom,
		     then the tools on their own row), each a group of controls of one height. -->
		<div class="bar title">
			<Back />
			<h1>{building?.name ?? (deletedBuilding || 'Building')}</h1>
			{#if unsaved}<span class="badge accent" role="status">Unsaved</span>{/if}
			{#if pickable.some((g) => g.items.length) || (mode === 'walls' && walls.length)}
				<button type="button" class="small" aria-expanded={details} aria-controls="details" onclick={() => (details = !details)}>Details</button>
			{/if}
			{#if building}
				<details class="building-actions" bind:this={buildingActions}>
					<summary aria-label="Building actions" title="Building actions">{compact ? 'Actions' : 'Building actions'}</summary>
					<div class="bar">
						<section>{@render owned('buildings', building)}</section>
						{#if templateWriter}
							<form onsubmit={saveTemplate} aria-label="Save as template" class="template">
								<label>Template name <input required maxlength={TEMPLATE_NAME_MAX} bind:this={templateInput} bind:value={templateName} /></label>
								<button disabled={writing || placing}><Icon name="template" size={16} /> Save as template</button>
							</form>
						{/if}
						<section>{@render del('buildings', 'building', building, () => showDeletedBuilding(building!.name))}</section>
					</div>
				</details>
			{/if}
		</div>
		{#if savedTemplate}
			<p class="landed" role="status">
				<span>Template <a href="/templates/#template-{savedTemplate.id}">{savedTemplate.name}</a> saved.</span>
				<button type="button" class="small" onclick={() => savedTemplate = undefined}>Dismiss</button>
			</p>
		{/if}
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
			{#if compact}
				<details class="floor-picker">
					<summary>Floors</summary>
					{@render floorNavigation()}
				</details>
			{:else}
				{@render floorNavigation()}
			{/if}
			<div class="tabs history" role="group" aria-label="History for this page session">
				<button bind:this={undoControl} title={(history.past.at(-1)?.label ? 'Undo: ' + history.past.at(-1)?.label : 'Undo') + ' (this page session)'} aria-label={'Undo' + (history.past.at(-1)?.label ? ': ' + history.past.at(-1)?.label : '')} aria-keyshortcuts="Control+Z" disabled={writing || placing || !history.past.length} onclick={() => command('undo')}>Undo</button>
				<button title={(history.future.at(-1)?.label ? 'Redo: ' + history.future.at(-1)?.label : 'Redo') + ' (this page session)'} aria-label={'Redo' + (history.future.at(-1)?.label ? ': ' + history.future.at(-1)?.label : '')} aria-keyshortcuts="Control+Shift+Z" disabled={writing || placing || !history.future.length} onclick={() => command('redo')}>Redo</button>
			</div>
			<!-- Ctrl+wheel zooms too, around the pointer; these around the plan's middle. -->
			<div class="tabs zoom" role="group" aria-label="Zoom">
				<button aria-label="Zoom out" title="Zoom out" disabled={zoom <= minZoom} onclick={() => plan?.zoomTo(zoom / ZOOM_STEP)}><Icon name="minus" size={16} /></button>
				<button class="tabular" title="Reset zoom to 100%" aria-label="Zoom {pct}, reset to 100%" onclick={() => plan?.zoomTo(SCALE)}>{pct}</button>
				<button aria-label="Zoom in" title="Zoom in" disabled={zoom >= MAX_SCALE} onclick={() => plan?.zoomTo(zoom * ZOOM_STEP)}><Icon name="plus" size={16} /></button>
				<button title="Fit the whole plan in the window (F)" aria-keyshortcuts="F" onclick={() => plan?.fit()}>Fit</button>
			</div>
			</div>
			<div class="bar tools-row">
			<fieldset class="tools" aria-describedby={building && !floors.length ? 'first-steps' : undefined}>
				<legend>Tool</legend>
				{#each Object.entries(MODES) as [m, label] (m)}
					{@const off = !!deletedBuilding || (!floors.length && m !== 'walls')}
					<label title="{label} ({TOOL_KEY[m as Mode]}){off ? ': add a floor first' : ''}"><input type="radio" name="tool" bind:group={mode} value={m} disabled={off} aria-keyshortcuts={TOOL_KEY[m as Mode]} onchange={resetDraw} /><Icon name={TOOL_ICONS[m as Mode]} size={24} /><span class="name">{label}</span></label>
				{/each}
			</fieldset>
			<button type="button" class="small how-to" aria-expanded={howTo} onclick={() => (howTo = !howTo)}>How to</button>
			</div>
			<div class="bar options">
			{#if mode === 'walls'}
				<div class="tabs" role="group" aria-label="Wall draft">
					<button onclick={() => editWalls(walls.slice(0, -1))} disabled={writing || !walls.length}>Remove last point</button>
					<button onclick={() => editWalls([])} disabled={writing || !walls.length}>Clear</button>
				</div>
				<button class="primary" onclick={saveWalls} aria-describedby={wallRoomIssue ? 'wall-room-issue' : undefined} disabled={writing || !wallsDirty || !!wallRoomIssue || (walls.length > 0 && wallIssues.length > 0)}>Save walls</button>
			{:else if mode === 'sockets'}
				<label>Sockets <input type="number" min="1" step="1" bind:value={socketCount}
					aria-invalid={!validSocketCount} aria-describedby={validSocketCount ? undefined : 'socket-count-error'} />
					{#if !validSocketCount}<span class="field-error" id="socket-count-error">Enter at least one socket.</span>{/if}
				</label>
				<label>Type <select bind:value={socketType}>
					{#each SOCKET_TYPES as t (t)}<option>{t}</option>{/each}
				</select></label>
			{/if}
			{#if mode !== 'edit'}
				<details class="draw-position">
					<summary>Position</summary>
					<form aria-label="Drawing cursor position" onsubmit={positionCursor}>
						<label>X (mm) <input name="corner-x" type="number" required value={kbd?.x ?? 0} /></label>
						<label>Y (mm) <input name="corner-y" type="number" required value={kbd?.y ?? 0} /></label>
						{#if drawAnchor}<label>Length (mm) <input name="length" type="number" min="100" step="any" /></label>{/if}
						<button>Move cursor</button>
					</form>
				</details>
			{/if}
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
			inset={{ x: 40, y: 40 }}
			fitOn={building ? `${building.id}:${floorId ?? ''}:${compact ? landscape : ''}` : null}
			keepVisible={details && mode === 'edit' ? selectedPoint : null}
			{walls}
			{floorId}
			rooms={floorRooms}
			{tables}
			{stockAreas}
			{rackSpaces}
			{sockets}
			{rackNames}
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
				clearFeedback();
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
			{socketGhosts}
			onwallcorner={mode === 'walls' && !writing && !placing ? (index, at) => {
				editWallCorner(snapToGrid(at), index);
				details = true;
			} : undefined}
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

		{#snippet byKeys()}On the focused plan, arrow keys move a cursor and Enter presses there; Shift+arrows pan.{/snippet}
		<div class="status" class:how-to-open={howTo}>
			{#if notice.text && !notice.undo}<p class="hintbar" role="status">{notice.text}</p>{/if}
			{#if howTo}
				<div class="hintbar">
					<strong>Keys</strong>
					<span>Focus the plan. {Object.entries(MODES).map(([m, label]) => TOOL_KEY[m as Mode] + ' ' + label).join(' · ')}.
					F fits, +/− zoom, 0 resets zoom. Escape cancels or deselects. Delete removes a selection.
					Ctrl/⌘+Z undoes, Ctrl/⌘+Shift+Z redoes.</span>
				</div>
			{/if}
			{#if pickable.some(group => group.kind === 'rack-space' && group.items.length)}
				<span class="legend hint">Thick edge = front · Colour = rack project · Free = empty</span>
			{/if}
			{#if deletedBuilding}<p class="hintbar" role="status">{deletedBuilding} was deleted. Use Undo to restore this building.</p>{/if}
			{#if floorId && !floorRooms.length}
				<p class="hintbar">{mode === 'room' ? 'Next: draw a room. ' : ''}No rooms on {floors.find((floor) => floor.id === floorId)?.name}. Draw one with Add room (R).</p>
			{/if}
			{#if wallRoomIssue}
				<p class="warn" id="wall-room-issue" role="status">{wallRoomIssue}</p>
			{/if}
			{#if sharedSockets.length}
				<p class="warn" data-shared-sockets>
					Shared sockets: {sharedSockets.map((s) => s.name).join(', ')}. More than one cable each. Nothing is blocked.
				</p>
			{/if}

			{#if building && !floors.length}
				<ol class="steps" id="first-steps" data-first-steps>
					<li>{building.walls?.length ? 'Walls saved.' : 'Draw the walls, then Save walls.'}</li>
					<li>Add a floor: open Add floor (+) in the bar above and enter its name.</li>
					<li>Add its rooms, then what goes in them. The other tools open with the first floor.</li>
				</ol>
			{/if}
			{#if mode === 'walls' && (howTo || (walls.length && wallIssues.length))}
				<p class="hintbar">
					<span class="say">
					{#if building?.walls?.length && !wallsDirty}
						Walls saved. Drag or type a corner to edit.
					{:else if wallsClosed}
						Loop closed. Save the walls, or remove the last point to keep drawing.
					{:else if walls.length >= 3}
						{Click} to add grid points; {click} the ringed first point to close the loop.
					{:else}
						{Click} to add grid points.
					{/if}
					{#if !touch}{@render byKeys()}{/if}
					</span>
					{#if walls.length && wallIssues.length}<span>{wallIssues.join(', ')}</span>{/if}
				</p>
			{:else if mode === 'edit'}
				{#if howTo}
					<div class="hintbar">
						<ul class="say">
							<li>{Click} a shape to open Details. Drag its body to move it or a handle to reshape it.</li>
							{#if touch}<li>Drag empty space to pan. Pinch to zoom.</li>
							{:else}<li>Ctrl+drag keeps the ratio. Shift+drag moves a side.</li>
							<li>Arrows nudge 100 mm. Ctrl or Alt with arrows nudges 1 m. Shift+arrows pans.</li>{/if}
						</ul>
					</div>
				{/if}
			{:else if howTo}
				<p class="hintbar">
					<span class="say">
					{#if mode === 'room'}Press at one corner of the room, drag to the opposite corner and release. A {click} places a 3 × 2 m room.{/if}
					{#if mode === 'table'}Inside a room, press at one corner of the table, drag to the opposite corner and release. A {click} places a 1.6 × 0.8 m table.{/if}
					{#if mode === 'stock-area'}Press at one corner of the stock area, inside a room to put it in that room or outside every room to put it on the floor, drag to the opposite corner and release. A {click} places a 2 × 1 m one.{/if}
					{#if mode === 'rack-space'}{Click} inside a room to place it there.{/if}
					{#if !touch}{@render byKeys()}{/if}
					</span>
					{#if mode === 'sockets'}
						<span class="say">{lineStart ? `Release at the end of the line, in ${lineStart.room.name}.` : 'Press inside a room at the start of the line, drag to its end and release.'}</span>
					{/if}
				</p>
			{/if}

		</div>

	</div>
	<div class="sr-only" aria-live="polite" aria-atomic="true">{details && target ? `Selected ${target.kind} ${target.item.name}.` : ''}</div>
	<div class="sr-only" aria-live="polite" aria-atomic="true" data-kbd>{kbd ? `Cursor at ${kbd.x}, ${kbd.y} mm${roomUnder(kbd) ? `, in ${roomUnder(kbd)!.name}` : ''}. ${drawn?.text ?? ''}` : ''}</div>
	{#if pickable.some((g) => g.items.length) || (mode === 'walls' && walls.length)}
		<aside class="details card" class:open={details} aria-label="Details">
			{#if compact && details}
				<div class="bar sheet-controls">
					<button title={'Undo: ' + (history.past.at(-1)?.label ?? 'No changes')} disabled={writing || placing || !history.past.length} onclick={() => command('undo')}>Undo</button>
					<button title={'Redo: ' + (history.future.at(-1)?.label ?? 'No changes')} disabled={writing || placing || !history.future.length} onclick={() => command('redo')}>Redo</button>
					<button onclick={() => plan?.fit()}>Fit</button>
					<button onclick={closeSheet}>Close</button>
				</div>
			{/if}
			<div class="bar">
				<!-- One heading, the name; its kind a line above it. -->
				<h2>
					{#if mode === 'walls' && walls.length}
						Walls
					{:else if target && picked}
						<span class="kind">{target.kind}</span>
						<span class:mono={target.kind === 'rack-space'}>{target.item.name}</span>
					{:else}
						Nothing selected{#if currentRoom} <span class="hint">in {currentRoom.name}</span>{/if}
					{/if}
				</h2>
				{#if !compact}<button type="button" class="small" onclick={() => details = false}>Hide details</button>{/if}
			</div>
			<div id="details" class="body" hidden={!details} oninputcapture={() => { savedField = ''; }}>
				{#if mode === 'walls' && wallPoints.length}
					{@const p = wallPoints[wallIndex]}
					<section>
						<form class="fields" aria-label="Wall corners" onsubmit={cornerSubmit(editWallCorner)}>
							<label class="wide">Wall corner
								<select value={wallIndex} onchange={(e) => { clearFeedback(); fieldDirty = false; wallPick = Number(e.currentTarget.value); }}>
									{#each wallPoints as point, i (i)}<option value={i}>{cornerName(point, wallPoints, i)}</option>{/each}
								</select>
							</label>
							{#key wallIndex}{@render cornerCoordinates(p)}{/key}
							<button type="button" class="end" disabled={writing} onclick={() => addWallCorner(wallIndex)}>Add corner after</button>
							<button type="button" class="end" disabled={writing || wallPoints.length <= (wallsClosed ? 3 : 2)}
								onclick={() => changeWallPoints(wallPoints.filter((_, i) => i !== wallIndex), wallIndex)}>Remove corner</button>
						</form>
						<div class="origin">
							<strong>Building origin</strong>
							<p>Shifts coordinates on every floor so this corner becomes (0, 0). The layout stays in place.</p>
							<button type="button" class="wide" disabled={writing || placing || (!p.x && !p.y)} onclick={setOrigin}>Set origin at this corner</button>
						</div>
						<div class="fields">
							{#each walls.slice(0, -1) as from, i (i)}
								<label class="wide">Side {i + 1} length (mm)
									<input type="number" min="100" step="any" class="tabular" value={shown('wall-' + i, Number(segmentLength(from, walls[i + 1]).toFixed(2)))} oninput={() => (fieldDirty = true)}
										data-field={'wall-' + i} aria-invalid={invalid('wall-' + i)} aria-describedby={description('wall-' + i)}
										onchange={typed((n) => changeWallPoints(resizeWallSide(wallPoints, i, n, wallsClosed), (i + 1) % wallPoints.length))} />
									{@render feedback('wall-' + i)}
								</label>
							{/each}
						</div>
					</section>
				{:else if pickable.some((g) => g.items.length)}
				<section>
				<form class="fields" novalidate onsubmit={(e) => e.preventDefault()} aria-label="Selected shape"
					oninput={(e) => { if (e.target instanceof HTMLInputElement) fieldDirty = true; }}>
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
					{#if target && picked}
						{@const t = target}
						{#key picked}
							<label class="wide">Name
								<input value={shown('name', t.item.name)} required data-name aria-invalid={invalid('name')} aria-describedby={description('name')} onchange={(e) => {
									const name = e.currentTarget.value;
									applyField('name', { name }, () => {
										if (!name.trim()) error = 'Enter a name.';
										else rename(t, name);
									});
								}} />
								{@render feedback('name')}
							</label>
							{#if rack}
								{@const r = rack}
								<label>X (mm) <input type="number" step="100" value={shown('x', r.x)} data-x data-field="x" aria-invalid={invalid('x')} aria-describedby={description('x')}
									onchange={typed((n) => placeRack(r, { x: n, y: r.y }, r.orientation))} />{@render feedback('x')}</label>
								<label>Y (mm) <input type="number" step="100" value={shown('y', r.y)} data-y data-field="y" aria-invalid={invalid('y')} aria-describedby={description('y')}
									onchange={typed((n) => placeRack(r, { x: r.x, y: n }, r.orientation))} />{@render feedback('y')}</label>
								<label>Angle (&deg;) <input type="number" step="1" value={shown('angle', r.orientation)} data-angle data-field="angle" aria-invalid={invalid('angle')} aria-describedby={description('angle')}
									onchange={typed((n) => placeRack(r, r, n, false))} />{@render feedback('angle')}</label>
				<div class="wide row">
					<button type="button" onclick={() => rotate(-15)}>Rotate -15&deg;</button>
					<button type="button" onclick={() => rotate(15)}>Rotate +15&deg;</button>
					<button type="button" onclick={() => rotate(90)}>Rotate +90&deg;</button>
				</div>
							{:else if socket}
								{@const ps = socket}
								<label>X (mm) <input type="number" step="100" value={shown('x', ps.x)} data-x data-field="x" aria-invalid={invalid('x')} aria-describedby={description('x')}
									onchange={typed((n) => placeSocket(ps, { x: n, y: ps.y ?? 0 }))} />{@render feedback('x')}</label>
								<label>Y (mm) <input type="number" step="100" value={shown('y', ps.y)} data-y data-field="y" aria-invalid={invalid('y')} aria-describedby={description('y')}
									onchange={typed((n) => placeSocket(ps, { x: ps.x ?? 0, y: n }))} />{@render feedback('y')}</label>
							{:else}
								{@const c = (t.item as Entity & { corners: Polygon | null }).corners}
								{#if c}
									{@const b = extent(c)}
									<label>X (mm) <input type="number" step="100" value={shown('x', b.minX)} data-x data-field="x" aria-invalid={invalid('x')} aria-describedby={description('x')}
										onchange={typed((n) => reshape(t, moveTo(c, { x: n, y: b.minY }), true))} />{@render feedback('x')}</label>
									<label>Y (mm) <input type="number" step="100" value={shown('y', b.minY)} data-y data-field="y" aria-invalid={invalid('y')} aria-describedby={description('y')}
										onchange={typed((n) => reshape(t, moveTo(c, { x: b.minX, y: n }), true))} />{@render feedback('y')}</label>
									{#if isRect(c)}
										<label>Width (mm) <input type="number" step="100" min="100" value={shown('width', b.maxX - b.minX)} data-w data-field="width" aria-invalid={invalid('width')} aria-describedby={description('width')}
											onchange={typed((n) => n > 0 && reshape(t, resized(c, n, b.maxY - b.minY), false))} />{@render feedback('width')}</label>
										<label>Depth (mm) <input type="number" step="100" min="100" value={shown('depth', b.maxY - b.minY)} data-d data-field="depth" aria-invalid={invalid('depth')} aria-describedby={description('depth')}
											onchange={typed((n) => n > 0 && reshape(t, resized(c, b.maxX - b.minX, n), false))} />{@render feedback('depth')}</label>
									{:else}
										<p class="hint tabular" data-dims>{b.maxX - b.minX} &times; {b.maxY - b.minY} mm overall.</p>
									{/if}
								{/if}
							{/if}
						{/key}
						<p class="hint wide">Coordinates relative to {roomOf(t.item)?.name ?? 'the building origin'}.</p>
					{/if}
				</form>
				</section>
				{#if target && picked && (target.item as Shaped).corners?.length}
					{@const t = target}
					{@const c = (t.item as Entity & { corners: Polygon }).corners}
					{@const i = Math.min(cornerPick, c.length - 1)}
					<section>
						<form class="fields" aria-label="Shape corners" onsubmit={cornerSubmit((at) => editCorner(t, i, at))}>
							<label class="wide">Corner
								<select class="tabular" value={i} onchange={(e) => { clearFeedback(); fieldDirty = false; cornerPick = Number(e.currentTarget.value); }} data-corner>
									{#each c as p, j (j)}<option value={j}>{cornerName(p, c, j)}</option>{/each}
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
				<label>Type <select value={socket.type} onchange={(e) => {
					if (!socket || writing || placing) return;
					socket.type = e.currentTarget.value;
					save('power-sockets', socket);
				}}>
					{#each SOCKET_TYPES as type (type)}<option>{type}</option>{/each}
				</select></label>
				</section>
				{/if}
				{#if rack}
				<section>
				<p>{@render owned('rack-spaces', rack)}</p>
				{#if !racksReady}
					<p class="hint">Rack occupancy unavailable.</p>
				{:else if rackIn}
					<p>{rack.name} holds <a id="occupied-rack" class="mono" href="/rack/?id={rackIn.id}">{rackIn.name}</a>. Move it first to delete this rack-space.</p>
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
				{#if target && picked && mode !== 'walls' && (!rack || (racksReady && !rackIn))}
					{@const t = target}
					<section>{@render del(t.path, t.kind, t.item, () => dropTarget(t))}</section>
				{/if}
			</div>
		</aside>
	{/if}

	{#if !refusedField}<Callout bind:text={error} />{/if}
</main>

<style>
	main > :global(p.callout) {
		top: auto;
		bottom: var(--space-3);
	}
	@media (orientation: portrait) and (max-width: 720px) {
		main:has(.details.open) > :global(p.callout) {
			bottom: calc(min(45dvh, 26rem) + var(--space-2));
		}
	}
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
			/ minmax(0, 1fr) min(24rem, 34vw);
		gap: var(--space-3);
		max-width: none;
		height: calc(100dvh - var(--bar-h, 0px));
		padding: var(--space-3);
		overflow: hidden;
	}
	main:not(:has(.details.open)) {
		grid-template-columns: minmax(0, 1fr) 0;
		column-gap: 0;
	}
	.details:not(.open) {
		display: none;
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
		box-shadow: var(--shadow);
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
		z-index: 3;
		overflow: visible;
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
	.ribbon :global(a.back) {
		min-width: 24px;
		min-height: 24px;
	}
	.ribbon h1 {
		margin: 0;
		font-size: 1.15rem;
	}
	.ribbon :is(input:not([type='checkbox'], [type='radio']), form button) {
		height: var(--control);
	}
	.building-actions {
		margin-left: auto;
	}
	.building-actions > .bar,
	.draw-position > form,
	.floor-action > form {
		position: absolute;
		z-index: 13;
		max-height: 42dvh;
		max-width: 100%;
		overflow: auto;
		background: var(--surface);
		border: 1px solid var(--border-strong);
		border-radius: var(--radius);
		padding: var(--space-2);
		box-shadow: var(--shadow);
	}
	.building-actions > .bar {
		right: 0;
	}
	.floor-action > form {
		left: var(--space-2);
		flex-wrap: wrap;
	}
	.draw-position > form {
		left: var(--space-2);
	}
	.options {
		height: max(44px, var(--control));
		flex-wrap: nowrap;
	}
	.options .tabs { flex-wrap: nowrap; }
	.options > label {
		display: flex;
		flex-direction: row;
		align-items: center;
		gap: var(--space-1);
	}
	.options > label select {
		max-width: 12rem;
	}
	.options .field-error {
		background: var(--surface);
	}
	.origin {
		margin-block: var(--space-3);
		padding-block: var(--space-3);
		border-block: 1px solid var(--border);
	}
	.origin p { margin-block: var(--space-2); }
	.building-actions > .bar {
		margin-top: var(--space-2);
	}
	.ribbon summary {
		display: inline-flex;
		align-items: center;
		justify-content: center;
		gap: var(--space-1);
		min-height: max(24px, var(--control));
		padding-inline: var(--space-2);
		background: var(--surface);
		border: 1px solid var(--border-strong);
		border-radius: var(--radius-sm);
		box-shadow: var(--shadow-sm);
		white-space: nowrap;
	}
	.ribbon summary::after {
		content: '';
		width: 0.4rem;
		height: 0.4rem;
		border-right: 2px solid currentColor;
		border-bottom: 2px solid currentColor;
		transform: rotate(45deg);
	}
	.ribbon details[open] > summary::after { transform: rotate(225deg); }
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
		position: absolute;
		inset: 0 auto auto 0;
		max-height: 45%;
		overflow: auto;
		pointer-events: none;
		display: flex;
		flex-direction: column;
		gap: var(--space-2);
		max-width: 60rem;
	}
	.status > * {
		pointer-events: auto;
	}
	.legend {
		align-self: start;
		background: var(--surface);
		padding: var(--space-1) var(--space-2);
		border-radius: var(--radius);
		pointer-events: none;
	}
	.status > p {
		margin: 0;
		box-shadow: var(--shadow);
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

	/* Folded, the panel is its title bar alone. */
	.details {
		grid-area: details;
		align-self: start;
		display: flex;
		flex-direction: column;
		max-height: 100%;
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

	.hintbar ul {
		flex-basis: 100%;
		margin: 0;
		padding-inline-start: var(--space-5);
	}
	.tools {
		display: flex;
		flex-wrap: wrap;
		max-width: 100%;
	}
	.tools label:has(:disabled) {
		color: var(--muted);
		border-color: var(--border-strong);
		background: transparent;
	}
	.title h1 {
		flex: 1;
		overflow-wrap: anywhere;
	}
	.building-actions > .bar {
		display: grid;
	}
	.building-actions section + :is(section, form),
	.building-actions form + section {
		border-top: 1px solid var(--border);
		padding-top: var(--space-2);
	}
	.draw-position form {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-2);
		align-items: end;
	}
	.draw-position input,
	.toolbar input[type='number'] {
		width: 6rem;
	}
	.status:not(.how-to-open) .say {
		display: none;
	}

	@media (max-width: 720px), (max-height: 30rem) {
		main {
			display: flex;
			flex-direction: column;
			height: auto;
			min-height: calc(100dvh - var(--bar-h, 0px));
			overflow: visible;
			gap: var(--space-1);
			padding: var(--space-1);
		}
		main > .ribbon {
			position: relative;
			margin: 0;
			max-height: none;
			overflow: visible;
		}
		.ribbon > *,
		.toolbar {
			padding: var(--space-1);
		}
		.toolbar {
			gap: var(--space-1);
		}
		.bar {
			gap: var(--space-1);
		}
		.ribbon .history {
			margin-left: 0;
			order: -1;
		}
		.floor-picker {
			position: static;
			order: 1;
		}
		.floor-picker .floors {
			position: absolute;
			z-index: 13;
			background: var(--surface);
			border: 1px solid var(--border-strong);
			border-radius: var(--radius);
			padding: var(--space-2);
			box-shadow: var(--shadow);
		}
		.floor-picker .floors {
			left: var(--space-1);
			width: min(21rem, calc(100% - 2 * var(--space-1)));
		}
		.building-actions > .bar {
			right: var(--space-1);
			width: min(21rem, calc(100% - 2 * var(--space-1)));
		}
		.building-actions form {
			flex-wrap: wrap;
		}
		.building-actions form label {
			flex-wrap: wrap;
		}
		.floor-picker .floors {
			max-height: 50dvh;
			overflow: auto;
		}
		.floor-action[open] {
			flex-basis: 100%;
		}
		.floor-action > form {
			position: static;
			display: flex;
			width: 100%;
			max-height: none;
		}
		.tools-row, .options {
			flex-wrap: nowrap;
			overflow-x: auto;
			scrollbar-width: thin;
		}
		.tools-row > *, .options > * {
			flex: none;
		}
		.tools-row .tools {
			flex-wrap: nowrap;
			max-width: none;
		}
		.options {
			height: 56px;
		}
		/* Landscape phones: an idle options row would take a seventh of the height. */
		@media (max-height: 30rem) {
			.options:not(:has(*)) { display: none; }
		}
		.options .tabs {
			padding: 0;
		}
		.options > label select {
			max-width: 8rem;
		}
		.draw-position > form {
			position: fixed;
			top: calc(var(--bar-h, 0px) + var(--space-2));
			left: var(--space-2);
			right: var(--space-2);
			max-height: 65dvh;
		}
		.ribbon .tabs > button {
			padding-inline: var(--space-1);
		}
		.title h1 {
			min-width: 0;
			overflow: hidden;
			text-overflow: ellipsis;
			white-space: nowrap;
		}
		.details .sheet-controls {
			flex: none;
		}
		.sheet-controls button {
			padding-inline: var(--space-2);
		}
		.floors .tabs {
			flex-wrap: wrap;
		}
		.tools {
			gap: 0;
			padding: 0;
		}
		.tools .name {
			position: absolute;
			width: 1px;
			height: 1px;
			overflow: hidden;
			clip-path: inset(50%);
		}
		.tools label {
			min-height: 24px;
			min-width: 24px;
			padding: var(--space-1);
		}
		.canvas {
			flex: none;
			height: 55dvh;
		}
		.details {
			width: 100%;
			max-height: none;
		}
		.ribbon, .canvas {
			scroll-margin-top: var(--bar-h, 3.25rem);
		}
		:global(main:has(.details.open)) {
			padding-bottom: min(45dvh, 26rem);
		}
		.details.open {
			position: fixed;
			z-index: 14;
			inset: auto 0 0;
			width: 100%;
			max-height: min(45dvh, 26rem);
		}
		.details .body {
			overscroll-behavior: contain;
		}
		.status:empty {
			display: none;
		}
	}
	@media (min-width: 721px) and (max-height: 30rem) {
		.ribbon {
			display: grid;
			grid-template-columns: minmax(0, 1fr) auto;
			gap: var(--space-1);
		}
		.ribbon .title {
			grid-column: 1;
			grid-row: 1;
		}
		.toolbar {
			display: contents;
		}
		.toolbar > .bar:first-child {
			grid-column: 2;
			grid-row: 1;
			padding-inline-end: var(--space-1);
		}
		.toolbar > .tools-row,
		.toolbar > .options,
		.ribbon > .landed,
		.ribbon > .delete-issue {
			grid-column: 1 / -1;
		}
		.toolbar > .tools-row,
		.toolbar > .options {
			padding-inline: var(--space-1);
			min-width: 0;
		}
	}
	@media (orientation: landscape) and (max-height: 30rem), (orientation: landscape) and (max-width: 720px) {
		.details.open {
			inset: var(--bar-h, 0px) 0 0 auto;
			width: min(22rem, 48vw);
			max-height: none;
		}
		main:has(.details.open) > :global(p.callout) {
			right: min(22rem, 48vw);
			max-width: calc(52vw - var(--space-4));
		}
		main:has(.details.open) {
			padding-bottom: var(--space-1);
		}
		main:has(.details.open) .canvas {
			width: calc(100% - min(22rem, 48vw));
			height: calc(100dvh - var(--bar-h, 0px));
		}
	}
	@media (pointer: coarse) {
		.ribbon :is(button, summary, select, input:not([type='radio']), .tools label, :global(a.back)),
		.details :is(button, select, input) {
			min-width: 44px;
			min-height: 44px;
		}
		.details :global(a) {
			display: inline-flex;
			align-items: center;
			min-width: 44px;
			min-height: 44px;
		}
		.tools label {
			padding-inline: var(--space-1);
		}
	}
</style>
