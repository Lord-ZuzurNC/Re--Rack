<script lang="ts">
	// Calendar (DESIGN §10-11): one month of milestone-events, each highlighted in its
	// project's color over its window. A system-engineer or project-manager of a project,
	// or an admin, adds or deletes its events; the server refuses anyone else.
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError, getToken } from '#lib/api';
	import Bell from '#lib/Bell.svelte';
	import type { Project } from '#lib/ownership';
	import { addMonths, covers, monthGrid, type Milestone } from '#lib/milestones';
	import { projectColor } from '#lib/scope';

	const today = new Date().toISOString().slice(0, 10);
	const month = $derived(/^\d{4}-\d{2}$/.test(page.url.searchParams.get('month') ?? '') ? page.url.searchParams.get('month')! : today.slice(0, 7));
	const grid = $derived(monthGrid(Number(month.slice(0, 4)), Number(month.slice(5, 7))));

	let events = $state<Milestone[]>([]);
	let projects = $state<Project[]>([]);
	let form = $state({ project_id: '', name: '', from: '', to: '', advance_days: 3 });
	let error = $state('');

	async function run(fn: () => Promise<void>) {
		try {
			error = '';
			await fn();
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return void goto('/login/');
			error = String(err instanceof Error ? err.message : err);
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
		run(async () => {
			events.push(await api<Milestone>('POST', 'milestone-events', body));
			form = { ...form, name: '', from: '', to: '' };
		});
	};
	const remove = (ev: Milestone) =>
		run(async () => {
			await api('DELETE', `milestone-events/${ev.id}`);
			events = events.filter((x) => x.id !== ev.id);
		});
</script>

<svelte:head><title>Calendar - Re::Rack</title></svelte:head>

<main>
	<p><a href="/">Home</a></p>
	<Bell />
	<h1>Calendar</h1>
	<nav aria-label="Month">
		<a href="?month={addMonths(month, -1)}">Previous</a>
		<strong data-month>{month}</strong>
		<a href="?month={addMonths(month, 1)}">Next</a>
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
									<span class="event" data-event={ev.name} style="background: {projectColor(ev.project_id, projects)}" title="{ev.name}, {name(ev.project_id)}">{ev.name}</span>
								{/each}
							{/if}
						</td>
					{/each}
				</tr>
			{/each}
		</tbody>
	</table>

	<h2>Milestone-events</h2>
	<ul>
		{#each events as ev (ev.id)}
			<li>
				<span class="swatch" style="background: {projectColor(ev.project_id, projects)}"></span>
				{ev.name}, {name(ev.project_id)}: <span class="tabular">{ev.from.slice(0, 10)}</span> to <span class="tabular">{ev.to.slice(0, 10)}</span>, alert
				<span class="tabular">{ev.advance_days}</span> day(s) before
				<button onclick={() => remove(ev)}>Delete</button>
			</li>
		{:else}
			<li>None yet.</li>
		{/each}
	</ul>
	<form onsubmit={create} aria-label="New milestone-event">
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
		<button>Add milestone</button>
	</form>
	{#if error}<p role="alert">{error}</p>{/if}
</main>

<style>
	.month {
		border-collapse: collapse;
		table-layout: fixed;
		width: 100%;
		max-width: 60em;
	}
	.month td {
		border: 1px solid #ccc;
		height: 4.5em;
		vertical-align: top;
		padding: 2px;
	}
	.month td.today {
		outline: 2px solid #222;
		outline-offset: -2px;
	}
	.num,
	.tabular {
		font-variant-numeric: tabular-nums;
	}
	.event {
		display: block;
		margin-top: 2px;
		padding: 0 3px;
		color: #fff;
		font-size: 0.8em;
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
		text-shadow: 0 0 2px #000;
	}
	.swatch {
		display: inline-block;
		width: 1em;
		height: 1em;
		vertical-align: middle;
	}
	form label {
		margin-right: 1em;
	}
</style>
