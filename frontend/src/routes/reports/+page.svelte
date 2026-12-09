<script lang="ts">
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
	import { CADENCES, CADENCE_TIMING, MAX_LAST_ALERTS, formOf, newForm, runWord, scheduleBody, scopeName, windowOf, type Allowed, type Report, type Schedule } from '#lib/reports';
	import { errorText } from '#lib/text';
	import Callout from '#lib/Callout.svelte';
	import { ask, say } from '#lib/notice.svelte';

	let reports = $state<Report[]>([]);
	let schedules = $state<Schedule[]>([]);
	let projects = $state<Project[]>([]);
	let allowed = $state<Allowed>({ report: [], schedule: [], mail: true });
	let project = $state('');
	let form = $state(newForm());
	let editing = $state<Schedule | null>(null); // the schedule the dialog edits, none when it makes one
	let busy = $state(false);
	let error = $state('');
	let loaded = $state(false); // the first load came back: an empty list is truly empty
	// Each modal shows its own refusal, inside it.
	let generateError = $state('');
	let scheduleError = $state('');
	let generateDialog: HTMLDialogElement;
	let scheduleDialog: HTMLDialogElement;

	async function run(fn: () => Promise<void>, fail = (msg: string) => (error = msg)) {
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
	const load = async () => {
		[reports, schedules, projects, allowed] = await Promise.all([
			api<Report[]>('GET', 'reports'),
			api<Schedule[]>('GET', 'scheduled-reports'),
			api<Project[]>('GET', 'projects'),
			api<Allowed>('GET', 'reports/allowed')
		]);
		loaded = true;
		// A report mail links here as ?report=<id>: its Open button takes the focus, which scrolls to it.
		const linked = Number(new URLSearchParams(location.search).get('report'));
		await tick();
		if (linked) document.querySelector<HTMLElement>(`[data-report="${linked}"] button`)?.focus();
	};
	onMount(() => {
		run(load);
	});

	// A global report is one click; a project report comes from its modal, which shows the refusal.
	const generate = (type: string, project_id?: number) =>
		run(
			async () => {
				await api('POST', 'reports', { type, project_id });
				reports = await api<Report[]>('GET', 'reports');
				if (project_id) generateDialog.close();
				say(`${project_id ? `Report of ${scopeName(project_id, projects)}` : 'Global report'} generated: it is first in the list.`);
			},
			project_id ? (msg) => (generateError = msg) : undefined
		);
	// Fetch the PDF with the session cookie so the page can show any refusal.
	const open = (r: Report) =>
		run(async () => {
			const res = await fetch(`/api/v1/reports/${r.id}/pdf`, { credentials: 'same-origin' });
			if (!res.ok) throw new ApiError(res.status, (await res.json().catch(() => ({}))).error ?? res.statusText);
			window.open(URL.createObjectURL(await res.blob()), '_blank');
		});
	// Deleting is narrower than viewing (can_delete): its creator, an admin, or a lead of its project.
	async function remove(r: Report) {
		if (!(await ask(`Delete the ${formatUTC(r.created_at)} report?`, 'Its PDF goes with it.'))) return;
		run(async () => {
			await api('DELETE', `reports/${r.id}`);
			reports = reports.filter((x) => x.id !== r.id);
			say('Report deleted.');
		});
	}
	const titled = (s: Schedule) => `${s.cadence} ${scopeName(s.project_id, projects)} report`;
	const put = (s: Schedule) => (schedules = schedules.map((x) => (x.id === s.id ? s : x)));
	function openSchedule(s?: Schedule) {
		editing = s ?? null;
		form = s ? formOf(s) : newForm();
		scheduleError = '';
		scheduleDialog.showModal();
	}
	const schedule = (e: SubmitEvent) => {
		e.preventDefault();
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
			const ran = await api<Schedule>('POST', `scheduled-reports/${s.id}/run`);
			put(ran);
			reports = await api<Report[]>('GET', 'reports');
			if (ran.last_run_status === 'failed') error = `The ${titled(ran)} failed: ${ran.last_run_detail}`;
			else say(`The ${titled(ran)} ran: ${ran.last_run_detail}.`);
		});
	async function unschedule(s: Schedule) {
		if (!(await ask(`Stop the ${titled(s)}?`, 'No more reports are generated or mailed from it; those already made stay.', 'Stop it'))) return;
		run(async () => {
			await api('DELETE', `scheduled-reports/${s.id}`);
			schedules = schedules.filter((x) => x.id !== s.id);
			say(`The ${titled(s)} stopped.`);
		});
	}
	const named = (ids: number[]) => ids.filter((id) => id !== 0);
