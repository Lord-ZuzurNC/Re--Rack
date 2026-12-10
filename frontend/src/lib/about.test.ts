import { describe, expect, it } from 'vitest';
import { APP_NAME, BUILT, COMMIT, isBeta, REPO_URL, VERSION } from './about';

describe('about', () => {
	it('names the tool and its repository (SPEC §13)', () => {
		expect(APP_NAME).toBe('Re::Rack');
		expect(REPO_URL).toBe('https://github.com/Lord-ZuzurNC/Re--Rack');
	});
	// The last tag gives "0.1.1b", no git "0.0.0-dev": never git describe's "-5-g0aa8898".
	it('is MAJOR.MINOR.PATCH plus a stage suffix, with no leading v', () => {
		expect(VERSION).toMatch(/^\d+\.\d+\.\d+[a-z]*(-dev)?$/);
	});
	it('names the commit by its short hash, or nothing with no git', () => {
		expect(COMMIT).toMatch(/^([0-9a-f]{4,})?$/);
	});
	it('dates its build', () => {
		expect(BUILT).toMatch(/^\d{4}-\d{2}-\d{2}$/);
	});
	it('knows a beta by the b closing its number', () => {
		expect(isBeta('0.9.11b')).toBe(true);
		expect(isBeta('1.0.0')).toBe(false);
		expect(isBeta('0.0.0-dev')).toBe(false);
		expect(isBeta('0.9.1b-dev')).toBe(false); // the b ends it
		expect(isBeta('rehab')).toBe(false); // and follows a digit
	});
});
