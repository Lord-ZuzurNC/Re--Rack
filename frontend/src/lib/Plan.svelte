<script lang="ts">
	// One floor's plan (SPEC §6): walls, rooms and what sits in them, drawn by the building
	// editor (editable, with its handlers) and by global-visual (read-only, with `lit` and a
	// rack-space hover). Every coordinate is in millimetres; whatever sits in a room is drawn
	// in a Group placed at the room's origin, so it moves with the room.
	import { untrack } from 'svelte';
	import { Stage, Layer, Line, Circle, Group, Rect, Shape, Text, type KonvaDragTransformEvent } from 'svelte-konva';
	import type { Stage as KonvaStage } from 'konva/lib/Stage';
	import type { KonvaEventObject, Node } from 'konva/lib/Node';
	import { GRID_SIZE_MM, snapToGrid, type Point } from '#lib/geometry/grid';
	import { spaceLabel } from '#lib/floor-plan';
	import { MIN_SCALE, SCALE, clampScale, floorPoints, fitView, gridPoints, isPan, pinch, scrollBy, viewOf, zoomAt } from '#lib/viewport';
	import { flat, offset, planKey, powerLines, rackQuad, roomOrigin, RACK_FOOTPRINT, type RackSpace, type Room, type Shaped, type Socket, type StockArea } from '#lib/plan';
	import { extent } from '#lib/geometry/containment';
	import { midpoints, type Polygon } from '#lib/geometry/deformableQuad';
	import { normalizeAngleDeg } from '#lib/geometry/orientation';
	import { CLOSE_RADIUS_MM, isClosed } from '#lib/geometry/wall';
	import { segmentLength } from '#lib/building-editor';
	import type { PowerLink } from '#lib/power';

	type Ev<T = MouseEvent> = KonvaEventObject<T>;
	let {
		walls,
		floorId = null,
		rooms,
		tables,
		stockAreas,
		rackSpaces,
		sockets,
		label,
		summary,
		editable = false,
		viewOnly = false,
		selected = null,
		marker = null,
		preview = null,
		closable = false,
		drawing = false,
		cursor = null,
		measure = null,
		blocked = null,
		ghost = null,
		fitOn = null,
		keepVisible = null,
		minScale = $bindable(MIN_SCALE),
		keys = 'Use arrow keys to pan, plus and minus to zoom, or 0 to reset zoom.',
		onkey,
		inset = null,
		lit = null,
		gridOpacity = 1,
		breathing = new Map(),
		rackColors,
		free = null,
		notes = new Map(),
		rackNames = new Map(),
		powerLinks = [],
		scale = $bindable(SCALE),
		onstageclick,
		socketGhosts = [],
		onwallcorner,
		onstagemove,
		onstagedown,
		onstageup,
		ongesturecancel,
		oncornermove,
		onsidemove,
		onshapeend,
		onshapeclick,
		onbodymove,
		onrackmove,
		onrackend,
		onrackrotate,
		onrackclick,
		onrackhover,
		onsocketmove,
		onsocketend,
		onsocketclick
	}: {
		walls: readonly Point[];
		floorId?: number | null; // its stock-areas outside any room are drawn on the plan
		rooms: Room[]; // this floor's
		tables: Shaped[];
		stockAreas: StockArea[];
		rackSpaces: RackSpace[];
		sockets: Socket[];
		label: string;
		summary: string;
		editable?: boolean; // drag bodies, corners, rack-spaces and power-sockets
		viewOnly?: boolean; // global visual presentation and controls
		selected?: string | null; // "<kind>:<id>" from the editor picker or focused floor contents
		marker?: Point | null; // floor-plan point to circle
		preview?: readonly Point[] | null; // a dashed segment: where the next wall would go, or the socket line being drawn
		closable?: boolean; // ring the first wall point: clicking it closes the loop
		drawing?: boolean; // a press on empty plan starts drawing a shape (onstagedown), not panning
		cursor?: string | null; // the CSS cursor over empty plan: the editor's, by tool
		measure?: { at: Point; text: string } | null; // a line of figures under a plan point: the size of what is drawn or dragged
		blocked?: { outline: readonly Point[]; at: Point; text: string } | null;
		ghost?: readonly Point[] | null; // the unclamped points of a drag, in floor coordinates
		fitOn?: string | null; // fit once when this editor floor first becomes visible
		keepVisible?: Point | null; // selection point to keep on screen while the editor docks
		minScale?: number; // Fit can lower the usual zoom minimum for a large floor
		keys?: string; // what the keys do on the focused plan, for screen readers
		onkey?: (e: KeyboardEvent) => boolean; // a key on the focused plan, first: true when it took it
		inset?: Point | null; // fill the parent instead of the fixed size, the plan's origin this far (px) from its top-left corner; the wheel scrolls the plan
		lit?: Set<string> | null; // "<kind>:<id>" of the tables/stock-areas/rack-spaces in scope; the others are dimmed
		gridOpacity?: number; // the grid dots' opacity, below 1 where the plan matters more than aligning on it
		breathing?: Map<string, string>; // "<kind>:<id>" -> color of the places holding a breathing project's object
		rackColors: Map<number, string>; // rack-space id -> its rack's project color, the front edge's (neutral when empty)
		free?: Set<number> | null; // empty rack-spaces (global-visual): a dashed outline, free to hold a rack
		rackNames?: Map<number, string>;
		notes?: Map<number, string>; // rack-space id -> a line under its name (its rack's free U)
		powerLinks?: PowerLink[]; // rack-spaces whose rack's power-supply is cabled to a socket: a yellow line each (power.ts)
		scale?: number; // px per mm; with `inset`, Ctrl+wheel and zoomTo change it, between MIN_SCALE and MAX_SCALE
		socketGhosts?: readonly Point[];
		onwallcorner?: (index: number, at: Point) => void;
		onstageclick?: (e: Ev) => void;
		onstagemove?: (e: Ev | null) => void; // pointer moved over the plan, or null when it left
		onstagedown?: (e: Ev) => void; // a press anywhere on the plan
		onstageup?: (e: Ev) => void; // its release over the plan
		ongesturecancel?: () => void; // roll back an interrupted edit
		oncornermove?: (item: { corners: Polygon | null }, i: number, e: KonvaDragTransformEvent) => void;
		onsidemove?: (item: { corners: Polygon | null }, side: number, e: KonvaDragTransformEvent) => void; // a side's midpoint handle dragged: adds a corner there
		onshapeend?: (path: string, item: { id: number; name: string }) => void;
		onshapeclick?: (kind: string, id: number) => void;
		onbodymove?: (item: { corners: Polygon | null }, e: KonvaDragTransformEvent) => void;
		onrackmove?: (r: RackSpace, e: KonvaDragTransformEvent) => void;
		onrackrotate?: (r: RackSpace, angle: number) => void;
		onrackend?: (r: RackSpace, e: KonvaDragTransformEvent) => void;
		onrackclick?: (r: RackSpace, e: Ev<PointerEvent>, source: HTMLElement) => void;
		onrackhover?: (r: RackSpace | null, e: Ev) => void;
		onsocketmove?: (s: Socket, e: KonvaDragTransformEvent) => void;
		onsocketend?: (s: Socket, e: KonvaDragTransformEvent) => void;
		onsocketclick?: (s: Socket) => void;
	} = $props();

	// ponytail: without `inset` a fixed plan size (12 x 7 m) at a fixed zoom. With it the
	// stage is its parent's size, the wheel or a drag on empty plan (a finger's too) scrolls
	// it every way, before the origin too, and Ctrl+wheel, two fingers or zoomTo zoom it.
	const WIDTH = 1200;
	const HEIGHT = 700;
	// Handles, dots and labels keep their size on screen at any zoom: px over the scale.
	const HANDLE = $derived(6 / scale);
	const touch = matchMedia('(pointer: coarse)').matches;
	const cornerHit = $derived(touch ? 32 / scale : 0);
	let wallDrag = $state<{ index: number; point: Point } | null>(null);
	const displayedWalls = $derived(wallDrag && onwallcorner ? walls.map((p, i) =>
		i === wallDrag!.index || (i === walls.length - 1 && wallDrag!.index === 0 && isClosed(walls)) ? wallDrag!.point : p
	) : walls);
	let rackHover = $state<RackSpace | null>(null);
	let shapeHover = $state<{ item: { id: number; name: string }; key: string } | null>(null);
	const DOT = $derived(1.2 / scale); // grid dot radius
	// A dragged rack-space or power-socket is placed by its handlers alone (staticConfig):
	// svelte-konva would otherwise keep the drop position, even where a refused drop put it back.
	// A power-socket: a black disc with a yellow lightning bolt, unlike any shape's handle.
	const BOLT = $derived([0.15, -0.75, -0.4, 0.1, -0.02, 0.1, -0.15, 0.75, 0.4, -0.1, 0.02, -0.1].map((v) => v * HANDLE));
	const uid = $props.id();
	const rackBox = extent(RACK_FOOTPRINT);
	let turning = $state<{ id: number; angle: number } | null>(null);
	function turnAngle(r: Point, p: Point) {
		return normalizeAngleDeg(Math.round(Math.atan2(p.x - r.x, r.y - p.y) * 180 / Math.PI));
	}
	let frame: HTMLDivElement;
	let stage = $state<{ node: KonvaStage }>();
	let box = $state({ w: 0, h: 0 }); // the parent's size, when filling it
	let scroll = $state<Point>({ x: 0, y: 0 });
	const width = $derived(inset ? box.w : WIDTH);
	const height = $derived(inset ? box.h : HEIGHT);
	// Where the plan's origin is on the stage, in px.
	const pan = $derived(inset ? { x: inset.x - scroll.x, y: inset.y - scroll.y } : { x: 0, y: 0 });
	const view = $derived(viewOf(pan, width, height, scale));
	function zoomAnchor(): Point {
		const centre = { x: width / 2, y: height / 2 };
		if (!viewOnly || !focusPoints.length) return centre;
		const box = extent(focusPoints);
		let point = { x: (box.minX + box.maxX) / 2, y: (box.minY + box.maxY) / 2 };
		for (const { racks, origin } of contents) {
			const rack = racks.find((r) => selected === `rack-space:${r.id}`);
			if (rack) point = offset(rack, origin);
		}
		const x = pan.x + point.x * scale;
		const y = pan.y + point.y * scale;
		return x >= 0 && x <= width && y >= 0 && y <= height ? { x, y } : centre;
	}
	export function zoomTo(next: number, at: Point = zoomAnchor()) {
		if (!inset) return;
		next = clampScale(next, minScale);
		const p = zoomAt(pan, scale, next, at);
		scroll = { x: inset.x - p.x, y: inset.y - p.y };
		scale = next;
	}
	export const zoomBy = (factor: number) => zoomTo(scale * factor);
	/** Bring a point in the floor frame into view from the DOM counterpart. */
	export function showPoint(at: Point, focus = true, aboveSheet = false) {
		if (!inset) return;
		// The phone sheet occupies at most 42svh. Leave space for a rotated rack
		// even when the previous view was zoomed all the way in.
		const available = aboveSheet
			? Math.min(height, window.innerHeight * 0.58 - frame.getBoundingClientRect().top)
			: height;
		if (viewOnly) {
			const limit = aboveSheet ? Math.min(width, available) / 1200 : scale;
			scale = Math.max(SCALE, Math.min(scale, limit));
		}
		const targetY = Math.max(50, available / 2);
		scroll = { x: inset.x + at.x * scale - width / 2, y: inset.y + at.y * scale - targetY };
		if (focus) frame.focus({ preventScroll: true });
	}
	/** Shows the floor whole, including contents that extend past older room outlines. */
	export function fit() {
		if (!inset || width <= 2 * inset.x || height <= inset.y + inset.x) return;
		const all = viewOnly ? focusPoints : [
			...walls,
			{ x: 0, y: 0 },
			...floorStock.flatMap((s) => s.corners ?? []),
			...contents.flatMap(({ room, origin, tables, stock, racks, sockets }) => [
				...room.corners,
				...[...tables, ...stock].flatMap((s) => (s.corners ?? []).map((p) => offset(p, origin))),
				...racks.flatMap((r) => rackQuad(r).map((p) => offset(p, origin))),
				...sockets.map((s) => offset(s, origin))
			])
		];
		if (!all.length) {
			scroll = { x: 0, y: 0 };
			minScale = MIN_SCALE;
			scale = SCALE;
			return;
		}
		const v = fitView(extent(all), width, height, inset);
		scroll = { x: inset.x - v.pan.x, y: inset.y - v.pan.y };
		minScale = Math.min(MIN_SCALE, v.scale);
		scale = v.scale;
	}
	let fitted: string | null = null;
	$effect(() => {
		if (!fitOn || fitted === fitOn || !inset || width <= 2 * inset.x || height <= inset.y + inset.x) return;
		fitted = fitOn;
		untrack(fit);
	});
	/** The plan point at the middle of the view. */
	export const centre = (): Point => ({ x: (view.x0 + view.x1) / 2, y: (view.y0 + view.y1) / 2 });
	/** Keep the keyboard cursor visible as it moves off the edge. */
	export function reveal(at: Point) {
		if (!inset) return;
		const margin = inset.x / scale;
		if (at.x < view.x0 + margin || at.x > view.x1 - margin || at.y < view.y0 + margin || at.y > view.y1 - margin) {
			scroll = { x: inset.x + at.x * scale - width / 2, y: inset.y + at.y * scale - height / 2 };
		}
	}
	$effect(() => {
		const point = keepVisible;
		if (point && width && height) untrack(() => reveal(point));
	});
	function onKey(e: KeyboardEvent) {
		if (!inset) return;
		if (onkey?.(e)) return void e.preventDefault();
		if (e.altKey || e.ctrlKey || e.metaKey) return;
		const action = planKey(e.key);
		if (action === undefined) return;
		e.preventDefault();
		if (action === 'reset') {
			if (viewOnly) fit();
			else zoomTo(SCALE);
		}
		else if (typeof action === 'number') zoomTo(scale * action);
		else scroll = scrollBy(scroll, action.x, action.y);
	}
	const grid = $derived(gridPoints(view, GRID_SIZE_MM * Math.max(1, Math.ceil(MIN_SCALE / scale))));
	// Mouse and finger alike go through pointer events (a finger's button is 0 too).
	// A press on empty plan (the stage itself: the background layer does not listen), with
	// `inset` and not `drawing`: past isPan it drags the plan, `scroll` staying the one position the wheel moves
	// too, and the click Konva still fires on release is swallowed. Under it, a plain click.
	let grab: { x: number; y: number; scroll: Point; panning: boolean } | null = null;
	// The cursor says what a press would do: the editor's tool over empty plan (`cursor`), what
	// a drag of the shape or handle under it does (`hover`), a closed hand while the plan pans.
	let panning = $state(false);
	let hover = $state<string | null>(null);
	const hov = (c: string) => ({ onmouseenter: () => (hover = c), onmouseleave: () => (hover = null) });
	const press = (e: Ev) => {
		if (inset && !drawing && e.evt.button === 0 && e.target === e.target.getStage()) grab = { x: e.evt.clientX, y: e.evt.clientY, scroll, panning: false };
	};
	const drag = (e: PointerEvent) => {
		if (!grab || !e.isPrimary || fingers) return;
		const dx = e.clientX - grab.x;
		const dy = e.clientY - grab.y;
		if (grab.panning || isPan(dx, dy)) {
			grab.panning = panning = true;
			scroll = scrollBy(grab.scroll, -dx, -dy);
		}
	};

	// Two fingers zoom and pan the plan together (pinch). From the second finger down until
	// the last one lifts, nothing else happens: no pan, no click, no shape drawn. A drag the
	// first finger readied on a shape is called off; one already moving is dropped where it is.
	type Ts = Ev<TouchEvent>;
	let fingers: { from: [Point, Point]; pan: Point; scale: number } | null = null;
	const two = (e: Ts): [Point, Point] => {
		const [a, b] = e.target.getStage()!.getPointersPositions();
		return [a, b];
	};
	const touchStart = (e: Ts) => {
		if (!inset || e.evt.touches.length !== 2) return;
		fingers = { from: two(e), pan, scale };
		for (const n of e.target.getStage()!.find((n: Node) => n.draggable())) {
			if (n.isDragging()) n.stopDrag();
			else {
				// Off and on again forgets a drag not started yet.
				n.draggable(false);
				n.draggable(true);
			}
		}
	};
	const touchMove = (e: Ts) => {
		if (!fingers || e.evt.touches.length < 2) return;
		const r = pinch(fingers.pan, fingers.scale, fingers.from, two(e), minScale);
		scroll = { x: inset!.x - r.pan.x, y: inset!.y - r.pan.y };
		scale = r.scale;
	};
	// After the pointerup (and click) of the last finger: pointer events come first.
	const touchEnd = (e: Ts) => {
		if (!e.evt.touches.length) fingers = null;
	};
	const dragOrigins = new Map<Node, Point>();
	const pointers = new Set<number>();
	let cancelling = false;
	function cancelGesture(event: Event) {
		const inside = event.target instanceof Element && frame?.contains(event.target);
		if (event.type === 'lostpointercapture' && !pointers.has((event as PointerEvent).pointerId)) return;
		if (event.type === 'blur' && event.target !== window) return;
		if (!inside && !pointers.size && !grab && !fingers && !dragOrigins.size) return;
		grab = fingers = null;
		panning = false;
		hover = turning = null;
		wallDrag = null;
		shapeHover = null;
		rackHover = null;
		pointers.clear();
		cancelling = true;
		for (const [node, at] of dragOrigins) node.position(at);
		for (const node of stage?.node.find((node: Node) => node.draggable()) ?? []) node.stopDrag();
		dragOrigins.clear();
		cancelling = false;
		ongesturecancel?.();
	}
	$effect(() => {
		// Stop Konva before its window-level touchcancel handler can commit a drag.
		const events = ['pointercancel', 'touchcancel', 'lostpointercapture', 'blur'];
		for (const event of events) window.addEventListener(event, cancelGesture, true);
		return () => {
			for (const event of events) window.removeEventListener(event, cancelGesture, true);
		};
	});
	// A stage event, from the primary pointer and outside a pinch only.
	const solo = (e: Ev<PointerEvent>) => e.evt.isPrimary && !fingers;

	// Paper inks are fixed. Read the surrounding chrome again when the flavor changes.
	const css = getComputedStyle(document.documentElement);
	const color = (name: string, style = css) => style.getPropertyValue(name).trim();
	const diagram = {
		paper: color('--paper'),
		paperInk: color('--plan-paper-ink'),
		room: color('--plan-room'),
		table: color('--plan-table'),
		stock: color('--plan-stock'),
		inScope: color('--plan-in-scope'),
		rackFill: color('--plan-rack-fill'),
		freeFill: color('--plan-free-fill'),
		hatch: color('--plan-hatch'),
		rackEdge: color('--plan-rack-edge'),
		socket: color('--plan-socket'),
		sharedSocket: color('--plan-socket-shared'),
		bolt: color('--plan-bolt'),
		selection: color('--plan-selection'),
		viewSelection: color('--plan-view-selection')
	};
	const readInk = (style: CSSStyleDeclaration) => {
		const v = (name: string) => color(name, style);
		return { paper: v('--surface'), grid: v('--border-strong'), wall: v('--text'), text: v('--text'), power: v('--power-line'), danger: v('--danger'), mono: v('--mono') };
	};
	let ink = $state(readInk(css));
	$effect(() => {
		const watch = new MutationObserver(() => (ink = readInk(getComputedStyle(document.documentElement))));
		watch.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });
		return () => watch.disconnect();
	});

	// Rooms without corners have no origin, so their contents cannot be drawn yet.
	const placedRooms = $derived(rooms.filter((r): r is Room & { corners: Polygon } => r.corners !== null));
	const byParent = <T, K>(list: T[], keyOf: (item: T) => K) => {
		const groups = new Map<K, T[]>();
		for (const item of list) {
			const key = keyOf(item);
			const group = groups.get(key);
			if (group) group.push(item);
			else groups.set(key, [item]);
		}
		return groups;
	};
	const placed = <T extends { x: number | null; y: number | null }>(list: T[]) =>
		list.filter((item): item is T & Point => item.x !== null && item.y !== null);
	const tablesByRoom = $derived(byParent(tables, (t) => t.room_id));
	const racksByRoom = $derived(byParent(placed(rackSpaces), (r) => r.room_id));
	const socketsByRoom = $derived(byParent(placed(sockets), (s) => s.room_id));
	const stockByParent = $derived(byParent(stockAreas, (s) => `${s.parent_type}:${s.parent_id}`));
	const floorStock = $derived(stockByParent.get(`floor:${floorId}`) ?? []);
	const contents = $derived(placedRooms.map((room) => ({
		room,
		origin: roomOrigin(room.corners),
		tables: tablesByRoom.get(room.id) ?? [],
		stock: stockByParent.get(`room:${room.id}`) ?? [],
		racks: racksByRoom.get(room.id) ?? [],
		sockets: socketsByRoom.get(room.id) ?? []
	})));
	const occupied = $derived(contents.flatMap(({ room, origin, racks }) => [
		...room.corners,
		...racks.flatMap((rack) => rackQuad(rack).map((p) => offset(p, origin)))
	]));
	const focusPoints = $derived(floorPoints(occupied, floorStock.flatMap((s) => s.corners ?? []), [...walls]));
	const lines = $derived(powerLines(powerLinks, rackSpaces, sockets, placedRooms));
	// An empty rack-space is free space, in every scope: never dimmed.
	const opacity = (kind: string, id: number) => (lit && !lit.has(`${kind}:${id}`) && !(kind === 'rack-space' && free?.has(id)) ? 0.25 : 1);

	const glow = (kind: string, id: number) => {
		const key = `${kind}:${id}`;
		return (!lit || lit.has(key)) ? breathing.get(key) : undefined;
	};
	const hasGlow = $derived(!viewOnly && (
		floorStock.some((s) => s.corners && glow('stock-area', s.id)) ||
		contents.some((c) => c.tables.some((t) => t.corners && glow('table', t.id)) ||
			c.stock.some((s) => s.corners && glow('stock-area', s.id)) ||
			c.racks.some((r) => glow('rack-space', r.id))))
	);

	// Only the non-listening milestone layer redraws on a frame. Reduced motion holds at peak.
	let pulse = $state(1);
	$effect(() => {
		if (!hasGlow) return;
		const motion = matchMedia('(prefers-reduced-motion: reduce)');
		let animation: number;
		function tick(t: number) {
			pulse = 0.5 + 0.5 * Math.cos((t / 2400) * 2 * Math.PI);
			animation = requestAnimationFrame(tick);
		}
		function syncMotion() {
			cancelAnimationFrame(animation);
			pulse = 1;
			if (!motion.matches) animation = requestAnimationFrame(tick);
		}
		syncMotion();
		motion.addEventListener('change', syncMotion);
		return () => {
			cancelAnimationFrame(animation);
			motion.removeEventListener('change', syncMotion);
		};
	});
