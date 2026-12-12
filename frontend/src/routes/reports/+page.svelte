<script lang="ts">
	import { focusAfterRemove, restoreFocus } from '#lib/focus';
	import Load from '#lib/Load.svelte';
	import { loadTask } from '#lib/load.svelte';
	const task = <T,>(get: () => Promise<T>, apply: (data: T) => void) => loadTask(get, apply, () => { void goto('/login/'); });
	// Reports (SPEC §12): generate a global-report (admins) or a project-report (a role on
	// the project, or admin), list every report one may view with who created it, open its
	// PDF; schedule one (admin any scope, system-engineer/project-manager their project), then
	// edit, pause, run now or stop it, each row saying when it runs next and how the last run went.
	// What is offered comes from the server (reports/allowed), which also enforces it.
	import Icon from '#lib/Icon.svelte';
	import { onMount, tick } from 'svelte';
	import { goto } from '$app/navigation';
	import { api, ApiError } from '#lib/api';
	import Bell from '#lib/Bell.svelte';
	import type { Project } from '#lib/ownership';
	import { projectColor } from '#lib/scope';
	import { formatUTC } from '#lib/dates';
	import { CADENCES, CADENCE_TIMING, MAX_LAST_ALERTS, REPORT_TYPES, pdfSize, reportCoverage, formOf, newForm, runWord, scheduleBody, scopeName, windowOf, type Allowed, type Report, type Schedule } from '#lib/reports';
	import { errorText } from '#lib/text';
	import Callout from '#lib/Callout.svelte';
	import { ask, dismissForm, say } from '#lib/notice.svelte';

	let reports = $state<Report[]>([]);
	let schedules = $state<Schedule[]>([]);
	let projects = $state<Project[]>([]);
	let allowed = $state<Allowed>({ report: [], schedule: [], mail: true });
	let project = $state('');
	let form = $state(newForm());
	let editing = $state<Schedule | null>(null); // the schedule the dialog edits, none when it makes one
	let busy = $state(false);
	let generating = $state<'global-report' | 'project-report' | 'scheduled' | null>(null);
	let filter = $state('');
	let historyPage = $state(0);
	const pageSize = 10;
	const matching = $derived(reports.filter((r) => !filter || r.type === filter));
	const lastPage = $derived(Math.max(0, Math.ceil(matching.length / pageSize) - 1));
	const pageIndex = $derived(Math.min(historyPage, lastPage));
	const shown = $derived(matching.slice(pageIndex * pageSize, (pageIndex + 1) * pageSize));
	const reportName = (r: Report) => `${REPORT_TYPES[r.type]}, ${scopeName(r.project_id, projects)}, ${formatUTC(r.created_at)}, report ${r.id}`;
	const pdfHref = (r: Report) => `/api/v1/reports/${r.id}/pdf`;
	let error = $state('');
	// Each modal shows its own refusal, inside it.
	let generateError = $state('');
	let scheduleError = $state('');
	let invalidDate = $state<string | null>(null);
	let invalidProject = $state(false);
	let scheduleInitial = '';
	const cancelSchedule = () => dismissForm(scheduleDialog, JSON.stringify(form) !== scheduleInitial, busy);
	let generateDialog: HTMLDialogElement;
	let generateOpener: HTMLButtonElement | undefined;
	let scheduleOpener: HTMLElement | null;
	let scheduleDialog: HTMLDialogElement;

	async function run(fn: () => Promise<void>, fail = (msg: string) => (error = msg)) {
		if (busy) return;
		try {
			fail('');
			busy = true;
			await fn();
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return void goto('/login/');
			fail(errorText(err));
		} finally {
			busy = false;
		}
	}
	const historyLoad = task(() => api<Report[]>('GET', 'reports'), async (value) => {
		reports = value;
		const linked = Number(new URLSearchParams(location.search).get('report'));
		const row = reports.findIndex((r) => r.id === linked);
		if (row < 0) return;
		historyPage = Math.floor(row / pageSize);
		await tick();
		document.querySelector<HTMLElement>(`[data-report="${linked}"] [data-open-pdf]`)?.focus();
	});
	const schedulesLoad = task(() => api<Schedule[]>('GET', 'scheduled-reports'), (value) => { schedules = value; });
	const projectsLoad = task(() => api<Project[]>('GET', 'projects'), (value) => { projects = value; });
	const allowedLoad = task(() => api<Allowed>('GET', 'reports/allowed'), (value) => { allowed = value; });
	onMount(() => { void Promise.allSettled([historyLoad.run(), schedulesLoad.run(), projectsLoad.run(), allowedLoad.run()]); });

	// A global report is one click; a project report comes from its modal, which shows the refusal.
	const showNewest = () => {
		filter = '';
		historyPage = 0;
	};
	const generate = (type: 'global-report' | 'project-report', project_id?: number) =>
		run(
			async () => {
				generating = type;
				try {
					const made = await api<Report>('POST', 'reports', { type, project_id });
					reports.unshift(made);
					showNewest();
					if (project_id) generateDialog.close();
					say(`${REPORT_TYPES[type]} generated and ready to open.`);
				} finally {
					generating = null;
				}
			},
			project_id ? (msg) => (generateError = msg) : undefined
		);
	// Deleting is narrower than viewing (can_delete): its creator, an admin, or a lead of its project.
	async function remove(r: Report, button: HTMLButtonElement) {
		if (busy) return;
		const actions = Array.from(document.querySelectorAll<HTMLButtonElement>('[data-delete-report]'));
		if (!(await ask(`Delete the ${formatUTC(r.created_at)} report?`, 'Its PDF goes with it.'))) return;
		run(async () => {
			await api('DELETE', `reports/${r.id}`);
			historyPage = pageIndex;
			reports = reports.filter((x) => x.id !== r.id);
			await tick();
			focusAfterRemove(actions, button, document.getElementById('history-title'));
			say('Report deleted.');
		});
	}
	const titled = (s: Schedule) => `${s.cadence} ${scopeName(s.project_id, projects)} report`;
	const put = (s: Schedule) => (schedules = schedules.map((x) => (x.id === s.id ? s : x)));
	function openSchedule(s?: Schedule) {
		scheduleOpener = document.activeElement as HTMLElement | null;
		editing = s ?? null;
		form = s ? formOf(s) : newForm();
		scheduleError = '';
		invalidDate = null;
		scheduleInitial = JSON.stringify(form);
		scheduleDialog.showModal();
		if (s) scheduleDialog.querySelector<HTMLElement>('#cadence')?.focus();
	}
	const schedule = async (e: SubmitEvent) => {
		e.preventDefault();
		if (busy) return;
		invalidDate = null;
		const invalid = scheduleDialog.querySelector<HTMLInputElement | HTMLSelectElement>(':invalid');
		if (invalid) {
			invalidDate = invalid.id;
			await tick();
			invalid.focus();
			return;
		}
		run(
			async () => {
				if (editing) {
					const saved = await api<Schedule>('PUT', `scheduled-reports/${editing.id}`, scheduleBody(form));
					put(saved);
					say(`The ${titled(saved)} is saved.`);
				} else {
					const made = await api<Schedule>('POST', 'scheduled-reports', scheduleBody(form));
					schedules.push(made);
					say(`The ${titled(made)} is scheduled.`);
				}
				scheduleDialog.close();
			},
			(msg) => (scheduleError = msg)
		);
	};
	const pause = (s: Schedule) =>
		run(async () => {
			const saved = await api<Schedule>('PUT', `scheduled-reports/${s.id}`, scheduleBody({ ...formOf(s), paused: !s.paused }));
			put(saved);
			say(`The ${titled(saved)} is ${saved.paused ? 'paused: it runs only when asked' : 'running again'}.`);
		});
	// A failed run is not a refused call: the schedule comes back saying what went wrong.
	const runNow = (s: Schedule) =>
		run(async () => {
			generating = 'scheduled';
			try {
				const ran = await api<Schedule>('POST', `scheduled-reports/${s.id}/run`);
				put(ran);
				reports = await api<Report[]>('GET', 'reports');
				showNewest();
				if (ran.last_run_status === 'failed') error = `The ${titled(ran)} failed: ${ran.last_run_detail}`;
				else say(`The ${titled(ran)} ran: ${ran.last_run_detail}.`);
			} finally {
				generating = null;
			}
		});
	async function unschedule(s: Schedule, button: HTMLButtonElement) {
		if (busy) return;
		const actions = Array.from(document.querySelectorAll<HTMLButtonElement>('[data-delete-schedule]'));
		if (!(await ask(`Stop the ${titled(s)}?`, 'No more reports are generated or mailed from it; those already made stay.', 'Stop it'))) return;
		run(async () => {
			await api('DELETE', `scheduled-reports/${s.id}`);
			schedules = schedules.filter((x) => x.id !== s.id);
			await tick();
			focusAfterRemove(actions, button, document.getElementById('scheduled-title'));
			say(`The ${titled(s)} stopped.`);
		});
	}
	const named = (ids: number[]) => ids.filter((id) => id !== 0);
