import { describe, expect, it } from 'vitest';
import type { Project } from './ownership';
import { CADENCES, CADENCE_TIMING, MAX_LAST_ALERTS, formOf, newForm, runWord, REPORT_TYPES, reportCoverage, pdfSize, parseReportDay, scheduleBody, scopeName, windowOf, type Schedule, type ScheduleForm } from './reports';

const projects: Project[] = [{ id: 3, project_name: 'Acme', tag: 'acme', color: 'red' }];

describe('scopeName', () => {
	it('names global, a project, or an unknown one', () => {
		expect(scopeName(null, projects)).toBe('global');
		expect(scopeName(0, projects)).toBe('global');
		expect(scopeName(3, projects)).toBe('Acme');
		expect(scopeName(9, projects)).toBe('project 9');
	});
});

const none = { since_previous: false, last_alerts: 0, alerts_from: null, alerts_to: null };
const made: Schedule = {
	...none,
	id: 1,
	project_id: 3,
	cadence: 'daily',
	paused: true,
	created_by: 'a@x.io',
	last_run_at: null,
	last_run_status: '',
	last_run_detail: '',
	recipients: [],
	next_run: null
};

describe('windowOf', () => {
	it('is since the previous run, the last n, else the range by day', () => {
		expect(windowOf({ ...none, since_previous: true })).toBe('alerts since the previous run');
		expect(windowOf({ ...none, last_alerts: 5 })).toBe('last 5 alerts');
		expect(windowOf({ ...none, last_alerts: 1 })).toBe('last 1 alert');
		expect(windowOf({ ...none, alerts_from: '2026-01-01T00:00:00Z', alerts_to: '2026-02-01T00:00:00Z' })).toBe('alerts from 1 Jan 2026 to 1 Feb 2026');
	});
});

describe('runWord', () => {
	it('names each result of a run', () => {
		expect((['', 'sent', 'not-mailed', 'failed'] as const).map(runWord)).toEqual(['never run', 'sent', 'not mailed', 'failed']);
	});
});

describe('the form', () => {
	it('starts weekly, since the previous run, running', () => {
		expect(newForm()).toEqual({ scope: '', cadence: 'weekly', paused: false, mode: 'since', last: 10, from: '', to: '' });
	});
	it('is filled from a schedule since its previous run', () => {
		expect(formOf({ ...made, since_previous: true })).toEqual({ scope: '3', cadence: 'daily', paused: true, mode: 'since', last: 10, from: '', to: '' });
	});
	it('is filled from a last-n schedule of the global scope', () => {
		expect(formOf({ ...made, project_id: null, paused: false, last_alerts: 4 })).toEqual({ scope: '0', cadence: 'daily', paused: false, mode: 'last', last: 4, from: '', to: '' });
	});
	it('is filled from a fixed range, by day', () => {
		expect(formOf({ ...made, alerts_from: '2026-01-01T00:00:00Z', alerts_to: '2026-02-01T00:00:00Z' })).toMatchObject({ mode: 'range', last: 10, from: '01/01/2026', to: '01/02/2026' });
	});
});

describe('scheduleBody', () => {
	const f: ScheduleForm = { scope: '3', cadence: 'weekly', paused: false, mode: 'last', last: 10, from: '01/01/2026', to: '01/02/2026' };
	it('sends the last n only', () => {
		expect(scheduleBody(f)).toEqual({ project_id: 3, cadence: 'weekly', paused: false, last_alerts: 10 });
	});
	it('sends since the previous run only, and paused', () => {
		expect(scheduleBody({ ...f, mode: 'since', paused: true })).toEqual({ project_id: 3, cadence: 'weekly', paused: true, since_previous: true });
	});
	it('sends the range only, as UTC days', () => {
		expect(scheduleBody({ ...f, mode: 'range' })).toEqual({ project_id: 3, cadence: 'weekly', paused: false, alerts_from: '2026-01-01T00:00:00Z', alerts_to: '2026-02-01T00:00:00Z' });
	});
	it('sends no project for the global scope', () => {
		expect(scheduleBody({ ...f, scope: '0' }).project_id).toBeNull();
	});
	it('lists the cadences, their timing and the most alerts', () => {
		expect(CADENCES).toEqual(['daily', 'weekly', 'monthly']);
		expect(CADENCE_TIMING).toEqual({ daily: 'every day at 00:00 UTC', weekly: 'every Sunday at 00:00 UTC', monthly: 'the 1st of each month at 00:00 UTC' });
		expect(MAX_LAST_ALERTS).toBe(1000);
	});
});

describe('report history details', () => {
	it('names all report types', () => {
		expect(REPORT_TYPES).toEqual({ 'global-report': 'Global report', 'project-report': 'Project report', scheduled: 'Scheduled report' });
	});
	it('describes a snapshot and the alerts bundled in older and newer reports', () => {
		const r = { type: 'scheduled' as const, last_alerts: 0, alerts_from: null, alerts_to: null };
		expect(reportCoverage(r)).toBe('Alert window unavailable');
		expect(reportCoverage({ ...r, type: 'global-report' })).toBe('Current inventory and alerts');
		expect(reportCoverage({ ...r, type: 'project-report' })).toBe('Current inventory and alerts');
		expect(reportCoverage({ ...r, last_alerts: 3 })).toBe('Last 3 alerts');
		expect(reportCoverage({ ...r, alerts_from: '2026-01-01T00:00:00Z' })).toBe('Alert window unavailable');
		expect(reportCoverage({ ...r, alerts_to: '2026-02-01T00:00:00Z' })).toBe('Alert window unavailable');
		expect(reportCoverage({ ...r, alerts_from: '2026-01-01T00:00:00Z', alerts_to: '2026-02-01T00:00:00Z' })).toBe('Alerts from 1 Jan 2026 to 1 Feb 2026');
	});

	it('shows the PDF size in bytes or rounded KiB', () => {
		expect([0, 1023, 1024, 1537].map(pdfSize)).toEqual(['0 B', '1023 B', '1 KiB', '2 KiB']);
	});
});

describe('fixed report dates', () => {
	it.each([
		['29/02/2024', '2024-02-29'],
		['31/12/2026', '2026-12-31'],
		[' 01/02/2026 ', '2026-02-01'],
		['29/02/2025', ''],
		['31/04/2026', ''],
		['00/01/2026', ''],
		['01/13/2026', ''],
		['1/2/2026', ''],
		['2026-02-01', ''],
		['01/01/0000', ''],
		['a01/02/2026', ''],
		['01/02/2026a', ''],
		['', '']
	])('parses %j as %j', (input, expected) => {
		expect(parseReportDay(input)).toBe(expected);
	});
});
