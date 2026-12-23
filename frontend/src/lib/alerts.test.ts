import { describe, expect, it } from 'vitest';

// A refused write (a taken U position: 409 "U5-U6 overlaps server ...") is shown in the
// page's Callout (a role="alert" line, kept until dismissed), which app.css fixes at the top
// centre of the viewport only as the last child of main. Placed anywhere else, it sat below the fold of a long page and the
// refusal looked silent.
describe('error alerts', () => {
	// Only full pages (every one has its own <main>) get the viewport-pin treatment. A
	// dialog's own alert (e.g. CreateObject.svelte) is already visible inside the dialog
	// without scrolling, so it's intentionally exempt. So is the login page: one short card,
	// its alert under the form it is about, kept until the next try. Route components
	// (DeleteIssue, RequestDecision) render inside a page or dialog, not as one.
	const files = import.meta.glob('/src/routes/**/+page.svelte', { query: '?raw', import: 'default', eager: true }) as Record<string, string>;
	const withAlert = Object.entries(files).filter(([path, src]) => /role="alert"|<Callout /.test(src) && path !== '/src/routes/login/+page.svelte');
	it('covers the root, requests, rack and building pages', () => {
		expect(withAlert.map(([path]) => path)).toEqual(expect.arrayContaining(['/src/routes/+page.svelte', '/src/routes/requests/+page.svelte', '/src/routes/rack/+page.svelte', '/src/routes/building/+page.svelte']));
	});
	it.each(withAlert)('%s keeps its alert last in main', (_, src) => {
		expect(src).toMatch(/(?:\{#if !\w+\})?<Callout bind:text=\{error\} \/>(?:\{\/if\})?\s*<\/main>/);
	});
});
