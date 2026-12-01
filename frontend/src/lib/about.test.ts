import { describe, expect, it } from 'vitest';
import { APP_NAME, REPO_URL, VERSION } from './about';

describe('about', () => {
	it('names the tool and its repository (DESIGN §13)', () => {
		expect(APP_NAME).toBe('Re::Rack');
		expect(REPO_URL).toBe('https://github.com/Lord-ZuzurNC/Re--Rack');
	});
	// A tag gives "0.1.1b", a commit past one "0.1.1b-5-g0aa8898", no git "0.0.0-dev".
	it('is MAJOR.MINOR.PATCH plus a stage suffix, with no leading v', () => {
		expect(VERSION).toMatch(/^\d+\.\d+\.\d+[a-z]*(-[\w.-]+)?$/);
	});
});
