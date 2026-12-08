<script lang="ts">
	// Calendar (SPEC §10-11): one month of milestone-events (filled in their project's
	// color) and reservations (outlined in it), each over its window; past 3 on a day, a
	// "+n events" row whose bubble lists the whole day. A system-engineer or project-manager of a project,
	// or an admin, adds or deletes its events; the server refuses anyone else.
	import Icon from '#lib/Icon.svelte';
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError, getToken } from '#lib/api';
	import Bell from '#lib/Bell.svelte';
	import type { Project } from '#lib/ownership';
	import { addMonths, calendarEvents, covers, due, monthGrid, SOON_DAYS, type CalEvent, type Milestone } from '#lib/milestones';
	import { OBJ_PATHS, projectColor, projectFill, type Entry, type Obj, type ObjKind } from '#lib/scope';
	import type { Request } from '#lib/requests';
	import { formatDate, formatMonth } from '#lib/dates';
	import { errorText } from '#lib/text';
	import Callout from '#lib/Callout.svelte';
	import { ask, say } from '#lib/notice.svelte';
	import { plural } from '#lib/text';
	import { canPlan, type Me, type Membership } from '#lib/roles';

	const today = new Date().toISOString().slice(0, 10);
	const month = $derived(/^\d{4}-\d{2}$/.test(page.url.searchParams.get('month') ?? '') ? page.url.searchParams.get('month')! : today.slice(0, 7));
	const grid = $derived(monthGrid(Number(month.slice(0, 4)), Number(month.slice(5, 7))));

	let events = $state<Milestone[]>([]);
	let projects = $state<Project[]>([]);
	let entries = $state<Entry[]>([]);
	let requests = $state<Request[]>([]);
	const all = $derived(calendarEvents(events, entries, requests));
	const MAX = 3; // events drawn in a day cell before "+n events"
	let form = $state({ project_id: '', name: '', from: '', to: '', advance_days: 3 });
	let error = $state('');
	// Who reads the page: New and Delete only for a project they may plan (lib/roles.ts).
	let me = $state<Me | null>(null);
	let memberships = $state<Membership[]>([]);
	const plans = (projectId: number) => !!me && canPlan(me, memberships, projectId);
	const plannable = $derived(projects.filter((p) => plans(p.id)));
	let loaded = $state(false); // the first load came back: an empty month is truly empty
	let newError = $state(''); // the modal's own, shown inside it
	let dialog: HTMLDialogElement;

	async function run(fn: () => Promise<void>, fail = (msg: string) => (error = msg)) {
		try {
			fail('');
			await fn();
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return void goto('/login/');
			fail(errorText(err));
		}
	}
	onMount(() => {
		if (!getToken()) return void goto('/login/');
		run(async () => {
			const kinds = Object.keys(OBJ_PATHS) as ObjKind[];
			let objs: Entry[][];
			[events, projects, requests, objs] = await Promise.all([
				api<Milestone[]>('GET', 'milestone-events'),
				api<Project[]>('GET', 'projects'),
				api<Request[]>('GET', 'requests'),
				Promise.all(kinds.map((kind) => api<Obj[]>('GET', OBJ_PATHS[kind]).then((l) => l.map((item) => ({ kind, item })))))
			]);
			entries = objs.flat();
			[me, memberships] = await Promise.all([api<Me>('GET', 'me'), api<Membership[]>('GET', 'project-memberships')]);
			loaded = true;
		});
	});

	// A phone's day cell fits a project code (OR), not a name cut to its first letter.
	const code = (id: number | null) => projects.find((p) => p.id === id)?.project_code ?? '·';
	const name = (id: number | null) => (id === null ? 'no project' : (projects.find((p) => p.id === id)?.project_name ?? `project ${id}`));
	const create = (e: SubmitEvent) => {
		e.preventDefault();
		const body = { ...form, project_id: Number(form.project_id), from: `${form.from}T00:00:00Z`, to: `${form.to}T00:00:00Z` };
		run(
			async () => {
				events.push(await api<Milestone>('POST', 'milestone-events', body));
				say(`Milestone ${form.name} added.`);
				form = { ...form, name: '', from: '', to: '' };
				dialog.close();
			},
			(msg) => (newError = msg)
		);
	};
	async function remove(ev: Milestone) {
		if (!(await ask(`Delete milestone ${ev.name}?`, `${name(ev.project_id)}'s items are no longer flagged around it, and its alerts stop.`))) return;
		run(async () => {
			await api('DELETE', `milestone-events/${ev.id}`);
			events = events.filter((x) => x.id !== ev.id);
			say(`Milestone ${ev.name} deleted.`);
		});
	}
</script>

