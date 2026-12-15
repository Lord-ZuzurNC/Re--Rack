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
	import { audienceText, CADENCES, CADENCE_TIMING, failureAdvice, MAX_LAST_ALERTS, pickScope, REPORT_TYPES, pdfSize, reportCoverage, reportTitle, runResult, runWord, savedScope, scheduleNames, formOf, newForm, scheduleBody, scopeName, windowOf, type Allowed, type Report, type Schedule } from '#lib/reports';
	import { errorText } from '#lib/text';
	import Callout from '#lib/Callout.svelte';
	import { ask, dismissForm, say } from '#lib/notice.svelte';

	let reports = $state<Report[]>([]);
	let schedules = $state<Schedule[]>([]);
	let projects = $state<Project[]>([]);
	let allowed = $state<Allowed>({ report: [], schedule: [], mail: true });
	let scope = $state<number | null>(null);
	let scopeMissing = $state(false);
	// The scope last generated for, kept for the next visit (SPEC §12).
	const SCOPE_KEY = 'rerack.reports.scope';
	let lastScheduleScope: number | null = null;
	let scopeFilter = $state<number | null>(null);
	let scheduleFilter = $state<number | null>(null);
	let markedReport = $state<number | null>(null);
	let reportStatus = $state('');
	let missingReport = $state(false);

	const failed = $derived(schedules.filter((s) => s.last_run_status === 'failed'));
	const names = $derived(scheduleNames(schedules, projects));
	const reportScopes = $derived([...new Set(reports.map((r) => r.project_id ?? 0))].sort((a, b) => scopeName(a, projects).localeCompare(scopeName(b, projects))));
	const recent = $derived(reports.find((r) => r.type !== 'scheduled' && (r.project_id ?? 0) === scope));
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
		// The scope of the last visit if still allowed, else Global for an admin, else the only one.
		scope = pickScope([savedScope(localStorage.getItem(SCOPE_KEY)), 0], value.report);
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
		if (busy) return;
		scopeMissing = scope === null;
		if (scope === null) return void document.getElementById('report-scope')?.focus();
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
				localStorage.setItem(SCOPE_KEY, String(id));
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
		if (!(await ask(`Delete ${reportTitle(r, projects)}?`, 'Its PDF goes with it.'))) return;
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
		// A new schedule starts on the scope last scheduled, else the one Generate shows.
		if (!s) form.scope = String(pickScope([lastScheduleScope, scope], allowed.schedule) ?? '');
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
	// A failed run is not a refused call: the schedule comes back saying what went wrong. Its
	// report, stored even when a mail failed, is marked in the history either way.
	const runNow = (s: Schedule) =>
		run(async () => {
			generating = true;
			try {
				const ran = await api<Schedule>('POST', `scheduled-reports/${s.id}/run`);
				put(ran);
				try {
					reports = await api<Report[]>('GET', 'reports');
				} catch {
					void historyLoad.run();
				}
				const result = runResult(titled(ran), ran);
				const made = latestRun(ran);
				if (made) await markReport(made, `Report #${made.id} is this run.`);
				if (result.ok) return say(result.text);
				error = result.text;
				await tick();
				document.getElementById(`schedule-${s.id}`)?.focus();
			} finally {
				generating = false;
			}
		}, undefined, `run the schedule for ${scopeName(s.project_id, projects)}`);
	const clearRuns = () => { scheduleFilter = null; historyPage = 0; reportStatus = ''; };
	async function unschedule(s: Schedule, button: HTMLButtonElement) {
		if (busy) return;
		const actions = Array.from(document.querySelectorAll<HTMLButtonElement>('[data-delete-schedule]'));
		if (!(await ask(`Remove the schedule “${names.get(s.id)}”?`, 'No more reports are generated or mailed from it; those already made stay.', 'Remove schedule'))) return;
		run(async () => {
			await api('DELETE', `scheduled-reports/${s.id}`);
			schedules = schedules.filter((x) => x.id !== s.id);
			if (scheduleFilter === s.id) clearRuns();
			await tick();
			focusAfterRemove(actions, button, document.getElementById('scheduled-title'));
			say(`The ${titled(s)} schedule is removed.`);
		}, undefined, `remove the schedule for ${scopeName(s.project_id, projects)}`);
	}
	async function showRuns(s: Schedule) {
		filter = '';
		scopeFilter = null;
		scheduleFilter = s.id;
		historyPage = 0;
		reportStatus = `Showing runs of ${names.get(s.id)}.`;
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
			<form class="row report-controls" aria-label="Generate report" novalidate onsubmit={(e) => { e.preventDefault(); void generate(); }}>
				<label>Scope <select id="report-scope" bind:value={scope} onchange={() => (scopeMissing = false)} aria-invalid={scopeMissing} aria-describedby={scopeMissing ? 'report-scope-error' : undefined}>
					<option value={null}>Choose a scope</option>
					{#each allowed.report as id (id)}<option value={id}>{scopeName(id, projects)}</option>{/each}
				</select>
				{#if scopeMissing}<span id="report-scope-error" class="field-error">Choose a scope to generate its report.</span>{/if}</label>
				<button class="primary" aria-disabled={busy}>{generating ? 'Generating…' : 'Generate'}</button>
				<span class="report-status" role="status">{generating ? 'Generating PDF…' : reportStatus}</span>
			</form>
		{:else}
			{#if !allowedLoad.loading && !allowedLoad.error}<p class="hint">Admins can generate global reports. Admins and project role holders can generate reports for their projects.</p>{/if}
			<span class="report-status" role="status">{reportStatus}</span>
		{/if}
		{#if missingReport}<p class="hint" role="alert">This report could not be found among the reports you can view.</p>{/if}
		{#if reports.length > 5}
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
		{#if scheduleFilter !== null}
			<p class="runs-chip"><span class="badge accent">Runs of: {names.get(scheduleFilter) ?? 'a removed schedule'} <button type="button" class="icon" aria-label="Clear the runs filter" title="Clear the runs filter" onclick={clearRuns}><Icon name="close" size={14} /></button></span></p>
		{/if}
		<Load label="Report history" tasks={{ 'Report history': historyLoad, 'Project names': projectsLoad, 'Report permissions': allowedLoad }} />
		{#if !historyLoad.error && (!historyLoad.loading || reports.length)}
		<!-- svelte-ignore a11y_no_noninteractive_tabindex (Keyboard scrolling.) -->
		<div class="table-wrap" role="region" aria-label="Report history" aria-busy={historyLoad.loading} tabindex="0"><table class="stack">
			<caption class="sr-only">Report history</caption>
			<thead><tr><th scope="col">Created</th><th scope="col">Type</th><th scope="col">Scope</th><th scope="col">Coverage and source</th><th scope="col">PDF</th></tr></thead>
			<tbody>
				{#each shown as r (r.id)}
					<tr data-report={r.id} class:highlighted={r.id === markedReport}>
						<td data-label="Created" class="tabular">{formatUTC(r.created_at)} <span class="muted">#{r.id}</span></td>
						<td data-label="Type"><span class="badge">{r.type === 'scheduled' ? 'Scheduled' : REPORT_TYPES[r.type]}</span></td>
						<td data-label="Scope"><span class="scope-name">{#if r.project_id}<span class="swatch" style="background: {projectColor(r.project_id, projects)}"></span> {/if}{scopeName(r.project_id, projects)}</span></td>
						<td data-label="Coverage and source">
							{#if r.type === 'scheduled'}
								{reportCoverage(r)}
								{#if r.schedule_id && names.has(r.schedule_id)}
									<a class="schedule-link" href="#schedule-{r.schedule_id}">{names.get(r.schedule_id)}</a>
								{:else if r.schedule_id && !schedulesLoad.loading && !schedulesLoad.error}
									<span class="hint schedule-link">From a removed schedule</span>
								{/if}
							{:else if r.created_by}<span class="hint">By {r.created_by}</span>{:else}–{/if}
						</td>
						<td data-label="PDF">
							<div class="row pdf">
								<span class="tabular">{pdfSize(r.pdf_bytes)}</span>
								<a data-open-pdf href={pdfHref(r)} target="_blank" rel="noopener" aria-label="Open PDF for {reportName(r)} (new tab)">Open</a>
								<a href={`${pdfHref(r)}?download=1`} download aria-label="Download PDF for {reportName(r)}">Download</a>
								{#if r.can_delete}<button class="icon danger" data-delete-report aria-disabled={busy} onclick={(e) => remove(r, e.currentTarget)} aria-label="Delete {reportName(r)}" title="Delete this report"><Icon name="trash" /></button>{/if}
							</div>
						</td>
					</tr>
				{:else}
					<tr><td colspan="5" class="muted">{filter || scopeFilter !== null || scheduleFilter !== null ? 'No reports match these filters.' : allowed.report.length ? 'No reports yet. Choose a scope above and generate the first one.' : 'No reports yet. Reports of your projects appear here once someone generates them.'}</td></tr>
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
			<div class="failure-banner" role="status">
				<p>{failed.length === 1 ? 'One schedule’s last run failed:' : `${failed.length} schedules’ last runs failed:`}</p>
				<ul>{#each failed as s (s.id)}<li><a href="#schedule-{s.id}">{names.get(s.id)}</a></li>{/each}</ul>
			</div>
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
					{@const report = latestRun(s)}
					{@const mine = allowed.schedule.includes(s.project_id ?? 0)}
					<li data-schedule={s.id} class:paused={s.paused}>
						<h3 id="schedule-{s.id}" tabindex="-1">
							<span class="scope-name">{#if s.project_id}<span class="swatch" style="background: {projectColor(s.project_id, projects)}"></span>{/if}{names.get(s.id)}</span>
							<span class="badge" data-run={s.last_run_status}>{s.last_run_status ? `Last run ${runWord(s.last_run_status)}` : 'Never run'}</span>
							{#if s.paused}<span class="badge">Paused</span>{/if}
						</h3>
						<p class="hint">Bundles {windowOf(s)}{' · '}{s.paused ? 'Runs only when asked' : `Next run ${formatUTC(s.next_run)}`}{#if s.last_run_at}{' · '}Last run {formatUTC(s.last_run_at)}{/if}</p>
						{#if s.last_run_status === 'failed' && s.last_run_detail}
							<p class="failure">{s.last_run_detail}</p>
							<p class="hint">{failureAdvice(s.last_run_detail)}</p>
						{/if}
						{#if s.recipients.length}
							<details class="audience">
								<summary>{audienceText(s, projects, allowed.mail)}</summary>
								<ul>{#each s.recipients as email (email)}<li>{email}</li>{/each}</ul>
							</details>
						{:else}
							<p class="hint">{audienceText(s, projects, allowed.mail)}</p>
						{/if}
						<div class="row schedule-actions">
							{#if mine}
								<button class="small" aria-disabled={busy} onclick={() => runNow(s)} aria-label="Run now: {names.get(s.id)}">Run now</button>
								<button class="small" aria-disabled={busy} onclick={() => { if (!busy) openSchedule(s); }} aria-label="Edit: {names.get(s.id)}">Edit</button>
							{/if}
							{#if report}<a class="anchor" href={pdfHref(report)} target="_blank" rel="noopener" aria-label="Open report #{report.id} (new tab)">Open report</a>{/if}
							{#if s.last_run_at}<button type="button" class="small" onclick={() => showRuns(s)} aria-label="Runs of {names.get(s.id)}">Runs</button>{/if}
							{#if mine}
								<details class="more">
									<summary aria-label="More actions: {names.get(s.id)}">More</summary>
									<div class="row">
										<button class="small" aria-disabled={busy} onclick={() => pause(s)}>{s.paused ? 'Resume' : 'Pause'}</button>
										<button class="small danger" data-delete-schedule aria-disabled={busy} onclick={(e) => unschedule(s, e.currentTarget)}>Remove schedule</button>
									</div>
								</details>
							{/if}
						</div>
					</li>
				{/each}
			</ul>
			{#if !schedules.length}<p class="hint">{allowed.schedule.length ? `No schedules yet. Schedule a report to get its PDF generated on a cadence${allowed.mail ? ' and mailed' : ''}.` : 'No schedules for your projects yet.'}</p>{/if}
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
					<option value="" disabled>Choose a scope</option>
					{#each allowed.schedule as id (id)}<option value={String(id)}>{scopeName(id, projects)}</option>{/each}
				</select>
				{#if invalidDate === 'schedule-scope'}<span id="schedule-scope-error" class="field-error">Choose a scope.</span>{/if}
			</label>
			{/if}
			<label>
				Cadence
				<select id="cadence" bind:value={form.cadence}>{#each CADENCES as c (c)}<option value={c}>{c[0].toUpperCase() + c.slice(1)} ({CADENCE_TIMING[c]})</option>{/each}</select>
			</label>
			<fieldset>
				<legend>Alerts to bundle</legend>
				<label><input type="radio" bind:group={form.mode} value="since" /> Alerts fired since the previous run</label>
				<label><input type="radio" bind:group={form.mode} value="last" /> The most recent alerts</label>
				{#if form.mode === 'last'}<label>Number of alerts <input id="alert-count" aria-invalid={invalidDate === 'alert-count'} aria-describedby={invalidDate === 'alert-count' ? 'alert-count-error' : undefined} type="number" min="1" max={MAX_LAST_ALERTS} required={form.mode === 'last'} bind:value={form.last} />{#if invalidDate === 'alert-count'}<span id="alert-count-error" class="field-error">Enter 1 to {MAX_LAST_ALERTS} alerts.</span>{/if}</label>{/if}
				<label><input type="radio" bind:group={form.mode} value="range" /> Alerts fired in a fixed date range</label>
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

	/* A date never breaks inside. */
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
	/* An idle live region waits rendered and takes no room. */
	.report-status:empty {
		position: absolute;
		width: 1px;
		height: 1px;
		overflow: hidden;
		clip-path: inset(50%);
	}
	.runs-chip .badge { font-size: inherit; }
	.runs-chip button { color: inherit; }
	.pdf { flex-wrap: wrap; align-items: center; }
	.scope-name { display: inline-flex; align-items: center; gap: var(--space-2); }
	/* Schedules are rows of one list, divided by a border: no card in the card. */
	.schedule-list { margin: 0; padding: 0; list-style: none; }
	.schedule-list > li { padding-block: var(--space-3); overflow-wrap: anywhere; }
	.schedule-list > li + li { border-top: 1px solid var(--border); }
	.schedule-list h3 { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); margin: 0 0 var(--space-1); font-size: 1rem; }
	.schedule-list p { margin: 0 0 var(--space-1); }
	.schedule-list .paused h3 .scope-name { color: var(--muted); }
	.schedule-actions { flex-wrap: wrap; align-items: center; margin-top: var(--space-2); }
	.more > summary { cursor: pointer; color: var(--muted); }
	.more > .row { margin-top: var(--space-2); }
	.audience > summary { cursor: pointer; color: var(--muted); font-size: 0.9em; }
	.audience ul { margin: var(--space-1) 0 0; font-size: 0.9em; }
	.failure { color: var(--danger-text); }
	.failure-banner {
		margin-bottom: var(--space-3);
		padding: var(--space-3) var(--space-4);
		border: 1px solid var(--danger-line);
		border-radius: var(--radius);
		background: var(--danger-soft);
		color: var(--danger-text);
	}
	.failure-banner p { margin: 0; }
	.failure-banner ul { margin: var(--space-1) 0 0; padding-left: var(--space-5); }
	.highlighted, tr.highlighted > td { background: var(--surface-2); }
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
