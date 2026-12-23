<script lang="ts">
	import { putFresh } from '#lib/put-fresh';
	import { tick, untrack } from 'svelte';
	import Load from '#lib/Load.svelte';
	import { loadSection, loadTask } from '#lib/load.svelte';
	const task = <T,>(get: () => Promise<T>, apply: (data: T) => void) => loadTask(get, apply, () => { void goto('/login/'); });
	import { afterNavigate, goto } from '$app/navigation';
	import { page, type ReadonlyURL } from '$app/state';
	import { api, ApiError } from '#lib/api';
	import { connectedSupplies, fedItems, itemsAt, projectRows } from '#lib/detail-inventory';
	import PageHead from '#lib/PageHead.svelte';
	import { returnTo } from '#lib/nav';
	import { itemReserveHref, slotReserveHref } from '#lib/requests';
	import { editMountFields, heightU, mountFormOf, neighbours, newMountForm, placeFields, slotBlocker, type Kind, type Placed, type Rail } from '#lib/rack';
	import Back from '#lib/Back.svelte';
	import Stakes from '#lib/Stakes.svelte';
	import { unknownStakes, objectHolds, moveTargets } from '#lib/move';
	import RackFaces from '#lib/RackFaces.svelte';
	import { covers, type Milestone } from '#lib/milestones';
	import { pendingSlots, type Request } from '#lib/requests';
	import { formatURange, pendingAt } from '#lib/rack-planning';
	import { utcDay } from '#lib/dates';
	import Icon from '#lib/Icon.svelte';
	import MountFields from '#lib/MountFields.svelte';
	import ItemInfo from '#lib/ItemInfo.svelte';
	import Ownership from '#lib/Ownership.svelte';
	import Cables from '#lib/Cables.svelte';
	import { dropVmHost, ownerLabel, vmHosts, type Owned, type Project } from '#lib/ownership';
	import { overloads, POWER_UNITS, powerFields, racksInRoom, type Cable, type PowerItem, type Unit } from '#lib/power';
	import { COLORS, freeRuns, HOLDERS, keyOf, KIND_LABELS, locate, OBJ_PATHS, objectHref, PLACE_PATHS, placeHref, projectColor, type Entry, type Obj, type ObjKind, type Places } from '#lib/scope';
	import { errorText, named } from '#lib/text';
	import Callout from '#lib/Callout.svelte';
	import { ask, say } from '#lib/notice.svelte';
	import { canMove, canPlan, type Me, type Membership } from '#lib/roles';
	import Panel from '#lib/Panel.svelte';
	import { focusAfterRemove } from '#lib/focus';

	const today = utcDay();

	const kind = $derived(page.url.searchParams.get('kind') as ObjKind);
	const id = $derived(Number(page.url.searchParams.get('id')));
	let item = $state<Obj | null>(null);
	let invalidEdit = $state('');
	let missing = $state(false);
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
	let people = $state<{ id: number; display_name: string; email: string }[]>([]);
	// The page this one was opened from, where deleting the object returns (nav.ts returnTo).
	let origin: ReadonlyURL | undefined;
	afterNavigate(({ from }) => (origin ??= from?.url ?? page.url));

	let open = $state<'move' | null>(null);

	// Move form.
	let moveFilter = $state('');
	const targets = $derived(item ? moveTargets(HOLDERS[kind as keyof typeof HOLDERS], racks, places, item, moveFilter) : []);
	let moveTo = $state(''); // "<container kind>:<id>"
	let mv = $state(newMountForm());
	let moveConfirmation = $state<Stakes>();

	const editingProject = $derived(projects.find((p) => p.id === item?.project_id));
	const projectName = $derived(editingProject?.project_name ?? 'Its project');
	const editable = $derived(!!me && !!item && !editingProject?.closed && canMove(me, memberships, item.project_id));
	const connected = $derived(cables.filter((c) => c.consumer_kind === kind && c.consumer_id === id).length);
	const fed = $derived(kind === 'power-supply' ? cables.filter((c) => c.provider_kind === kind && c.provider_id === id).length : 0);
	const hostNames = $derived.by(() => hosts.map((p) => p.project_name));
	const powerAlerts = $derived(item ? overloads(kind, item as PowerItem, cables, supplies) : []);
	const holds = $derived.by(() => item ? objectHolds(kind, item, requests, events, today, hosts) : []);
	const holdReady = $derived.by(() => !requestLoad.loading && !eventLoad.loading && !projectLoad.loading && !requestLoad.error && !eventLoad.error && !projectLoad.error);
	const pendingReservation = $derived(requests.find((r) => r.status === 'pending' && r.type === 'item-reservation' && r.item_kind === kind && r.item_id === id));
	const pendingVM = $derived(requests.find((r) => r.status === 'pending' && r.type === 'vm' && r.server_id === id && kind === 'server'));
	const leads = $derived(memberships.filter((m) => m.account_id !== me?.id &&
		(m.project_id === item?.project_id || hosts.some((p) => p.id === m.project_id))
		&& (m.role === 'project-manager' || m.role === 'system-engineer')
	).map((m) => {
		const person = people.find((p) => p.id === m.account_id);
		return person?.display_name || person?.email || `Account #${m.account_id}`;
	}));
	const unknown = $derived.by(() => unknownStakes(!!requestLoad.error, !!eventLoad.error, !!cableLoad.error));
	const stakes = $derived.by(() => {
		const lines = [...unknown];
		if (requestLoad.loading || eventLoad.loading || projectLoad.loading || cableLoad.loading) lines.push('Holds or power connections are still loading.');
		if (projectLoad.error) lines.push('VM hosts unknown: projects could not load.');
		if (hostNames.length) lines.push('Hosts VMs for ' + hostNames.join(', ') + '.');
		if (!cableLoad.error && !cableLoad.loading) {
			if (connected) lines.push('Connected power cables: ' + connected + '.');
			if (fed) lines.push('Items powered by this supply: ' + fed + '.');
		}
		const contacts = [...new Set(leads)].join(', ') || 'the project manager or system engineers';
		return holds.length || lines.length ? { holds, lines, contacts, retry: unknown.length || projectLoad.error ? retryStakes : undefined } : undefined;
	});
	let editing = $state<'details' | 'power' | null>(null);
	let ed = $state({ name: '', mount: newMountForm(), powerMode: 'single', powerValue: null as number | null, powerUnit: 'W' as Unit });
	let originalEdit: typeof ed;
	let moved = $state<{ previous: Obj; from: string; to: string } | null>(null);
	let moving = $state(false);

	const entry = $derived(item && ({ kind, item } as Entry));
	const loc = $derived(entry ? locate(entry, [...racks.map((r): Entry => ({ kind: 'rack', item: r })), entry], places) : {});
	const hosts = $derived(item ? vmHosts(item.tags, projects) : []);
	const inRack = $derived(item?.parent_type === 'rack' ? racks.find((r) => r.id === item!.parent_id) : undefined);
	const near = $derived.by(() => neighbours(around, `${kind}:${id}`));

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

	const itemLoad = task(async () => {
		try {
			return await api<Obj>('GET', `${OBJ_PATHS[kind]}/${id}`);
		} catch (err) {
			if (err instanceof ApiError && err.status === 404) return null;
			throw err;
		}
	}, (value) => {
		missing = value === null;
		if (value) {
			setItem(value);
			return nearbyLoad.run();
		}
		item = null;
	});
	const rackLoad = task(() => api<Obj[]>('GET', 'racks'), (value) => { racks = value; });
	const projectLoad = task(() => api<Project[]>('GET', 'projects?include_closed=true'), (value) => { projects = value; });
	const loadSupplies = () => api<PowerItem[]>('GET', 'power-supplies');
	const cableLoad = task(() => api<Cable[]>('GET', 'power-cables'), (value) => { cables = value; });
	const requestLoad = task(() => api<Request[]>('GET', 'requests'), (value) => { requests = value; });
	const eventLoad = task(() => projectRows<Milestone>('milestone-events', [item?.project_id, inRack?.project_id, ...mounted.map(({ item }) => item.project_id)]), (value) => { events = value; });
	const retryStakes = loadSection({ requestLoad, eventLoad, cableLoad, projectLoad }).run;
	const peopleLoad = task(() => api<typeof people>('GET', 'people'), (value) => { people = value; });
	const memberLoad = task(() => projectRows<Membership>('project-memberships', [item?.project_id, ...hosts.map((p) => p.id)]), (value) => { memberships = value; });
	const fileableLoad = task(() => api<Project[]>('GET', 'me/projects'), (value) => { fileable = value; });
	const meLoad = task(() => api<Me>('GET', 'me'), (value) => { me = value; });

	const placeLoads = Object.entries(PLACE_PATHS).map(([name, path]) => ({
		path,
		task: task(() => api<Places[string]>('GET', path), (value) => { places[name] = value; })
	}));
	let peers = $state<Entry[]>([]);
	const nearbyLoad = task(() => {
		if (!item) return Promise.resolve([]);
		return itemsAt(item.parent_type === 'rack' ? ['server', 'equipment', 'power-supply'] : [kind], item);
	}, (value) => { peers = value; });
	const nearby = $derived(item ? peers.filter(({ item: other }) =>
		other.parent_type === item?.parent_type && other.parent_id === item?.parent_id) : []);
	const mounted = $derived(item?.parent_type === 'rack' ? nearby as Placed[] : []);
	const around = $derived(item?.parent_type === 'rack' ? nearby : nearby.filter((e) => e.kind === kind));
	let fedObjects = $state<Entry[]>([]);
	const powerLoad = task(() => Promise.all([
		fedItems(cables, new Set(kind === 'power-supply' ? [id] : []), new Set()),
		connectedSupplies(cables, new Set([`${kind}:${id}`]), new Set())
	]), ([fed, providers]) => { fedObjects = fed; supplies = providers; });
	let destination = $state<Entry[]>([]);
	const destinationLoad = task(() => itemsAt(['server', 'equipment', 'power-supply'], { parent_type: 'rack', parent_id: moveRack!.id }),
		(value) => { destination = value; });
	const sameRack = $derived(!!moveRack && moveRack.id === inRack?.id);
	const destinationBusy = $derived(!!moveRack && (sameRack
		? nearbyLoad.loading || !!nearbyLoad.error
		: destinationLoad.loading || !!destinationLoad.error));
	const destinationContents = $derived((sameRack ? mounted : destination)
		.filter((e) => keyOf(e as Entry) !== `${kind}:${id}`) as Placed[]);
	$effect(() => {
		if (!item || itemLoad.loading || rackLoad.loading || nearbyLoad.loading) return;
		void item.project_id;
		void mounted;
		void inRack;
		untrack(() => { void eventLoad.run(); });
	});
	$effect(() => {
		if (!item || itemLoad.loading || projectLoad.loading) return;
		void item.project_id;
		void hosts;
		untrack(() => { void memberLoad.run(); });
	});
	$effect(() => {
		if (!item || itemLoad.loading || cableLoad.loading) return;
		void cables;
		untrack(() => { void powerLoad.run(); });
	});

	function pickMoveTarget(target: string) {
		moveTo = target;
		mv.uPosition = null as unknown as number;
		destination = [];
		if (moveRack && !sameRack) void destinationLoad.run();
	}
	const pending = $derived(moveRack ? pendingSlots(requests, moveRack.id) : []);
	const openRuns = $derived.by(() => {
		if (!moveRack || (kind === 'power-supply' && (mv.mountMode === '0u' || moveRack.shape === '2-posts'))) return [];
		const rails = kind === 'power-supply' ? ['rear'] as const : moveRack.shape === '2-posts' ? ['front'] as const : ['front', 'rear'] as const;
		const full = kind !== 'power-supply' && mv.depth === 'full';
		return rails.flatMap((rail) => freeRuns(moveRack.height!, destinationContents, pending, full ? undefined : rail)
			.filter((run) => run.size >= mv.size)
			.map((run) => ({ run, rail })));
	});
	const pendingMove = $derived(mv.uPosition == null || !moveRack || (kind === 'power-supply' && mv.mountMode === '0u') ? [] :
		[...new Set((kind === 'power-supply' ? ['rear'] as const : mv.depth === 'full' ? ['front', 'rear'] as const : [mv.rail as 'front' | 'rear'])
			.flatMap((rail) => pendingAt(pending, mv.uPosition, rail, mv.size)))]);
	async function load() {
		await Promise.allSettled([itemLoad.run(), rackLoad.run(), projectLoad.run(), cableLoad.run(), requestLoad.run(), fileableLoad.run(), meLoad.run(), peopleLoad.run(), ...placeLoads.map(({ task }) => task.run())]);
	}

	function setItem(it: Obj) {
		item = it;
		moveTo = '';
		resetEditor(it);
		mv = { ...ed.mount };
	}

	function resetEditor(it: Obj) {
		const mount = kind === 'non-rack-equipment' ? newMountForm() : mountFormOf({ kind, item: it } as Placed);
		const declared = kind === 'power-supply' ? it.maximum_draw : it.power_usage;
		ed = { name: it.name, mount, powerMode: it.power_mode ?? 'single', powerValue: declared?.value ?? null, powerUnit: declared?.unit ?? 'W' };
		originalEdit = $state.snapshot(ed);
		invalidEdit = '';
	}

	// Another object's page is this same component with another query: load again.
	$effect(() => {
		if (kind === 'rack') return void goto(`/rack/?id=${id}`, { replace: true });
		[item, editing, open, moved, missing] = [null, null, null, null, false];
		if (!Object.hasOwn(HOLDERS, kind) || !id) return void (missing = true);
		untrack(() => { void run(load); });
	});

	function save(e: SubmitEvent) {
		e.preventDefault();
		const form = e.currentTarget as HTMLFormElement;
		const invalid = form.querySelector<HTMLInputElement>(':invalid');
		invalidEdit = invalid?.id ?? '';
		if (invalid) {
			invalid.focus();
			return;
		}
		const details = editing === 'details';
		const edited = $state.snapshot(ed);
		const original = originalEdit;
		run(async () => {
			await putFresh<Obj>(`${OBJ_PATHS[kind]}/${id}`, (fresh) => {
				const placed = fresh.parent_type === 'rack' && fresh.u_position != null;
				const fields = (values: typeof ed): Record<string, unknown> => details
					? { name: values.name, ...(kind === 'non-rack-equipment' ? {} : editMountFields(kind as Kind, values.mount, placed)) }
					: powerFields(kind, values.powerMode, values.powerValue, values.powerUnit);
				const before = fields(original);
				const change = Object.fromEntries(Object.entries(fields(edited)).filter(([key, value]) => JSON.stringify(value) !== JSON.stringify(before[key])));
				// Changing depth to half at the current position also needs the selected rail.
				if (placed && change.depth === 'half') change.rail = edited.mount.rail;
				if (placed && fresh.parent_id === item?.parent_id && kind !== 'power-supply' && kind !== 'non-rack-equipment' &&
					('size' in change || 'size_u' in change || 'depth' in change || 'rail' in change)) {
					const next = { ...fresh, ...change };
					const blocker = slotBlocker(
						{ u: fresh.u_position!, size: heightU({ kind, item: next } as Placed), rails: next.depth === 'full' ? ['front', 'rear'] : [next.rail as Rail] },
						mounted.filter((p) => p.item.u_position != null && keyOf(p as Entry) !== `${kind}:${id}`)
					);
					if (blocker) throw new Error(`${blocker.item.name} is in the way at this position. Use Move to pick a free one.`);
				}
				return change;
			});
			await load();
			await stopEdit();
			say(`${item!.name} saved.`);
		});
	}

	function position(it: Obj): string {
		const place = it.parent_type === 'rack' ? racks.find((r) => r.id === it.parent_id) : places[it.parent_type]?.find((p) => p.id === it.parent_id);
		const where = named(it.parent_type, place?.name ?? `#${it.parent_id}`);
		if (it.u_position == null) return it.mount_mode === '0u' ? `${where}, 0U` : where;
		const size = heightU({ kind, item: it } as Placed);
		return `${where}, ${formatURange({ from: it.u_position, to: Math.max(it.u_position, Math.floor(it.u_position + size - 0.5)) })}${it.rail ? `, ${it.rail} rail` : ''}`;
	}

	function move(e: SubmitEvent) {
		e.preventDefault();
		if (!item || moving || destinationBusy || (stakes && !moveConfirmation?.validate())) return;
		let previous = $state.snapshot(item);
		const [parent_type, pid] = moveTo.split(':');
		const mount = kind === 'non-rack-equipment' ? {} : placeFields(kind as Kind, parent_type === 'rack' ? mv : null);
		void run(async () => {
			moving = true;
			try {
				const saved = await putFresh<Obj>(`${OBJ_PATHS[kind]}/${id}`, (fresh) => {
					previous = fresh;
					return { parent_type, parent_id: Number(pid), ...mount };
				});
				moved = { previous, from: position(previous), to: position(saved) };
				await load();
				open = null;
				say(`${saved.name} moved from ${moved.from} to ${moved.to}.`);
			} finally {
				moving = false;
			}
		});
	}

	async function moveBack() {
		if (!item || !moved || moving) return;
		const { previous, from } = moved;
		if (!(await ask(`Move ${item.name} back to ${from}?`, '', 'Move back', 'default', { stakes }))) return;
		await run(async () => {
			moving = true;
			try {
				const mount = kind === 'non-rack-equipment' ? {} : placeFields(kind as Kind, previous.parent_type === 'rack' ? mountFormOf({ kind, item: previous } as Placed) : null);
				const restored = await putFresh<Obj>(`${OBJ_PATHS[kind]}/${id}`, { parent_type: previous.parent_type, parent_id: previous.parent_id, ...mount });
				moved = null;
				await load();
				say(`${restored.name} moved back to ${from}.`);
			} finally {
				moving = false;
			}
		});
	}

	function startEdit(card: 'details' | 'power') {
		if (item) resetEditor(item);
		editing = card;
	}
	// The Edit button is re-created when the form closes, so Panel cannot give focus back to it.
	const stopEdit = async () => {
		const card = editing;
		editing = null;
		await tick();
		document.querySelector<HTMLElement>(`[data-edit="${card}"]`)?.focus();
	};

	const copyName = () => run(async () => {
		await navigator.clipboard.writeText(item!.name);
		say('Name copied.');
	});

	async function stopHosting(p: Project, button: HTMLButtonElement) {
		if (!(await ask(`Stop hosting VMs for ${p.project_name}?`, `${item!.name} loses its ${p.tag}::vm relation. Hosting again takes a new approved request.`, 'Stop hosting'))) return;
		const actions = Array.from(document.querySelectorAll<HTMLButtonElement>('[data-stop-hosting]'));
		run(async () => {
			await dropVmHost(item as Owned, p);
			await load();
			await tick();
			focusAfterRemove(actions, button, document.getElementById('object-title'));
			say(`${item!.name} no longer hosts VMs for ${p.project_name}.`);
		});
	}

	async function remove() {
		if (!item) return;
		const name = item.name;
		const consequences = [`Deleting ${name} cannot be undone.`];
		if (connected || fed || cableLoad.error || cableLoad.loading) consequences.push('All its power connections will be removed.');
		if (hostNames.length) consequences.push('It will stop hosting these VMs.');
		if (!(await ask(`Delete ${name}?`, consequences.join(' '), 'Delete', 'danger', { stakes }))) return;
		await run(async () => {
			await api('DELETE', `${OBJ_PATHS[kind]}/${id}`);
			say(`${name} deleted.`);
			await goto(returnTo(origin, page.url), { replace: true });
		});
	}

	function filingReturn(href: string) {
		return `${href}&return=object`;
	}

