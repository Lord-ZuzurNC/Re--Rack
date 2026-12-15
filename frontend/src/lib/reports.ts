// Reports (SPEC §12) as the API returns them, and the scheduled-report form's body.
// Who may generate, see or schedule what is the server's (GET reports/allowed); this
// only names and shapes.
import type { Project } from './ownership';
import { formatDate, formatUTC } from './dates';
import { plural } from './text';

export const REPORT_TYPES = {
	'global-report': 'Global report',
	'project-report': 'Project report',
	scheduled: 'Scheduled report'
} as const;

export interface Report {
	id: number;
	type: keyof typeof REPORT_TYPES;
	project_id: number | null;
	schedule_id: number | null;
	created_by: string;
	created_at: string;
	pdf_bytes: number;
	last_alerts: number;
	alerts_from: string | null;
	alerts_to: string | null;
	/** The window ran from the schedule's previous run (alerts_from, to the second), not between two days. */
	since_previous?: boolean;
	/** Read-only: its creator, an admin, or a system-engineer/project-manager of its project. */
	can_delete: boolean;
}

/** Coverage is frozen at generation time, independently of any later schedule edits. */
export function reportCoverage(r: Pick<Report, 'type' | 'last_alerts' | 'alerts_from' | 'alerts_to' | 'since_previous'>): string {
	if (r.type !== 'scheduled') return 'Current inventory and alerts';
	if (r.last_alerts) return `Last ${plural(r.last_alerts, 'alert')}`;
	if (r.since_previous && r.alerts_from) return `Alerts since the previous run (${formatUTC(r.alerts_from)})`;
	if (r.alerts_from && r.alerts_to) return `Alerts from ${formatDate(r.alerts_from)} to ${formatDate(r.alerts_to)}`;
	return 'Alert window unavailable';
}

export const pdfSize = (bytes: number): string => bytes < 1024 ? `${bytes} B` : `${Math.round(bytes / 1024)} KiB`;

export interface Schedule {
	id: number;
	project_id: number | null;
	cadence: Cadence;
	paused: boolean;
	since_previous: boolean; // the alert window is one of: since the previous run, the last n, a fixed range
	last_alerts: number;
	alerts_from: string | null;
	alerts_to: string | null;
	created_by: string;
	last_run_at: string | null;
	last_run_status: RunStatus;
	last_run_detail: string; // the server's sentence on the last run
	recipients: string[]; // computed by the server: the scope's viewers who logged in at least once
	next_run: string | null; // computed by the server: none while paused
}

/** How a schedule's last run went: '' before the first. */
export type RunStatus = '' | 'sent' | 'not-mailed' | 'failed';
const RUN_WORDS: Record<RunStatus, string> = { '': 'never run', sent: 'sent', 'not-mailed': 'not mailed', failed: 'failed' };
/** The word a run status is shown as. */
export const runWord = (status: RunStatus): string => RUN_WORDS[status];

export const CADENCES = ['daily', 'weekly', 'monthly'] as const;
export type Cadence = (typeof CADENCES)[number];
/** When each cadence runs (SPEC §12). */
export const CADENCE_TIMING: Record<Cadence, string> = {
	daily: 'every day at 00:00 UTC',
	weekly: 'every Sunday at 00:00 UTC',
	monthly: 'the 1st of each month at 00:00 UTC'
};
/** The most alerts a last-n window takes (models.MaxLastAlerts). */
export const MAX_LAST_ALERTS = 1000;

/** The project ids (0: global) the account may report on and schedule, and whether the app can mail. */
export interface Allowed {
	report: number[];
	schedule: number[];
	mail: boolean;
}

/** A scope's name: "Global" for none, else its project's name. */
export const scopeName = (id: number | null, projects: Project[]): string =>
	id ? (projects.find((p) => p.id === id)?.project_name ?? `project ${id}`) : 'Global';

/** A schedule's alert window in words: with neither since nor last n, the server always gives both dates. */
export const windowOf = (s: Pick<Schedule, 'since_previous' | 'last_alerts' | 'alerts_from' | 'alerts_to'>): string =>
	s.since_previous
		? 'alerts since last run'
		: s.last_alerts
			? `last ${plural(s.last_alerts, 'alert')}`
			: `alerts from ${formatDate(s.alerts_from)} to ${formatDate(s.alerts_to)}`;

const SCHEDULE_DAYS: Record<Cadence, string> = {
	daily: 'Every day',
	weekly: 'Every Sunday',
	monthly: 'First day of each month'
};

/** A schedule named by when and for whom: "Every Sunday · Orion". */
const scheduleLabel = (s: Schedule, projects: Project[]): string => `${SCHEDULE_DAYS[s.cadence]} · ${scopeName(s.project_id, projects)}`;

