<script lang="ts">
	// Reservation requests (SPEC §5, §9): the tables, and "Make a reservation" above them, a
	// modal whose first step picks the type (rack-space, rack position, VM hosting) and then
	// shows that type's fields. `?type=` opens it on a type (`&rack=`/`&server=` picking that
	// rack-position's rack or vm's server: slotReserveHref). An object's "Make a reservation"
	// (reserveHref) opens it on `?type=item-reservation&kind=&id=`: no picker, that object
	// named and its project pre-picked, only the window left to fill.
	import Icon from '#lib/Icon.svelte';
	import { onMount, untrack } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError, getToken } from '#lib/api';
	import Bell from '#lib/Bell.svelte';
	import type { Project } from '#lib/ownership';
	import { newMountForm, railsOf, slotFromQuery, SOCKET_TYPES, type Kind, type Placed, type Rail } from '#lib/rack';
	import { OBJ_PATHS, projectColor, type Obj, type ObjKind } from '#lib/scope';
	import RackFaces from '#lib/RackFaces.svelte';
	import type { IconName } from '#lib/icons';
	import { formatDate } from '#lib/dates';
	import { clash, conflicts, decisions, itemReservationRequest, itemReserveHref, rackFilingProjects, slotOf, pickedId, rackPositionRequest, rackProject, releaseOn, rackSpaceRequest, splitRequests, targetOf, typeOf, TYPES, vmRequest, type Filing, type Request } from '#lib/requests';
	import { errorText } from '#lib/text';
	import Callout from '#lib/Callout.svelte';
	import { ask, say } from '#lib/notice.svelte';

	type Rack = { id: number; name: string; height: number; shape: string; parent_type: string; parent_id: number; project_id: number | null; tags: string[] };

	let me = $state(0);
	let requests = $state<Request[]>([]);
	let projects = $state<Project[]>([]); // every project, to name a request's
	let fileable = $state<Project[]>([]); // the ones the reader holds a role on, the only ones to file against
	let racks = $state<Rack[]>([]);
	let rackSpaces = $state<{ id: number; name: string }[]>([]);
	let hosts = $state<{ id: number; name: string }[]>([]); // internal servers, the ones a vm request may target
	let error = $state('');
	let loaded = $state(false); // the first load came back: an empty list is truly empty

	const freeRackSpaces = $derived(rackSpaces.filter((s) => !racks.some((r) => r.parent_type === 'rack-space' && r.parent_id === s.id)));
	const split = $derived(splitRequests(requests, me));
	const clashes = $derived(conflicts(requests));
	const projectName = (id: number) => projects.find((p) => p.id === id)?.project_name ?? `project ${id}`;

	const PICKER: Record<(typeof TYPES)[number], { icon: IconName; label: string }> = {
		'rack-space': { icon: 'rack', label: 'Rack space reservation' },
		'rack-position': { icon: 'server', label: 'Server position reservation' },
		vm: { icon: 'vm', label: 'VM hosting reservation' }
	};
	let dialog: HTMLDialogElement;
	let open = $state(false); // the modal is: its refusals show in it, not behind it
	// Only main's callout clears itself: a refusal in the open modal stays next to its form.
	let type = $state<Request['type'] | ''>('');

	// Shared by every type.
	let filing = $state<Filing>({ projectId: 0, name: '', from: '', to: '' });
	// rack-space form
	let rackSpaceId = $state(0);
	let height = $state(42);
	let shape = $state('4-posts');
	// rack-position form
	let rackId = $state(0);
	let kind = $state<Kind>('server');
	let m = $state(newMountForm());
	const eligibleRacks = $derived(racks.filter((r) => rackFilingProjects(r, fileable).length));
	const rack = $derived(eligibleRacks.find((r) => r.id === rackId));
	const filingProjects = $derived(type === 'rack-position' && rack ? rackFilingProjects(rack, fileable) : fileable);
	const twoPosts = $derived(rack?.shape === '2-posts');
	// Picking a rack picks its project too, when it has one the filer may file for (not internal),
	// and loads what it holds, to draw it with the slot asked for.
	let contents = $state<Placed[]>([]);
	function pickRack(id: number) {
		rackId = id;
		const owner = rack ? rackProject(rack, fileable) : 0;
		if (owner) filing.projectId = owner;
		if (twoPosts) m.rail = 'front';
		contents = [];
		if (!rack) return;
		run(async () => {
			const kinds = ['server', 'equipment', 'power-supply'] as const;
			const lists = await Promise.all(kinds.map((k) => api<Obj[]>('GET', OBJ_PATHS[k]).then((l) => l.map((item) => ({ kind: k, item }) as Placed))));
			if (rackId === id) contents = lists.flat().filter((p) => p.item.parent_type === 'rack' && p.item.parent_id === id);
		});
	}
	function pickSlot(u: number, rail: Rail) {
		m.uPosition = u;
		m.rail = rail;
	}
	// The slot the form asks for, as RackFaces draws it.
	const proposed = $derived.by(() => {
		const u = kind === 'power-supply' && m.mountMode === '0u' ? null : m.uPosition;
		if (u == null) return null;
		const item = { kind, item: { u_position: u, depth: m.depth, rail: m.rail } } as unknown as Placed;
		return { u, size: m.size, rails: railsOf(item), label: filing.name || 'new' };
	});
	// vm form
	let serverId = $state(0);
	// item-reservation: the object it reserves, set from the query only
	let target = $state<{ kind: ObjKind; item: Obj } | null>(null);
	// A "Release on" the new "Reserve from" now passes is cleared, to be picked again. On a
	// "Reserve from" change only: typing a year into "Release on" passes through 0002, 0020...
	// (an earlier day typed there is the input's own min refusal).
	$effect(() => {
		const from = filing.from;
		untrack(() => (filing.to = releaseOn(from, filing.to)));
	});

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
		[{ id: me }, requests, projects, fileable, racks, rackSpaces, hosts] = await Promise.all([
			api<{ id: number }>('GET', 'me'),
			api<Request[]>('GET', 'requests'),
			api<Project[]>('GET', 'projects'),
			api<Project[]>('GET', 'me/projects'),
			api<Rack[]>('GET', 'racks'),
			api<{ id: number; name: string }[]>('GET', 'rack-spaces'),
			api<{ id: number; name: string }[]>('GET', 'servers?tag=internal')
		]);
		loaded = true;
	}

	// An object's "Make a reservation": that object and its project; without one, no item-reservation.
	// An internal rack's or server's (slotReserveHref): that rack or server picked, `?rack=`/`?server=`.
	async function prefill(q: URLSearchParams) {
		if (type === 'rack-position') {
			pickRack(pickedId(q, 'rack', eligibleRacks));
			if (rack) {
				const slot = slotFromQuery(q);
				pickSlot(slot.u, twoPosts ? 'front' : slot.rail);
			}
		}
		if (type === 'vm') serverId = pickedId(q, 'server', hosts);
		if (type === 'rack-space') rackSpaceId = pickedId(q, 'rack_space', freeRackSpaces);
		const k = q.get('kind') ?? '';
		if (type !== 'item-reservation') return;
		if (!Object.hasOwn(OBJ_PATHS, k)) return void (type = '');
		const item = await api<Obj>('GET', `${OBJ_PATHS[k as ObjKind]}/${Number(q.get('id'))}`);
		if (!itemReserveHref(k, item, fileable)) {
			type = '';
			error = 'This object cannot be reserved. It needs to belong to one of your projects and have no reservation window.';
			return;
		}
		target = { kind: k as ObjKind, item };
		filing.projectId = item.project_id!;
	}

	onMount(() => {
		if (!getToken()) return void goto('/login/');
		run(async () => {
			await load();
			type = typeOf(page.url.searchParams);
			if (!type) return;
			await prefill(page.url.searchParams);
			if (!type) return;
			dialog.showModal();
			open = true;
		});
	});

	async function file(e: SubmitEvent) {
		e.preventDefault();
		const body =
			type === 'rack-space'
				? rackSpaceRequest(filing, rackSpaceId, height, shape)
				: type === 'vm'
					? vmRequest(filing, serverId)
					: type === 'item-reservation' && target
						? itemReservationRequest(filing, target.kind, target.item.id)
						: rackPositionRequest(filing, rackId, kind, m);
		// Overlapping pending requests may both be filed (SPEC §5): the filer is told, and both rows say so.
		const over = requests.filter((r) => r.status === 'pending' && clash(body as unknown as Request, r)).map((r) => `#${r.id}`);
		if (over.length && !(await ask(`This overlaps pending request ${over.join(', ')}`, 'Both stay pending, each marked as conflicting: whoever decides picks one. File it anyway?', 'File anyway'))) return;
		run(async () => {
			const made = await api<Request>('POST', 'requests', body);
			[filing.name, type] = ['', ''];
			dialog.close();
			await load();
			say(`Request #${made.id} filed: it waits for a system engineer or project manager of its project.`);
		});
	}

	// An override undoes the other lead's decision: asked first, naming what follows.
	async function decide(r: Request, verb: 'approve' | 'reject') {
		const what = `request #${r.id}`;
		if (r.status !== 'pending') {
			const follows =
				verb === 'approve'
					? 'The earlier rejection is replaced, and the request is carried out as filed.'
					: r.type === 'vm'
						? 'The earlier approval is replaced: the server no longer hosts the project’s VMs.'
						: r.type === 'item-reservation'
							? 'The earlier approval is replaced: the reservation window comes off the object.'
							: `The earlier approval is replaced: the ${r.item_kind}${r.item?.name ? ` ${r.item.name}` : ''} it placed is deleted.`;
			if (!(await ask(`Override: ${verb} ${what}?`, follows, verb === 'reject' ? 'Override: reject' : 'Override: approve'))) return;
		}
		run(async () => {
			await api('POST', `requests/${r.id}/${verb}`);
			await load();
			say(`Request #${r.id} ${verb === 'approve' ? 'approved' : 'rejected'}.`);
		});
	}
	// Deleting a request undoes nothing: an approved one's item stays where it is.
	async function withdraw(r: Request) {
		const body = r.status === 'approved' ? 'Its item stays where it is, reserved as approved: deleting the request moves nothing.' : r.status === 'pending' ? 'Nobody can approve it any more.' : '';
		if (!(await ask(`Delete request #${r.id}?`, body))) return;
		run(async () => {
			await api('DELETE', `requests/${r.id}`);
			await load();
			say(`Request #${r.id} deleted.`);
		});
	}