{#snippet chip(ev: CalEvent, today: boolean = false)}
	{@const c = projectFill(ev.project_id, projects)}
	<span
		class="event {ev.kind}"
		class:breathing={today}
		data-event={ev.label}
		data-kind={ev.kind}
		style="--breathe: {c.fill}; {ev.kind === 'milestone' ? `background: ${c.fill}; color: ${c.ink}` : `border-color: ${c.fill}`}"
		title="{ev.label}, {name(ev.project_id)}{ev.kind === 'reservation' ? ', reservation' : ''}"
		><span class="full">{ev.label}</span><span class="code mono" aria-hidden="true">{code(ev.project_id)}</span></span
	>
{/snippet}

<svelte:head><title>Calendar - Re::Rack</title></svelte:head>

<main>
	<Bell />
	<h1>Calendar</h1>
	<section class="card">
	<nav aria-label="Month" class="row month-nav">
		<a href="?month={addMonths(month, -1)}" class="button">‹ Previous</a>
		<strong data-month>{formatMonth(month)}</strong>
		<a href="?month={addMonths(month, 1)}" class="button">Next ›</a>
		{#if !loaded && !error}<span class="muted" role="status">Loading…</span>{/if}
	</nav>
	<table class="month">
		<thead><tr>{#each ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'] as d (d)}<th scope="col">{d}</th>{/each}</tr></thead>
		<tbody>
			{#each grid as week, w (w)}
				<tr>
					{#each week as day, i (i)}
						<td data-day={day || undefined} class:today={day === today}>
							{#if day}
								{@const list = all.filter((ev) => covers(ev, day))}
								<span class="num">{Number(day.slice(8))}</span>
								{#each list.slice(0, MAX) as ev (ev.key)}{@render chip(ev, day === today)}{/each}
								{#if list.length > MAX}
									<span class="more" data-more tabindex="0">
										+{list.length - MAX} event{list.length - MAX > 1 ? 's' : ''}
										<span class="bubble" role="tooltip">
											<strong>{formatDate(day)}</strong>
											{#each list as ev (ev.key)}{@render chip(ev, day === today)}{/each}
										</span>
									</span>
								{/if}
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
	{#if plannable.length}<p><button type="button" class="primary" data-new onclick={() => dialog.showModal()}><Icon name="plus" size={16} /> New milestone-event</button></p>{/if}
	{#if events.length}
		<div class="table-wrap"><table class="milestones">
			<thead><tr><th scope="col">Name</th><th scope="col">Project</th><th scope="col">Date</th><th scope="col">Alert</th><th></th></tr></thead>
			<tbody>
				{#each [...events].sort((a, b) => a.from.localeCompare(b.from)) as ev (ev.id)}
					{@const d = due(ev, today)}
					<tr data-milestone={ev.name}>
						<td>{ev.name}</td>
						<td><span class="swatch" style="background: {projectColor(ev.project_id, projects)}"></span> {name(ev.project_id)}</td>
						<td class="tabular" data-due={d || undefined} title={d === 'past' ? 'Past' : d === 'soon' ? `Within ${SOON_DAYS} days` : undefined}>
							{formatDate(ev.from)}{ev.to.slice(0, 10) === ev.from.slice(0, 10) ? '' : ` to ${formatDate(ev.to)}`}
						</td>
						<td class="tabular">{plural(ev.advance_days, 'day')} before</td>
						<td>{#if plans(ev.project_id)}<button class="danger icon" onclick={() => remove(ev)} aria-label="Delete milestone {ev.name}" title="Delete"><Icon name="trash" /></button>{/if}</td>
					</tr>
				{/each}
			</tbody>
		</table></div>
	{:else}
		<p>None yet.</p>
	{/if}
	</section>
	<dialog bind:this={dialog} aria-labelledby="new-milestone-title">
		<form onsubmit={create} aria-label="New milestone-event">
			<h2 id="new-milestone-title">New milestone-event</h2>
			<label>
				Project
				<select required bind:value={form.project_id}>
					<option value="" disabled>pick one</option>
					{#each plannable as p (p.id)}<option value={String(p.id)}>{p.project_name}</option>{/each}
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
	<Callout bind:text={error} />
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
		overflow: visible; /* the "+n events" bubble leaves its cell */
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
	.event .code {
		display: none;
	}
	/* The phone: each chip shows its project's code; the label stays for screen readers and in the title. */
	@media (max-width: 45rem) {
		.month td > .event {
			padding-inline: 2px;
			text-align: center;
			text-overflow: clip;
		}
		.month td > .event .full {
			position: absolute;
			width: 1px;
			height: 1px;
			overflow: hidden;
			clip-path: inset(50%);
		}
		.month td > .event .code {
			display: inline;
		}
	}
	.event {
		display: block;
		margin-top: 3px;
		padding: 1px 6px;
		border: 1.5px solid transparent;
		border-radius: 4px;
		font-size: 0.78em;
		font-weight: 600;
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	/* A reservation: outlined in its project's color, in the page's own text color. */
	.event.reservation {
		background: transparent;
		color: var(--text);
		border-style: solid;
	}
	.more {
		position: relative;
		display: block;
		margin-top: 3px;
		padding: 1px 6px;
		font-size: 0.78em;
		font-weight: 600;
		color: var(--muted);
		cursor: default;
	}
	.more:hover,
	.more:focus-visible {
		color: var(--text);
	}
	.bubble {
		display: none;
		position: absolute;
		top: 100%;
		left: 0;
		z-index: 10;
		width: max(100%, 14rem);
		padding: var(--space-2);
		background: var(--surface);
		border: 1px solid var(--border-strong);
		border-radius: var(--radius-sm);
		box-shadow: var(--shadow-lg);
		font-size: 1rem;
	}
	.more:hover .bubble,
	.more:focus .bubble {
		display: block;
	}
	/* Toward the week's end it opens leftwards, so it stays on the page. */
	td:nth-child(n + 5) .bubble {
		left: auto;
		right: 0;
	}
	.bubble strong {
		display: block;
		font-size: 0.85em;
		color: var(--muted);
	}
	/* A milestone's date, approaching or past: the status hues (as a request's), apart from
	   the project colors, which only ever fill a swatch or an event. */
	.milestones td[data-due='soon'] {
		background: var(--warning-soft);
		color: var(--warning);
		font-weight: 600;
	}
	.milestones td[data-due='past'] {
		background: var(--danger-soft);
		color: var(--danger);
		font-weight: 600;
	}
</style>
