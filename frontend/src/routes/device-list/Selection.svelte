<script lang="ts">
	import { onMount } from 'svelte';
	import { api } from '#lib/api';
	import { canWriteTemplates, type Me } from '#lib/roles';
	import { itemReservationRequest, itemReserveHref, type Request } from '#lib/requests';
	import { tagRefusal, type Project } from '#lib/ownership';
	import { OBJ_PATHS, keyOf, type Entry, type Obj } from '#lib/scope';
	import { errorText } from '#lib/text';
	import Panel from '#lib/Panel.svelte';

	let { me, projects, selected, today, done }: {
		me: Me;
		projects: Project[];
		selected: Entry[];
		today: string;
		done: (key: string, saved?: Obj) => void;
	} = $props();

	let fileable = $state<Project[]>([]);
	let requests = $state<Request[]>([]);
	let ready = $state(false);
	let action = $state<'tag' | 'reserve'>();
	$effect(() => {
		if (!busy && !selected.length) action = undefined;
	});
	let busy = $state(false);
	let tag = $state('');
	let from = $state('');
	let to = $state('');
	let result = $state('');
	let failures = $state<string[]>([]);

	onMount(async () => {
		try {
			[fileable, requests] = await Promise.all([
				api<Project[]>('GET', 'me/projects'),
				api<Request[]>('GET', 'requests')
			]);
			ready = true;
		} catch (error) {
			result = 'Could not load selection permissions. ' + errorText(error);
		}
	});

	function skip({ kind, item }: Entry) {
		if (projects.find(p => p.id === item.project_id)?.closed) return 'Closed project';
		if (action === 'tag') {
			if (!canWriteTemplates(me.global_role)) return 'Read only';
			if (!tag || /[\s,]/.test(tag)) return 'Enter a single tag';
			if (item.tags.includes(tag)) return 'Already tagged';
			return tagRefusal(OBJ_PATHS[kind], me.global_role, item.tags, [...item.tags, tag], item.project_id ?? null);
		}
		if (requests.some(r => r.status === 'pending' && r.type === 'item-reservation' && r.item_kind === kind && r.item_id === item.id)) return 'Pending request';
		if (item.reservation_to || item.reservation_from) return 'Already reserved';
		return itemReserveHref(kind, item, fileable) ? '' : 'No filing permission for this project';
	}
	const preview = $derived(selected.map(entry => ({ entry, reason: skip(entry) })));
	const eligible = $derived(preview.filter(row => !row.reason));

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		if (busy || !action) return;
		busy = true;
		result = '';
		failures = [];
		let count = 0;
		const batch = eligible.slice();
		for (const { entry } of batch) {
			const path = OBJ_PATHS[entry.kind] + '/' + entry.item.id;
			try {
				// Re-read before a whole-object PUT. Never transfer a request to a new owner.
				const item = await api<Obj>('GET', path);
				if (entry.item.project_id !== item.project_id) throw new Error('Project changed. Refresh the list.');
				const reason = skip({ kind: entry.kind, item });
				if (reason) throw new Error(reason);
				if (action === 'tag') {
					const saved = await api<Obj>('PUT', path, { ...item, tags: [...item.tags, tag] });
					done(keyOf(entry), saved);
				} else {
					const body = itemReservationRequest({ projectId: item.project_id!, name: '', from, to }, entry.kind, item.id);
					requests.push(await api<Request>('POST', 'requests', body));
					done(keyOf(entry));
				}
				count++;
			} catch (error) {
				failures.push(entry.item.name + ' — ' + errorText(error));
			}
		}
		result = (action === 'tag' ? 'Tagged ' : 'Filed requests for ') + count + ' of ' + batch.length + ' eligible rows.';
		busy = false;
	}
</script>

{#if ready && selected.length && !action}
	<div class="row">
		<button onclick={() => action = 'tag'}>Add tag…</button>
		{#if fileable.length}<button onclick={() => action = 'reserve'}>Reserve…</button>{/if}
	</div>
{/if}
{#if action && (selected.length || busy)}
	<Panel onclose={() => { if (!busy) action = undefined; }}>
		<form onsubmit={submit} aria-busy={busy}>
			{#if action === 'tag'}
				<label>Tag <input required pattern="[^\s,]+" bind:value={tag} disabled={busy} /></label>
			{:else}
				<label>Reserve from <input type="date" min={today} max={to || undefined} bind:value={from} disabled={busy} /></label>
				<label>Release on <input required type="date" min={from || today} bind:value={to} disabled={busy} /></label>
			{/if}
			<ul>
				{#each preview as { entry, reason } (keyOf(entry))}
					<li>{entry.item.name} — {reason ? 'Skip · ' + reason : 'Eligible'}</li>
				{/each}
			</ul>
			<button disabled={busy || !eligible.length}>{action === 'tag' ? 'Add tag' : 'File requests'} ({eligible.length})</button>
			<button type="button" disabled={busy} onclick={() => action = undefined}>Cancel</button>
		</form>
	</Panel>
{/if}
{#if result}<p role="status">{result}</p>{/if}
{#if failures.length}<ul aria-live="assertive">{#each failures as error}<li>{error}</li>{/each}</ul>{/if}
