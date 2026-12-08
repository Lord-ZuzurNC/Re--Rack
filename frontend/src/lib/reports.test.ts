import { describe, expect, it } from 'vitest';
import type { Project } from './ownership';
import { CADENCES, scheduleBody, scopeName, windowOf, type ScheduleForm } from './reports';

const projects: Project[] = [{ id: 3, project_name: 'Acme', tag: 'acme', color: 'red' }];

describe('scopeName', () => {
	it('names global, a project, or an unknown one', () => {
		expect(scopeName(null, projects)).toBe('global');
		expect(scopeName(0, projects)).toBe('global');
		expect(scopeName(3, projects)).toBe('Acme');
		expect(scopeName(9, projects)).toBe('project 9');
	});
});

describe('windowOf', () => {
	it('is the last n, else the range by day', () => {
		expect(windowOf({ last_alerts: 5, alerts_from: null, alerts_to: null })).toBe('last 5 alerts');
		expect(windowOf({ last_alerts: 1, alerts_from: null, alerts_to: null })).toBe('last 1 alert');
		expect(windowOf({ last_alerts: 0, alerts_from: '2026-01-01T00:00:00Z', alerts_to: '2026-02-01T00:00:00Z' })).toBe('alerts from 1 Jan 2026 to 1 Feb 2026');
	});
});

describe('scheduleBody', () => {
	const f: ScheduleForm = { scope: '3', cadence: 'weekly', mode: 'last', last: 10, from: '2026-01-01', to: '2026-02-01' };
	it('sends the last n only', () => {
		expect(scheduleBody(f)).toEqual({ project_id: 3, cadence: 'weekly', last_alerts: 10 });
	});
	it('sends the range only, as UTC days', () => {
		expect(scheduleBody({ ...f, mode: 'range' })).toEqual({ project_id: 3, cadence: 'weekly', alerts_from: '2026-01-01T00:00:00Z', alerts_to: '2026-02-01T00:00:00Z' });
	});
	it('sends no project for the global scope', () => {
		expect(scheduleBody({ ...f, scope: '0' }).project_id).toBeNull();
	});
	it('lists the cadences', () => expect(CADENCES).toEqual(['daily', 'weekly', 'monthly']));
});
