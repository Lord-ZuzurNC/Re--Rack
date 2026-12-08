// Reports (SPEC §12) as the API returns them, and the scheduled-report form's body.
// Who may generate, see or schedule what is the server's (GET reports/allowed); this
// only names and shapes.
import type { Project } from './ownership';
import { formatDate } from './dates';
import { plural } from './text';

export interface Report {
	id: number;
	type: 'global-report' | 'project-report' | 'scheduled';
	project_id: number | null;
	schedule_id: number | null;
	created_by: string;
	created_at: string;
	/** Read-only: its creator, an admin, or a system-engineer/project-manager of its project. */
	can_delete: boolean;
}

export interface Schedule {
	id: number;
	project_id: number | null;
	cadence: Cadence;
	last_alerts: number;
	alerts_from: string | null;
	alerts_to: string | null;
	created_by: string;
	recipients: string[]; // computed by the server: the scope's viewers who logged in at least once
}

export const CADENCES = ['daily', 'weekly', 'monthly'] as const;
export type Cadence = (typeof CADENCES)[number];

/** The project ids (0: global) the account may report on and schedule. */
export interface Allowed {
	report: number[];
	schedule: number[];
}

/** A scope's name: "global" for none, else its project's name. */
export const scopeName = (id: number | null, projects: Project[]): string =>
	id ? (projects.find((p) => p.id === id)?.project_name ?? `project ${id}`) : 'global';

/** A schedule's alert window in words: with no last n, the server always gives both dates. */
export const windowOf = (s: Pick<Schedule, 'last_alerts' | 'alerts_from' | 'alerts_to'>): string =>
	s.last_alerts ? `last ${plural(s.last_alerts, 'alert')}` : `alerts from ${formatDate(s.alerts_from)} to ${formatDate(s.alerts_to)}`;

export interface ScheduleForm {
	scope: string; // a project id, '0' for global
	cadence: Cadence;
	mode: 'last' | 'range';
	last: number;
	from: string; // YYYY-MM-DD
	to: string;
}

/** The POST scheduled-reports body of `f`: one alert window, the other left out. */
export function scheduleBody(f: ScheduleForm): Record<string, unknown> {
	const body: Record<string, unknown> = { project_id: Number(f.scope) || null, cadence: f.cadence };
	if (f.mode === 'last') body.last_alerts = f.last;
	else Object.assign(body, { alerts_from: `${f.from}T00:00:00Z`, alerts_to: `${f.to}T00:00:00Z` });
	return body;
}
