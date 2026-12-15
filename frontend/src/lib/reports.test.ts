import { describe, expect, it } from 'vitest';
import type { Project } from './ownership';
import { CADENCES, CADENCE_TIMING, MAX_LAST_ALERTS, formOf, newForm, runWord, REPORT_TYPES, reportCoverage, pdfSize, scheduleBody, scopeName, windowOf, audienceText, failureAdvice, pickScope, reportTitle, runResult, savedScope, scheduleNames, type Schedule, type ScheduleForm } from './reports';

const projects: Project[] = [{ id: 3, project_name: 'Acme', tag: 'acme', color: 'red' }];

describe('scopeName', () => {
	it('names global, a project, or an unknown one', () => {
		expect(scopeName(null, projects)).toBe('Global');
		expect(scopeName(0, projects)).toBe('Global');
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
		expect(windowOf({ ...none, since_previous: true })).toBe('alerts since last run');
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
		expect(formOf({ ...made, alerts_from: '2026-01-01T00:00:00Z', alerts_to: '2026-02-01T00:00:00Z' })).toMatchObject({ mode: 'range', last: 10, from: '2026-01-01', to: '2026-02-01' });
	});
});

describe('scheduleBody', () => {
	const f: ScheduleForm = { scope: '3', cadence: 'weekly', paused: false, mode: 'last', last: 10, from: '2026-01-01', to: '2026-02-01' };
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
		expect(reportCoverage({ ...r, since_previous: true, alerts_from: '2026-12-14T22:44:10Z', alerts_to: '2026-12-14T23:00:00Z' })).toBe('Alerts since the previous run (14 Dec 2026 22:44 UTC)');
		expect(reportCoverage({ ...r, since_previous: true, alerts_to: '2026-12-14T23:00:00Z' })).toBe('Alert window unavailable');
		expect(reportCoverage({ ...r, since_previous: true, last_alerts: 2, alerts_from: '2026-12-14T22:44:10Z' })).toBe('Last 2 alerts');
	});

	it('shows the PDF size in bytes or rounded KiB', () => {
		expect([0, 1023, 1024, 1537].map(pdfSize)).toEqual(['0 B', '1023 B', '1 KiB', '2 KiB']);
	});
});

describe('schedule names', () => {
	it('tells two schedules of one cadence and scope apart by window, then by number', () => {
		const weekly = { ...made, cadence: 'weekly' as const };
		const names = scheduleNames([
			{ ...weekly, id: 1, since_previous: true },
			{ ...weekly, id: 2, last_alerts: 10 },
			{ ...weekly, id: 3, last_alerts: 10 },
			{ ...weekly, id: 4, project_id: null, last_alerts: 10 },
			{ ...made, id: 5, last_alerts: 10 },
			{ ...made, id: 6, cadence: 'monthly' as const, last_alerts: 10 }
		], projects);
		expect([...names]).toEqual([
			[1, 'Every Sunday · Acme · alerts since last run'],
			[2, 'Every Sunday · Acme · last 10 alerts · #2'],
			[3, 'Every Sunday · Acme · last 10 alerts · #3'],
			[4, 'Every Sunday · Global'],
			[5, 'Every day · Acme'],
			[6, 'First day of each month · Acme']
		]);
	});
});

describe('audience', () => {
	const to = (n: number) => Array.from({ length: n }, (_, i) => `p${i}@x.io`);
	it('counts the people and says whether they were mailed', () => {
		expect(audienceText({ project_id: 3, recipients: to(13), last_run_status: 'sent' }, projects, true)).toBe('Mailed to 13 people (everyone on Acme who has logged in)');
		expect(audienceText({ project_id: null, recipients: to(1), last_run_status: 'sent' }, projects, true)).toBe('Mailed to 1 person (every admin who has logged in)');
		expect(audienceText({ project_id: 3, recipients: to(2), last_run_status: '' }, projects, true)).toBe('To be mailed to 2 people (everyone on Acme who has logged in)');
		expect(audienceText({ project_id: 3, recipients: to(2), last_run_status: 'failed' }, projects, true)).toBe('To be mailed to 2 people (everyone on Acme who has logged in)');
		expect(audienceText({ project_id: 3, recipients: to(2), last_run_status: 'sent' }, projects, false)).toBe('Would be mailed to 2 people (everyone on Acme who has logged in)');
	});
	it('says when there is nobody to mail', () => {
		expect(audienceText({ project_id: 3, recipients: [], last_run_status: 'sent' }, projects, true)).toBe('Nobody to mail yet: no one on Acme has logged in.');
		expect(audienceText({ project_id: null, recipients: [], last_run_status: '' }, projects, false)).toBe('Nobody to mail yet: no admin has logged in.');
	});
});

describe('run now', () => {
	it('reports what the run did from its status', () => {
		expect(runResult('weekly Acme report', { last_run_status: 'sent', last_run_detail: 'report 4 mailed to 2 recipients' }))
			.toEqual({ ok: true, text: 'The weekly Acme report ran: report 4 mailed to 2 recipients.' });
		expect(runResult('weekly Acme report', { last_run_status: 'not-mailed', last_run_detail: '' }))
			.toEqual({ ok: true, text: 'The weekly Acme report ran.' });
		expect(runResult('weekly Acme report', { last_run_status: 'failed', last_run_detail: 'report 5 stored, but not mailed to everyone: smtp down' }))
			.toEqual({ ok: false, text: 'The weekly Acme report failed: report 5 stored, but not mailed to everyone: smtp down.' });
	});
	it('advises on a failed run', () => {
		expect(failureAdvice('report 5 stored, but not mailed to everyone: smtp down')).toBe('The PDF is in the report history. Check the address in Settings, People, then use Run now.');
		expect(failureAdvice('schedule 3: no such project')).toBe('Use Run now to try again.');
	});
});

describe('scope defaults', () => {
	it('reads a saved scope, refusing anything but an id', () => {
		expect([null, '', '0', '12', '1.5', 'x3', '3x', '-1'].map(savedScope)).toEqual([null, null, 0, 12, null, null, null, null]);
	});
	it('takes the first preferred scope still allowed, else the only one', () => {
		expect(pickScope([7, 0], [0, 3, 7])).toBe(7);
		expect(pickScope([9, null, 0], [0, 3])).toBe(0);
		expect(pickScope([null, 0], [0, 3])).toBe(0);
		expect(pickScope([9], [3])).toBe(3);
		expect(pickScope([9], [3, 4])).toBeNull();
		expect(pickScope([], [])).toBeNull();
	});
});

it('names a report for its deletion', () => {
	expect(reportTitle({ id: 2, type: 'project-report', project_id: 3, created_at: '2026-12-14T22:44:00Z' }, projects)).toBe('project report #2 (Acme, 14 Dec 2026 22:44 UTC)');
	expect(reportTitle({ id: 5, type: 'global-report', project_id: null, created_at: '2026-12-14T22:44:00Z' }, projects)).toBe('global report #5 (Global, 14 Dec 2026 22:44 UTC)');
});
