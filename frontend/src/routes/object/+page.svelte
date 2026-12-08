<script lang="ts">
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
	import { api, ApiError, getToken } from '#lib/api';
	import PageHead from '#lib/PageHead.svelte';
	import { returnTo } from '#lib/nav';
	import { itemReserveHref, slotReserveHref } from '#lib/requests';
	import { editMountFields, mountFormOf, newMountForm, placeFields, type Kind, type Placed } from '#lib/rack';
	import { moveStakes, reservationOf } from '#lib/move';
	import RackFaces from '#lib/RackFaces.svelte';
	import { covers, type Milestone } from '#lib/milestones';
	import type { Request } from '#lib/requests';
	import MountFields from '#lib/MountFields.svelte';
	import ItemInfo from '#lib/ItemInfo.svelte';
	import Ownership from '#lib/Ownership.svelte';
	import Cables from '#lib/Cables.svelte';
	import { dropVmHost, vmHosts, type Owned, type Project } from '#lib/ownership';
	import { POWER_UNITS, powerFields, type Cable, type PowerItem, type Unit } from '#lib/power';
	import { COLORS, HOLDERS, keyOf, locate, OBJ_PATHS, PLACE_PATHS, placeHref, type Entry, type Obj, type ObjKind, type Places } from '#lib/scope';
	import { errorText } from '#lib/text';
	import Callout from '#lib/Callout.svelte';
	import { say } from '#lib/notice.svelte';
	import { canMove, type Me, type Membership } from '#lib/roles';
	import Panel from '#lib/Panel.svelte';

	const today = new Date().toISOString().slice(0, 10);

	const kind = $derived(page.url.searchParams.get('kind') as ObjKind);
	const id = $derived(Number(page.url.searchParams.get('id')));
	let item = $state<Obj | null>(null);
	let racks = $state<Obj[]>([]);
	let places = $state<Places>({});
	let projects = $state<Project[]>([]);
	let fileable = $state<Project[]>([]);
	let supplies = $state<PowerItem[]>([]);
	let cables = $state<Cable[]>([]);
	let requests = $state<Request[]>([]);
	let events = $state<Milestone[]>([]);
	let mounted = $state<Placed[]>([]); // everything in its rack, for the rack slice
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

	async function load() {
		const [it, rs, pl, pr, sp, cb, rq, ev] = await Promise.all([
			api<Obj>('GET', `${OBJ_PATHS[kind]}/${id}`),
			api<Obj[]>('GET', 'racks'),
			Promise.all(Object.entries(PLACE_PATHS).map(async ([k, path]) => [k, await api('GET', path)])),
			api<Project[]>('GET', 'projects'),
			api<PowerItem[]>('GET', 'power-supplies'),
			api<Cable[]>('GET', 'power-cables'),
			api<Request[]>('GET', 'requests'),
			api<Milestone[]>('GET', 'milestone-events')
		]);
		// The rack slice (SPEC §10): what shares its rack, by kind.
		const [sv, eq] = it.parent_type === 'rack' ? await Promise.all([api<Obj[]>('GET', 'servers'), api<Obj[]>('GET', 'equipment')]) : [[], []];
		const inIt = (k: Kind, l: Obj[]) => l.filter((o) => o.parent_type === 'rack' && o.parent_id === it.parent_id).map((o) => ({ kind: k, item: o }) as unknown as Placed);
		mounted = [...inIt('server', sv), ...inIt('equipment', eq), ...inIt('power-supply', sp as unknown as Obj[])];
		[me, memberships, fileable] = await Promise.all([api<Me>('GET', 'me'), api<Membership[]>('GET', 'project-memberships'), api<Project[]>('GET', 'me/projects')]);
		[item, racks, places, projects, supplies, cables, requests, events] = [it, rs, Object.fromEntries(pl), pr, sp, cb, rq, ev];
		moveTo = '';
		moveChecked = false;
		const mount = kind === 'non-rack-equipment' ? newMountForm() : mountFormOf({ kind, item: it } as Placed);
		const declared = kind === 'power-supply' ? it.maximum_draw : it.power_usage;
		mv = { ...mount };
		ed = { name: it.name, mount, powerMode: it.power_mode ?? 'single', powerValue: declared?.value ?? null, powerUnit: declared?.unit ?? 'W' };
	}

	// Another object's page is this same component with another query: load again.
	$effect(() => {
		if (!getToken()) return void goto('/login/');
		if (kind === 'rack') return void goto(`/rack/?id=${id}`, { replaceState: true });
		[item, editing, open] = [null, false, null];
		if (!(kind in HOLDERS)) return void (error = `Unknown object kind: ${kind}`);
		run(load);
	});

	// The whole object as it is, with the edited fields over it: PUT replaces it in place.
	function save(e: SubmitEvent) {
		e.preventDefault();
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

	function remove(e: SubmitEvent) {
		e.preventDefault();
		run(async () => {
			await api('DELETE', `${OBJ_PATHS[kind]}/${id}`);
			say(`${item!.name} deleted.`);
			goto(returnTo(origin, page.url), { replaceState: true });
		});
	}
</script>

<svelte:head><title>{item?.name ?? 'Object'} - Re::Rack</title></svelte:head>

<main>
	{#if item && entry}
		<PageHead {open} may={!!me && canMove(me, memberships, item.project_id)} onmove={() => toggle('move')} ondelete={() => toggle('delete')} reserve={slotReserveHref(kind, item, fileable)} reserveLabel="VM hosting reservation">
			<h1 class="mono">{item.name}</h1>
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
				<h2>Move {kind} {item.name}</h2>
				<label>
					Move to
					<select required bind:value={moveTo}>
						<option value="" disabled>pick a target</option>
						{#each HOLDERS[kind as keyof typeof HOLDERS] as h (h)}
							<optgroup label={h}>
								{#each h === 'rack' ? racks : (places[h] ?? []) as c (c.id)}
									<option value="{h}:{c.id}">{h} {c.name}{h === 'rack' ? ` (${(c as Obj).height}U, ${(c as Obj).shape})` : ''}</option>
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
				<h2>Delete {kind} {item.name}</h2>
				<button class="danger">Confirm delete</button>
				<button type="button" onclick={() => (open = null)}>Cancel</button>
			</form></Panel>
		{/if}
		<div class="grid">
			<section class="card" aria-label="Details">
				<h2>Details</h2>
				{#if editing}
					<form onsubmit={save} aria-label="Edit">
						<label>Name <input required bind:value={ed.name} /></label>
						{#if kind !== 'non-rack-equipment'}<MountFields kind={kind as Kind} bind:form={ed.mount} rack={inRack as { height: number; shape: string } | undefined} mounted={item.parent_type === 'rack'} fixedPlace />{/if}
						<label>Power input <select bind:value={ed.powerMode}><option value="single">single (1 cable)</option><option value="redundant">redundant (1-2 cables)</option></select></label>
						<label>
							{kind === 'power-supply' ? 'Maximum draw' : 'Power usage'}
							<input type="number" min="0" step="any" placeholder="optional" bind:value={ed.powerValue} />
						</label>
						<label>Unit <select bind:value={ed.powerUnit}>{#each POWER_UNITS as u (u)}<option>{u}</option>{/each}</select></label>
						<p class="hint">Use Move to change the position or rail.{#if item.parent_type === 'rack' && item.depth} To change depth, move the item out of the rack first.{/if}</p>
						<p class="row">
							<button class="primary">Save</button>
							<button type="button" onclick={() => ((editing = false), run(load))}>Cancel</button>
						</p>
					</form>
				{:else}
					<ItemInfo {entry} {projects} {today} reserve={itemReserveHref(kind, item, fileable)} />
					<button type="button" data-edit onclick={() => (editing = true)}>Edit</button>
				{/if}
			</section>

			<section class="card" aria-label="Location">
				<h2>Location</h2>
				<p data-location>
					{#if loc.rack}
						Mounted in <a href={placeHref(loc)}>rack {loc.rack.name}</a>{#if loc.room}, room {loc.room.name}{/if}{#if loc.building}, {loc.building.name}{/if}.
					{:else if placeHref(loc)}
						{kind === 'non-rack-equipment' && item.parent_type === 'table' ? 'On' : 'In'}
						<a href={placeHref(loc)}>{item.parent_type} {loc.holder?.name}</a>{#if loc.room}, room {loc.room.name}{/if}, {loc.floor?.name}, {loc.building?.name}.
					{:else}
						In {item.parent_type} {loc.holder?.name ?? item.parent_id}.
					{/if}
				</p>
				{#if inRack}
					<!-- Its rack, every other item dimmed: where it sits among them. -->
					<RackFaces rack={inRack} contents={mounted} {projects} lit={new Set([keyOf(entry)])} milestones={events.filter((ev) => covers(ev, today))} />
				{/if}
			</section>

			<section class="card owner-card" aria-label="Project and tags">
				<h2>Project and tags</h2>
				<p><Ownership path={OBJ_PATHS[kind]} item={item as Owned} {projects} {run} reload={load} /></p>
			</section>

			{#if hosts.length}
				<section class="card" aria-label="VM hosting" data-vm-hosts>
					<h2><span class="badge vm">VM host</span> VM hosting</h2>
					<ul class="vm-hosts">
						{#each hosts as p (p.id)}
							<li>
								<span class="project"><span class="swatch" style="background: {COLORS[p.color]}"></span> {p.project_name}</span>
								<button class="danger" onclick={() => run(async () => { await dropVmHost(item as Owned, p); await load(); })} aria-label="Stop hosting VMs for {p.project_name}" title="Stop hosting VMs for {p.project_name}">×</button>
							</li>
						{/each}
					</ul>
				</section>
			{/if}

			<section class="card" aria-label="Power">
				<h2>Power</h2>
				<p><Cables {kind} {item} {cables} {supplies} sockets={(places['power-socket'] ?? []) as unknown as { id: number; name: string; shared_socket: boolean }[]} {run} reload={load} /></p>
			</section>
		</div>
	{/if}

	<Callout bind:text={error} />
</main>

<style>
	p {
		margin: 0 0 var(--space-3);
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