</script>

<!-- Released anywhere, after Konva's own handlers on its canvas (the click among them). -->
<svelte:window onpointermove={drag} onpointerup={(e) => {
	pointers.delete(e.pointerId);
	if (!e.isPrimary) return;
	grab = null;
	panning = false;
}} />

<!-- A focusable region, as a scrolling one is: its keys pan and zoom the plan (planKey). -->
<!-- svelte-ignore a11y_no_noninteractive_tabindex, a11y_no_noninteractive_element_interactions -->
<div
	class="plan"
	class:fill={inset}
	role="region"
	aria-label={label}
	aria-describedby="{uid}-keys"
	tabindex={inset ? 0 : undefined}
	onkeydown={onKey}
	onpointerdowncapture={(e) => pointers.add(e.pointerId)}
	bind:this={frame}
	style:width={inset ? null : `${WIDTH}px`}
	style:cursor={panning ? 'grabbing' : (editable && hover) || cursor}
	bind:clientWidth={box.w}
	bind:clientHeight={box.h}
	data-pan="{pan.x},{pan.y}"
	data-scale={scale}
	data-selected={selected}
	data-breathing={[...breathing.keys()].join(' ')}
	data-power-lines={lines.map((l) => l.rackSpace).join(' ')}
>
	<span id="{uid}-keys" class="sr-only">{keys}</span>
	<div role="img" aria-label={summary}>
	{#if width && height}
	<Stage
		bind:this={stage}
		{width}
		{height}
		x={pan.x}
		y={pan.y}
		scaleX={scale}
		scaleY={scale}
		ondragstart={(e) => dragOrigins.set(e.target, e.target.position())}
		ondragend={(e) => dragOrigins.delete(e.target)}
		onpointerclick={(e) => {
			if (!solo(e) || grab?.panning) return;
			onstageclick?.(e);
		}}
		onpointerdown={(e) => {
			if (!solo(e)) return;
			press(e);
			onstagedown?.(e);
		}}
		onpointerup={(e) => solo(e) && onstageup?.(e)}
		onpointermove={(e) => solo(e) && onstagemove?.(e)}
		onpointerleave={() => onstagemove?.(null)}
		ontouchstart={touchStart}
		ontouchmove={touchMove}
		ontouchend={touchEnd}
		onwheel={(e) => {
			if (!inset) return;
			e.evt.preventDefault();
			// Ctrl+wheel (a trackpad pinch too) zooms around the pointer, a notch (100) by ~1.1.
			if (e.evt.ctrlKey) zoomTo(scale * Math.exp(-e.evt.deltaY / 1000), e.target.getStage()!.getPointerPosition() ?? undefined);
			else scroll = scrollBy(scroll, e.evt.deltaX, e.evt.deltaY);
		}}
	>
		<Layer listening={false}>
			<Rect x={view.x0} y={view.y0} width={view.x1 - view.x0} height={view.y1 - view.y0} fill={ink.paper} />
			<!-- A dot on every grid intersection, all in one shape: a viewport holds thousands. -->
			<Shape
				fill={ink.grid}
				opacity={gridOpacity}
				sceneFunc={(ctx, shape) => {
					ctx.beginPath();
					for (const p of grid) {
						ctx.moveTo(p.x + DOT, p.y);
						ctx.arc(p.x, p.y, DOT, 0, 2 * Math.PI);
					}
					ctx.fillShape(shape);
				}}
			/>
			<Line points={flat(displayedWalls)} stroke={ink.wall} strokeWidth={4} strokeScaleEnabled={false} />
			{#each displayedWalls as p, i (i)}
				<Circle x={p.x} y={p.y} radius={3 / scale} fill={ink.wall} />
			{/each}
			{#if preview && !wallDrag}
				<Line points={flat(preview)} stroke={ink.wall} strokeWidth={2} dash={[8, 6]} strokeScaleEnabled={false} />
			{/if}
			<!-- The ring is where a click closes the loop, in mm, so it matches at any zoom. -->
			{#if closable}<Circle {...walls[0]} radius={CLOSE_RADIUS_MM} stroke={ink.text} strokeWidth={3} dash={[8, 4]} strokeScaleEnabled={false} />{/if}
		</Layer>
		<!-- Keep editor names at screen size, including when a footprint is narrower than its name. -->
		<!-- max (mm) keeps side-by-side rack names apart; hover shows the whole name. -->
		{#snippet plate(text: string, x: number, y: number, centered = false, max = Infinity)}
			{@const w = Math.min(width / scale, (10 + text.length * 7.5) / scale, max)}
			{@const left = centered ? x - w / 2 : x}
			<Rect x={left} {y} width={w} height={18 / scale} cornerRadius={3 / scale} fill={ink.paper} listening={false} />
			<Text x={left} y={y + 3 / scale} width={w} align="center" text={text} fontFamily={ink.mono} fontSize={12 / scale}
				fill={ink.text} wrap="none" ellipsis listening={false} />
		{/snippet}
		{#snippet nameplate(name: string, x: number, y: number, w: number, h: number, mono = false, fill = ink.text)}
			<Text
				{x} {y} text={name} width={w} height={h}
				wrap="none" ellipsis fontSize={12 / scale} lineHeight={1.3}
				fontFamily={mono ? ink.mono : undefined}
				fontStyle={mono ? '600' : undefined}
				{fill} stroke={mono ? undefined : ink.paper} strokeWidth={viewOnly ? 3 : 5}
				strokeScaleEnabled={false} fillAfterStrokeEnabled listening={false}
			/>
		{/snippet}
		<!-- Figures and a refusal's reason, written on the plan where they apply. -->
		{#snippet tag(text: string, x: number, y: number)}
			{@const w = Math.min(290, Math.max(12, width - 12), viewOnly ? 290 : 12 + Math.max(...text.split('\n').map((line) => line.length)) * 7.5) / scale}
			{@const h = (16 * Math.max(text.split('\n').length, Math.ceil(text.length * 8 / (w * scale)))) / scale}
			{@const left = Math.max(view.x0 + 6 / scale, Math.min(x, view.x1 - w - 6 / scale))}
			{@const top = Math.max(view.y0 + 6 / scale, Math.min(y + 8 / scale, view.y1 - h - 6 / scale))}
			{#if !viewOnly}<Rect x={left} y={top} width={w} height={h + 8 / scale} cornerRadius={4 / scale} fill={ink.paper} listening={false} />{/if}
			<Text
				x={left} y={viewOnly ? Math.max(view.y0 + 6 / scale, Math.min(y + 6 / scale, view.y1 - h - 6 / scale)) : top}
				{text} width={w} padding={viewOnly ? 0 : 4 / scale} fontSize={12 / scale} lineHeight={1.3}
				fontFamily={ink.mono} fontStyle="600" fill={ink.text} stroke={viewOnly ? ink.paper : undefined} strokeWidth={3}
				strokeScaleEnabled={false} fillAfterStrokeEnabled listening={false}
			/>
		{/snippet}
		{#snippet outline(points: number[])}
			<!-- The solid keyline and dashed accent distinguish selection independently of hue. -->
			<Line {points} closed stroke={diagram.paper} strokeWidth={5} strokeScaleEnabled={false} listening={false} />
			<Line {points} closed stroke={diagram.selection} strokeWidth={3} strokeScaleEnabled={false} dash={[8, 4]} listening={false} />
		{/snippet}
		{#snippet handles(kind: string, item: { id: number; name: string; corners: Polygon | null }, color: string)}
			{#if item.corners}
				{@const b = extent(item.corners)}
		{#each item.corners as c, i (i)}
			<Circle
				x={c.x}
				y={c.y}
				radius={HANDLE}
				hitStrokeWidth={cornerHit}
				fill={color}
				draggable
				onpointerclick={(e) => {
					e.cancelBubble = true;
					if (solo(e) && selected !== kind + ':' + item.id) onshapeclick?.(kind, item.id);
				}}
				ondragmove={(e) => oncornermove?.(item, i, e)}
				ondragend={() => { if (!cancelling) onshapeend?.(`${kind}s`, item); }}
				{...hov((2 * c.x - b.minX - b.maxX) * (2 * c.y - b.minY - b.maxY) > 0 ? 'nwse-resize' : 'nesw-resize')}
			/>
		{/each}
		<!-- A smaller hollow handle mid-side: dragging it adds a corner there. -->
		{#each midpoints(item.corners) as m, i (i)}
			<Circle
				x={m.x}
				y={m.y}
				radius={HANDLE / 2}
				hitStrokeWidth={touch ? 38 : 0}
				fill={ink.paper}
				stroke={color}
				strokeWidth={2}
				strokeScaleEnabled={false}
				draggable
				onpointerclick={(e) => {
					e.cancelBubble = true;
					if (solo(e) && selected !== kind + ':' + item.id) onshapeclick?.(kind, item.id);
				}}
				ondragmove={(e) => onsidemove?.(item, i, e)}
				ondragend={() => { if (!cancelling) onshapeend?.(`${kind}s`, item); }}
				{...hov('copy')}
			/>
		{/each}
			{/if}
		{/snippet}
		<Layer>
			{#snippet quad(kind: string, item: { id: number; name: string; corners: Polygon | null }, color: string)}
				{#if item.corners}
					{@const b = extent(item.corners)}
					{@const corners = item.corners}
					{@const points = flat(corners)}
					{@const pad = 5 / scale}
					<Group onmouseenter={() => { if (!viewOnly) shapeHover = { item, key: kind + ':' + item.id }; }}
						onmouseleave={() => { if (shapeHover?.item === item) shapeHover = null; }}
						onpointerclick={(e) => {
						if (!editable || !onshapeclick || !solo(e)) return;
						e.cancelBubble = true;
						onshapeclick(kind, item.id);
					}}>
						<Line
							{points}
							closed
							fill={color + '33'}
							stroke={color}
							strokeWidth={2}
							strokeScaleEnabled={false}
							opacity={kind === 'room' ? 1 : opacity(kind, item.id)}
							draggable={editable}
							ondragmove={(e) => onbodymove?.(item, e)}
							ondragend={() => { if (!cancelling) onshapeend?.(`${kind}s`, item); }}
							{...hov('move')}
						/>
						{#if selected === `${kind}:${item.id}`}{@render outline(points)}{/if}
						{#if !viewOnly}
							{@render plate(item.name, b.minX + pad, b.minY + pad)}
						{:else if b.maxX - b.minX > 2 * pad && b.maxY - b.minY > 2 * pad}
							<Group listening={false} clipFunc={(ctx) => {
								ctx.beginPath();
								ctx.moveTo(corners[0].x, corners[0].y);
								for (const c of corners.slice(1)) ctx.lineTo(c.x, c.y);
								ctx.closePath();
							}}>
								{@render nameplate(item.name, b.minX + pad, b.minY + (viewOnly ? pad : 12 / scale), b.maxX - b.minX - 2 * pad, b.maxY - b.minY - 2 * pad)}
							</Group>
						{/if}
						{#if editable && shapeHover?.key === kind + ':' + item.id && selected !== shapeHover.key}
							{@render handles(kind, item, color)}
						{/if}
					</Group>
				{/if}
			{/snippet}
			<!-- Every room first, so no room is drawn over another room's contents. -->
			{#each placedRooms as r (r.id)}{@render quad('room', r, diagram.room)}{/each}
			{#each floorStock as s (s.id)}{@render quad('stock-area', s, diagram.stock)}{/each}
			{#each contents as c (c.room.id)}
				<Group {...c.origin}>
					{#each c.tables as t (t.id)}{@render quad('table', t, diagram.table)}{/each}
					{#each c.stock as s (s.id)}{@render quad('stock-area', s, diagram.stock)}{/each}
					{#each c.racks as r (r.id)}
						<Group
							x={r.x}
							y={r.y}
							rotation={turning?.id === r.id ? turning.angle : r.orientation}
							draggable={editable}
							staticConfig
							ondragmove={(e) => onrackmove?.(r, e)}
							ondragend={(e) => { if (!cancelling) onrackend?.(r, e); }}
							onpointerclick={(e) => {
								if (!solo(e)) return;
								if (!onrackclick) return;
								e.cancelBubble = true;
								onrackclick(r, e, frame);
							}}
							onmouseenter={(e) => {
								hover = 'move';
								if (!viewOnly) rackHover = r;
								onrackhover?.(r, e);
							}}
							onmouseleave={(e) => {
								hover = null;
								rackHover = null;
								onrackhover?.(null, e);
							}}
						>
							{@const dim = viewOnly ? 1 : opacity('rack-space', r.id)}
							{@const inScope = lit?.has(`rack-space:${r.id}`)}
							{@const empty = free?.has(r.id)}
							{@const box = { x: rackBox.minX, y: rackBox.minY, width: rackBox.maxX - rackBox.minX, height: rackBox.maxY - rackBox.minY }}
							<Rect {...box} fill={viewOnly && empty ? diagram.freeFill : inScope ? diagram.inScope : diagram.rackFill} stroke={diagram.rackEdge} strokeWidth={2} strokeScaleEnabled={false} dash={empty ? [6, 4] : undefined} opacity={dim} />
							{#if viewOnly && !empty && !inScope}
								<Group clip={box} listening={false}>
									{#each Array.from({ length: 14 }, (_, i) => box.x - box.height + i * 120) as x (x)}
										<Line points={[x, box.y + box.height, x + box.height, box.y]} stroke={diagram.hatch} strokeWidth={1} strokeScaleEnabled={false} />
									{/each}
								</Group>
							{/if}
							<!-- Thick edge = front of the rack-space. -->
							<Line points={flat(RACK_FOOTPRINT.slice(0, 2))} stroke={rackColors.get(r.id) ?? diagram.rackEdge} strokeWidth={5} strokeScaleEnabled={false} opacity={dim} />
							{#if selected === `rack-space:${r.id}`}
								{#if viewOnly}
									<Line points={flat(RACK_FOOTPRINT)} closed stroke={diagram.paper} strokeWidth={6} strokeScaleEnabled={false} listening={false} />
									<Line points={flat(RACK_FOOTPRINT)} closed stroke={diagram.viewSelection} dash={[9, 5]} strokeWidth={3} strokeScaleEnabled={false} listening={false} />
								{:else}
									{@render outline(flat(RACK_FOOTPRINT))}
								{/if}
							{/if}
							{#if viewOnly}
								{@const name = empty ? 'Free' : rackNames.get(r.id) ?? r.name}
								{@const note = empty ? spaceLabel(r.name) : notes.get(r.id) ?? ''}
								{@const lines = [name, ...note.split(' · ')]}
								{@const compact = 500 * scale < Math.max(...lines.map(line => line.length)) * 7.6 || 840 * scale < 42}
								{@const figure = empty ? 'Free' : note === 'No reservations' ? '0' : note.split(' ')[0]}
								{@const label = compact ? figure : lines.join('\n')}
								{@const w = Math.max(500, (figure.length * 7.6 + 4) / scale)}
								{#if compact}
									<Rect x={-w / 2} y={-8 / scale} width={w} height={16 / scale} fill={empty ? diagram.freeFill : inScope ? diagram.inScope : diagram.rackFill} listening={false} />
								{/if}
								<Text x={-w / 2} y={compact ? -6 / scale : -420} width={w} align="center" text={label} fontSize={12 / scale} fontFamily={ink.mono} fontStyle="bold" fill={empty || inScope ? diagram.paperInk : diagram.rackEdge} listening={false} />
								{#if breathing.has(`rack-space:${r.id}`)}
									<Circle x={210} y={370} radius={4 / scale} fill={diagram.paperInk} stroke={diagram.paper} strokeWidth={1} strokeScaleEnabled={false} listening={false} />
								{/if}
							{:else}
								<Group rotation={-(turning?.id === r.id ? turning.angle : r.orientation)} listening={false}>
									{@render plate(rackNames.get(r.id) ?? r.name, 0, -9 / scale, true, 500)}
								</Group>
							{/if}
						</Group>
						{#if editable && onrackrotate && selected === `rack-space:${r.id}`}
							{@const front = midpoints(rackQuad(r))[0]}
							{@const handle = { x: front.x + (front.x - r.x) * (18 / scale / -rackBox.minY), y: front.y + (front.y - r.y) * (18 / scale / -rackBox.minY) }}
							<Line points={flat([front, handle])} stroke={ink.text} strokeWidth={2} strokeScaleEnabled={false} listening={false} />
							<Circle
								{...handle}
								radius={HANDLE}
								fill={ink.paper}
								stroke={ink.text}
								strokeWidth={2}
								strokeScaleEnabled={false}
								draggable
								staticConfig
								{...hov('crosshair')}
								onpointerclick={(e) => (e.cancelBubble = true)}
								ondragmove={(e) => {
									const p = e.target.position();
									if (p.x !== r.x || p.y !== r.y) turning = { id: r.id, angle: turnAngle(r, p) };
								}}
								ondragend={(e) => {
									if (cancelling) return;
									const p = e.target.position();
									e.target.position(handle);
									turning = null;
									if (p.x !== r.x || p.y !== r.y) {
										onrackrotate(r, turnAngle(r, p));
									}
								}}
							/>
							{#if turning?.id === r.id}{@render tag(`${turning.angle}°`, handle.x, handle.y)}{/if}
						{/if}
					{/each}
				</Group>
			{/each}
			<!-- Power lines over the rack-spaces, under the sockets they end on, dimmed with their rack-space. -->
			{#each lines as l, i (i)}
				<Line points={flat(l.points)} stroke={ink.power} strokeWidth={3} strokeScaleEnabled={false} lineCap="round" opacity={opacity('rack-space', l.rackSpace)} listening={false} />
			{/each}
			{#each contents as c (c.room.id)}
				<Group {...c.origin}>
					{#each c.sockets as s (s.id)}
						<Group
							x={s.x}
							y={s.y}
							staticConfig
							draggable={editable}
							ondragmove={(e) => onsocketmove?.(s, e)}
							ondragend={(e) => { if (!cancelling) onsocketend?.(s, e); }}
							{...hov('move')}
							onpointerclick={(e) => {
								if (!editable || !onsocketclick || !solo(e)) return;
								e.cancelBubble = true;
								onsocketclick(s);
							}}
						>
							{#if selected === `power-socket:${s.id}`}
								<Circle radius={1.8 * HANDLE} stroke={diagram.paper} strokeWidth={5} strokeScaleEnabled={false} listening={false} />
								<Circle radius={1.8 * HANDLE} stroke={diagram.selection} strokeWidth={3} strokeScaleEnabled={false} dash={[8, 4]} listening={false} />
							{/if}
							<Circle radius={HANDLE} fill={diagram.socket} stroke={s.shared_socket ? diagram.sharedSocket : diagram.socket} strokeWidth={s.shared_socket ? 3 : 1} strokeScaleEnabled={false} />
							<Line points={BOLT} closed fill={diagram.bolt} listening={false} />
						</Group>
						{#if s.shared_socket}{@render nameplate('Y', s.x + HANDLE, s.y - 2 * HANDLE, 14 / scale, 16 / scale)}{/if}
					{/each}
				</Group>
			{/each}
			{#if !viewOnly}
				{#each displayedWalls.slice(0, -1) as a, i (i)}
					{@const b = displayedWalls[i + 1]}
					{@const label = Math.round(segmentLength(a, b)) + ' mm'}
					{@const deg = (Math.atan2(b.y - a.y, b.x - a.x) * 180) / Math.PI}
					<!-- Along its wall, centred, read left to right or bottom to top. -->
					<Text x={(a.x + b.x) / 2} y={(a.y + b.y) / 2} text={label}
						rotation={deg > 90 ? deg - 180 : deg <= -90 ? deg + 180 : deg}
						offsetX={(label.length * 0.6 * 11) / 2 / scale} offsetY={18 / scale}
						fontFamily={ink.mono} fontSize={11 / scale} fill={ink.text} stroke={ink.paper} strokeWidth={4}
						strokeScaleEnabled={false} fillAfterStrokeEnabled listening={false} />
				{/each}
				<Circle x={0} y={0} radius={8 / scale} fill={ink.paper} stroke={ink.text} strokeWidth={2} strokeScaleEnabled={false} listening={false} />
				<Line points={[-6 / scale, 0, 6 / scale, 0]} stroke={ink.text} strokeWidth={1} strokeScaleEnabled={false} listening={false} />
				<Line points={[0, -6 / scale, 0, 6 / scale]} stroke={ink.text} strokeWidth={1} strokeScaleEnabled={false} listening={false} />
				{#if view.x0 <= 0 && view.x1 >= 0 && view.y0 <= 0 && view.y1 >= 0}
					{@const bounds = displayedWalls.length ? extent(displayedWalls) : null}
					{@const left = bounds && -bounds.minX > bounds.maxX}
					{@const above = bounds && -bounds.minY > bounds.maxY}
					{@const x = Math.max(view.x0, Math.min(view.x1 - 108 / scale, (left ? -132 : 24) / scale))}
					{@const y = Math.max(view.y0, Math.min(view.y1 - 18 / scale, (above ? -40 : 22) / scale))}
					{@render plate('Origin (0, 0)', x, y)}
				{/if}
				{#each socketGhosts as point, i (i)}
					<Circle {...point} radius={HANDLE} fill={ink.paper} stroke={ink.text} strokeWidth={2}
						strokeScaleEnabled={false} dash={[3, 3]} listening={false} />
				{/each}
			{/if}
			{#if ghost}
				{#if ghost.length === 1}
					<Circle {...ghost[0]} radius={HANDLE} stroke={ink.text} dash={[3, 3]} strokeWidth={2} strokeScaleEnabled={false} listening={false} />
				{:else}
					<Line points={flat(ghost)} closed={ghost.length > 2} stroke={ink.text} dash={[3, 5]} strokeWidth={2} strokeScaleEnabled={false} listening={false} />
				{/if}
			{/if}
			{#if blocked}
				<Line points={flat(blocked.outline)} closed stroke={ink.text} strokeWidth={5} strokeScaleEnabled={false} listening={false} />
				<Line points={flat(blocked.outline)} closed stroke={ink.danger} strokeWidth={3} strokeScaleEnabled={false} dash={[2, 5]} listening={false} />
				{@render tag(blocked.text, blocked.at.x, blocked.at.y)}
			{/if}

			{#if measure}{@render tag(measure.text, measure.at.x, measure.at.y)}{/if}
			{#if onwallcorner}
				{#each (isClosed(walls) ? walls.slice(0, -1) : walls) as point, i (i)}
					<Circle {...point} radius={HANDLE} hitStrokeWidth={touch ? 32 : 0} fill={ink.paper} stroke={ink.wall}
						strokeWidth={2} strokeScaleEnabled={false} draggable staticConfig
						onpointerclick={(e) => {
							if (i === 0 && closable) return;
							e.cancelBubble = true;
							onwallcorner?.(i, point);
						}}
						ondragmove={(e) => {
							const at = snapToGrid(e.target.position());
							wallDrag = { index: i, point: at };
							e.target.position(at);
						}}
						ondragend={(e) => {
							const at = wallDrag?.point ?? point;
							wallDrag = null;
							if (cancelling) return;
							e.target.position(point);
							onwallcorner?.(i, at);
						}} {...hov('move')} />
				{/each}
			{/if}
			{#if editable && selected}
				{#each placedRooms as item (item.id)}
					{#if selected === 'room:' + item.id}{@render handles('room', item, diagram.room)}{/if}
				{/each}
				{#each floorStock as item (item.id)}
					{#if selected === 'stock-area:' + item.id}{@render handles('stock-area', item, diagram.stock)}{/if}
				{/each}
				{#each contents as c (c.room.id)}
					<Group {...c.origin}>
						{#each c.tables as item (item.id)}
							{#if selected === 'table:' + item.id}{@render handles('table', item, diagram.table)}{/if}
						{/each}
						{#each c.stock as item (item.id)}
							{#if selected === 'stock-area:' + item.id}{@render handles('stock-area', item, diagram.stock)}{/if}
						{/each}
					</Group>
				{/each}
			{/if}
			{#if rackHover && !viewOnly}
				{@const point = stage?.node.getRelativePointerPosition()}
				{#if point}{@render tag(rackHover.name + ' · ' + (rackNames.get(rackHover.id) ?? 'Unknown'), point.x + 8 / scale, point.y)}{/if}
			{:else if shapeHover && !viewOnly}
				{@const point = stage?.node.getRelativePointerPosition()}
				{#if point}{@render tag(shapeHover.item.name, point.x + 8 / scale, point.y)}{/if}
			{/if}
			{#if marker}<Circle {...marker} radius={viewOnly ? HANDLE : HANDLE * 1.5} fill={viewOnly ? ink.paper : undefined} stroke={ink.text} strokeWidth={2} strokeScaleEnabled={false} listening={false} />{/if}
		</Layer>
		{#if hasGlow}
			<Layer listening={false}>
				<Group opacity={pulse}>
					{#snippet milestoneShape(kind: string, item: Shaped | StockArea)}
						{@const color = glow(kind, item.id)}
						{#if color && item.corners}
							<Line points={flat(item.corners)} closed stroke={color} strokeWidth={4} strokeScaleEnabled={false} />
						{/if}
					{/snippet}
					{#each floorStock as s (s.id)}{@render milestoneShape('stock-area', s)}{/each}
					{#each contents as c (c.room.id)}
						<Group {...c.origin}>
							{#each c.tables as t (t.id)}{@render milestoneShape('table', t)}{/each}
							{#each c.stock as s (s.id)}{@render milestoneShape('stock-area', s)}{/each}
							{#each c.racks as r (r.id)}
								{@const color = glow('rack-space', r.id)}
								{#if color}
									<Line x={r.x} y={r.y} rotation={r.orientation} points={flat(RACK_FOOTPRINT)} closed stroke={color} strokeWidth={3} strokeScaleEnabled={false} shadowColor={color} shadowBlur={14 / scale} />
								{/if}
							{/each}
						</Group>
					{/each}
				</Group>
			</Layer>
		{/if}
	</Stage>
	{/if}
	</div>
</div>

<style>
	.plan {
		position: relative;
		max-width: 100%; /* the fixed-size plan scrolls in its frame, not the page */
		overflow: auto;
		border: 1px solid var(--border-strong);
		border-radius: var(--radius);
		box-shadow: var(--shadow);
		background: var(--surface);
	}
	.plan:focus-visible {
		outline: 2px solid var(--accent);
		outline-offset: -3px;
	}
	/* The whole of its parent, which draws any frame itself. */
	.plan.fill {
		width: 100%;
		height: 100%;
		border: none;
		border-radius: 0;
		box-shadow: none;
		overflow: hidden;
		touch-action: none; /* fingers pan and zoom the plan, not the page */
	}
</style>