/**
 * Each schedule's name, told apart from the others: two of one cadence and scope add their
 * alert window, and their number if that is the same too.
 */
export function scheduleNames(schedules: Schedule[], projects: Project[]): Map<number, string> {
	const twice = (names: string[]) => (name: string) => names.filter((other) => other === name).length > 1;
	const short = schedules.map((s) => scheduleLabel(s, projects));
	const long = schedules.map((s, i) => (twice(short)(short[i]) ? `${short[i]} · ${windowOf(s)}` : short[i]));
	return new Map(schedules.map((s, i) => [s.id, twice(long)(long[i]) ? `${long[i]} · #${s.id}` : long[i]]));
}

/**
 * Who a schedule's report goes to, as the server computed it (`recipients`), and whether it
 * went: mailed on its last run, to be mailed on the next, or only "would be" with mail off.
 */
export function audienceText(s: Pick<Schedule, 'project_id' | 'recipients' | 'last_run_status'>, projects: Project[], mail: boolean): string {
	const scope = s.project_id ? scopeName(s.project_id, projects) : '';
	if (!s.recipients.length) return `Nobody to mail yet: ${scope ? `no one on ${scope}` : 'no admin'} has logged in.`;
	const verb = !mail ? 'Would be mailed to' : s.last_run_status === 'sent' ? 'Mailed to' : 'To be mailed to';
	return `${verb} ${plural(s.recipients.length, 'person', 'people')} (${scope ? `everyone on ${scope}` : 'every admin'} who has logged in)`;
}

/** What Run now did, from the schedule it returned: `ok` false when the run failed. */
export function runResult(title: string, s: Pick<Schedule, 'last_run_status' | 'last_run_detail'>): { ok: boolean; text: string } {
	const ok = s.last_run_status !== 'failed';
	const detail = s.last_run_detail ? `: ${s.last_run_detail}` : '';
	return { ok, text: `The ${title} ${ok ? 'ran' : 'failed'}${detail}.` };
}

/** What to do about a failed run: a mail that did not leave still left its PDF in the history. */
export const failureAdvice = (detail: string): string =>
	detail.includes('not mailed')
		? 'The PDF is in the report history. Check the address in Settings, People, then use Run now.'
		: 'Use Run now to try again.';

/** A scope kept as text (localStorage) back as an id, null for anything else. */
export const savedScope = (text: string | null): number | null => (/^\d+$/.test(String(text)) ? Number(text) : null);

/** The first preferred scope still allowed, else the only one allowed, else none. */
export function pickScope(preferred: (number | null)[], allowed: number[]): number | null {
	const kept = preferred.find((id) => allowed.includes(id as number));
	return kept ?? (allowed.length === 1 ? allowed[0] : null);
}

/** A report named for its deletion: "project report #2 (Orion, 14 Dec 2026, 22:44 UTC)". */
export const reportTitle = (r: Pick<Report, 'id' | 'type' | 'project_id' | 'created_at'>, projects: Project[]): string =>
	`${REPORT_TYPES[r.type].toLowerCase()} #${r.id} (${scopeName(r.project_id, projects)}, ${formatUTC(r.created_at)})`;

export interface ScheduleForm {
	scope: string; // a project id, '0' for global
	cadence: Cadence;
	paused: boolean;
	mode: 'since' | 'last' | 'range';
	last: number;
	from: string; // YYYY-MM-DD
	to: string;
}

/** An empty form: weekly, bundling what fired since the previous run, which never goes stale. */
export const newForm = (): ScheduleForm => ({ scope: '', cadence: 'weekly', paused: false, mode: 'since', last: 10, from: '', to: '' });

const reportDay = (iso: string | null): string => (iso ?? '').slice(0, 10);

/** The form editing `s`: what it holds, the windows it does not use left as a new form's. */
export const formOf = (s: Schedule): ScheduleForm => ({
	...newForm(),
	scope: String(s.project_id ?? 0),
	cadence: s.cadence,
	paused: s.paused,
	mode: s.since_previous ? 'since' : s.last_alerts ? 'last' : 'range',
	last: s.last_alerts || 10,
	from: reportDay(s.alerts_from),
	to: reportDay(s.alerts_to)
});

/** The POST or PUT scheduled-reports body of `f`: one alert window, the others left out. */
export function scheduleBody(f: ScheduleForm): Record<string, unknown> {
	const body: Record<string, unknown> = { project_id: Number(f.scope) || null, cadence: f.cadence, paused: f.paused };
	if (f.mode === 'since') body.since_previous = true;
	else if (f.mode === 'last') body.last_alerts = f.last;
	else Object.assign(body, { alerts_from: `${f.from}T00:00:00Z`, alerts_to: `${f.to}T00:00:00Z` });
	return body;
}
