<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { api, ApiError, getToken } from '#lib/api';
	import type { Project } from '#lib/ownership';
	import { SOCKET_TYPES, type Kind } from '#lib/rack';
	import { decisions, rackPositionRequest, rackSpaceRequest, splitRequests, targetOf, toDate, vmRequest, type Filing, type Request } from '#lib/requests';

	type Rack = { id: number; name: string; height: number; shape: string; parent_type: string; parent_id: number };

	let me = $state(0);
	let requests = $state<Request[]>([]);
	let projects = $state<Project[]>([]);
	let racks = $state<Rack[]>([]);
	let rackSpaces = $state<{ id: number; name: string }[]>([]);
	let hosts = $state<{ id: number; name: string }[]>([]); // internal servers, the ones a vm request may target
	let error = $state('');

	const freeRackSpaces = $derived(rackSpaces.filter((s) => !racks.some((r) => r.parent_type === 'rack-space' && r.parent_id === s.id)));
	const split = $derived(splitRequests(requests, me));
	const projectName = (id: number) => projects.find((p) => p.id === id)?.project_name ?? `project ${id}`;

	// Shared by both forms.
	let filing = $state<Filing>({ projectId: 0, name: '', from: '', to: '' });
	// rack-space form
	let rackSpaceId = $state(0);
	let height = $state(42);
	let shape = $state('4-posts');
	// rack-position form
	let rackId = $state(0);
	let kind = $state<Kind>('server');
	let m = $state({ size: 1, depth: 'front', rail: 'front', outlets: 8, socketType: SOCKET_TYPES[0], mountMode: 'rack-u', uPosition: 1 });
	// vm form
	let serverId = $state(0);

	async function run(fn: () => Promise<void>) {
		try {
			error = '';
			await fn();
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return goto('/login/');
			error = String(err);
		}
	}

	async function load() {
		[{ id: me }, requests, projects, racks, rackSpaces, hosts] = await Promise.all([
			api<{ id: number }>('GET', 'me'),
			api<Request[]>('GET', 'requests'),
			api<Project[]>('GET', 'projects'),
			api<Rack[]>('GET', 'racks'),
			api<{ id: number; name: string }[]>('GET', 'rack-spaces'),
			api<{ id: number; name: string }[]>('GET', 'servers?tag=internal')
		]);
	}

	onMount(() => {
		if (!getToken()) return void goto('/login/');
		run(load);
	});

	const file = (body: () => unknown) => (e: SubmitEvent) => {
		e.preventDefault();
		run(async () => {
			await api('POST', 'requests', body());
			filing.name = '';
			await load();
		});
	};

	const decide = (r: Request, verb: 'approve' | 'reject') =>
		run(async () => {
			await api('POST', `requests/${r.id}/${verb}`);
			await load();
		});
	// Deleting a request undoes nothing: an approved one's item stays where it is.
	const withdraw = (r: Request) =>
		run(async () => {
			await api('DELETE', `requests/${r.id}`);
			await load();
		});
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
							<td>{r.id}</td>
							<td>{r.type}</td>
							<td>{projectName(r.project_id)}</td>
							<td>{targetOf(r)}</td>
							<td>{#if r.type === 'vm'}VMs, no item{:else}{r.item_kind} {r.item?.name}{#if r.item_id}&nbsp;(id {r.item_id}){/if}{/if}</td>
							<td>{toDate(r.reservation_from) || '–'} → {toDate(r.reservation_to) || '–'}</td>
							<td><span class="badge" data-status={r.status}>{r.status}</span></td>
							<td data-requester>{r.requester}</td>
							<td data-approver>{#if r.approver}{r.approver}{#if r.decided_by_role}&nbsp;<span class="muted">({r.decided_by_role})</span>{/if}{:else}–{/if}</td>
							<td class="actions">
								{#each decisions(r) as verb (verb)}
									<button class:primary={verb === 'approve'} class:danger={verb === 'reject'} class="small" onclick={() => decide(r, verb)}>
										{r.status === 'pending' ? '' : 'Override: '}{verb === 'approve' ? 'Approve' : 'Reject'}
									</button>
								{/each}
								{#if r.can_delete}<button class="danger small" onclick={() => withdraw(r)}>Delete</button>{/if}
							</td>
						</tr>
					{/each}
				</tbody>
			</table></div>
		{:else}
			<p class="muted">None.</p>
		{/if}
	</section>
{/snippet}

{#snippet common()}
	<label>
		For project
		<select required bind:value={filing.projectId}>
			<option value={0} disabled>pick a project</option>
			{#each projects as p (p.id)}<option value={p.id}>{p.project_name}</option>{/each}
		</select>
	</label>
	<p class="hint">You may file only against a project you hold a role on.</p>
	<label>Item name <input required bind:value={filing.name} /></label>
	<label>Reserved from <input type="date" bind:value={filing.from} /></label>
	<label>Released on <input type="date" required={filing.from !== ''} bind:value={filing.to} /></label>
{/snippet}

<main>
	<h1>Reservation requests</h1>
	{@render table('To decide', split.toDecide)}
	{@render table('Mine', split.mine)}
	{@render table('All requests', requests)}

	<div class="grid">
	<section class="card">
	<h2>Request rack positions</h2>
	<form onsubmit={file(() => rackPositionRequest(filing, rackId, kind, m))} aria-label="Request rack positions">
		<label>
			Rack
			<select required bind:value={rackId}>
				<option value={0} disabled>pick a rack</option>
				{#each racks as r (r.id)}<option value={r.id}>{r.name} ({r.height}U, {r.shape})</option>{/each}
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
		{@render common()}
		<label>Height (U) <input type="number" required min="1" step="1" bind:value={m.size} /></label>
		{#if kind === 'power-supply'}
			<label>Outlets <input type="number" required min="1" bind:value={m.outlets} /></label>
			<label>Socket type <select bind:value={m.socketType}>{#each SOCKET_TYPES as t (t)}<option>{t}</option>{/each}</select></label>
			<label>Mount <select bind:value={m.mountMode}><option value="rack-u">rear rail, at a U position</option><option value="0u">0U, on the frame</option></select></label>
		{:else}
			<label>Depth <select bind:value={m.depth}><option>front</option><option>front-to-rear</option></select></label>
			{#if m.depth === 'front'}
				<label>Rail <select bind:value={m.rail}><option>front</option><option>rear</option></select></label>
			{/if}
		{/if}
		{#if kind !== 'power-supply' || m.mountMode === 'rack-u'}
			<label>U position <input type="number" required min="1" step="0.5" bind:value={m.uPosition} /></label>
		{/if}
		<button>File request</button>
	</form>
	</section>

	<section class="card">
	<h2>Request a rack-space</h2>
	<form onsubmit={file(() => rackSpaceRequest(filing, rackSpaceId, height, shape))} aria-label="Request a rack-space">
		<label>
			Rack-space
			<select required bind:value={rackSpaceId}>
				<option value={0} disabled>pick an empty rack-space</option>
				{#each freeRackSpaces as s (s.id)}<option value={s.id}>{s.name} (id {s.id})</option>{/each}
			</select>
		</label>
		{@render common()}
		<label>Rack height (U) <input type="number" required min="6" max="48" bind:value={height} /></label>
		<label>Shape <select bind:value={shape}><option>2-posts</option><option>4-posts</option></select></label>
		<button>File request</button>
	</form>
	</section>

	<section class="card">
	<h2>Request VM hosting</h2>
	<form onsubmit={file(() => vmRequest(filing, serverId))} aria-label="Request VM hosting">
		<label>
			Internal server
			<select required bind:value={serverId}>
				<option value={0} disabled>pick an internal server</option>
				{#each hosts as h (h.id)}<option value={h.id}>{h.name} (id {h.id})</option>{/each}
			</select>
		</label>
		<label>
			For project
			<select required bind:value={filing.projectId}>
				<option value={0} disabled>pick a project</option>
				{#each projects as p (p.id)}<option value={p.id}>{p.project_name}</option>{/each}
			</select>
		</label>
		<label>Reserved from <input type="date" bind:value={filing.from} /></label>
		<label>Released on <input type="date" required={filing.from !== ''} bind:value={filing.to} /></label>
		<p class="hint">The project's workload runs as VMs on that server: nothing is placed. Approving it marks the server as hosting the project's VMs; the window is the time that hosting is meant for, alerted on as it nears its end like any reservation.</p>
		<button>File request</button>
	</form>
	</section>
	</div>

	{#if error}<p role="alert">{error}</p>{/if}
</main>

<style>
	section h2 {
		margin-top: 0;
	}
	.actions {
		white-space: nowrap;
	}
	.actions button + button {
		margin-left: var(--space-1);
	}
</style>
