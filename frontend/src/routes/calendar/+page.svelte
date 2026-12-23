<script lang="ts">
	// Calendar (SPEC §10-11): one month of outlined reservations and project-colored milestones,
	// each over its window, on one row across a week (lib/milestones.ts layoutWeek).
	// Reservations come first and are never folded away. Milestones keep a weekly lane.
	// One pending group can use the space below them each day. Clicking a day or pressing Enter opens its details.
	// Pending requests' windows show, dashed, behind a toggle. The grid is one tab stop, walked
	// with the arrow keys. Beside the month, what is frozen now or within SOON_DAYS days. A
	// system-engineer or project-manager of a project, or an admin, adds, edits or deletes its
	// milestones; the server refuses anyone else.
	import Icon from '#lib/Icon.svelte';
	import { MediaQuery } from 'svelte/reactivity';
	import { onMount, tick } from 'svelte';
	import { goto, replaceState } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError } from '#lib/api';
	import Bell from '#lib/Bell.svelte';
	import type { Project } from '#lib/ownership';
	import { agendaDays, breathing, projectReturn, windowDates, addMonths, calendarEvents, covers, dayLabel, due, frozen, frozenMilestones, groupPending, layoutWeek, milestoneItemCount, milestoneScope, monthGrid, moveDay, SOON_DAYS, validMonth, type CalEvent, type Milestone, type Slot } from '#lib/milestones';
	import { OBJ_PATHS, projectColor, projectFill, readFilter, type Entry, type Obj, type ObjKind } from '#lib/scope';
	import type { Request } from '#lib/requests';
	import { endingSoon } from '#lib/today';
	import { formatDate, formatDay, formatMonth, utcDay } from '#lib/dates';
	import { errorText } from '#lib/text';
	import Callout from '#lib/Callout.svelte';
	import { ask, say } from '#lib/notice.svelte';
	import { dismissOutside } from '#lib/dismiss.svelte';
	import { plural } from '#lib/text';
	import { canPlan, type Me, type Membership } from '#lib/roles';
	import { focusAfterRemove } from '#lib/focus';

	const today = utcDay();
	const phone = new MediaQuery('(max-width: 45rem)');
	const returnTo = $derived(projectReturn(page.url.searchParams.get('return')));
	const month = $derived(validMonth(page.url.searchParams.get('month') ?? '', today.slice(0, 7)));
	const project = $derived(readFilter(page.url.searchParams).project); // the views' own ?project=, so a link carries it
	const grid = $derived(monthGrid(Number(month.slice(0, 4)), Number(month.slice(5, 7))));
	// This page's URL with `set` written in (an empty value dropped), everything else kept.
	const link = (set: Record<string, string>) => {
		const q = new URLSearchParams(page.url.search);
		for (const [k, v] of Object.entries(set)) (v ? q.set(k, v) : q.delete(k));
		return `?${q}`;
	};
	const stay = { reset: false }; // Kit 3: keeps both scroll and focus

	let events = $state<Milestone[]>([]);
	let projects = $state<Project[]>([]);
	let entries = $state<Entry[]>([]);
	let requests = $state<Request[]>([]);
	const pending = $derived(page.url.searchParams.get('pending') === '1');
	const mine = (id: number | null) => !project || String(id) === project;
	const activeProjects = $derived(breathing(events, today));
	const all = $derived(calendarEvents(events, entries, requests, today).filter((ev) => mine(ev.project_id)));
	const ending = $derived(page.url.searchParams.get('ending') === 'soon');
	const drawn = $derived(groupPending(all.filter((ev) => ending ? endingSoon(ev, today) : pending || ev.kind !== 'pending')));
	const calendar = $derived.by(() => {
		const dates = grid.flat().filter(Boolean);
		const byDate = new Map<string, CalEvent[]>(dates.map((day) => [day, []]));
		const byWeek = grid.map(() => new Set<CalEvent>());
		const projectIds = new Set<number | null>();
		const leading = grid[0].indexOf(dates[0]);
		const order = ['reservation', 'milestone', 'pending'];
		for (const ev of [...drawn].sort((a, b) => order.indexOf(a.kind) - order.indexOf(b.kind))) {
			const from = ev.from.slice(0, 10);
			if (ev.to < dates[0] || from > dates[dates.length - 1]) continue;
			const start = from <= dates[0] ? 0 : Number(from.slice(8)) - 1;
			for (let i = start; i < dates.length && dates[i] <= ev.to; i++) {
				byDate.get(dates[i])!.push(ev);
				byWeek[Math.floor((leading + i) / 7)].add(ev);
				projectIds.add(ev.project_id);
			}
		}
		return { byDate, byWeek, projectIds };
	});
	const soon = $derived(frozen(all, today).filter((ev) => !ending || endingSoon(ev, today)));
	const frozenProjects = $derived(frozenMilestones(events.filter((ev) => mine(ev.project_id)), entries, today).filter((line) => line.count > 0));
	const MAX = 3; // lanes drawn in a day cell before milestones fold into "+n"
	const weeks = $derived(grid.map((week, i) => layoutWeek(week, [...calendar.byWeek[i]], MAX)));
	const scope = $derived(milestoneScope(events.filter((ev) => mine(ev.project_id)), month, today));
	let form = $state({ project_id: '', name: '', from: '', to: '', advance_days: 3 });
	let editing = $state<Milestone | null>(null); // the milestone the dialog edits; null, it adds one
	let error = $state('');
	// Who reads the page: New, Edit and Delete only for a project they may plan (lib/roles.ts).
	let me = $state<Me | null>(null);
	let memberships = $state<Membership[]>([]);
	const plans = (projectId: number) => !!me && projects.some((p) => p.id === projectId && !p.closed) && canPlan(me, memberships, projectId);
	const plannable = $derived(projects.filter((p) => plans(p.id)));
	let loaded = $state(false); // the first load came back: an empty month is truly empty
	let failed = $state(''); // why it did not: shown in the grid's place, with Retry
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
	const load = () =>
		run(
			async () => {
				const kinds = Object.keys(OBJ_PATHS) as ObjKind[];
				let objs: Entry[][];
				[events, projects, requests, objs] = await Promise.all([
					api<Milestone[]>('GET', 'milestone-events'),
					api<Project[]>('GET', 'projects?include_closed=true'),
					api<Request[]>('GET', 'requests?active_hosting=true'),
					Promise.all(kinds.map((kind) => api<Obj[]>('GET', OBJ_PATHS[kind]).then((l) => l.map((item) => ({ kind, item })))))
				]);
				entries = objs.flat();
				[me, memberships] = await Promise.all([api<Me>('GET', 'me'), api<Membership[]>('GET', 'project-memberships')]);
				loaded = true;
				await tick();
				if (page.url.searchParams.get('add') === 'milestone' && plannable.some((p) => String(p.id) === project)) {
					replaceState(link({ add: '' }), page.state);
					edit(null);
				} else {
					const day = page.url.searchParams.get('day');
					if (day && calendar.byDate.has(day) && open !== day) {
						if (phone.current) cell(day)?.focus();
						else await show(day);
					}
				}
			},
			(msg) => (failed = msg)
		);
	onMount(load);

	// The grid's one tab stop: the day last focused, else today, else the 1st.
	let cursor = $state('');
	const linkedDate = $derived(page.url.searchParams.get('date'));
	const at = $derived(cursor.slice(0, 7) === month ? cursor :
		linkedDate && calendar.byDate.has(linkedDate) ? linkedDate :
		today.slice(0, 7) === month ? today : `${month}-01`);
	let open = $state(''); // the day whose full list is open
	const cell = (day: string) => document.querySelector<HTMLElement>(`[data-day="${day}"]`);
	dismissOutside(() => open ? cell(open) : null, () => { if (!dialog?.open) open = ''; });
	async function show(day: string) {
		open = open === day ? '' : day;
		await tick();
		(document.getElementById(`detail-${open}`) ?? cell(day))?.focus();
	}
	async function key(e: KeyboardEvent, day: string) {
		if (e.key === 'Escape' && open === day) {
			e.preventDefault();
			return void show(day);
		}
		if (e.target !== e.currentTarget) return; // a key inside the open list is its own
		if (e.key === 'Enter' || e.key === ' ') {
			e.preventDefault();
			return void show(day);
		}
		const next = moveDay(day, e.key);
		if (!next) return;
		e.preventDefault();
		if (next.slice(0, 7) !== month) await goto(link({ month: next.slice(0, 7) }), stay);
		await tick();
		cell(next)?.focus();
	}

	const name = (id: number | null) => (id === null ? 'Internal' : (projects.find((p) => p.id === id)?.project_name ?? `project ${id}`));
	const blank = (day = at) => ({
		project_id: plannable.some((p) => String(p.id) === project) ? project : plannable.length === 1 ? String(plannable[0].id) : '',
		name: '', from: day, to: day, advance_days: 3
	});
	function edit(ev: Milestone | null, day = at) {
		if (ev) form = { project_id: String(ev.project_id), name: ev.name, from: ev.from.slice(0, 10), to: ev.to.slice(0, 10), advance_days: ev.advance_days };
		else form = blank(day);
		editing = ev;
		newError = '';
		dialog.showModal();
	}
	const save = (e: SubmitEvent) => {
		e.preventDefault();
		const body = { ...form, project_id: Number(form.project_id), from: `${form.from}T00:00:00Z`, to: `${form.to}T00:00:00Z` };
		run(
			async () => {
				if (editing) {
					const saved = await api<Milestone>('PUT', `milestone-events/${editing.id}`, body);
					events = events.map((x) => (x.id === saved.id ? saved : x));
				} else events.push(await api<Milestone>('POST', 'milestone-events', body));
				say(`Milestone ${form.name} ${editing ? 'saved' : 'added'}.`);
				dialog.close();
				form = blank();
				editing = null;
			},
			(msg) => (newError = msg)
		);
	};
	async function remove(ev: Milestone, button: HTMLButtonElement) {
		if (!(await ask(`Delete milestone ${ev.name}?`, `${name(ev.project_id)}'s items are no longer flagged around it, and its alerts stop.`))) return;
		const actions = Array.from(document.querySelectorAll<HTMLButtonElement>('[data-milestone-action]'));
		run(async () => {
			await api('DELETE', `milestone-events/${ev.id}`);
			events = events.filter((x) => x.id !== ev.id);
			await tick();
			focusAfterRemove(actions, button, document.getElementById('milestones-title'));
			say(`Milestone ${ev.name} deleted.`);
		});
	}