</script>

<svelte:head><title>{item?.name ?? 'Object'} - Re::Rack</title></svelte:head>

<main>
	{#if item && entry}
		<PageHead {open} may={editable} onmove={() => (open = open === 'move' ? null : 'move')} ondelete={remove}
			reserve={!pendingVM && slotReserveHref(kind, item, fileable) ? filingReturn(slotReserveHref(kind, item, fileable)!) : null} reserveLabel="VM hosting reservation">
			{#snippet moreActions()}
				{@const reserve = pendingReservation || !item ? null : itemReserveHref(kind, item, fileable)}
				{#if reserve}<a class="button" href={filingReturn(reserve)} data-reserve><Icon name="calendar" /> Make a reservation</a>{/if}
			{/snippet}
			<h1 class="mono" id="object-title" tabindex="-1">{item.name}</h1>
			<p class="row muted">
				<span class="badge" data-kind>{KIND_LABELS[kind]}</span>
				<span><span class="swatch" style="background: {projectColor(item.project_id, projects)}"></span> {projectName === 'Its project' ? ownerLabel(item.project_id ?? null, projects) : projectName}</span>
				<button type="button" class="icon" onclick={copyName} aria-label="Copy name" title="Copy name"><Icon name="template" size={16} /></button>
			</p>
		</PageHead>
		<Load quiet label="Object details" tasks={{
			Object: itemLoad, Racks: rackLoad, Projects: projectLoad,
			'Power cables': cableLoad, Requests: requestLoad, Milestones: eventLoad, People: peopleLoad,
			'Project roles': memberLoad, 'Available projects': fileableLoad, 'Object permissions': meLoad,
			...Object.fromEntries(placeLoads.map(({ path, task }) => [path.replaceAll('-', ' '), task])),
			'Nearby items': nearbyLoad, 'Connected objects': powerLoad
		}} />
		{#if requestLoad.loading || eventLoad.loading}
			<p class="muted" aria-busy="true">Checking holds…</p>
		{/if}
		{#each unknown as message}<p class="muted">{message}</p>{/each}
		{#if holds.length || powerAlerts.length}
			<ul class="strip" aria-label="Object holds" data-reservation>
				{#each powerAlerts as alert (alert.id)}
					<li class="over" data-power-alert><a href={kind === 'power-supply' ? '#power' : objectHref({ kind: 'power-supply', item: alert })}>{alert.label}</a></li>
				{/each}
				{#each holds as hold}
					<li class:upcoming={hold.upcoming}><a href={hold.href}>{hold.label}</a><span class="tabular">{hold.window}</span></li>
				{/each}
			</ul>
		{:else if holdReady && !unknown.length}
			<p class="muted">Nothing holds this object</p>
		{/if}
		{#if near.prev || near.next}
			<nav class="row neighbours" aria-label="Neighbouring objects" data-neighbours>
				{#if near.prev}<a href={objectHref(near.prev)}>Previous · <span class="mono">{near.prev.item.name}</span></a>{/if}
				{#if near.next}<a href={objectHref(near.next)}>Next · <span class="mono">{near.next.item.name}</span></a>{/if}
			</nav>
		{/if}
		{#if moved}
			<p class="row" role="status">Moved from {moved.from} to {moved.to}. {#if editable}<button class="small" disabled={moving} onclick={moveBack}>Move back</button>{/if}</p>
		{/if}
		{#if open === 'move'}
			<Panel onclose={() => (open = null)}><form class="card panel" onsubmit={move} aria-label="Move">
				<h2>Move <span class="mono">{item.name}</span></h2>
				<label>Filter targets <input type="search" placeholder="building, room or name" bind:value={moveFilter} /></label>
				<label>
					Move to
					<select required aria-label="Move to" bind:value={() => moveTo, pickMoveTarget}>
						<option value="" disabled>{targets.length ? 'pick a target' : 'no target matches'}</option>
						{#each targets as group (group.label)}
							<optgroup label={group.label}>
								{#each group.options as option (option.value)}<option value={option.value}>{option.label}</option>{/each}
							</optgroup>
						{/each}
					</select>
				</label>
				{#if moveRack}
					<MountFields kind={kind as Kind} bind:form={mv} rack={moveRack as { height: number; shape: string }} placeOnly />
					{#if destinationBusy}
						<Load task={sameRack ? nearbyLoad : destinationLoad} label="Destination rack contents" />
					{:else}
						<div class="destination">
							<RackFaces rack={moveRack} contents={destinationContents} {projects} compact preview proposed={pending} {openRuns}
								onrun={(u, rail) => { mv.uPosition = u; if (kind !== 'power-supply' && mv.depth !== 'full') mv.rail = rail; }} />
							{#if pendingMove.length}<p class="hint">Overlaps pending {pendingMove.join(', ')}.</p>{/if}
						</div>
					{/if}
				{/if}
				{#if stakes}
					{#key JSON.stringify([moveTo, mv, stakes])}
						<Stakes data={stakes} bind:this={moveConfirmation} />
					{/key}
				{/if}
				<button class="primary" disabled={moving || destinationBusy}>Move {item.name}</button>
				<button type="button" onclick={() => (open = null)}>Cancel</button>
			</form></Panel>
		{/if}
		<div class="grid">
			<div class="card-stack">
			<section class="card" aria-label="Details">
				<div class="card-head"><h2>Details</h2>{#if editable && editing !== 'details'}<button type="button" class="small" data-edit="details" onclick={() => startEdit('details')}>Edit</button>{/if}</div>
				{#if editing === 'details'}
					<Panel onclose={stopEdit}><form onsubmit={save} novalidate aria-label="Edit details">
						<label>Name <input id="object-name" class="mono" aria-invalid={invalidEdit === 'object-name'} aria-describedby={invalidEdit === 'object-name' ? 'object-name-error' : undefined} required bind:value={ed.name} />{#if invalidEdit === 'object-name'}<span class="field-error" id="object-name-error">Enter a name.</span>{/if}</label>
						{#if kind !== 'non-rack-equipment'}
							<MountFields kind={kind as Kind} bind:form={ed.mount} rack={inRack as { height: number; shape: string } | undefined} mounted={item.parent_type === 'rack'} fixedPlace pickRail={item.depth === 'full' && item.u_position != null} {invalidEdit} />
							<p class="hint">Use Move to change the position or rail.{#if item.parent_type === 'rack' && item.depth}{' '}Depth changes in place when the other rail is free there.{/if}</p>
						{/if}
						<p class="row"><button class="primary">Save</button><button type="button" onclick={stopEdit}>Cancel</button></p>
					</form></Panel>
				{:else}
					<ItemInfo own {entry} {projects} {today} />
				{/if}
			</section>

			<section class="card owner-card" aria-label="Project and tags">
				{#if projectLoad.loading || memberLoad.loading}
					<p class="muted" aria-busy="true">Loading project and tags…</p>
				{:else}
					<Ownership inlineCard projectStakes={stakes} {editable} path={OBJ_PATHS[kind]} item={item as Owned} {projects} {run} reload={load} />
				{/if}
			</section>

			{#if hosts.length}
				<section class="card" aria-label="VM hosting" data-vm-hosts>
					<h2>VM hosting</h2>
					<ul class="vm-hosts">
						{#each hosts as p (p.id)}
							<li>
								<span class="project"><span class="swatch" style="background: {COLORS[p.color]}"></span> {p.project_name}</span>
								{#each holds.filter((hold) => hold.label.startsWith(`VM hosting for ${p.project_name} · `)) as hold (hold.href)}
									<span class="tabular">{hold.window} · <a href={hold.href}>{hold.label.split(' · ')[1]}</a></span>
								{/each}
								{#if me && !p.closed && !editingProject?.closed && canPlan(me, memberships, p.id)}<button class="small" data-stop-hosting onclick={(e) => stopHosting(p, e.currentTarget)} aria-label="Stop hosting VMs for {p.project_name}">Stop hosting</button>{/if}
							</li>
						{/each}
					</ul>
				</section>
			{/if}

			<section class="card" id="power" aria-label="Power">
				<div class="card-head"><h2>Power</h2>{#if editable && editing !== 'power'}<button type="button" class="small" data-edit="power" onclick={() => startEdit('power')}>Edit</button>{/if}</div>
				{#if editing === 'power'}
					<Panel onclose={stopEdit}><form onsubmit={save} aria-label="Edit power">
						<label>Power input <select bind:value={ed.powerMode}><option value="single">Single (1 cable)</option><option value="redundant">Redundant (1–2 cables)</option></select></label>
						<div class="draw">
							<label>{kind === 'power-supply' ? 'Maximum draw' : 'Power draw'} <input type="number" min="0" step="any" placeholder="Optional" bind:value={ed.powerValue} /></label>
							<select aria-label="Unit" bind:value={ed.powerUnit}>{#each POWER_UNITS as u (u)}<option>{u}</option>{/each}</select>
						</div>
						<p class="row"><button class="primary">Save</button><button type="button" onclick={stopEdit}>Cancel</button></p>
					</form></Panel>
				{:else if cableLoad.loading || powerLoad.loading || placeLoads.some(({ path, task }) => path === PLACE_PATHS['power-socket'] && task.loading)}
					<p class="muted" aria-busy="true">Loading power connections…</p>
				{:else}
					<Cables capacityUnknown={!!cableLoad.error || cableLoad.loading} cardPower {editable} {kind} {item} {cables} {supplies} {loadSupplies} {racks} objects={fedObjects} sockets={(places['power-socket'] ?? []) as unknown as { id: number; name: string; shared_socket: boolean; room_id?: number }[]}
						rooms={loc.room ? places.room ?? [] : []} roomId={loc.room?.id} nearRacks={racksInRoom(racks, places['rack-space'] ?? [], loc.room?.id)} {run} reload={load} />
				{/if}
			</section>
			</div>
			<section class="card location" aria-label="Location">
				<h2>Location</h2>
				{#if rackLoad.loading || placeLoads.some(({ task }) => task.loading)}
					<p class="muted" aria-busy="true">Loading location…</p>
				{:else}
					<p data-location>
						{#if loc.rack}
							Mounted in <a href={placeHref(loc)}>{named('rack', loc.rack.name)}</a>,
							{#if item.u_position != null}<span class="mono">U{item.u_position}</span>, {item.rail ? `${item.rail} rail` : kind === 'power-supply' ? 'rear rail' : 'both rails'}{:else}{item.mount_mode === '0u' ? 'on the frame (0U)' : 'not placed'}{/if}{#if loc.room}, {named('room', loc.room.name)}{/if}{#if loc.floor}, {loc.floor.name}{/if}{#if loc.building}, {loc.building.name}{/if}.
						{:else if placeHref(loc)}
							{kind === 'non-rack-equipment' && item.parent_type === 'table' ? 'On' : 'In'}
							<a href={placeHref(loc)}>{named(item.parent_type, loc.holder?.name ?? '')}</a>{#if loc.room}, {named('room', loc.room.name)}{/if}, {loc.floor?.name}, {loc.building?.name}.
						{:else}
							In {named(item.parent_type, loc.holder?.name ?? String(item.parent_id))}.
						{/if}
					</p>
					{#if inRack}
						<p><a href="/rack-view/?name={encodeURIComponent(item.name)}" data-rack-view>Rack view</a></p>
						<!-- Its rack, every other item dimmed: where it sits among them. -->
						<RackFaces rack={inRack} contents={mounted} {projects} compact currentRack subject={keyOf(entry)} lit={new Set([keyOf(entry)])} milestones={events.filter((ev) => covers(ev, today))} />
					{/if}
				{/if}
			</section>

		</div>
	{:else}
		<Back />
		<h1>Object</h1>
		{#if missing}
			<p data-missing>
				{#if !Object.hasOwn(HOLDERS, kind)}This link names {kind ? `an unknown kind of object, “${kind}”` : 'no kind of object'}.
				{:else if !id}This link names no {KIND_LABELS[kind].toLowerCase()} id.
				{:else}No {KIND_LABELS[kind].toLowerCase()} with id {id}: it may have been deleted.{/if}
			</p>
			<p><a href="/device-list/">Open the device list</a></p>
		{:else}<Load task={itemLoad} label="Object" />{/if}
	{/if}

	<Callout bind:text={error} />
</main>

<style>
	p {
		margin: 0 0 var(--space-3);
	}
	.grid { align-items: start; }
	.card-stack { display: grid; gap: var(--space-5); min-width: 0; }
	.location { min-width: 0; }
	/* The grid gap spaces the cards; the heading and its Edit button share one line. */
	.card-stack > :global(.card) { margin-bottom: 0; }
	.destination { flex-basis: 100%; min-width: 0; }
	.neighbours { margin-bottom: var(--space-4); }
	:global(.head [data-reserve]) { min-height: 24px; }
	@media (pointer: coarse) {
		:global(.head [data-reserve]) { min-height: 44px; }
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
		list-style: none;
		margin: var(--space-2) 0 var(--space-4);
		padding: var(--space-2) var(--space-3);
		border: 1px solid var(--warning-line);
		border-radius: var(--radius);
		background: var(--warning-soft);
	}
	.strip li {
		display: flex;
		flex-wrap: wrap;
		gap: 0 var(--space-2);
	}
	.strip .tabular {
		white-space: nowrap;
	}
	/* Not begun yet: quieter than what holds it now. */
	.strip .upcoming {
		color: var(--muted);
	}
	.strip .over a {
		color: var(--danger-text);
		font-weight: 650;
	}
	.panel {
		margin-top: var(--space-3);
		padding: var(--space-5);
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
		flex-wrap: wrap;
		gap: var(--space-2);
		padding: var(--space-1) 0;
	}
	.vm-hosts .project {
		font-weight: 600;
	}
</style>