</script>

<svelte:head><title>Requests · Re::Rack</title></svelte:head>

{#snippet table(label: string, list: Request[])}
	<section class="card" aria-label={label}>
		<h2>{label}</h2>
		{#if list.length}
			<div class="table-wrap"><table>
				<thead><tr><th>#</th><th>Type</th><th>For</th><th>Target</th><th>Item</th><th>Window</th><th>Status</th><th>Requester</th><th>Approver</th><th></th></tr></thead>
				<tbody>
					{#each list as r (r.id)}
						<tr>
							<td class="mono nowrap">#{r.id}</td>
							<td class="nowrap">{r.type}</td>
							<td><span class="swatch" style="background: {projectColor(r.project_id, projects)}"></span> {projectName(r.project_id)}</td>
							<td data-target>{targetOf(r)}</td>
							<td data-item>
								{#if r.type === 'vm'}VMs{#if r.item?.name}&nbsp;{r.item.name}{/if}, no item{:else if r.type === 'item-reservation'}the existing {r.item_kind}{:else}{r.item_kind} {r.item?.name}{#if r.item_id}&nbsp;(id {r.item_id}){/if}{/if}
								{#if slotOf(r)}<br /><span class="muted tabular" data-slot>{slotOf(r)}</span>{/if}
							</td>
							<td class="tabular window">{#if r.reservation_from || r.reservation_to}{formatDate(r.reservation_from) || 'now'} → {formatDate(r.reservation_to) || '–'}{:else}<span class="muted">No window</span>{/if}</td>
							<td>
								<span class="badge" data-status={r.status}>{r.status}</span>
								{#if clashes.has(r.id)}<br /><span class="clash" data-conflicts>Conflicts with {clashes.get(r.id)!.map((n) => `#${n}`).join(', ')}</span>{/if}
							</td>
							<td data-requester>{r.requester}</td>
							<td data-approver>{#if r.approver}{r.approver}{#if r.decided_by_role}&nbsp;<span class="muted">({r.decided_by_role})</span>{/if}{:else}–{/if}</td>
							<td class="actions">
								{#each decisions(r) as verb (verb)}
									<button class:primary={verb === 'approve'} class:danger={verb === 'reject'} class="small" onclick={() => decide(r, verb)}>
										{r.status === 'pending' ? '' : 'Override: '}{verb === 'approve' ? 'Approve' : 'Reject'}
									</button>
								{/each}
								{#if r.can_delete}<button class="danger icon" onclick={() => withdraw(r)} aria-label="Delete request #{r.id}" title="Delete"><Icon name="trash" /></button>{/if}
							</td>
						</tr>
					{/each}
				</tbody>
			</table></div>
		{:else}
			<p class="muted">{loaded ? 'None.' : 'Loading…'}</p>
		{/if}
	</section>
{/snippet}

<main>
	<Bell />
	<h1>Requests</h1>
	<p><button type="button" class="primary" data-new onclick={() => ((type = type === 'item-reservation' ? '' : type), (open = true), dialog.showModal())}><Icon name="plus" size={16} /> Make a reservation</button></p>
	{@render table('To decide', split.toDecide)}
	{@render table('Mine', split.mine)}
	{@render table('All requests', requests)}

	<dialog bind:this={dialog} aria-labelledby="reserve-title" onclose={() => (open = false)}>
		<form onsubmit={file} aria-label="Make a reservation">
			<h2 id="reserve-title">Make a reservation</h2>
			{#if type === 'item-reservation'}
				<p data-target>Reserve the existing {target?.kind} <strong>{target?.item.name}</strong> (id {target?.item.id}).</p>
			{:else}
				<fieldset class="types" aria-label="Type">
					{#each TYPES as t (t)}
						<label><input type="radio" name="type" value={t} bind:group={type} /><Icon name={PICKER[t].icon} size={28} />{PICKER[t].label}</label>
					{/each}
				</fieldset>
			{/if}
			{#snippet project()}
				<label>
					Project
					<select required bind:value={filing.projectId}>
						<option value={0} disabled>pick a project</option>
						{#each filingProjects as p (p.id)}<option value={p.id}>{p.project_name}</option>{/each}
					</select>
				</label>
			{/snippet}
			{#snippet named(label: string)}
				<div class="fields"><label>{label} <input required bind:value={filing.name} /></label></div>
			{/snippet}
			{#snippet dates()}
				<div class="fields">
					<label>Reserve from <input type="date" bind:value={filing.from} /></label>
					<label>Release on <input type="date" min={filing.from || undefined} required={filing.from !== '' || type === 'item-reservation'} bind:value={filing.to} /></label>
				</div>
			{/snippet}
			{#if type === 'rack-space'}
				{@render named('Rack name')}
				<div class="fields">
					<label>
						Rack-space
						<select required bind:value={rackSpaceId}>
							<option value={0} disabled>pick an empty rack-space</option>
							{#each freeRackSpaces as s (s.id)}<option value={s.id}>{s.name}</option>{/each}
						</select>
					</label>
					{@render project()}
				</div>
				<div class="fields">
					<label>Rack height (U) <input type="number" required min="6" max="48" bind:value={height} /></label>
					<label>Shape <select bind:value={shape}><option>2-posts</option><option>4-posts</option></select></label>
				</div>
				{@render dates()}
			{:else if type === 'rack-position'}
				<!-- MountFields' fields, laid out in rows here, Depth and Rail greyed out rather than
				     gone where they do not apply; MountFields itself stays as its other forms use it. -->
				{@render named('Object name')}
				<div class="fields">
					<label>
						Rack
						<select required bind:value={() => rackId, pickRack}>
							<option value={0} disabled>pick a rack</option>
							{#each eligibleRacks as r (r.id)}<option value={r.id}>{r.name}</option>{/each}
						</select>
					</label>
					<label>
						Kind
						<select bind:value={kind}>
							<option value="server">server</option>
							<option value="equipment">equipment</option>
							<option value="power-supply">power-supply</option>
						</select>
					</label>
					{@render project()}
				</div>
				<div class="fields">
					<label>Height (U) <input type="number" required min="1" max={kind === 'server' ? 5 : undefined} step="1" bind:value={m.size} /></label>
					<label>Position <input class="mono tabular" type="number" required min="1" max={rack ? rack.height - m.size + 1 : undefined} step="0.5" disabled={kind === 'power-supply' && m.mountMode === '0u'} bind:value={m.uPosition} /></label>
					{#if kind === 'power-supply'}<label>Mount <select bind:value={m.mountMode}><option value="rack-u">rear rail, at a U position</option><option value="0u">0U, on the frame</option></select></label>{/if}
				</div>
				<div class="fields">
					<label>
						Depth
						<select disabled={kind === 'power-supply'} bind:value={m.depth}>
							<option value="half">half (front or rear)</option>
							<option value="full" disabled={twoPosts}>full (front and rear)</option>
						</select>
					</label>
					<label>Rail <select disabled={kind === 'power-supply' || m.depth === 'full'} bind:value={m.rail}><option>front</option><option disabled={twoPosts}>rear</option></select></label>
					{#if kind === 'power-supply'}
						<label>Outlets <input type="number" required min="1" bind:value={m.outlets} /></label>
						<label>Socket type <select bind:value={m.socketType}>{#each SOCKET_TYPES as t (t)}<option>{t}</option>{/each}</select></label>
					{/if}
				</div>
				{@render dates()}
				{#if rack}
					<div class="preview" data-rack-preview>
						<RackFaces rack={rack as unknown as Obj} {contents} {projects} proposed={proposed ? [proposed] : []} ongap={pickSlot} />
						<p class="hint">The dashed slot is the one asked for. Click an empty U to put it there.</p>
					</div>
				{/if}
			{:else if type === 'vm'}
				{@render named('VM name')}
				<div class="fields">
					<label>
						Server
						<select required bind:value={serverId}>
							<option value={0} disabled>pick an internal server</option>
							{#each hosts as h (h.id)}<option value={h.id}>{h.name}</option>{/each}
						</select>
					</label>
					{@render project()}
				</div>
				{@render dates()}
				<p class="hint">The project's workload runs as VMs on that server: nothing is placed. Approving it marks the server as hosting the project's VMs; the window is the time that hosting is meant for, alerted on as it nears its end like any reservation.</p>
			{:else if type === 'item-reservation'}
				<p>Project <span class="swatch" style="background: {projectColor(filing.projectId, projects)}"></span> {projectName(filing.projectId)}</p>
				{@render dates()}
				<p class="hint">Nothing is created or moved: approving it sets this window on the object itself.</p>
			{/if}
			{#if open && error}<p role="alert">{error}</p>{/if}
			<p class="row actions">
				<button disabled={!type || !filingProjects.some((p) => p.id === filing.projectId) || (type === 'rack-position' && !rack)}>File request</button>
				<button type="button" onclick={() => dialog.close()}>Cancel</button>
			</p>
		</form>
	</dialog>

	{#if !open}<Callout bind:text={error} />{/if}
</main>

<style>
	.window {
		white-space: nowrap;
	}
	.nowrap {
		white-space: nowrap;
	}
	.clash {
		color: var(--warning);
		font-weight: 600;
		font-size: 0.85em;
		white-space: nowrap;
	}
	.preview {
		flex-basis: 100%;
		max-height: 24rem;
		overflow: auto;
	}
	section h2 {
		margin-top: 0;
	}
	.actions {
		white-space: nowrap;
	}
	/* The modal's fields, one row each as the type lays them out, the row's fields evenly wide. */
	.fields {
		flex-basis: 100%;
		display: grid;
		grid-auto-flow: column;
		grid-auto-columns: 1fr;
		gap: var(--space-3) var(--space-4);
	}
	.fields :where(input, select) {
		width: 100%;
		min-width: 0;
	}
	@media (max-width: 30rem) {
		.fields {
			grid-auto-flow: row;
		}
	}
	.actions button + button {
		margin-left: var(--space-1);
	}
	/* The type picker: one segmented control, three zones of icon and label, a radio each. */
	.types {
		display: grid;
		grid-template-columns: repeat(3, 1fr);
		gap: 0;
		padding: 0;
		overflow: hidden;
	}
	.types label {
		flex-direction: column;
		justify-content: center;
		gap: var(--space-2);
		padding: var(--space-3) var(--space-2);
		text-align: center;
		text-wrap: balance;
		color: var(--muted);
		font-weight: 550;
		font-size: 0.85em;
		cursor: pointer;
	}
	.types label + label {
		border-left: 1px solid var(--border);
	}
	.types label:hover {
		color: var(--text);
		background: var(--surface-2);
	}
	.types label:has(:checked) {
		color: var(--accent-text);
		background: var(--accent-soft);
	}
	.types label:has(:focus-visible) {
		box-shadow: inset var(--ring);
	}
	.types input {
		position: absolute;
		opacity: 0;
		pointer-events: none;
	}
</style>
