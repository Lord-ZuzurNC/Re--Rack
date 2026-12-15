<script lang="ts">
	import { firstInvalid } from '#lib/firstInvalid';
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
	import { CADENCES, CADENCE_TIMING, MAX_LAST_ALERTS, REPORT_TYPES, pdfSize, reportCoverage, formOf, newForm, scheduleBody, scheduleSentence, scopeName, type Allowed, type Report, type Schedule } from '#lib/reports';
	import { errorText } from '#lib/text';
	import Callout from '#lib/Callout.svelte';
	import { ask, dismissForm, say } from '#lib/notice.svelte';

	let reports = $state<Report[]>([]);
	let schedules = $state<Schedule[]>([]);
	let projects = $state<Project[]>([]);
	let allowed = $state<Allowed>({ report: [], schedule: [], mail: true });
	let scope = $state<number | null>(null);
	let lastScheduleScope: number | null = null;
	let scopeFilter = $state<number | null>(null);
	let scheduleFilter = $state<number | null>(null);
	let markedReport = $state<number | null>(null);
	let reportStatus = $state('');
	let missingReport = $state(false);

	const failed = $derived(schedules.filter((s) => s.last_run_status === 'failed'));
	const reportScopes = $derived([...new Set(reports.map((r) => r.project_id ?? 0))].sort((a, b) => scopeName(a, projects).localeCompare(scopeName(b, projects))));
	const recent = $derived(reports.find((r) => r.type !== 'scheduled' && (r.project_id ?? 0) === scope));
	const scheduleOf = (id: number | null) => schedules.find((s) => s.id === id);
	const latestRun = (s: Schedule) => reports.find((r) =>
		r.schedule_id === s.id && s.last_run_at && Date.parse(r.created_at) === Date.parse(s.last_run_at));

	let form = $state(newForm());
	let editing = $state<Schedule | null>(null); // the schedule the dialog edits, none when it makes one
	let busy = $state(false);
	let generating = $state(false);
	let filter = $state('');
	let historyPage = $state(0);
	const pageSize = 10;
	const matching = $derived(reports.filter((r) => (!filter || r.type === filter) && (scopeFilter === null || (r.project_id ?? 0) === scopeFilter) && (scheduleFilter === null || r.schedule_id === scheduleFilter)));
	const lastPage = $derived(Math.max(0, Math.ceil(matching.length / pageSize) - 1));
	const pageIndex = $derived(Math.min(historyPage, lastPage));
	const shown = $derived(matching.slice(pageIndex * pageSize, (pageIndex + 1) * pageSize));
	const reportName = (r: Report) => `${REPORT_TYPES[r.type]}, ${scopeName(r.project_id, projects)}, ${formatUTC(r.created_at)}, report ${r.id}`;
	const pdfHref = (r: Report) => `/api/v1/reports/${r.id}/pdf`;
	let error = $state('');
	// Each modal shows its own refusal, inside it.
	let scheduleError = $state('');
	let invalidDate = $state<string | null>(null);
	let scheduleInitial = '';
	const cancelSchedule = () => dismissForm(scheduleDialog, JSON.stringify(form) !== scheduleInitial, busy);
	let scheduleOpener: HTMLElement | null;
	let scheduleDialog: HTMLDialogElement;

	async function run(fn: () => Promise<void>, fail = (msg: string) => (error = msg), forbidden = '') {
		if (busy) return;
		try {
			fail('');
			busy = true;
			await fn();
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return void goto('/login/');
			fail(err instanceof ApiError && err.status === 403 && forbidden ? `Your role cannot ${forbidden}.` : errorText(err));
		} finally {
			busy = false;
		}
	}
	const historyLoad = task(() => api<Report[]>('GET', 'reports'), async (value) => {
		reports = value;
		const linked = new URLSearchParams(location.search).get('report');
		if (linked === null) return;
		const report = reports.find((r) => String(r.id) === linked);
		missingReport = !report;
		if (report) await markReport(report, `Showing report #${report.id} from your link.`);
	});
	const schedulesLoad = task(() => api<Schedule[]>('GET', 'scheduled-reports'), (value) => { schedules = value; });
	const projectsLoad = task(() => api<Project[]>('GET', 'projects'), (value) => { projects = value; });
	const allowedLoad = task(() => api<Allowed>('GET', 'reports/allowed'), (value) => {
		allowed = value;
		if (value.report.length === 1) scope = value.report[0];
	});
	onMount(() => { void Promise.allSettled([historyLoad.run(), schedulesLoad.run(), projectsLoad.run(), allowedLoad.run()]); });

	async function markReport(report: Report, message: string) {
		filter = '';
		scopeFilter = scheduleFilter = null;
		historyPage = Math.floor(reports.findIndex((r) => r.id === report.id) / pageSize);
		markedReport = report.id;
		reportStatus = message;
		await tick();
		document.querySelector<HTMLElement>(`[data-report="${report.id}"] [data-open-pdf]`)?.focus();
	}
	async function generate() {
		if (busy || scope === null) return;
		const id = scope;
		const name = scopeName(id, projects);
		const type = id === 0 ? 'global-report' : 'project-report';
		if (recent && Date.now() - Date.parse(recent.created_at) < 60_000) {
			const previous = recent;
			if (!(await ask(`Generate another report for ${name}?`, `Report #${previous.id} was generated less than a minute ago.`, 'Generate again', 'default', {
				links: [{ href: pdfHref(previous), label: `Open report #${previous.id}` }]
			}))) return;
		}
		await run(async () => {
			generating = true;
			try {
				const made = await api<Report>('POST', 'reports', { type, project_id: id || undefined });
				reports.unshift(made);
				await markReport(made, `Report #${made.id} generated for ${name}.`);
			} finally {
				generating = false;
			}
		}, undefined, `generate a report for ${name}`);
	}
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
		}, undefined, `delete report #${r.id} for ${scopeName(r.project_id, projects)}`);
	}
	const titled = (s: Schedule) => `${s.cadence} ${scopeName(s.project_id, projects)} report`;
	const put = (s: Schedule) => (schedules = schedules.map((x) => (x.id === s.id ? s : x)));
	function openSchedule(s?: Schedule) {
		scheduleOpener = document.activeElement as HTMLElement | null;
		editing = s ?? null;
		form = s ? formOf(s) : newForm();
		if (!s) {
			if (lastScheduleScope !== null && allowed.schedule.includes(lastScheduleScope)) form.scope = String(lastScheduleScope);
			else if (allowed.schedule.length === 1) form.scope = String(allowed.schedule[0]);
		}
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
		const invalid = firstInvalid(scheduleDialog);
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
					lastScheduleScope = made.project_id ?? 0;
					say(`The ${titled(made)} is scheduled.`);
				}
				scheduleDialog.close();
			},
			(msg) => (scheduleError = msg),
			`${editing ? 'edit the schedule' : 'schedule a report'} for ${scopeName(Number(form.scope), projects)}`
		);
	};
	const pause = (s: Schedule) =>
		run(async () => {
			const saved = await api<Schedule>('PUT', `scheduled-reports/${s.id}`, scheduleBody({ ...formOf(s), paused: !s.paused }));
			put(saved);
			say(`The ${titled(saved)} is ${saved.paused ? 'paused: it runs only when asked' : 'running again'}.`);
		}, undefined, `${s.paused ? 'resume' : 'pause'} the schedule for ${scopeName(s.project_id, projects)}`);
	// A failed run is not a refused call: the schedule comes back saying what went wrong.
	const runNow = (s: Schedule) =>
		run(async () => {
			generating = true;
			try {
				const ran = await api<Schedule>('POST', `scheduled-reports/${s.id}/run`);
				put(ran);
				if (ran.last_run_status === 'failed') {
					await tick();
					document.getElementById(`schedule-${s.id}`)?.focus();
				} else {
					say(`The ${titled(ran)} ran.`);
				}
				try {
					reports = await api<Report[]>('GET', 'reports');
				} catch {
					void historyLoad.run();
				}
			} finally {
				generating = false;
			}
		}, undefined, `run the schedule for ${scopeName(s.project_id, projects)}`);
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
		}, undefined, `stop the schedule for ${scopeName(s.project_id, projects)}`);
	}
	async function showRuns(s: Schedule) {
		filter = '';
		scopeFilter = null;
		scheduleFilter = s.id;
		historyPage = 0;
		reportStatus = `Showing runs of the ${titled(s)}.`;
		await tick();
		document.getElementById('history-title')?.focus();
	}
