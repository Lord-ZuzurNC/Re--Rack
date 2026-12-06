<script lang="ts">
	// Calendar (DESIGN §10-11): one month of milestone-events, each highlighted in its
	// project's color over its window. A system-engineer or project-manager of a project,
	// or an admin, adds or deletes its events; the server refuses anyone else.
	import Icon from '#lib/Icon.svelte';
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError, getToken } from '#lib/api';
	import Bell from '#lib/Bell.svelte';
	import type { Project } from '#lib/ownership';
	import { addMonths, covers, monthGrid, type Milestone } from '#lib/milestones';
	import { projectColor } from '#lib/scope';
	import { formatDate } from '#lib/dates';

	const today = new Date().toISOString().slice(0, 10);
	const month = $derived(/^\d{4}-\d{2}$/.test(page.url.searchParams.get('month') ?? '') ? page.url.searchParams.get('month')! : today.slice(0, 7));
	const grid = $derived(monthGrid(Number(month.slice(0, 4)), Number(month.slice(5, 7))));

	let events = $state<Milestone[]>([]);
	let projects = $state<Project[]>([]);
	let form = $state({ project_id: '', name: '', from: '', to: '', advance_days: 3 });
	let error = $state('');
	let newError = $state(''); // the modal's own, shown inside it
	let dialog: HTMLDialogElement;

	async function run(fn: () => Promise<void>, fail = (msg: string) => (error = msg)) {
		try {
			fail('');
			await fn();
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return void goto('/login/');
			fail(String(err instanceof Error ? err.message : err));
		}
	}
	onMount(() => {
		if (!getToken()) return void goto('/login/');
		run(async () => {
			[events, projects] = await Promise.all([api<Milestone[]>('GET', 'milestone-events'), api<Project[]>('GET', 'projects')]);
		});
	});

	const name = (id: number) => projects.find((p) => p.id === id)?.project_name ?? `project ${id}`;
	const create = (e: SubmitEvent) => {
		e.preventDefault();
		const body = { ...form, project_id: Number(form.project_id), from: `${form.from}T00:00:00Z`, to: `${form.to}T00:00:00Z` };
		run(
			async () => {
				events.push(await api<Milestone>('POST', 'milestone-events', body));
				form = { ...form, name: '', from: '', to: '' };
				dialog.close();
			},
			(msg) => (newError = msg)
		);
	};
	const remove = (ev: Milestone) =>
		run(async () => {
			await api('DELETE', `milestone-events/${ev.id}`);
			events = events.filter((x) => x.id !== ev.id);
		});
</script>

<svelte:head><title>Calendar - Re::Rack</title></svelte:head>

<main>
	<Bell />
	<h1>Calendar</h1>
	<section class="card">
	<nav aria-label="Month" class="row month-nav">
		<a href="?month={addMonths(month, -1)}" class="button">‹ Previous</a>
		<strong data-month class="tabular">{formatDate(`${month}-01`).slice(3)}</strong>
		<a href="?month={addMonths(month, 1)}" class="button">Next ›</a>
	</nav>
	<table class="month">
		<thead><tr>{#each ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'] as d (d)}<th scope="col">{d}</th>{/each}</tr></thead>
		<tbody>
			{#each grid as week, w (w)}
				<tr>
					{#each week as day, i (i)}
						<td data-day={day || undefined} class:today={day === today}>
							{#if day}
								<span class="num">{Number(day.slice(8))}</span>
								{#each events.filter((ev) => covers(ev, day)) as ev (ev.id)}
									<span class="event" class:breathing={covers(ev, today)} data-event={ev.name} style="--breathe: {projectColor(ev.project_id, projects)}; background: {projectColor(ev.project_id, projects)}" title="{ev.name}, {name(ev.project_id)}">{ev.name}</span>
								{/each}
							{/if}
						</td>
					{/each}
				</tr>
			{/each}
		</tbody>
	</table>
	</section>

	<section class="card">
	<h2>Milestone-events</h2>
	<p><button type="button" class="primary" data-new onclick={() => dialog.showModal()}><Icon name="plus" size={16} /> New milestone-event</button></p>
	<ul class="list">
		{#each events as ev (ev.id)}
			<li>
				<span class="swatch" style="background: {projectColor(ev.project_id, projects)}"></span>
				{ev.name}, {name(ev.project_id)}: <span class="tabular">{formatDate(ev.from)}</span> to <span class="tabular">{formatDate(ev.to)}</span>, alert
				<span class="tabular">{ev.advance_days}</span> day(s) before
				<button class="danger icon" onclick={() => remove(ev)} aria-label="Delete" title="Delete"><Icon name="trash" /></button>
			</li>
		{:else}
			<li>None yet.</li>
		{/each}
	</ul>
	</section>
	<dialog bind:this={dialog} aria-labelledby="new-milestone-title">
		<form onsubmit={create} aria-label="New milestone-event">
			<h2 id="new-milestone-title">New milestone-event</h2>
			<label>
				Project
				<select required bind:value={form.project_id}>
					<option value="" disabled>pick one</option>
					{#each projects as p (p.id)}<option value={String(p.id)}>{p.project_name}</option>{/each}
				</select>
			</label>
			<label>Name <input required bind:value={form.name} /></label>
			<label>From <input type="date" required bind:value={form.from} /></label>
			<label>To <input type="date" required min={form.from} bind:value={form.to} /></label>
			<label>Alert days before <input type="number" min="0" required bind:value={form.advance_days} /></label>
			{#if newError}<p role="alert">{newError}</p>{/if}
			<p class="row actions">
				<button>Add milestone</button>
				<button type="button" onclick={() => dialog.close()}>Cancel</button>
			</p>
		</form>
	</dialog>
	{#if error}<p role="alert">{error}</p>{/if}
</main>

<style>
	.month-nav {
		margin-bottom: var(--space-4);
	}
	.month-nav strong {
		min-width: 6em;
		text-align: center;
		font-size: 1.1em;
	}
	.button {
		padding: 0.4rem 0.8rem;
		border: 1px solid var(--border-strong);
		border-radius: var(--radius-sm);
		background: var(--surface);
		box-shadow: var(--shadow-sm);
		color: var(--text);
		font-weight: 550;
		text-decoration: none;
	}
	.button:hover {
		background: var(--surface-2);
	}
	.month {
		table-layout: fixed;
		box-shadow: none;
	}
	.month th {
		text-align: center;
	}
	.month td {
		height: 6em;
		vertical-align: top;
		padding: var(--space-1);
		border-right: 1px solid var(--border);
	}
	.month td:last-child {
		border-right: none;
	}
	.month td:not([data-day]) {
		background: var(--surface-2);
	}
	.month td.today {
		background: var(--accent-soft);
		box-shadow: inset 0 0 0 2px var(--accent);
	}
	.num {
		display: block;
		padding: 0 var(--space-1);
		font-size: 0.85em;
		font-weight: 600;
		color: var(--muted);
		font-variant-numeric: tabular-nums;
	}
	.today .num {
		color: var(--accent-text);
	}
	.event {
		display: block;
		margin-top: 3px;
		padding: 1px 6px;
		border-radius: 4px;
		color: #fff;
		font-size: 0.78em;
		font-weight: 600;
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
		text-shadow: 0 0 2px #000;
	}
</style>
