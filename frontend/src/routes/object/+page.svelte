<script lang="ts">
	import { untrack } from 'svelte';
	import Load from '#lib/Load.svelte';
	import { loadTask } from '#lib/load.svelte';
	const task = <T,>(get: () => Promise<T>, apply: (data: T) => void) => loadTask(get, apply, () => { void goto('/login/'); });
	// An object's own page, /object/?kind=<kind>&id=<id> (SPEC §10): a server, equipment,
	// power-supply or non-rack-equipment with its attributes (and an Edit form for the ones a
	// new object is given, changed where it is: name, size, depth, power; where it sits, rail
	// and U position included, changes only by Move, which first names what it would disturb:
	// its reservation, the request behind it, its project's milestones),
	// where it physically is (a link to that rack or plan), its project and tags, its power
	// cables and its reservation window. Move and Delete sit top-right (PageHead), their forms
	// open under it. A rack's own page is /rack/. The server holds every rule: the forms show
	// its rejection as-is.
	import { afterNavigate, goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError } from '#lib/api';
	import PageHead from '#lib/PageHead.svelte';
	import { returnTo } from '#lib/nav';
	import { itemReserveHref, slotReserveHref } from '#lib/requests';
	import { editMountFields, mountFormOf, neighbours, newMountForm, placeFields, type Kind, type Placed } from '#lib/rack';
	import { deleteStakes, moveStakes, reservationOf } from '#lib/move';
	import RackFaces from '#lib/RackFaces.svelte';
	import { covers, type Milestone } from '#lib/milestones';
	import type { Request } from '#lib/requests';
	import MountFields from '#lib/MountFields.svelte';
	import ItemInfo from '#lib/ItemInfo.svelte';
	import Ownership from '#lib/Ownership.svelte';
	import Cables from '#lib/Cables.svelte';
	import { dropVmHost, ownerLabel, vmHosts, type Owned, type Project } from '#lib/ownership';
	import { POWER_UNITS, powerFields, type Cable, type PowerItem, type Unit } from '#lib/power';
	import { COLORS, HOLDERS, keyOf, KIND_LABELS, locate, OBJ_PATHS, objectHref, PLACE_PATHS, placeHref, projectColor, type Entry, type Obj, type ObjKind, type Places } from '#lib/scope';
	import { errorText, named } from '#lib/text';
	import Callout from '#lib/Callout.svelte';
	import { ask, say } from '#lib/notice.svelte';
	import { canMove, canPlan, type Me, type Membership } from '#lib/roles';
	import Panel from '#lib/Panel.svelte';

	const today = new Date().toISOString().slice(0, 10);

	const kind = $derived(page.url.searchParams.get('kind') as ObjKind);
	const id = $derived(Number(page.url.searchParams.get('id')));
	let item = $state<Obj | null>(null);
	let invalidEdit = $state('');
	let racks = $state<Obj[]>([]);
	let places = $state<Places>({});
	let projects = $state<Project[]>([]);
	let fileable = $state<Project[]>([]);
	let supplies = $state<PowerItem[]>([]);
	let cables = $state<Cable[]>([]);
	let requests = $state<Request[]>([]);
	let events = $state<Milestone[]>([]);
	let error = $state('');
	let me = $state<Me | null>(null);
	let memberships = $state<Membership[]>([]);
	// The page this one was opened from, where deleting the object returns (nav.ts returnTo).
	let origin: URL | undefined;
	afterNavigate(({ from }) => (origin ??= from?.url ?? page.url));

	// The head's Move or Delete form, open under it.
	let open = $state<'move' | 'delete' | null>(null);
	const toggle = (form: 'move' | 'delete') => (open = open === form ? null : form);

	// Move form.
	let moveTo = $state(''); // "<container kind>:<id>"
	let mv = $state(newMountForm());
	let moveChecked = $state(false); // the stakes read: move it anyway
	let deleteChecked = $state(false);
	const stakes = $derived(
		item ? moveStakes(kind, item as Parameters<typeof moveStakes>[1], requests, events, projects.find((p) => p.id === item!.project_id)?.project_name ?? 'Its project', today) : []
	);

	// Edit form: the object's own fields, where it already is.
	let editing = $state(false);
	let ed = $state({ name: '', mount: newMountForm(), powerMode: 'single', powerValue: null as number | null, powerUnit: 'W' as Unit });

	const entry = $derived(item && ({ kind, item } as Entry));
	const loc = $derived(entry ? locate(entry, [...racks.map((r): Entry => ({ kind: 'rack', item: r })), entry], places) : {});
	const hosts = $derived(item ? vmHosts(item.tags, projects) : []); // a server's `<project>::vm`, SPEC §4
	const inRack = $derived(item?.parent_type === 'rack' ? racks.find((r) => r.id === item!.parent_id) : undefined);
	const held = $derived(item ? reservationOf(kind, item as Parameters<typeof reservationOf>[1], requests, today) : null);
	const near = $derived(neighbours(around, `${kind}:${id}`));
	// What goes with it when it is deleted (lib/move.ts): said in the Delete form.
	const goes = $derived(
		item
			? deleteStakes(kind, item as Parameters<typeof deleteStakes>[1], requests, today, cables.filter((c) => c.consumer_kind === kind && c.consumer_id === id).length, kind === 'power-supply' ? cables.filter((c) => c.provider_kind === kind && c.provider_id === id).length : 0, hosts.map((p) => p.project_name))
			: []
	);
	const moveRack = $derived(moveTo.startsWith('rack:') ? racks.find((r) => `rack:${r.id}` === moveTo) : undefined);

	async function run(fn: () => Promise<void>) {
		try {
			error = '';
			await fn();
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return goto('/login/');
			error = errorText(err);
		}
	}

	const itemLoad = task(() => api<Obj>('GET', `${OBJ_PATHS[kind]}/${id}`), (value) => { setItem(value); });
	const rackLoad = task(() => api<Obj[]>('GET', 'racks'), (value) => { racks = value; });
	const projectLoad = task(() => api<Project[]>('GET', 'projects'), (value) => { projects = value; });
	const supplyLoad = task(() => api<PowerItem[]>('GET', 'power-supplies'), (value) => { supplies = value; });
	const cableLoad = task(() => api<Cable[]>('GET', 'power-cables'), (value) => { cables = value; });
	const requestLoad = task(() => api<Request[]>('GET', 'requests'), (value) => { requests = value; });
	const eventLoad = task(() => api<Milestone[]>('GET', 'milestone-events'), (value) => { events = value; });
	const memberLoad = task(() => api<Membership[]>('GET', 'project-memberships'), (value) => { memberships = value; });
	const fileableLoad = task(() => api<Project[]>('GET', 'me/projects'), (value) => { fileable = value; });
	const meLoad = task(() => api<Me>('GET', 'me'), (value) => { me = value; });

	const placeLoads = Object.entries(PLACE_PATHS).map(([name, path]) => ({
		path,
		task: task(() => api<Places[string]>('GET', path), (value) => { places[name] = value; })
	}));
	let peers = $state<Entry[]>([]);
	const peerLoads = (['server', 'equipment', 'non-rack-equipment'] as const).map((peerKind) => ({
		peerKind,
		task: task(() => api<Obj[]>('GET', OBJ_PATHS[peerKind]), (value) => {
			peers = [...peers.filter((entry) => entry.kind !== peerKind), ...value.map((item) => ({ kind: peerKind, item }))];
		})
	}));
	const nearby = $derived(item ? [...peers, ...supplies.map((item) => ({ kind: 'power-supply' as const, item: item as Obj }))].filter(({ item: other }) =>
		other.parent_type === item?.parent_type && other.parent_id === item?.parent_id) : []);
	const mounted = $derived(item?.parent_type === 'rack' ? nearby as Placed[] : []);
	const around = $derived(item?.parent_type === 'rack' ? nearby : nearby.filter((e) => e.kind === kind));
	const fedObjects = $derived(peers);
	async function load() {
		await Promise.allSettled([itemLoad.run(), rackLoad.run(), projectLoad.run(), supplyLoad.run(), cableLoad.run(), requestLoad.run(), eventLoad.run(), memberLoad.run(), fileableLoad.run(), meLoad.run(), ...placeLoads.map(({ task }) => task.run()), ...peerLoads.map(({ task }) => task.run())]);
	}

	function setItem(it: Obj) {
		item = it;
		moveTo = '';
		moveChecked = deleteChecked = false;
		const mount = kind === 'non-rack-equipment' ? newMountForm() : mountFormOf({ kind, item: it } as Placed);
		const declared = kind === 'power-supply' ? it.maximum_draw : it.power_usage;
		mv = { ...mount };
		ed = { name: it.name, mount, powerMode: it.power_mode ?? 'single', powerValue: declared?.value ?? null, powerUnit: declared?.unit ?? 'W' };
	}

	// Another object's page is this same component with another query: load again.
	$effect(() => {
		if (kind === 'rack') return void goto(`/rack/?id=${id}`, { replace: true });
		[item, editing, open] = [null, false, null];
		if (!(kind in HOLDERS)) return void (error = `Unknown object kind: ${kind}`);
		untrack(() => { void run(load); });
	});

	// The whole object as it is, with the edited fields over it: PUT replaces it in place.
	function save(e: SubmitEvent) {
		e.preventDefault();
		const form = e.currentTarget as HTMLFormElement;
		const invalid = form.querySelector<HTMLInputElement>(':invalid');
		invalidEdit = invalid?.id ?? '';
		if (invalid) {
			invalid.focus();
			return;
		}
		const mount = kind === 'non-rack-equipment' ? {} : editMountFields(kind as Kind, ed.mount, item?.parent_type === 'rack');
		run(async () => {
			await api('PUT', `${OBJ_PATHS[kind]}/${id}`, { ...item, name: ed.name, ...mount, ...powerFields(kind, ed.powerMode, ed.powerValue, ed.powerUnit) });
			await load();
			editing = false;
			say(`${item!.name} saved.`);
		});
	}

	function move(e: SubmitEvent) {
		e.preventDefault();
		const [parent_type, pid] = moveTo.split(':');
		const mount = kind === 'non-rack-equipment' ? {} : placeFields(kind as Kind, parent_type === 'rack' ? mv : null);
		run(async () => {
			await api('PUT', `${OBJ_PATHS[kind]}/${id}`, { ...item, parent_type, parent_id: Number(pid), ...mount });
			await load();
			open = null;
			say(`${item!.name} moved.`);
		});
	}

	// Leaving the Edit form drops what was typed: its fields are the saved ones again.
	const stopEdit = () => ((editing = false), run(load));

	const copyName = () => run(async () => {
		await navigator.clipboard.writeText(item!.name);
		say('Name copied.');
	});

	async function stopHosting(p: Project) {
		if (!(await ask(`Stop hosting VMs for ${p.project_name}?`, `${item!.name} loses its ${p.tag}::vm relation. Hosting again takes a new approved request.`, 'Stop hosting'))) return;
		run(async () => {
			await dropVmHost(item as Owned, p);
			await load();
			say(`${item!.name} no longer hosts VMs for ${p.project_name}.`);
		});
	}

	function remove(e: SubmitEvent) {
		e.preventDefault();
		run(async () => {
			await api('DELETE', `${OBJ_PATHS[kind]}/${id}`);
			say(`${item!.name} deleted.`);
			goto(returnTo(origin, page.url), { replace: true });
		});
	}
