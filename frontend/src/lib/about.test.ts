import { describe, expect, it } from 'vitest';
import { APP_NAME, REPO_URL, VERSION } from './about';

describe('about', () => {
	it('names the tool, its repository and its version (DESIGN §13)', () => {
		expect(APP_NAME).toBe('Re::Rack');
		expect(REPO_URL).toBe('https://github.com/Lord-ZuzurNC/Re--Rack');
		expect(VERSION).toBe('0.1b');
	});
	it('keeps the version MAJOR.MINOR plus a stage suffix', () => {
		expect(VERSION).toMatch(/^\d+\.\d+[a-z]*$/);
	});
});