</script>

<svelte:head><title>Reports - Re::Rack</title></svelte:head>

<main>
	<header class="page-title"><h1>Reports</h1><Bell inline /></header>

	<section class="card" aria-label="Reports list">
		<h2 id="history-title" tabindex="-1">Generated reports</h2>
		{#if allowed.report.length}
			<p class="row">
				{#if allowed.report.includes(0)}
					<button type="button" class="primary" aria-disabled={busy} onclick={() => generate('global-report')}>{generating === 'global-report' ? 'Generating…' : 'Generate global report'}</button>
				{/if}
				{#if named(allowed.report).length}
					<button type="button" class:primary={!allowed.report.includes(0)} data-new aria-disabled={busy} onclick={(e) => { if (!busy) { generateOpener = e.currentTarget; invalidProject = false; generateDialog.showModal(); } }}><Icon name="plus" size={16} /> Generate project report</button>
				{/if}
			</p>
		{/if}
		<p role="status">{generating && generating !== 'project-report' ? 'Generating PDF…' : ''}</p>
		{#if reports.length}
			<label class="filter">
				Report type
				<select bind:value={filter} onchange={() => (historyPage = 0)}>
					<option value="">All types</option>
					{#each Object.entries(REPORT_TYPES) as [type, label] (type)}<option value={type}>{label}</option>{/each}
				</select>
				{#if invalidProject}<span id="report-project-error" class="field-error">Choose a project.</span>{/if}
			</label>
		{/if}
		<Load task={historyLoad} label="Report history" />
		{#if !historyLoad.error && (!historyLoad.loading || reports.length)}
		<!-- svelte-ignore a11y_no_noninteractive_tabindex (Keyboard scrolling.) -->
		<div class="table-wrap" role="region" aria-label="Report history" aria-busy={historyLoad.loading} tabindex="0"><table class="stack">
			<caption class="sr-only">Report history</caption>
			<thead><tr><th scope="col">Created</th><th scope="col">Type</th><th scope="col">Scope</th><th scope="col">Coverage</th><th scope="col">Created by</th><th scope="col">PDF</th><th scope="col"><span class="sr-only">Actions</span></th></tr></thead>
			<tbody>
				{#each shown as r (r.id)}
					<tr data-report={r.id}>
						<td data-label="Created" class="tabular">{formatUTC(r.created_at)}</td>
						<td data-label="Type"><span class="badge">{REPORT_TYPES[r.type]}</span></td>
						<td data-label="Scope">{#if r.project_id}<span class="swatch" style="background: {projectColor(r.project_id, projects)}"></span> {/if}{scopeName(r.project_id, projects)}</td>
						<td data-label="Coverage">{reportCoverage(r)}</td>
						<td data-label="Created by">{r.created_by}</td>
						<td data-label="PDF">
							<span class="tabular">{pdfSize(r.pdf_bytes)}</span>
							<div class="row">
								<a data-open-pdf href={pdfHref(r)} target="_blank" rel="noopener" aria-label="Open PDF for {reportName(r)} (new tab)">Open</a>
								<a href={`${pdfHref(r)}?download=1`} download aria-label="Download PDF for {reportName(r)}">Download</a>
							</div>
						</td>
						<td data-label="Actions">{#if r.can_delete}<button class="danger icon" data-delete-report aria-disabled={busy} onclick={(e) => remove(r, e.currentTarget)} aria-label="Delete {reportName(r)}" title="Delete"><Icon name="trash" /></button>{/if}</td>
					</tr>
				{:else}
					<tr><td colspan="7" class="muted">{filter ? 'No reports of this type.' : 'No reports yet.'}</td></tr>
				{/each}
			</tbody>
		</table></div>
		{/if}
		{#if lastPage}
			<nav class="row pagination" aria-label="Report history pages">
				<button type="button" class="small" aria-disabled={!pageIndex} onclick={() => { if (pageIndex) historyPage = pageIndex - 1; }}>Previous</button>
				<span class="tabular" role="status">Page {pageIndex + 1} of {lastPage + 1}</span>
				<button type="button" class="small" aria-disabled={pageIndex === lastPage} onclick={() => { if (pageIndex < lastPage) historyPage = pageIndex + 1; }}>Next</button>
			</nav>
		{/if}
	</section>

	<section class="card" aria-label="Scheduled reports">
		<h2 id="scheduled-title" tabindex="-1">Scheduled</h2>
		{#if allowed.schedule.length}
			<p><button type="button" data-new aria-disabled={busy} onclick={() => { if (!busy) openSchedule(); }}><Icon name="plus" size={16} /> Schedule a report</button></p>
		{/if}
		{#if !allowed.mail && (allowed.schedule.length || schedules.length)}
			<p class="hint" data-mail-off><span class="badge" data-run="not-mailed">mail off</span> This server has no mail set up: scheduled reports are generated and listed above, but nobody is mailed.</p>
		{/if}
		<Load task={schedulesLoad} label="Scheduled reports" />
		{#if !schedulesLoad.loading && !schedulesLoad.error}
		<!-- svelte-ignore a11y_no_noninteractive_tabindex (Keyboard scrolling.) -->
		<div class="table-wrap" role="region" aria-label="Report schedules" aria-busy={schedulesLoad.loading} tabindex="0"><table class="stack">
			<thead><tr><th>Scope</th><th>Cadence</th><th>Alerts</th><th>Next run</th><th>Last run</th><th>Created by</th><th>Recipients</th><th></th></tr></thead>
			<tbody>
				{#each schedules as s (s.id)}
					<tr data-schedule={s.id}>
						<td data-label="Scope">{#if s.project_id}<span class="swatch" style="background: {projectColor(s.project_id, projects)}"></span> {/if}{scopeName(s.project_id, projects)}</td>
						<td data-label="Cadence">{s.cadence}<br /><span class="muted">{CADENCE_TIMING[s.cadence]}</span></td>
						<td data-label="Alerts">{windowOf(s)}</td>
						<td data-label="Next run">{#if s.paused}<span class="badge">paused</span>{:else}<span class="tabular">{formatUTC(s.next_run)}</span>{/if}</td>
						<td data-label="Last run" class="last-run">
							<span class="badge" data-run={s.last_run_status}>{runWord(s.last_run_status)}</span>
							{#if s.last_run_at}<span class="tabular">{formatUTC(s.last_run_at)}</span><br /><span class="muted">{s.last_run_detail}</span>{/if}
						</td>
						<td data-label="Created by">{s.created_by}</td>
						<td data-label="Recipients">{s.recipients.join(', ') || 'nobody yet'}</td>
						<td data-label="Actions">
							{#if allowed.schedule.includes(s.project_id ?? 0)}
								<span class="row">
									<button class="small" aria-disabled={busy} onclick={() => { if (!busy) openSchedule(s); }} aria-label="Edit the {titled(s)}">Edit</button>
									<button class="small" aria-disabled={busy} onclick={() => runNow(s)} aria-label="Run the {titled(s)} now">Run now</button>
									<button class="small" aria-disabled={busy} onclick={() => pause(s)} aria-label="{s.paused ? 'Resume' : 'Pause'} the {titled(s)}">{s.paused ? 'Resume' : 'Pause'}</button>
									<button class="danger icon" data-delete-schedule aria-disabled={busy} onclick={(e) => unschedule(s, e.currentTarget)} aria-label="Stop the {titled(s)}" title="Stop"><Icon name="trash" /></button>
								</span>
							{/if}
						</td>
					</tr>
				{:else}
					<tr><td colspan="8" class="muted">{'No scheduled reports yet.'}</td></tr>
				{/each}
			</tbody>
		</table></div>
		{/if}
	</section>
	<Load task={projectsLoad} label="Project names" />
	<Load task={allowedLoad} label="Report permissions" />
	<dialog bind:this={generateDialog} aria-labelledby="generate-title" onclose={() => restoreFocus(generateOpener, document.getElementById('history-title'))}>
		<form
			aria-label="Project report"
			novalidate
			onsubmit={(e) => {
				e.preventDefault();
				invalidProject = !project;
				if (invalidProject) { generateDialog.querySelector('select')?.focus(); return; }
				generate('project-report', Number(project));
			}}
		>
			<h2 id="generate-title">Generate project report</h2>
			<label>
				Project
				<select required aria-invalid={invalidProject} aria-describedby={invalidProject ? 'report-project-error' : undefined} bind:value={project}>
					<option value="" disabled>pick one</option>
					{#each named(allowed.report) as id (id)}<option value={String(id)}>{scopeName(id, projects)}</option>{/each}
				</select>
			</label>
			{#if generateError}<p role="alert">{generateError}</p>{/if}
			<p role="status">{generating === 'project-report' ? 'Generating PDF…' : ''}</p>
			<p class="row actions">
				<button aria-disabled={busy}>{generating === 'project-report' ? 'Generating…' : 'Generate project report'}</button>
				<button type="button" onclick={() => generateDialog.close()}>Cancel</button>
			</p>
		</form>
	</dialog>
	<dialog bind:this={scheduleDialog} aria-labelledby="schedule-title" onclose={() => restoreFocus(scheduleOpener, document.getElementById('scheduled-title'))} oncancel={(e) => { e.preventDefault(); void cancelSchedule(); }}>
		<form aria-label={editing ? 'Edit a scheduled report' : 'Schedule a report'} novalidate onsubmit={schedule}>
			<h2 id="schedule-title">{editing ? `Edit the ${titled(editing)}` : 'Schedule a report'}</h2>
			<label>
				Scope
				<select id="schedule-scope" aria-invalid={invalidDate === 'schedule-scope'} aria-describedby={invalidDate === 'schedule-scope' ? 'schedule-scope-error' : undefined} required disabled={!!editing} bind:value={form.scope}>
					<option value="" disabled>pick one</option>
					{#each editing ? [Number(form.scope)] : allowed.schedule as id (id)}<option value={String(id)}>{scopeName(id, projects)}</option>{/each}
				</select>
				{#if invalidDate === 'schedule-scope'}<span id="schedule-scope-error" class="field-error">Choose a scope.</span>{/if}
			</label>
			<label>
				Cadence
				<select id="cadence" bind:value={form.cadence}>{#each CADENCES as c (c)}<option value={c}>{c}: {CADENCE_TIMING[c]}</option>{/each}</select>
			</label>
			<fieldset>
				<legend>Alerts bundled</legend>
				<label><input type="radio" bind:group={form.mode} value="since" /> fired since the previous run</label>
				<label><input type="radio" bind:group={form.mode} value="last" /> last alerts</label>
				{#if form.mode === 'last'}<label>Number of alerts <input id="alert-count" aria-invalid={invalidDate === 'alert-count'} aria-describedby={invalidDate === 'alert-count' ? 'alert-count-error' : undefined} type="number" min="1" max={MAX_LAST_ALERTS} required={form.mode === 'last'} bind:value={form.last} />{#if invalidDate === 'alert-count'}<span id="alert-count-error" class="field-error">Enter 1 to {MAX_LAST_ALERTS} alerts.</span>{/if}</label>{/if}
				<label><input type="radio" bind:group={form.mode} value="range" /> fixed date range</label>
				{#if form.mode === 'range'}
					<label>From <input id="alerts-from" type="date" max={form.to || undefined} aria-invalid={invalidDate === 'alerts-from'} aria-describedby={invalidDate === 'alerts-from' ? 'alerts-from-error' : undefined} required bind:value={form.from} />{#if invalidDate === 'alerts-from'}<span id="alerts-from-error" class="field-error">Enter a start date on or before the end date.</span>{/if}</label>
					<label>To <input id="alerts-to" type="date" min={form.from || undefined} aria-invalid={invalidDate === 'alerts-to'} aria-describedby={invalidDate === 'alerts-to' ? 'alerts-to-error' : undefined} required bind:value={form.to} />{#if invalidDate === 'alerts-to'}<span id="alerts-to-error" class="field-error">Enter an end date on or after the start date.</span>{/if}</label>
				{/if}
			</fieldset>
			{#if form.mode === 'range'}<p class="hint">A fixed range does not move: every run bundles the alerts of the same days.</p>{/if}
			<p class="hint">
				Recipients are not picked: every admin, plus for a project its role holders, who have logged in at least once.
				{#if !allowed.mail}This server has no mail set up: the reports are generated, nobody is mailed.{/if}
			</p>
			{#if scheduleError}<p id="schedule-error" role="alert">{scheduleError}</p>{/if}
			<p class="row actions">
				<button aria-disabled={busy}>{editing ? 'Save' : 'Schedule'}</button>
				<button type="button" onclick={cancelSchedule}>Cancel</button>
			</p>
		</form>
	</dialog>
	<Callout bind:text={error} />
</main>

<style>
	input[type="date"] { width: 100%; min-width: 0; }
	.page-title {
		display: flex;
		align-items: flex-start;
		justify-content: space-between;
		gap: var(--space-3);
	}

	/* A date never breaks inside; the run's sentence gets room to read. */
	td .tabular {
		white-space: nowrap;
	}
	.pagination {
		margin-top: var(--space-3);
	}
	.pagination button {
		box-shadow: none;
		transition: none;
	}
	p[role='status']:empty {
		margin: 0;
	}
	.last-run {
		min-width: 12rem;
	}
	section h2 {
		margin-top: 0;
	}
	/* How the last run went: the word says it, the tone follows. */
	.badge[data-run='sent'] {
		background: var(--success-soft);
		color: var(--success-text);
		border-color: var(--success-line);
	}
	.badge[data-run='not-mailed'] {
		background: var(--warning-soft);
		color: var(--warning-text);
		border-color: var(--warning-line);
	}
	.badge[data-run='failed'] {
		background: var(--danger-soft);
		color: var(--danger-text);
		border-color: var(--danger-line);
	}
</style>