</script>

<svelte:head><title>Reports - Re::Rack</title></svelte:head>

<main>
	<header class="page-title"><h1>Reports</h1><Bell inline /></header>
	<p>Generate, download and schedule PDFs of inventory and alerts.</p>

	<section class="card" aria-label="Reports list">
		<h2 id="history-title" tabindex="-1">Generated reports</h2>
		<p class="hint">Global and project reports include current inventory and alerts. Scheduled runs bundle alerts for their configured window.</p>
		{#if allowed.report.length}
			<form class="row report-controls" aria-label="Generate report" onsubmit={(e) => { e.preventDefault(); void generate(); }}>
				<label>Scope <select bind:value={scope}>
					<option value={null}>Choose a scope</option>
					{#each allowed.report as id (id)}<option value={id}>{scopeName(id, projects)}</option>{/each}
				</select></label>
				<button class="primary" aria-disabled={busy} disabled={scope === null}>{generating ? 'Generating…' : 'Generate'}</button>
			</form>
		{:else if !allowedLoad.loading && !allowedLoad.error}
			<p class="hint">Admins can generate global reports. Admins and project role holders can generate reports for their projects.</p>
		{/if}
		<p class="report-status" role="status">{generating ? 'Generating PDF…' : reportStatus}</p>
		{#if missingReport}<p class="hint" role="alert">This report could not be found among the reports you can view.</p>{/if}
		{#if reports.length}
			<div class="row report-controls">
				<label>Report type
					<select bind:value={filter} onchange={() => (historyPage = 0)}>
						<option value="">All types</option>
						{#each Object.entries(REPORT_TYPES) as [type, label] (type)}<option value={type}>{label}</option>{/each}
					</select>
				</label>
				<label>Scope filter <select bind:value={scopeFilter} onchange={() => (historyPage = 0)}>
					<option value={null}>All scopes</option>
					{#each reportScopes as id (id)}<option value={id}>{scopeName(id, projects)}</option>{/each}
				</select></label>
			</div>
		{/if}
		{#if scheduleFilter !== null}<button type="button" class="small" onclick={() => { scheduleFilter = null; historyPage = 0; reportStatus = ''; }}>Clear runs filter</button>{/if}
		<Load label="Report history" tasks={{ 'Report history': historyLoad, 'Project names': projectsLoad, 'Report permissions': allowedLoad }} />
		{#if !historyLoad.error && (!historyLoad.loading || reports.length)}
		<!-- svelte-ignore a11y_no_noninteractive_tabindex (Keyboard scrolling.) -->
		<div class="table-wrap" role="region" aria-label="Report history" aria-busy={historyLoad.loading} tabindex="0"><table class="stack">
			<caption class="sr-only">Report history</caption>
			<thead><tr><th scope="col">Created</th><th scope="col">Type</th><th scope="col">Scope</th><th scope="col">Coverage and source</th><th scope="col">PDF</th><th scope="col"><span class="sr-only">Actions</span></th></tr></thead>
			<tbody>
				{#each shown as r (r.id)}
					<tr data-report={r.id} class:highlighted={r.id === markedReport}>
						<td data-label="Created" class="tabular">{formatUTC(r.created_at)} <span class="muted">#{r.id}</span></td>
						<td data-label="Type"><span class="badge">{r.type === 'scheduled' ? 'Scheduled' : REPORT_TYPES[r.type]}</span></td>
						<td data-label="Scope"><span class="scope-name">{#if r.project_id}<span class="swatch" style="background: {projectColor(r.project_id, projects)}"></span> {/if}{scopeName(r.project_id, projects)}</span></td>
						<td data-label="Source">
							{#if r.type === 'scheduled'}
								{reportCoverage(r)}
								{#if scheduleOf(r.schedule_id)}
									<a class="schedule-link" href="#schedule-{r.schedule_id}">{scheduleOf(r.schedule_id)?.cadence} {scopeName(r.project_id, projects)} schedule</a>
								{:else if r.schedule_id && !schedulesLoad.loading && !schedulesLoad.error}
									<p class="hint">Schedule #{r.schedule_id} is unavailable.</p>
								{/if}
							{:else if r.created_by}<span class="hint">By {r.created_by}</span>{:else}–{/if}
						</td>
						<td data-label="PDF">
							<span class="tabular">{pdfSize(r.pdf_bytes)}</span>
							<div class="row">
								<a data-open-pdf href={pdfHref(r)} target="_blank" rel="noopener" aria-label="Open PDF for {reportName(r)} (new tab)">Open</a>
								<a href={`${pdfHref(r)}?download=1`} download aria-label="Download PDF for {reportName(r)}">Download</a>
							</div>
						</td>
						<td data-label="Actions">{#if r.can_delete}<button class="icon muted-icon" data-delete-report aria-disabled={busy} onclick={(e) => remove(r, e.currentTarget)} aria-label="Delete {reportName(r)}" title="Delete"><Icon name="trash" /></button>{/if}</td>
					</tr>
				{:else}
					<tr><td colspan="6" class="muted">{filter || scopeFilter !== null || scheduleFilter !== null ? 'No reports match these filters.' : 'No reports yet. Reports appear here after generation.'}</td></tr>
				{/each}
			</tbody>
		</table></div>
		{/if}
		{#if lastPage}
			<nav class="row pagination" aria-label="Report history pages">
				<button type="button" class="small" aria-disabled={!pageIndex} onclick={() => { if (pageIndex) historyPage = pageIndex - 1; }}>Previous</button>
				<span class="tabular muted" role="status">Page {pageIndex + 1} of {lastPage + 1}</span>
				<button type="button" class="small" aria-disabled={pageIndex === lastPage} onclick={() => { if (pageIndex < lastPage) historyPage = pageIndex + 1; }}>Next</button>
			</nav>
		{/if}
	</section>

	<section class="card" aria-label="Scheduled reports">
		<h2 id="scheduled-title" tabindex="-1">Scheduled</h2>
		{#if failed.length}
			<p class="failure" role="status">{failed.length === 1 ? 'One schedule’s last run failed.' : `${failed.length} schedules’ last runs failed.`}
				{#each failed as s (s.id)} <a class="anchor" href="#schedule-{s.id}">{titled(s)}</a>{/each}
			</p>
		{/if}
		{#if allowed.schedule.length}
			<p><button type="button" data-new aria-disabled={busy} onclick={() => { if (!busy) openSchedule(); }}>Schedule a report</button></p>
		{:else if !allowedLoad.loading && !allowedLoad.error}
			<p class="hint">Admins can schedule reports. System engineers and project managers can schedule reports for their projects.</p>
		{/if}
		{#if !allowed.mail && (allowed.schedule.length || schedules.length)}
			<p class="hint" data-mail-off><span class="badge" data-run="not-mailed">Mail off</span> Scheduled PDFs still appear in the report history. This server has no outgoing mail configured.</p>
		{/if}
		<Load task={schedulesLoad} label="Scheduled reports" />
		{#if !schedulesLoad.loading && !schedulesLoad.error}
			<ul class="schedule-list" aria-label="Report schedules">
				{#each schedules as s (s.id)}
					{@const sentence = scheduleSentence(s, projects)}
					{@const report = latestRun(s)}
					<li class="card" data-schedule={s.id} class:highlighted={s.last_run_status === 'failed'}>
						{#if allowed.schedule.includes(s.project_id ?? 0)}
							<div class="row schedule-actions">
								<button class="small" aria-disabled={busy} onclick={() => { if (!busy) openSchedule(s); }} aria-label="Edit the {titled(s)}">Edit</button>
								<button class="small" aria-disabled={busy} onclick={() => runNow(s)} aria-label="Run the {titled(s)} now">Run now</button>
								<button class="small" aria-disabled={busy} onclick={() => pause(s)} aria-label="{s.paused ? 'Resume' : 'Pause'} the {titled(s)}">{s.paused ? 'Resume' : 'Pause'}</button>
								<button class="icon muted-icon" data-delete-schedule aria-disabled={busy} onclick={(e) => unschedule(s, e.currentTarget)} aria-label="Stop the {titled(s)}" title="Stop"><Icon name="trash" /></button>
							</div>
						{/if}
						<h3 id="schedule-{s.id}" tabindex="-1">
							{sentence[0]} · <span class="scope-name">{#if s.project_id}<span class="swatch" style="background: {projectColor(s.project_id, projects)}"></span> {/if}{sentence[1]}</span> · {sentence[2]} · <span class="badge" data-run={s.last_run_status}>{sentence[3]}</span>
						</h3>
						<p class="hint">{s.paused ? 'Paused' : `Next run ${formatUTC(s.next_run)}`}{#if s.last_run_at}{' · '}Last run {formatUTC(s.last_run_at)}{/if}</p>
						{#if s.last_run_status === 'failed' && s.last_run_detail}<p class="failure">{s.last_run_detail}</p>{/if}
						{#if s.recipients.length}<p class="hint">{allowed.mail ? 'Mailed to' : 'Would be mailed to'} {s.recipients.join(', ')}</p>{/if}
						<div class="row">
							{#if report}<a class="anchor" href={pdfHref(report)} target="_blank" rel="noopener" aria-label="Open report #{report.id} (new tab)">Open report</a>{/if}
							<button type="button" class="small" onclick={() => showRuns(s)}>Runs</button>
						</div>
					</li>
				{/each}
			</ul>
			{#if !schedules.length}<p class="hint">No schedules yet. Schedules generate PDFs automatically and mail them when outgoing mail is available.</p>{/if}
		{/if}
	</section>
	<dialog bind:this={scheduleDialog} aria-labelledby="schedule-title" onclose={() => restoreFocus(scheduleOpener, document.getElementById('scheduled-title'))} oncancel={(e) => { e.preventDefault(); void cancelSchedule(); }}>
		<form aria-label={editing ? 'Edit a scheduled report' : 'Schedule a report'} novalidate onsubmit={schedule}>
			<h2 id="schedule-title">{editing ? `Edit the ${titled(editing)}` : 'Schedule a report'}</h2>
			{#if editing}
				<p>Scope <strong>{scopeName(editing.project_id, projects)}</strong></p>
			{:else}
			<label>
				Scope
				<select id="schedule-scope" aria-invalid={invalidDate === 'schedule-scope'} aria-describedby={invalidDate === 'schedule-scope' ? 'schedule-scope-error' : undefined} required bind:value={form.scope}>
					<option value="" disabled>pick one</option>
					{#each allowed.schedule as id (id)}<option value={String(id)}>{scopeName(id, projects)}</option>{/each}
				</select>
				{#if invalidDate === 'schedule-scope'}<span id="schedule-scope-error" class="field-error">Choose a scope.</span>{/if}
			</label>
			{/if}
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

		.report-controls { align-items: end; flex-wrap: wrap; }
	.report-status { min-height: 1.5em; }
	.report-status:empty { background: none; }
	.scope-name { display: inline-flex; align-items: center; gap: var(--space-1); white-space: nowrap; }
	.schedule-list { display: grid; gap: var(--space-3); padding: 0; list-style: none; }
	.schedule-list li { overflow-wrap: anywhere; }
	.schedule-actions { flex-wrap: wrap; }
	.schedule-list h3 { font-size: 1rem; }
	.failure { color: var(--danger-text); }
	.failure a { margin-inline-end: var(--space-2); }
	.highlighted, tr.highlighted > td { background: var(--surface-2); }
	button.muted-icon { color: var(--muted); }
	.schedule-link { display: block; }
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