</script>

<!-- A chip: in the grid it has its week's `slot` (the label on its first day there, joined to
     its neighbours) and is no tab stop; in a day's open list it stands whole. -->
{#snippet chip(ev: CalEvent, day: string, slot: Slot | null = null)}
	{@const c = projectFill(ev.project_id, projects)}
	{@const cont = !!slot && !slot.lead}
	{@const start = ev.from.slice(0, 10) === day}
	{@const end = ev.to.slice(0, 10) === day}
	{@const dates = windowDates(ev.from, ev.to)}
	{@const projectLabel = ev.kind === 'pending' && ev.rackId && ev.project_id === null ? 'Multiple projects' : name(ev.project_id)}
	{@const milestone = ev.kind === 'milestone' ? events.find((m) => `milestone:${m.id}` === ev.key) : undefined}
	<svelte:element
		this={ev.href ? 'a' : 'span'}
		href={ev.href || undefined}
		tabindex={slot && ev.href ? -1 : undefined}
		class="event tabular {ev.kind}"
		class:breathing={ev.project_id !== null && activeProjects.has(ev.project_id)}
		class:join-l={cont}
		class:join-r={slot && !slot.end}
		class:lead={slot?.lead}
		class:past={ev.to.slice(0, 10) < today}
		class:starts={start}
		class:ends={end}
		data-event={ev.label}
		data-kind={ev.kind}
		style="--breathe: {c.fill}; --reservation-project: {c.fill}; --span: {slot?.span ?? 1}; {ev.kind === 'milestone' ? `background: ${c.fill}; color: ${c.ink}` : ''}"
		title="{ev.label} · {projectLabel} · {dates}{ev.where ? ` · ${ev.where}` : ''}"
	>
		{#if !cont}
			<span class="full">
				{#if ev.kind === 'reservation'}<span class="swatch" style="background: {c.fill}"></span>{' '}{/if}
				{#if !slot}<span class="kind">{ev.kind}</span>{' · '}{/if}
				{ev.label}{#if ev.where}{' '}<span class="where">· {ev.where}</span>{/if}
				{#if !slot}{' '}<span>· {projectLabel} · {dates}{#if milestone}{' · '}{plural(milestoneItemCount(entries, milestone.project_id), 'item')} held{/if}</span>
				{:else if ev.kind === 'reservation'}<span class="event-dates">{dates}</span>{/if}
			</span>
		{/if}
		<!-- Every day of a span keeps the marker line, blank mid-span, so the bar keeps one height. -->
		{#if slot}<span class="edge" aria-hidden="true">{start && end ? 'Start / end' : start ? 'Start' : end ? 'End' : '\u00a0'}</span>{/if}
	</svelte:element>
	{#if !slot && milestone && plans(milestone.project_id)}
		<button type="button" class="small" onclick={() => edit(milestone)}>Edit {milestone.name}</button>
	{/if}
	{#if !slot && ev.kind === 'pending' && ev.requestIds && ev.rackId}
		<div class="row">{#each ev.requestIds as id (id)}<a href="/requests/?request={id}">#{id}</a>{/each}</div>
	{/if}
{/snippet}

{#snippet detail(day: string, list: CalEvent[])}
	{#each list as ev (ev.key)}
		{@render chip(ev, day)}
	{:else}
		<span class="muted">Nothing scheduled.</span>
	{/each}
	{#if plannable.length}
		<button type="button" class="small" aria-label="Add milestone on this day, {formatDay(day)}" onclick={() => edit(null, day)}>Add milestone on this day</button>
	{/if}
{/snippet}

{#snippet table(list: Milestone[])}
	<!-- svelte-ignore a11y_no_noninteractive_tabindex (Keyboard scrolling.) -->
	<div class="table-wrap" role="region" aria-label="Upcoming milestones" tabindex="0"><table class="stack milestones">
		<thead><tr><th scope="col">Name</th><th scope="col">Project</th><th scope="col">Date</th><th scope="col">Alert lead</th><th></th></tr></thead>
		<tbody>
			{#each list as ev (ev.id)}
				{@const d = due(ev, today)}
				{@const state = d === 'past' ? 'Past' : covers(ev, today) ? 'Under way' : d === 'soon' ? 'Soon' : ''}
				<tr data-milestone={ev.name}>
					<td data-label="Name">{ev.name}</td>
					<td data-label="Project"><span class="swatch" style="background: {projectColor(ev.project_id, projects)}"></span> {name(ev.project_id)}</td>
					<td data-label="Date" class="tabular" data-due={d || undefined}>
						{formatDate(ev.from)}{ev.to.slice(0, 10) === ev.from.slice(0, 10) ? '' : ` to ${formatDate(ev.to)}`}
						{#if state}<span class="badge" data-state={state}>{state}</span>{/if}
					</td>
					<td data-label="Alert lead" class="tabular alert-lead">{plural(ev.advance_days, 'day')}</td>
					<td data-label="Actions">
						{#if plans(ev.project_id)}
							<span class="row">
								<button type="button" data-milestone-action onclick={() => edit(ev)} aria-label="Edit milestone {ev.name}">Edit</button>
								<button type="button" class="danger icon" data-milestone-action onclick={(e) => remove(ev, e.currentTarget)} aria-label="Delete milestone {ev.name}" title="Delete"><Icon name="trash" /></button>
							</span>
						{/if}
					</td>
				</tr>
			{/each}
		</tbody>
	</table></div>
{/snippet}

<svelte:head><title>Calendar - Re::Rack</title></svelte:head>

<main>
	<h1>Calendar</h1>
	<Bell />
	<div class="layout">
	<section class="card">
	<nav aria-label="Month" class="month-nav">
		<div class="row paging">
			<h2 aria-live="polite">{formatMonth(month)}</h2>
			<div class="row">
				<a href={link({ month: addMonths(month, -1) })} class="button">‹ Previous</a>
				<a href={link({ month: '' })} class="button" aria-current={month === today.slice(0, 7) ? 'page' : undefined}>Today</a>
				<a href={link({ month: addMonths(month, 1) })} class="button">Next ›</a>
			</div>
		</div>
		<div class="row filters">
			<label class="pick">
				<span class="sr-only">Go to month</span>
				<input data-month type="month" value={month} onchange={(e) => goto(link({ month: validMonth(e.currentTarget.value, month) }), stay)} />
			</label>
			<label class="pick">
				<span class="sr-only">Project</span>
				<select data-project onchange={(e) => goto(link({ project: e.currentTarget.value }), stay)}>
					<option value="">All projects</option>
					{#each projects as p (p.id)}<option value={String(p.id)} selected={String(p.id) === project}>{p.project_name}</option>{/each}
				</select>
			</label>
			<label class="toggle"><input type="checkbox" checked={pending} data-pending-toggle onchange={(e) => goto(link({ pending: e.currentTarget.checked ? '1' : '' }), stay)} /> Pending requests</label>
		</div>
	</nav>
	{#if failed}
		<p role="alert" class="row">{failed} <button type="button" onclick={load}>Retry</button></p>
	{:else if !loaded}
		<p class="muted" role="status">Loading…</p>
	{:else}
		{@const n = projectFill(null, projects)}
		<ul class="legend" aria-label="Legend">
			<li><span class="event milestone" style="background: {n.fill}; color: {n.ink}">Milestone</span></li>
			<li><span class="event reservation">Reservation: do not move</span></li>
			{#if pending}<li><span class="event pending">Pending request</span></li>{/if}
			{#if [...activeProjects].some((id) => calendar.projectIds.has(id))}<li class="muted">Highlighted: its project is in a milestone window today.</li>{/if}
			{#each projects.filter((p) => calendar.projectIds.has(p.id)) as p (p.id)}
				<li><span class="swatch" style="background: {projectColor(p.id, projects)}"></span> {p.project_name}</li>
			{/each}
		</ul>
		{#if !calendar.projectIds.size}<p class="muted" data-empty>Nothing scheduled in {formatMonth(month)}.</p>{/if}
		{#if phone.current}
			{#each agendaDays(calendar.byDate) as [day, list] (day)}
				<section class="agenda" data-day={day} id="day-{day}" aria-labelledby="heading-{day}" tabindex="-1" class:linked-date={day === linkedDate}>
					<h3 id="heading-{day}" aria-current={day === today ? 'date' : undefined}>
						{day === today ? 'Today · ' : ''}{formatDay(day)}
					</h3>
					<span class="muted tabular">{plural(list.length, 'event')}</span>
					{@render detail(day, list)}
				</section>
			{/each}
		{:else}
		<p class="muted" id="grid-keys">Arrows move, Enter opens a day, PgUp/PgDn change month.</p>
		<!-- svelte-ignore a11y_no_noninteractive_element_to_interactive_role -->
		<table class="month" role="grid" aria-label={formatMonth(month)} aria-describedby="grid-keys">
			<thead><tr>{#each ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'] as d (d)}<th scope="col">{d}</th>{/each}</tr></thead>
			<tbody>
				{#each grid as week, w (w)}
					<tr>
						{#each week as day, i (i)}
							{#if day}
								{@const list = calendar.byDate.get(day) ?? []}
								{@const { rows, more, pendingMore } = weeks[w][i]}
								<td
									role="gridcell"
									data-day={day}
									id="day-{day}"
									class:today={day === today}
									class:linked-date={day === linkedDate}
									tabindex={day === at ? 0 : -1}
									aria-current={day === today ? 'date' : undefined}
									aria-label={dayLabel(day, list, today)}
									aria-expanded={open === day}
									aria-controls={open === day ? `detail-${day}` : undefined}
									onfocus={() => (cursor = day)}
									onkeydown={(e) => key(e, day)}
									onclick={(e) => {
										if (!(e.target instanceof Element) || e.target.closest('.bubble, button, a')) return;
										void show(day);
									}}
								>
									<span class="num tabular">{Number(day.slice(8))}</span>
									{#each rows as slot, r (r)}
										{#if slot}{@render chip(slot.ev, day, slot)}{:else}<span class="event" aria-hidden="true">&nbsp;</span>{/if}
									{/each}
									{#if more}
										<button type="button" class="more tabular" data-more tabindex="-1" aria-label="{plural(more, 'more milestone')}" title="{plural(more, 'more milestone')}" aria-expanded={open === day} aria-controls={open === day ? `detail-${day}` : undefined} onclick={() => show(day)}>
											+{more} ◆
										</button>
									{/if}
									{#if pendingMore}
										<button type="button" class="more tabular" tabindex="-1" aria-label={`+${pendingMore} pending`} aria-expanded={open === day} aria-controls={open === day ? `detail-${day}` : undefined} onclick={() => show(day)}>+{pendingMore} pend.</button>
									{/if}
									{#if open === day}
										<div class="bubble" id="detail-{day}" role="group" aria-label={formatDay(day)} tabindex="-1">
											<strong class="tabular">{formatDate(day)}</strong>
											{@render detail(day, list)}
											<button type="button" onclick={() => show(day)}>Close</button>
										</div>
									{/if}
								</td>
							{:else}
								<td></td>
							{/if}
						{/each}
					</tr>
				{/each}
			</tbody>
		</table>
		{/if}
	{/if}
	</section>
	<!-- What may not move now, or soon: the reservations under way or starting within SOON_DAYS days. -->
	<section class="card frozen" aria-labelledby="frozen-title">
		<h2 id="frozen-title">{ending ? 'Reservations ending soon' : 'Frozen now / soon'}</h2>
		{#if ending}<p><a href={link({ ending: '' })}>Show all calendar events</a></p>{/if}
		<p class="muted tabular">As of {formatDate(today)}</p>
		{#if soon.length || (!ending && frozenProjects.length)}
			<ul class="list">
				{#each ending ? [] : frozenProjects as line (line.projectId)}
					<li class="milestone-freeze">
						<span class="swatch" style="background: {projectColor(line.projectId, projects)}"></span>
						<span>{name(line.projectId)}</span>
						<span class="muted">Milestone · <a href={line.href}>{plural(line.count, 'item')}</a></span>
						<span class="when tabular">Until {formatDate(line.until)}</span>
					</li>
				{/each}
				{#each soon as ev (ev.key)}
					<li data-frozen={ev.label}>
						<span class="swatch" style="background: {projectColor(ev.project_id, projects)}"></span>
						<a href={ev.href}>{ev.label}</a>
						<span class="muted tabular">{name(ev.project_id)}{ev.where ? ` · ${ev.where}` : ''}</span>
						<span class="when tabular" class:now={ev.now}>{ev.now ? `now, until ${formatDate(ev.to)}` : windowDates(ev.from, ev.to)}</span>
					</li>
				{/each}
			</ul>
		{:else}
			<p class="muted tabular">{loaded ? ending ? `No reservations end in the next ${SOON_DAYS} days.` : `No reservation or milestone freezes now or in the next ${SOON_DAYS} days.` : failed ? 'Not loaded.' : 'Loading…'}</p>
		{/if}
	</section>
	</div>

	<section class="card milestone-card">
	<h2 id="milestones-title" tabindex="-1">Milestones</h2>
	{#if plannable.length}<p><button type="button" class="primary" data-new onclick={() => edit(null)}><Icon name="plus" size={16} /> New milestone</button></p>{/if}
	{#if scope.shown.length}
		{@render table(scope.shown)}
	{:else}
		<p>{loaded ? 'None this month or upcoming.' : failed ? 'Not loaded.' : 'Loading…'}</p>
	{/if}
	{#if scope.past.length}
		<details>
			<summary>Past (<span class="tabular">{scope.past.length}</span>)</summary>
			{@render table(scope.past)}
		</details>
	{/if}
	</section>
	<dialog bind:this={dialog} onclose={() => { if (returnTo) void goto(returnTo); }} aria-labelledby="new-milestone-title">
		<form onsubmit={save} aria-label={editing ? 'Edit milestone' : 'New milestone'}>
			<h2 id="new-milestone-title">{editing ? 'Edit milestone' : 'New milestone'}</h2>
			<label>
				Project
				<select required bind:value={form.project_id}>
					<option value="" disabled>Pick a project</option>
					{#each plannable as p (p.id)}<option value={String(p.id)}>{p.project_name}</option>{/each}
				</select>
			</label>
			<label>Name <input required bind:value={form.name} /></label>
			<label>From <input type="date" required bind:value={form.from} onchange={() => { if (form.to < form.from) form.to = form.from; }} /></label>
			<label>To <input type="date" required min={form.from} bind:value={form.to} /></label>
			<label>Alert, days before it starts <input type="number" min="0" required bind:value={form.advance_days} /></label>
			{#if form.to && form.to < today}<p class="past-warning">In the past: no alert will be sent.</p>{/if}
			{#if newError}<p role="alert">{newError}</p>{/if}
			<p class="row actions">
				<button>{editing ? 'Save' : 'Add milestone'}</button>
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
	.paging { justify-content: space-between; }
	.paging h2 { margin: 0; }
	.paging .row { gap: var(--space-1); }
	.filters { margin-top: var(--space-3); }
	.filters .pick { min-width: 0; max-width: 100%; }
	.month-nav .button[aria-current] { background: var(--accent-soft); border-color: var(--accent); }
	.toggle {
		flex-direction: row;
		align-items: center;
		gap: var(--space-2);
		font-weight: 550;
	}
	/* The month, the frozen list beside it; under it on a narrow screen. */
	.layout {
		display: grid;
		grid-template-columns: minmax(0, 1fr) 18rem;
		gap: var(--space-5);
		align-items: start;
	}
	@media (max-width: 70rem) {
		.layout {
			grid-template-columns: minmax(0, 1fr);
		}
	}
	.layout > .card {
		margin: 0;
	}
	.frozen h2 {
		margin-top: 0;
	}
	.frozen li {
		display: grid;
		grid-template-columns: auto 1fr;
		column-gap: var(--space-2);
	}
	.frozen li > :not(.swatch) {
		grid-column: 2;
	}
	.frozen li .swatch {
		margin-top: 0.35em;
	}
	.frozen .when {
		font-size: 0.85em;
		font-variant-numeric: tabular-nums;
	}
	.frozen .when.now {
		color: var(--warning-text);
		font-weight: 600;
	}
	.pick {
		flex-direction: row;
	}
	/* One line saying what a chip's shape means, and whose color is whose. */
	.legend {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2) var(--space-4);
		margin: 0 0 var(--space-3);
		padding: 0;
		list-style: none;
		font-size: 0.9em;
	}
	.legend .event {
		display: inline-block;
		margin: 0;
	}

	.month {
		table-layout: fixed;
		box-shadow: none;
		overflow: visible; /* a day's open list leaves its cell */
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
	.linked-date { outline: 2px solid var(--accent); outline-offset: -2px; }
	.month td[data-day] {
		position: relative; /* its open list hangs from it */
	}
	.month td:focus-visible {
		outline: none;
	}
	.month td:focus-visible::after {
		content: '';
		position: absolute;
		inset: 0;
		border: 2px solid var(--accent);
		z-index: 2;
		pointer-events: none;
	}

	.month td:last-child {
		border-right: none;
	}
	.month td:not([data-day]) {
		background: var(--surface-2);
	}
	.month td.today {
		background: var(--accent-soft);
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
		color: var(--surface);
		background: var(--accent-text);
		width: fit-content;
		border-radius: var(--radius);
	}
	.agenda {
		margin-top: var(--space-4);
		border-top: 1px solid var(--border);
		padding-block: var(--space-3);
	}
	.agenda h3 { margin: 0; }
	.agenda .event, .agenda button { margin-top: var(--space-2); }
	.agenda .event { font-size: 14px; padding: var(--space-2); }
	.kind { text-transform: capitalize; }
	.month td > .event {
		display: flex;
		flex-direction: column;
		align-items: flex-start;
		box-sizing: border-box;
		height: 3.75rem;
		line-height: 1.3;
	}
	.event .swatch { width: .75em; height: .75em; }
	.month .edge { margin-top: auto; }
	@media (max-width: 45rem) {
		.month-nav .button { padding-inline: var(--space-2); }
	}
	.agenda .row a, .milestone-freeze a {
		display: inline-flex;
		align-items: center;
		min-width: 24px;
		min-height: 24px;
	}
	@media (pointer: coarse) {
		.month-nav .button, .bubble a, .agenda a, .more { min-height: 44px; }
		.agenda .row a, .milestone-freeze a { min-width: 44px; min-height: 44px; }
	}

	.event {
		display: block;
		margin-top: 3px;
		padding: 1px 6px;
		border: 2px solid transparent;
		border-radius: var(--radius-xs);
		font-size: max(11px, 0.78em);
		font-weight: 600;
		overflow: hidden;
		white-space: nowrap;
		text-overflow: ellipsis;
	}
	/* Reservations have a solid outline. Pending requests have a dashed outline. */
	.event.reservation,
	.event.pending {
		background: var(--surface); /* the cells' own lines do not cross a span */
		color: var(--text);
		border-style: solid;
		border-color: var(--event-line);
		text-decoration: none;
	}
	.event.reservation {
		border-color: var(--reservation-outline, var(--event-line));
	}
	.event.pending {
		border-style: dashed;
		color: var(--muted);
	}
	/* One span across a week: no edge, gap or corner where it runs on into the next day's cell. */
	.month .event.join-l {
		margin-left: calc(-1 * var(--space-1));
		border-left-width: 0;
		border-top-left-radius: 0;
		border-bottom-left-radius: 0;
	}
	.month .event.join-r {
		margin-right: calc(-1 * var(--space-1) - 1px);
		border-right-width: 0;
		border-top-right-radius: 0;
		border-bottom-right-radius: 0;
	}
	a.event:hover {
		background: var(--surface-2);
	}
	.event .where {
		font-weight: 450;
		color: var(--muted);
	}
	/* Its label, once a week, has the whole span to be read in, over the days that follow. */
	@media (min-width: 45.01rem) {
		.month td > .event.lead {
			overflow: visible;
		}
		.month td > .event.lead .full {
			display: block;
			position: relative;
			z-index: 1;
			width: calc(var(--span) * 100%);
			overflow: hidden;
			text-overflow: ellipsis;
		}
	}
	.milestones .row {
		flex-wrap: nowrap;
	}
	.more {
		display: block;
		width: 100%;
		margin-top: 3px;
		padding: 1px 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
		border: 0;
		background: none;
		box-shadow: none;
		font-size: max(11px, 0.78em);
		font-weight: 600;
		color: var(--muted);
		text-align: left;
	}
	.more:hover {
		color: var(--text);
	}
	.bubble {
		position: absolute;
		top: 1.6em;
		left: 0;
		z-index: 10;
		width: max(100%, min(16rem, calc(400% - var(--space-2))));
		padding: var(--space-2);
		background: var(--surface);
		border: 1px solid var(--border-strong);
		border-radius: var(--radius-sm);
		box-shadow: var(--shadow-lg);
		font-size: 14px;
	}
	/* Here a name is read whole, however long. */
	.agenda .event, .bubble .event {
		white-space: normal;
		overflow-wrap: anywhere;
	}
	.bubble button {
		margin-top: var(--space-2);
	}
	/* Each anchor has at least four columns of space in its opening direction. */
	td:nth-child(n + 4) .bubble {
		left: auto;
		right: 0;
	}
	.bubble strong {
		display: block;
		font-size: 0.85em;
		color: var(--muted);
	}
	/* A milestone's date, past, under way or approaching: a word, in the status hues (as a
	   request's), apart from the project colors, which only ever fill a swatch or an event. */
	.badge[data-state='Soon'] {
		background: var(--warning-soft);
		color: var(--text);
		border-color: var(--warning-line);
	}
	.badge[data-state='Past'] {
		background: var(--surface-2);
		color: var(--muted);
		border-color: var(--border-strong);
	}
	.badge[data-state='Under way'] {
		background: var(--warning);
		color: var(--warning-strong-ink);
		border-color: var(--warning);
	}
	.event.past { filter: saturate(0.35); }
	.event.reservation.past { filter: none; color: var(--muted); }
	.event-dates { display: block; font-weight: 450; overflow: hidden; text-overflow: ellipsis; }

	.edge { display: block; font-weight: 450; }
	.milestone-card { margin-block-start: var(--space-5); }
	.alert-lead { white-space: nowrap; }
	.past-warning { color: var(--warning-text); }

	.month td { cursor: pointer; }
	[data-kind="reservation"] { --reservation-outline: color-mix(in srgb, var(--reservation-project) var(--reservation-color-weight), var(--text)); }
	details {
		margin-top: var(--space-4);
	}
	summary {
		font-weight: 550;
	}
</style>
