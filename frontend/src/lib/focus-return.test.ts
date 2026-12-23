import { expect, it } from 'vitest';

// Audit UI-04..09: each control that removes itself hands focus on (lib/focus.ts).
const src = import.meta.glob(['/src/lib/{CreateObject,Ownership,Views,Callout}.svelte', '/src/routes/{calendar,object}/+page.svelte'], { query: '?raw', import: 'default', eager: true }) as Record<string, string>;

it('keeps the create dialog open while its POST runs (UI-04)', () => {
	const s = src['/src/lib/CreateObject.svelte'];
	expect(s).toContain("oncancel={(e) => { if (busy) e.preventDefault(); }}");
	expect(s).toContain('<button type="button" disabled={busy} onclick={() => dialog.close()}>Cancel</button>');
	expect(s).toContain("{busy ? 'Creating…' : 'Create'}");
});

it('gives the re-created project Edit button the focus after cancel, Escape or save (UI-05)', () => {
	const s = src['/src/lib/Ownership.svelte'];
	expect(s).toContain('data-edit="ownership" onclick={edit}');
	expect(s).toContain('<Panel onclose={close}>');
	expect(s).toContain('onclick={close}>Cancel</button>');
	expect(s).toMatch(/await reload\(\);\s*await focusEdit\(\);/);
	expect(s).toMatch(/await tick\(\);\s*if \(inlineCard\) document\.querySelector<HTMLElement>\('\[data-edit="ownership"\]'\)\?\.focus\(\);/);
});

it('moves focus to a neighbour after deleting a milestone (UI-06)', () => {
	const s = src['/src/routes/calendar/+page.svelte'];
	expect(s).toMatch(/events = events\.filter\(\(x\) => x\.id !== ev\.id\);\s*await tick\(\);\s*focusAfterRemove\(actions, button, document\.getElementById\('milestones-title'\)\);/);
	expect(s).toContain('<h2 id="milestones-title" tabindex="-1">Milestones</h2>');
	expect(s).toContain('data-milestone-action onclick={(e) => remove(ev, e.currentTarget)}');
});

it('moves focus to a neighbour or the object title after stopping hosting (UI-07)', () => {
	const s = src['/src/routes/object/+page.svelte'];
	expect(s).toMatch(/await load\(\);\s*await tick\(\);\s*focusAfterRemove\(actions, button, document\.getElementById\('object-title'\)\);/);
	expect(s).toContain('id="object-title" tabindex="-1"');
	expect(s).toContain('data-stop-hosting onclick={(e) => stopHosting(p, e.currentTarget)}');
});

it('moves focus to the next chip, the name field or Filters after removing a filter (UI-08)', () => {
	const s = src['/src/lib/Views.svelte'];
	expect(s.match(/data-remove-chip onclick=\{removeChip\}/g)).toHaveLength(2);
	expect(s).toMatch(/await goto\(link\.href, \{ reset: false \}\);\s*await tick\(\);\s*focusAfterRemove\(actions, link,/);
	expect(s).toContain('if (e.button || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;');
});

it('gives focus back to where it came from, else the heading, after dismissing an error (UI-09)', () => {
	const s = src['/src/lib/Callout.svelte'];
	expect(s).toContain('onfocus={(e) => (from = e.relatedTarget as HTMLElement | null)} onclick={dismiss}');
	expect(s).toMatch(/text = '';[\s\S]*restoreFocus\(from, heading\);/);
});
