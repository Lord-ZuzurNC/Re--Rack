<script lang="ts">
	// The shell of the three views (SPEC §10): loads every object and container once,
	// shows the shared filter bar and hands the view the in-scope set from scope(). The
	// filter lives in the URL, so it carries over from one view to the next.
	import { onMount, type Snippet } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError, getToken } from '#lib/api';
	import type { Project } from '#lib/ownership';
	import Bell from '#lib/Bell.svelte';
	import { breathing, covers, type Milestone } from '#lib/milestones';
	import type { Cable } from '#lib/power';
	import { exportQuery, inScope, OBJ_PATHS, PLACE_PATHS, readFilter, RESERVATIONS, scope, withFilter, type Filter, type Inventory, type Obj, type ObjKind, type Scope } from '#lib/scope';
	import { errorText, plural } from './text';
	import Callout from './Callout.svelte';

	// `formats` the view exports in (SPEC §14), `extra` its own state the export needs (device-list's sort).
	let {
		view,
		children,
		formats = ['svg', 'pdf'],
		extra = {}
	}: {
		view: string;
		children: Snippet<[Inventory & { scope: Scope; filter: Filter; today: string; breathing: Set<number>; milestones: Milestone[] }]>;
		formats?: ('svg' | 'pdf')[];
		extra?: Record<string, string>;
	} = $props();

	const VIEWS = { 'global-visual': 'Global visual', 'rack-view': 'Rack view', 'device-list': 'Device list' };
	const today = new Date().toISOString().slice(0, 10);

	let inv = $state<Inventory | null>(null);
	// The milestones whose window is on today; their projects' objects breathe on global-visual and rack-view.
	let events = $state<Milestone[]>([]);
	const live = $derived(events.filter((ev) => covers(ev, today)));
	const on = $derived(breathing(events, today));
	let error = $state('');
	const filter = $derived(readFilter(page.url.searchParams));
	const s = $derived(inv && scope(inv.entries, inv.projects, filter, today));
	const tags = $derived(inv ? [...new Set([...inv.entries.flatMap((e) => e.item.tags), ...inv.projects.flatMap((p) => [p.tag, ...(p.tags ?? [])])])].sort() : []);
	const shown = $derived(inv && s ? inv.entries.filter((e) => inScope(e, s)) : []);
	const query = $derived(withFilter(new URLSearchParams(), filter).toString());

	onMount(async () => {
		if (!getToken()) return void goto('/login/');
		try {
			const kinds = Object.keys(OBJ_PATHS) as ObjKind[];
			const [objs, places, projects, evs, cables] = await Promise.all([
				Promise.all(kinds.map((kind) => api<Obj[]>('GET', OBJ_PATHS[kind]).then((l) => l.map((item) => ({ kind, item }))))),
				Promise.all(Object.entries(PLACE_PATHS).map(async ([k, path]) => [k, await api('GET', path)])),
				api<Project[]>('GET', 'projects'),
				api<Milestone[]>('GET', 'milestone-events'),
				api<Cable[]>('GET', 'power-cables')
			]);
			events = evs;
			inv = { entries: objs.flat(), places: Object.fromEntries(places), projects, cables };
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return void goto('/login/');
			error = errorText(err);
		}
	});

	// The export needs the bearer token, so it is fetched, then saved from a blob URL.
	async function exportAs(format: 'svg' | 'pdf') {
		error = '';
		const res = await fetch(`/api/v1/views/${view}/export?${exportQuery(page.url.searchParams, filter, format, extra)}`, { headers: { Authorization: `Bearer ${getToken()}` } });
		if (!res.ok) return void (error = errorText(new ApiError(res.status, (await res.json().catch(() => ({}))).error ?? `${res.status} ${res.statusText}`)));
		const a = document.createElement('a');
		a.href = URL.createObjectURL(await res.blob());
		a.download = `rerack-${view}.${format}`;
		a.click();
	}

	function apply(e: Event) {
		e.preventDefault();
		const form = (e.target as HTMLElement).closest('form') as HTMLFormElement;
		const f = readFilter(new URLSearchParams(new FormData(form) as unknown as Record<string, string>));
		goto(`?${withFilter(page.url.searchParams, f)}`, { replaceState: true, keepFocus: true, noScroll: true });
	}
	const clear = (e: Event) => {
		const form = (e.target as HTMLElement).closest('form') as HTMLFormElement;
		for (const el of form.querySelectorAll<HTMLInputElement | HTMLSelectElement>('input, select')) el.value = '';
		apply(e);
	};
</script>

<svelte:head><title>{VIEWS[view as keyof typeof VIEWS]} - Re::Rack</title></svelte:head>

<main>
	<Bell />
	<h1>{VIEWS[view as keyof typeof VIEWS]}</h1>
	<nav aria-label="Views" class="tabs">
		{#each Object.entries(VIEWS) as [v, label] (v)}
			<a href="/{v}/{query ? `?${query}` : ''}" aria-current={v === view ? 'page' : undefined}>{label}</a>
		{/each}
	</nav>

	{#if inv && s}
		<div class="card filters">
			<form aria-label="Filter" onchange={apply} onsubmit={apply}>
				<label>
					Project
					<select name="project" value={filter.project}>
						<option value="">any</option>
						{#each inv.projects as p (p.id)}<option value={String(p.id)}>{p.project_name} ({p.tag})</option>{/each}
					</select>
				</label>
				<label>Tag <input name="tag" list="filter-tags" value={filter.tag} /></label>
				<datalist id="filter-tags">{#each tags as t (t)}<option value={t}></option>{/each}</datalist>
				<label>Name <input name="name" type="search" value={filter.name} /></label>
				<label>Free U at least <input name="free_u" type="number" min="0" step="0.5" value={filter.freeU ?? ''} /></label>
				<label>Power at least (W) <input name="power" type="number" min="0" step="any" value={filter.power ?? ''} /></label>
				<label>
					Reservation
					<select name="reservation" value={filter.reservation}>
						<option value="">any</option>
						{#each RESERVATIONS as r (r)}<option>{r}</option>{/each}
					</select>
				</label>
				<button>Apply</button>
				<button type="button" onclick={clear}>Clear</button>
			</form>
			<div class="bar">
				<p role="status" data-scope-count>
					In scope: <span class="tabular">{plural(shown.filter((e) => e.kind === 'rack').length, 'rack')}</span>,
					<span class="tabular">{plural(shown.length, 'object')}</span> in all.
				</p>
				<p class="row">
					{#each formats as f (f)}<button type="button" data-export={f} onclick={() => exportAs(f)}>Export {f.toUpperCase()}</button>{/each}
				</p>
			</div>
		</div>
		{@render children({ ...inv, scope: s, filter, today, breathing: on, milestones: live })}
	{:else if !error}
		<p class="muted loading" role="status">Loading the inventory…</p>
	{/if}
	<Callout bind:text={error} />
</main>

<style>
	/* The phone: the filters two to a row (project and reservation, the long ones, alone),
	   so the results start half a screen sooner. */
	@media (max-width: 45rem), (max-height: 30rem) {
		.filters form {
			display: grid;
			grid-template-columns: 1fr 1fr;
		}
		.filters label {
			min-width: 0;
		}
		.filters label:has(select) {
			grid-column: 1 / -1;
		}
		.filters input {
			width: 100%;
		}
	}
	.filters form {
		margin-top: 0;
	}
	.bar {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-3);
		padding-top: var(--space-3);
		border-top: 1px solid var(--border);
	}
	.bar p {
		margin: 0;
	}
	[data-scope-count] {
		padding: 0;
		background: none;
		border: none;
		color: var(--muted);
	}
</style>