</script>

<svelte:head><title>Reports - Re::Rack</title></svelte:head>

<main>
	<Bell />
	<h1>Reports</h1>

	<section class="card" aria-label="Reports list">
		<h2>Generated reports</h2>
		{#if allowed.report.length}
			<p class="row">
				{#if allowed.report.includes(0)}
					<button type="button" class="primary" disabled={busy} onclick={() => generate('global-report')}>Generate global report</button>
				{/if}
				{#if named(allowed.report).length}
					<button type="button" class="primary" data-new onclick={() => generateDialog.showModal()}><Icon name="plus" size={16} /> Generate project report</button>
				{/if}
			</p>
		{:else}
			<p class="hint">Reports are generated by admins and by accounts with a role on a project.</p>
		{/if}
		<div class="table-wrap"><table>
			<thead><tr><th>Created</th><th>Type</th><th>Scope</th><th>Created by</th><th>PDF</th><th></th></tr></thead>
			<tbody>
				{#each reports as r (r.id)}
					<tr data-report={r.id}>
						<td class="tabular">{formatUTC(r.created_at)}</td>
						<td><span class="badge">{r.type}</span>{r.schedule_id ? ` (schedule ${r.schedule_id})` : ''}</td>
						<td>{#if r.project_id}<span class="swatch" style="background: {projectColor(r.project_id, projects)}"></span> {/if}{scopeName(r.project_id, projects)}</td>
						<td>{r.created_by}</td>
						<td><button class="small" onclick={() => open(r)}>Open</button></td>
						<td>{#if r.can_delete}<button class="danger icon" onclick={() => remove(r)} aria-label="Delete the {formatUTC(r.created_at)} report" title="Delete"><Icon name="trash" /></button>{/if}</td>
					</tr>
				{:else}
					<tr><td colspan="6" class="muted">{loaded ? 'No report you may view.' : 'Loading…'}</td></tr>
				{/each}
			</tbody>
		</table></div>
	</section>

	<section class="card" aria-label="Scheduled reports">
		<h2>Scheduled</h2>
		{#if allowed.schedule.length}
			<p><button type="button" class="primary" data-new onclick={() => openSchedule()}><Icon name="plus" size={16} /> Schedule a report</button></p>
		{/if}
		{#if !allowed.mail && (allowed.schedule.length || schedules.length)}
			<p class="hint" data-mail-off><span class="badge" data-run="not-mailed">mail off</span> This server has no mail set up: scheduled reports are generated and listed above, but nobody is mailed.</p>
		{/if}
		<div class="table-wrap"><table>
			<thead><tr><th>Scope</th><th>Cadence</th><th>Alerts</th><th>Next run</th><th>Last run</th><th>Created by</th><th>Recipients</th><th></th></tr></thead>
			<tbody>
				{#each schedules as s (s.id)}
					<tr data-schedule={s.id}>
						<td>{#if s.project_id}<span class="swatch" style="background: {projectColor(s.project_id, projects)}"></span> {/if}{scopeName(s.project_id, projects)}</td>
						<td>{s.cadence}<br /><span class="muted">{CADENCE_TIMING[s.cadence]}</span></td>
						<td>{windowOf(s)}</td>
						<td>{#if s.paused}<span class="badge">paused</span>{:else}<span class="tabular">{formatUTC(s.next_run)}</span>{/if}</td>
						<td class="last-run">
							<span class="badge" data-run={s.last_run_status}>{runWord(s.last_run_status)}</span>
							{#if s.last_run_at}<span class="tabular">{formatUTC(s.last_run_at)}</span><br /><span class="muted">{s.last_run_detail}</span>{/if}
						</td>
						<td>{s.created_by}</td>
						<td>{s.recipients.join(', ') || 'nobody yet'}</td>
						<td>
							{#if allowed.schedule.includes(s.project_id ?? 0)}
								<span class="row">
									<button class="small" onclick={() => openSchedule(s)} aria-label="Edit the {titled(s)}">Edit</button>
									<button class="small" disabled={busy} onclick={() => runNow(s)} aria-label="Run the {titled(s)} now">Run now</button>
									<button class="small" disabled={busy} onclick={() => pause(s)} aria-label="{s.paused ? 'Resume' : 'Pause'} the {titled(s)}">{s.paused ? 'Resume' : 'Pause'}</button>
									<button class="danger icon" onclick={() => unschedule(s)} aria-label="Stop the {titled(s)}" title="Stop"><Icon name="trash" /></button>
								</span>
							{/if}
						</td>
					</tr>
				{:else}
					<tr><td colspan="8" class="muted">{loaded ? 'No scheduled report you may view.' : 'Loading…'}</td></tr>
				{/each}
			</tbody>
		</table></div>
	</section>
	<dialog bind:this={generateDialog} aria-labelledby="generate-title">
		<form
			aria-label="Project report"
			onsubmit={(e) => {
				e.preventDefault();
				generate('project-report', Number(project));
			}}
		>
			<h2 id="generate-title">Generate project report</h2>
			<label>
				Project
				<select required bind:value={project}>
					<option value="" disabled>pick one</option>
					{#each named(allowed.report) as id (id)}<option value={String(id)}>{scopeName(id, projects)}</option>{/each}
				</select>
			</label>
			{#if generateError}<p role="alert">{generateError}</p>{/if}
			<p class="row actions">
				<button disabled={busy}>Generate project report</button>
				<button type="button" onclick={() => generateDialog.close()}>Cancel</button>
			</p>
		</form>
	</dialog>
	<dialog bind:this={scheduleDialog} aria-labelledby="schedule-title">
		<form aria-label={editing ? 'Edit a scheduled report' : 'Schedule a report'} onsubmit={schedule}>
			<h2 id="schedule-title">{editing ? `Edit the ${titled(editing)}` : 'Schedule a report'}</h2>
			<label>
				Scope
				<select required disabled={!!editing} bind:value={form.scope}>
					<option value="" disabled>pick one</option>
					{#each editing ? [Number(form.scope)] : allowed.schedule as id (id)}<option value={String(id)}>{scopeName(id, projects)}</option>{/each}
				</select>
			</label>
			<label>
				Cadence
				<select bind:value={form.cadence}>{#each CADENCES as c (c)}<option value={c}>{c}: {CADENCE_TIMING[c]}</option>{/each}</select>
			</label>
			<fieldset>
				<legend>Alerts bundled</legend>
				<label><input type="radio" bind:group={form.mode} value="since" /> fired since the previous run</label>
				<label><input type="radio" bind:group={form.mode} value="last" /> the last <input type="number" min="1" max={MAX_LAST_ALERTS} required={form.mode === 'last'} bind:value={form.last} /></label>
				<label><input type="radio" bind:group={form.mode} value="range" /> fired from <input type="date" max={form.to} required={form.mode === 'range'} bind:value={form.from} /></label>
				<label>to <input type="date" min={form.from} required={form.mode === 'range'} bind:value={form.to} /></label>
			</fieldset>
			{#if form.mode === 'range'}<p class="hint">A fixed range does not move: every run bundles the alerts of the same days.</p>{/if}
			<p class="hint">
				Recipients are not picked: every admin, plus for a project its role holders, who have logged in at least once.
				{#if !allowed.mail}This server has no mail set up: the reports are generated, nobody is mailed.{/if}
			</p>
			{#if scheduleError}<p role="alert">{scheduleError}</p>{/if}
			<p class="row actions">
				<button disabled={busy}>{editing ? 'Save' : 'Schedule'}</button>
				<button type="button" onclick={() => scheduleDialog.close()}>Cancel</button>
			</p>
		</form>
	</dialog>
	<Callout bind:text={error} />
</main>

<style>
	/* A date never breaks inside; the run's sentence gets room to read. */
	td .tabular {
		white-space: nowrap;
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
		color: var(--success);
		border-color: var(--success-line);
	}
	.badge[data-run='not-mailed'] {
		background: var(--warning-soft);
		color: var(--warning);
		border-color: var(--warning-line);
	}
	.badge[data-run='failed'] {
		background: var(--danger-soft);
		color: var(--danger);
		border-color: var(--danger-line);
	}
</style>