</script>

<svelte:head><title>{item?.name ?? 'Object'} - Re::Rack</title></svelte:head>

<main>
	{#each placeLoads as { path, task } (path)}<Load {task} label={path} />{/each}
	{#each peerLoads as { peerKind, task } (peerKind)}<Load {task} label={OBJ_PATHS[peerKind]} />{/each}
	<Load task={itemLoad} label="Object" />
	<Load task={rackLoad} label="Racks" />
	<Load task={projectLoad} label="Projects" />
	<Load task={supplyLoad} label="Power supplies" />
	<Load task={cableLoad} label="Power cables" />
	<Load task={requestLoad} label="Requests" />
	<Load task={eventLoad} label="Milestones" />
	<Load task={memberLoad} label="Project roles" />
	<Load task={fileableLoad} label="Available projects" />
	<Load task={meLoad} label="Object permissions" />
	{#if item && entry}
		<PageHead notifications {open} may={editable} onmove={() => toggle('move')} ondelete={() => toggle('delete')} reserve={slotReserveHref(kind, item, fileable)} reserveLabel="VM hosting reservation">
			<h1 class="mono">{item.name}</h1>
			<p class="row muted">
				<span class="badge" data-kind>{KIND_LABELS[kind]}</span>
				<!-- Its project's colour, as on the rack faces; the name is in the Project card. -->
				<span class="swatch" role="img" aria-label="Project: {ownerLabel(item.project_id ?? null, projects)}" title="Project: {ownerLabel(item.project_id ?? null, projects)}" style="background: {projectColor(item.project_id, projects)}"></span>
				<button type="button" class="small" onclick={copyName}>Copy name</button>
			</p>
			{#if near.prev || near.next}
				<nav class="row" aria-label="Neighbouring objects" data-neighbours>
					{#if near.prev}<a href={objectHref(near.prev)} aria-label="Previous: {near.prev.item.name}">← <span class="mono">{near.prev.item.name}</span></a>{/if}
					{#if near.next}<a href={objectHref(near.next)} aria-label="Next: {near.next.item.name}"><span class="mono">{near.next.item.name}</span> →</a>{/if}
				</nav>
			{/if}
			{#if held}
				<p class="strip" data-reservation>
					<strong>{held.window}</strong>
					{#if held.request}<span>by <a href="/requests/">request #{held.request.id}</a>, filed by {held.request.requester}{#if held.request.approver}, approved by {held.request.approver}{/if}</span>{/if}
					<a href="/calendar/">Calendar</a>
					{#if inRack}<a href="/rack-view/?name={encodeURIComponent(item.name)}">Rack view</a>{/if}
				</p>
			{/if}
		</PageHead>
		{#if open === 'move'}
			<Panel onclose={() => (open = null)}><form class="card panel" onsubmit={move} aria-label="Move">
				<h2>Move <span class="mono">{item.name}</span></h2>
				<label>
					Move to
					<select required aria-label="Move to" bind:value={moveTo}>
						<option value="" disabled>pick a target</option>
						{#each HOLDERS[kind as keyof typeof HOLDERS] as h (h)}
							<optgroup label={h.replace('-', ' ')}>
								{#each h === 'rack' ? racks : (places[h] ?? []) as c (c.id)}
									<option value="{h}:{c.id}">{named(h, c.name)}{h === 'rack' ? ` (${(c as Obj).height}U, ${(c as Obj).shape})` : ''}</option>
								{/each}
							</optgroup>
						{/each}
					</select>
				</label>
				{#if moveRack}<MountFields kind={kind as Kind} bind:form={mv} rack={moveRack as { height: number; shape: string }} placeOnly />{/if}
				{#if stakes.length}
					<div class="stakes" data-move-stakes>
						<p>Before you move {item.name}:</p>
						<ul>{#each stakes as line (line)}<li>{line}</li>{/each}</ul>
						<label class="check"><input type="checkbox" required bind:checked={moveChecked} /> I have checked with the people concerned: move it anyway</label>
					</div>
				{/if}
				<button class="primary">Move {item.name}</button>
				<button type="button" onclick={() => (open = null)}>Cancel</button>
			</form></Panel>
		{:else if open === 'delete'}
			<Panel onclose={() => (open = null)}><form class="card panel" onsubmit={remove} aria-label="Delete">
				<h2>Delete <span class="mono">{item.name}</span></h2>
				{#if goes.length}
					<div class="stakes" data-delete-stakes>
						<p>Deleting {item.name} cannot be undone:</p>
						<ul>{#each goes as line (line)}<li>{line}</li>{/each}</ul>
						<label class="check"><input type="checkbox" required bind:checked={deleteChecked} /> I have read this: delete it anyway</label>
					</div>
				{/if}
				<button class="danger">Confirm delete</button>
				<button type="button" onclick={() => (open = null)}>Cancel</button>
			</form></Panel>
		{/if}
		<div class="grid">
			<section class="card" aria-label="Details">
				<h2>Details</h2>
				<!-- Stays in place while its form is open: closing gives it the focus back. -->
				{#if editable}<p><button type="button" class="small" data-edit aria-expanded={editing} onclick={() => (editing ? stopEdit() : (editing = true))}>Edit</button></p>{/if}
				{#if editing}
					<Panel onclose={stopEdit}><form onsubmit={save} novalidate aria-label="Edit">
						<label>Name <input id="object-name" aria-invalid={invalidEdit === 'object-name'} aria-describedby={invalidEdit === 'object-name' ? 'object-name-error' : undefined} required bind:value={ed.name} />{#if invalidEdit === 'object-name'}<span class="field-error" id="object-name-error">Enter a name.</span>{/if}</label>
						{#if kind !== 'non-rack-equipment'}<MountFields kind={kind as Kind} bind:form={ed.mount} rack={inRack as { height: number; shape: string } | undefined} mounted={item.parent_type === 'rack'} fixedPlace {invalidEdit} />{/if}
						<label>Power input <select aria-label="Power input" bind:value={ed.powerMode}><option value="single">single (1 cable)</option><option value="redundant">redundant (1-2 cables)</option></select></label>
						<!-- A power-supply's maximum draw has one place: its Power card. -->
						{#if kind !== 'power-supply'}
							<div class="draw">
								<label>Power draw <input id="object-power" aria-invalid={invalidEdit === 'object-power'} aria-describedby={invalidEdit === 'object-power' ? 'object-power-error' : undefined} type="number" min="0" step="any" placeholder="optional" bind:value={ed.powerValue} />{#if invalidEdit === 'object-power'}<span id="object-power-error" class="field-error">Enter zero or more.</span>{/if}</label>
								<select aria-label="Unit" bind:value={ed.powerUnit}>{#each POWER_UNITS as u (u)}<option>{u}</option>{/each}</select>
							</div>
						{/if}
						<p class="hint">Use Move to change the position or rail.{#if item.parent_type === 'rack' && item.depth}{' '}To change depth, move the item out of the rack first.{/if}</p>
						<p class="row">
							<button class="primary">Save</button>
							<button type="button" onclick={stopEdit}>Cancel</button>
						</p>
					</form></Panel>
				{:else}
					<ItemInfo own {entry} {projects} {today} reserve={itemReserveHref(kind, item, fileable)} />
				{/if}
			</section>

			<section class="card tall" class:more={hosts.length} aria-label="Location">
				<h2>Location</h2>
				<p data-location>
					{#if loc.rack}
						Mounted in <a href={placeHref(loc)}>{named('rack', loc.rack.name)}</a>,
						{#if item.u_position != null}<span class="mono">U{item.u_position}</span>, {item.rail ? `${item.rail} rail` : kind === 'power-supply' ? 'rear rail' : 'both rails'}{:else}{item.mount_mode === '0u' ? 'on the frame (0U)' : 'not placed'}{/if}{#if loc.room}, {named('room', loc.room.name)}{/if}{#if loc.building}, {loc.building.name}{/if}.
					{:else if placeHref(loc)}
						{kind === 'non-rack-equipment' && item.parent_type === 'table' ? 'On' : 'In'}
						<a href={placeHref(loc)}>{named(item.parent_type, loc.holder?.name ?? '')}</a>{#if loc.room}, {named('room', loc.room.name)}{/if}, {loc.floor?.name}, {loc.building?.name}.
					{:else}
						In {named(item.parent_type, loc.holder?.name ?? String(item.parent_id))}.
					{/if}
				</p>
				{#if inRack}
					<!-- Its rack, every other item dimmed: where it sits among them. -->
					<RackFaces rack={inRack} contents={mounted} {projects} lit={new Set([keyOf(entry)])} milestones={events.filter((ev) => covers(ev, today))} />
				{/if}
			</section>

			<section class="card owner-card" aria-label="Project and tags">
				<h2>Project and tags</h2>
				<p><Ownership {editable} path={OBJ_PATHS[kind]} item={item as Owned} {projects} {run} reload={load} /></p>
			</section>

			{#if hosts.length}
				<section class="card" aria-label="VM hosting" data-vm-hosts>
					<h2><span class="badge vm">VM host</span> VM hosting</h2>
					<ul class="vm-hosts">
						{#each hosts as p (p.id)}
							<li>
								<span class="project"><span class="swatch" style="background: {COLORS[p.color]}"></span> {p.project_name}</span>
								{#if me && canPlan(me, memberships, p.id)}<button class="small" onclick={() => stopHosting(p)} aria-label="Stop hosting VMs for {p.project_name}">Stop hosting</button>{/if}
							</li>
						{/each}
					</ul>
				</section>
			{/if}

			<section class="card wide" aria-label="Power">
				<h2>Power</h2>
				<Cables {editable} {kind} {item} {cables} {supplies} {racks} objects={fedObjects} sockets={(places['power-socket'] ?? []) as unknown as { id: number; name: string; shared_socket: boolean }[]} {run} reload={load} />
			</section>
		</div>
	{:else}
		<h1>Object</h1>
	{/if}

	<Callout bind:text={error} />
</main>

<style>
	p {
		margin: 0 0 var(--space-3);
	}
	/* Two columns: the location (its rack drawn) beside the cards stacked on the left, power
	   across both, so no card sits beside an empty cell. One column on a phone (app.css). */
	@media (min-width: 45.01rem) and (min-height: 30.01rem) {
		/* The last left row takes the location's extra height, so the left cards stay stacked. */
		.grid {
			grid-template-columns: repeat(2, minmax(0, 1fr));
			grid-template-rows: auto 1fr;
		}
		.grid:has(.tall.more) {
			grid-template-rows: auto auto 1fr;
		}
		.tall {
			grid-row: span 2;
		}
		.tall.more {
			grid-row: span 3;
		}
		.wide {
			grid-column: 1 / -1;
		}
	}
	h1 + .row,
	nav.row {
		margin: var(--space-2) 0 0;
	}
	/* Value and unit side by side, the unit under no label of its own. */
	.draw {
		display: flex;
		align-items: flex-end;
		gap: var(--space-2);
	}
	/* Project, shared tags and relation tags each on their own line here (other pages keep them inline). */
	.owner-card :global(:is([data-owner], [data-tags], [data-relations])) {
		display: block;
		margin-bottom: var(--space-2);
	}
	/* The reservation under the title: its window first, the request and links after it. */
	.strip {
		display: flex;
		flex-wrap: wrap;
		align-items: baseline;
		gap: var(--space-1) var(--space-3);
		width: fit-content;
		margin: var(--space-2) 0 0;
		padding: var(--space-2) var(--space-3);
		border-left: 3px solid var(--warning-line);
		border-radius: var(--radius);
		background: var(--warning-soft);
	}
	.panel {
		margin-top: var(--space-3);
		padding: var(--space-5);
	}
	/* Its own row above the buttons: what is at stake is read before choosing. */
	.stakes {
		flex-basis: 100%;
		max-width: 60rem;
		padding: var(--space-3) var(--space-4);
		border: 1px solid var(--warning-line);
		border-radius: var(--radius);
		background: var(--warning-soft);
	}
	.stakes p,
	.stakes ul {
		margin: 0 0 var(--space-2);
	}
	.stakes ul {
		padding-left: var(--space-5);
	}
	.check {
		display: flex;
		gap: var(--space-2);
		align-items: baseline;
	}
	.vm-hosts {
		list-style: none;
		margin: 0;
		padding: 0;
	}
	.vm-hosts li {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-2);
		padding: var(--space-1) 0;
	}
	.vm-hosts .project {
		font-weight: 600;
	}
</style>
