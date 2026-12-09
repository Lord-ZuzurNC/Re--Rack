<script lang="ts">
	// One floor's plan (SPEC §6): walls, rooms and what sits in them, drawn by the building
	// editor (editable, with its handlers) and by global-visual (read-only, with `lit` and a
	// rack-space hover). Every coordinate is in millimetres; whatever sits in a room is drawn
	// in a Group placed at the room's origin, so it moves with the room.
	import { Stage, Layer, Line, Circle, Group, Rect, Shape, Text } from 'svelte-konva';
	import type { KonvaEventObject, Node } from 'konva/lib/Node';
	import type { Point } from '#lib/geometry/grid';
	import { SCALE, clampScale, gridPoints, isPan, pinch, scrollBy, viewOf, zoomAt } from '#lib/viewport';
	import { flat, planKey, powerLines, roomOrigin, RACK_FOOTPRINT, stockIn, type RackSpace, type Room, type Shaped, type Socket, type StockArea } from '#lib/plan';
	import { extent } from '#lib/geometry/containment';
	import { midpoints, type Polygon } from '#lib/geometry/deformableQuad';
	import { CLOSE_RADIUS_MM } from '#lib/geometry/wall';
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
		selected = null,
		marker = null,
		preview = null,
		closable = false,
		drawing = false,
		inset = null,
		lit = null,
		gridOpacity = 1,
		breathing = new Map(),
		rackColors,
		free = null,
		notes = new Map(),
		powerLinks = [],
		scale = $bindable(SCALE),
		onstageclick,
		onstagemove,
		onstagedown,
		onstageup,
		oncornermove,
		onsidemove,
		onshapeend,
		onshapeclick,
		onbodymove,
		onrackmove,
		onrackend,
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
		selected?: string | null; // "<kind>:<id>" from the editor picker or focused floor contents
		marker?: Point | null; // floor-plan point to circle
		preview?: readonly Point[] | null; // a dashed segment: where the next wall would go, or the socket line being drawn
		closable?: boolean; // ring the first wall point: clicking it closes the loop
		drawing?: boolean; // a press on empty plan starts drawing a shape (onstagedown), not panning
		inset?: Point | null; // fill the parent instead of the fixed size, the plan's origin this far (px) from its top-left corner; the wheel scrolls the plan
		lit?: Set<string> | null; // "<kind>:<id>" of the tables/stock-areas/rack-spaces in scope; the others are dimmed
		gridOpacity?: number; // the grid dots' opacity, below 1 where the plan matters more than aligning on it
		breathing?: Map<string, string>; // "<kind>:<id>" -> color of the places holding a breathing project's object
		rackColors: Map<number, string>; // rack-space id -> its rack's project color, the front edge's (neutral when empty)
		free?: Set<number> | null; // empty rack-spaces (global-visual): a dashed outline, free to hold a rack
		notes?: Map<number, string>; // rack-space id -> a line under its name (its rack's free U)
		powerLinks?: PowerLink[]; // rack-spaces whose rack's power-supply is cabled to a socket: a yellow line each (power.ts)
		scale?: number; // px per mm; with `inset`, Ctrl+wheel and zoomTo change it, between MIN_SCALE and MAX_SCALE
		onstageclick?: (e: Ev) => void;
		onstagemove?: (e: Ev | null) => void; // pointer moved over the plan, or null when it left
		onstagedown?: (e: Ev) => void; // a press anywhere on the plan
		onstageup?: (e: Ev) => void; // its release over the plan
		oncornermove?: (item: { corners: Polygon | null }, i: number, e: Ev<DragEvent>) => void;
		onsidemove?: (item: { corners: Polygon | null }, side: number, e: Ev<DragEvent>) => void; // a side's midpoint handle dragged: adds a corner there
		onshapeend?: (path: string, item: { id: number; name: string }) => void;
		onshapeclick?: (kind: string, id: number) => void;
		onbodymove?: (item: { corners: Polygon | null }, e: Ev<DragEvent>) => void;
		onrackmove?: (r: RackSpace, e: Ev<DragEvent>) => void;
		onrackend?: (r: RackSpace, e: Ev<DragEvent>) => void;
		onrackclick?: (r: RackSpace) => void;
		onrackhover?: (r: RackSpace | null, e: Ev) => void;
		onsocketmove?: (s: Socket, e: Ev<DragEvent>) => void;
		onsocketend?: (s: Socket, e: Ev<DragEvent>) => void;
		onsocketclick?: (s: Socket) => void;
	} = $props();

	// ponytail: without `inset` a fixed plan size (12 x 7 m) at a fixed zoom. With it the
	// stage is its parent's size, the wheel or a drag on empty plan (a finger's too) scrolls
	// it every way, before the origin too, and Ctrl+wheel, two fingers or zoomTo zoom it.
	const WIDTH = 1200;
	const HEIGHT = 700;
	// Handles, dots and labels keep their size on screen at any zoom: px over the scale.
	const HANDLE = $derived(6 / scale);
	const DOT = $derived(1.2 / scale); // grid dot radius
	// A dragged rack-space or power-socket is placed by its handlers alone (staticConfig):
	// svelte-konva would otherwise keep the drop position, even where a refused drop put it back.
	const ROOM_COLOR = '#3b6ea5';
	// A power-socket: a black disc with a yellow lightning bolt, unlike any shape's handle.
	const BOLT = $derived([0.15, -0.75, -0.4, 0.1, -0.02, 0.1, -0.15, 0.75, 0.4, -0.1, 0.02, -0.1].map((v) => v * HANDLE));
	const STOCK_COLOR = '#b8860b';
	const uid = $props.id();
	const rackBox = extent(RACK_FOOTPRINT);
	let frame: HTMLDivElement;
	let box = $state({ w: 0, h: 0 }); // the parent's size, when filling it
	let scroll = $state<Point>({ x: 0, y: 0 });
	const width = $derived(inset ? box.w : WIDTH);
	const height = $derived(inset ? box.h : HEIGHT);
	// Where the plan's origin is on the stage, in px.
	const pan = $derived(inset ? { x: inset.x - scroll.x, y: inset.y - scroll.y } : { x: 0, y: 0 });
	const view = $derived(viewOf(pan, width, height, scale));
	/** Zooms to `next` (clamped) around `at`, px on the stage (its centre by default): the plan point there stays put. */
	export function zoomTo(next: number, at: Point = { x: width / 2, y: height / 2 }) {
		if (!inset) return;
		next = clampScale(next);
		const p = zoomAt(pan, scale, next, at);
		scroll = { x: inset.x - p.x, y: inset.y - p.y };
		scale = next;
	}
	/** Bring a point in the floor frame into view from the DOM counterpart. */
	export function showPoint(at: Point) {
		if (!inset) return;
		scroll = { x: inset.x + at.x * scale - width / 2, y: inset.y + at.y * scale - height / 2 };
		frame.focus();
	}
	function onKey(e: KeyboardEvent) {
		if (!inset || e.altKey || e.ctrlKey || e.metaKey) return;
		const action = planKey(e.key);
		if (action === undefined) return;
		e.preventDefault();
		if (action === 'reset') zoomTo(SCALE);
		else if (typeof action === 'number') zoomTo(scale * action);
		else scroll = scrollBy(scroll, action.x, action.y);
	}
	const grid = $derived(gridPoints(view));
	// Mouse and finger alike go through pointer events (a finger's button is 0 too).
	// A press on empty plan (the stage itself: the background layer does not listen), with
	// `inset` and not `drawing`: past isPan it drags the plan, `scroll` staying the one position the wheel moves
	// too, and the click Konva still fires on release is swallowed. Under it, a plain click.
	let grab: { x: number; y: number; scroll: Point; panning: boolean } | null = null;
	const press = (e: Ev) => {
		if (inset && !drawing && e.evt.button === 0 && e.target === e.target.getStage()) grab = { x: e.evt.clientX, y: e.evt.clientY, scroll, panning: false };
	};
	const drag = (e: PointerEvent) => {
		if (!grab || !e.isPrimary || fingers) return;
		const dx = e.clientX - grab.x;
		const dy = e.clientY - grab.y;
		if (grab.panning || isPan(dx, dy)) {
			grab.panning = true;
			scroll = scrollBy(grab.scroll, -dx, -dy);
		}
	};

	// Two fingers zoom and pan the plan together (pinch). From the second finger down until
	// the last one lifts, nothing else happens: no pan, no click, no shape drawn. A drag the
	// first finger readied on a shape is called off; one already moving is dropped where it is.
	type Ts = Ev<TouchEvent>;
	let fingers: { from: [Point, Point]; pan: Point; scale: number } | null = null;
	let tapped: number | null = null; // the rack-space a finger's first tap previewed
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
		const r = pinch(fingers.pan, fingers.scale, fingers.from, two(e));
		scroll = { x: inset!.x - r.pan.x, y: inset!.y - r.pan.y };
		scale = r.scale;
	};
	// After the pointerup (and click) of the last finger: pointer events come first.
	const touchEnd = (e: Ts) => {
		if (!e.evt.touches.length) fingers = null;
	};
	// A stage event, from the primary pointer and outside a pinch only.
	const solo = (e: Ev<PointerEvent>) => e.evt.isPrimary && !fingers;

	// The plan's neutral colors, from the Catppuccin flavor's tokens (app.css), read again
	// whenever Settings switches flavor (data-theme on <html>). Colors that mean something
	// (projects, sockets, scope) stay the same in every flavor, but the power line's yellow:
	// lighter on the dark flavors, darker on Latte (--power-line).
	const readInk = () => {
		const css = getComputedStyle(document.documentElement);
		const v = (name: string) => css.getPropertyValue(name).trim();
		return { paper: v('--surface'), grid: v('--border-strong'), wall: v('--text'), shape: v('--surface-2'), text: v('--text'), edge: v('--muted'), power: v('--power-line'), accent: v('--accent'), mono: v('--mono') };
	};
	let ink = $state(readInk());
	$effect(() => {
		const watch = new MutationObserver(() => (ink = readInk()));
		watch.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });
		return () => watch.disconnect();
	});

	// Rooms without corners have no origin, so their contents cannot be drawn yet.
	const placedRooms = $derived(rooms.filter((r): r is Room & { corners: Polygon } => r.corners !== null));
	const inRoom = <T extends { room_id: number }>(list: T[], r: Room) => list.filter((x) => x.room_id === r.id);
	const placed = <T extends { x: number | null; y: number | null }>(list: T[]) =>
		list.filter((item): item is T & Point => item.x !== null && item.y !== null);
	const floorStock = $derived(stockIn(stockAreas, 'floor', floorId));
	const contents = $derived(placedRooms.map((room) => ({
		room,
		origin: roomOrigin(room.corners),
		tables: inRoom(tables, room),
		stock: stockIn(stockAreas, 'room', room.id),
		racks: placed(inRoom(rackSpaces, room)),
		sockets: placed(inRoom(sockets, room))
	})));
	const lines = $derived(powerLines(powerLinks, rackSpaces, sockets, placedRooms));
	// An empty rack-space is free space, in every scope: never dimmed.
	const opacity = (kind: string, id: number) => (lit && !lit.has(`${kind}:${id}`) && !(kind === 'rack-space' && free?.has(id)) ? 0.25 : 1);

	const glow = (kind: string, id: number) => {
		const key = `${kind}:${id}`;
		return (!lit || lit.has(key)) ? breathing.get(key) : undefined;
	};
	const hasGlow = $derived(
		floorStock.some((s) => s.corners && glow('stock-area', s.id)) ||
		contents.some((c) => c.tables.some((t) => t.corners && glow('table', t.id)) ||
			c.stock.some((s) => s.corners && glow('stock-area', s.id)) ||
			c.racks.some((r) => glow('rack-space', r.id)))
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
<svelte:window onpointermove={drag} onpointerup={() => (grab = null)} />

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
	bind:this={frame}
	style:width={inset ? null : `${WIDTH}px`}
	bind:clientWidth={box.w}
	bind:clientHeight={box.h}
	data-pan="{pan.x},{pan.y}"
	data-scale={scale}
	data-selected={selected}
	data-breathing={[...breathing.keys()].join(' ')}
	data-power-lines={lines.map((l) => l.rackSpace).join(' ')}
>
	<span id="{uid}-keys" class="sr-only">Use arrow keys to pan, plus and minus to zoom, or 0 to reset zoom.</span>
	<div role="img" aria-label={summary}>
	{#if width && height}
	<Stage
		{width}
		{height}
		x={pan.x}
		y={pan.y}
		scaleX={scale}
		scaleY={scale}
		onpointerclick={(e) => {
			if (!solo(e) || grab?.panning) return;
			if (e.evt.pointerType === 'touch' && e.target === e.target.getStage()) {
				tapped = null;
				onrackhover?.(null, e); // a finger's tap beside a rack-space hides its preview
			}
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
			// Ctrl+wheel (a trackpad pinch too) zooms around the pointer, a notch (100) by ~1.2.
			if (e.evt.ctrlKey) zoomTo(scale * Math.exp(-e.evt.deltaY / 500), e.target.getStage()!.getPointerPosition() ?? undefined);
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
			<Line points={flat(walls)} stroke={ink.wall} strokeWidth={4} strokeScaleEnabled={false} />
			{#each walls as p, i (i)}
				<Circle x={p.x} y={p.y} radius={3 / scale} fill={ink.wall} />
			{/each}
			{#if preview}
				<Line points={flat(preview)} stroke={ink.wall} strokeWidth={2} dash={[8, 6]} strokeScaleEnabled={false} />
			{/if}
			<!-- The ring is where a click closes the loop, in mm, so it matches at any zoom. -->
			{#if closable}<Circle {...walls[0]} radius={CLOSE_RADIUS_MM} stroke="#2e8b57" strokeWidth={3} strokeScaleEnabled={false} />{/if}
			{#if marker}<Circle {...marker} radius={HANDLE} stroke="#c00" strokeWidth={2} strokeScaleEnabled={false} />{/if}
		</Layer>
		<!-- A name in neutral ink, never dimmed; over a shape's tint, a paper halo keeps it apart from what it crosses. -->
		{#snippet nameplate(name: string, x: number, y: number, w: number, h: number, mono = false, fill = ink.text)}
			<Text
				{x} {y} text={name} width={w} height={h}
				wrap="none" ellipsis fontSize={12 / scale} lineHeight={1.3}
				fontFamily={mono ? ink.mono : undefined}
				fontStyle={mono ? '600' : undefined}
				{fill} stroke={mono ? undefined : ink.paper} strokeWidth={3}
				strokeScaleEnabled={false} fillAfterStrokeEnabled listening={false}
			/>
		{/snippet}
		{#snippet outline(points: number[])}
			<!-- The solid keyline and dashed accent distinguish selection independently of hue. -->
			<Line {points} closed stroke={ink.text} strokeWidth={5} strokeScaleEnabled={false} listening={false} />
			<Line {points} closed stroke={ink.accent} strokeWidth={3} strokeScaleEnabled={false} dash={[8, 4]} listening={false} />
		{/snippet}
		<Layer>
			{#snippet quad(kind: string, item: { id: number; name: string; corners: Polygon | null }, color: string)}
				{#if item.corners}
					{@const b = extent(item.corners)}
					{@const corners = item.corners}
					{@const points = flat(corners)}
					{@const pad = 5 / scale}
					<Group onpointerclick={(e) => {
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
							ondragend={() => onshapeend?.(`${kind}s`, item)}
						/>
						{#if selected === `${kind}:${item.id}`}{@render outline(points)}{/if}
						{#if b.maxX - b.minX > 2 * pad && b.maxY - b.minY > 2 * pad}
							<Group listening={false} clipFunc={(ctx) => {
								ctx.beginPath();
								ctx.moveTo(corners[0].x, corners[0].y);
								for (const c of corners.slice(1)) ctx.lineTo(c.x, c.y);
								ctx.closePath();
							}}>
								{@render nameplate(item.name, b.minX + pad, b.minY + pad, b.maxX - b.minX - 2 * pad, b.maxY - b.minY - 2 * pad)}
							</Group>
						{/if}
					{#if editable}
						{#each item.corners as c, i (i)}
							<Circle
								x={c.x}
								y={c.y}
								radius={HANDLE}
								fill={color}
								draggable
								ondragmove={(e) => oncornermove?.(item, i, e)}
								ondragend={() => onshapeend?.(`${kind}s`, item)}
							/>
						{/each}
						<!-- A smaller hollow handle mid-side: dragging it adds a corner there. -->
						{#each midpoints(item.corners) as m, i (i)}
							<Circle
								x={m.x}
								y={m.y}
								radius={HANDLE / 2}
								fill={ink.paper}
								stroke={color}
								strokeWidth={2}
								strokeScaleEnabled={false}
								draggable
								ondragmove={(e) => onsidemove?.(item, i, e)}
								ondragend={() => onshapeend?.(`${kind}s`, item)}
							/>
						{/each}
					{/if}
					</Group>
				{/if}
			{/snippet}
			<!-- Every room first, so no room is drawn over another room's contents. -->
			{#each placedRooms as r (r.id)}{@render quad('room', r, ROOM_COLOR)}{/each}
			{#each floorStock as s (s.id)}{@render quad('stock-area', s, STOCK_COLOR)}{/each}
			{#each contents as c (c.room.id)}
				<Group {...c.origin}>
					{#each c.tables as t (t.id)}{@render quad('table', t, '#2e8b57')}{/each}
					{#each c.stock as s (s.id)}{@render quad('stock-area', s, STOCK_COLOR)}{/each}
					{#each c.racks as r (r.id)}
						<Group
							x={r.x}
							y={r.y}
							rotation={r.orientation}
							draggable={editable}
							staticConfig
							ondragmove={(e) => onrackmove?.(r, e)}
							ondragend={(e) => onrackend?.(r, e)}
							onpointerclick={(e) => {
								if (!solo(e)) return;
								// A finger cannot hover: its first tap shows what hovering would, its second is the click.
								if (e.evt.pointerType === 'touch' && !editable && onrackhover && tapped !== r.id) {
									tapped = r.id;
									e.cancelBubble = true;
									onrackhover(r, e);
									return;
								}
								tapped = null;
								if (!onrackclick) return;
								e.cancelBubble = true;
								onrackclick(r);
							}}
							onmouseenter={(e) => onrackhover?.(r, e)}
							onmouseleave={(e) => onrackhover?.(null, e)}
						>
							{@const dim = opacity('rack-space', r.id)}
							{@const inScope = lit?.has(`rack-space:${r.id}`)}
							<Rect x={rackBox.minX} y={rackBox.minY} width={rackBox.maxX - rackBox.minX} height={rackBox.maxY - rackBox.minY} fill={inScope ? '#c4c9cf' : ink.shape} stroke={ink.edge} strokeWidth={2} strokeScaleEnabled={false} dash={free?.has(r.id) ? [6, 4] : undefined} opacity={dim} />
							<!-- Thick edge = front of the rack-space. -->
							<Line points={flat(RACK_FOOTPRINT.slice(0, 2))} stroke={rackColors.get(r.id) ?? ink.edge} strokeWidth={5} strokeScaleEnabled={false} opacity={dim} />
							{#if selected === `rack-space:${r.id}`}{@render outline(flat(RACK_FOOTPRINT))}{/if}
							{@render nameplate(r.name + (notes.has(r.id) ? `\n${notes.get(r.id)}` : ''), -250, -420, 500, 840, true, inScope ? '#333' : ink.text)}
						</Group>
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
							ondragend={(e) => onsocketend?.(s, e)}
							onpointerclick={(e) => {
								if (!editable || !onsocketclick || !solo(e)) return;
								e.cancelBubble = true;
								onsocketclick(s);
							}}
						>
							{#if selected === `power-socket:${s.id}`}
								<Circle radius={1.8 * HANDLE} stroke={ink.text} strokeWidth={5} strokeScaleEnabled={false} listening={false} />
								<Circle radius={1.8 * HANDLE} stroke={ink.accent} strokeWidth={3} strokeScaleEnabled={false} dash={[8, 4]} listening={false} />
							{/if}
							<Circle radius={HANDLE} fill="#000" stroke={s.shared_socket ? '#f33' : '#000'} strokeWidth={s.shared_socket ? 3 : 1} strokeScaleEnabled={false} />
							<Line points={BOLT} closed fill="#ffd400" listening={false} />
						</Group>
						{#if s.shared_socket}{@render nameplate('Y', s.x + HANDLE, s.y - 2 * HANDLE, 14 / scale, 16 / scale)}{/if}
					{/each}
				</Group>
			{/each}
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
