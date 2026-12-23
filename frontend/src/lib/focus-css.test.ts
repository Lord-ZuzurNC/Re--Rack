import { readFileSync } from 'node:fs';
import { expect, it } from 'vitest';

// Forced colors (Windows High Contrast) drop box-shadow, so a ring alone leaves no focus mark.
const sources: Record<string, string> = {
	...(import.meta.glob('/src/**/*.svelte', { query: '?raw', import: 'default', eager: true }) as Record<string, string>),
	'/src/app.css': readFileSync(new URL('../app.css', import.meta.url), 'utf8')
};

function ringOnly(css: string): string[] {
	const rules = css.replace(/\/\*[\s\S]*?\*\//g, '').matchAll(/([^{}]+)\{([^{}]*)\}/g);
	return [...rules]
		.filter(([, sel, body]) => /:focus(-visible)?\b/.test(sel) && !sel.includes(':focus-within'))
		.filter(([, , body]) => /box-shadow:[^;]*--ring/.test(body))
		.filter(([, , body]) => !/outline(-color)?:\s*(?!none|0\b)[^;]+/.test(body) || /outline:\s*(none|0)\b/.test(body))
		.map(([, sel]) => sel.trim());
}

it('flags a ring drawn only with box-shadow', () => {
	expect(ringOnly('a:focus-visible { outline: none; box-shadow: var(--ring); }')).toEqual(['a:focus-visible']);
	expect(ringOnly('a:focus-visible { box-shadow: var(--ring); }')).toEqual(['a:focus-visible']);
	expect(ringOnly('a:focus-visible { outline-color: transparent; box-shadow: var(--ring); }')).toEqual([]);
	expect(ringOnly('.c:focus-within { box-shadow: var(--ring); }')).toEqual([]);
});

it('removes a focus outline only where another mark replaces it', () => {
	// #content: skip-link target spanning the page; calendar cells draw a ::after border instead.
	const allowed = ['#content:focus', '.month td:focus-visible'];
	const bare = Object.values(sources).flatMap((src) =>
		[...src.replace(/\/\*[\s\S]*?\*\//g, '').matchAll(/([^{}]+)\{([^{}]*)\}/g)]
			.filter(([, sel, body]) => /:focus/.test(sel) && /outline:\s*(none|0)\b/.test(body))
			.map(([, sel]) => sel.trim())
	);
	expect(bare.filter((sel) => !allowed.includes(sel))).toEqual([]);
});

it('gives a frozen 1U item a focus ring distinct from its freeze ring', () => {
	expect(sources['/src/lib/RackFaces.svelte']).toMatch(/\.item\.ringed:not\(\.roomy\):focus-visible \{\s*outline-color: var\(--focus-on-paper\);\s*outline-offset: 2px;/);
});

it('names every sortable header without its button, which phones hide', () => {
	expect(sources['/src/app.css']).toMatch(/\.stack th\[aria-sort\] button \{\s*display: none;/);
	const unnamed = Object.entries(sources).flatMap(([path, src]) =>
		[...src.matchAll(/<th\b[^>]*\baria-sort\b[^>]*>/g)].filter(([tag]) => !/\baria-label=/.test(tag)).map(([tag]) => `${path}: ${tag}`)
	);
	expect(unnamed).toEqual([]);
	expect(Object.values(sources).join('').match(/<th\b[^>]*\baria-sort\b/g)?.length).toBe(5);
});

it('keeps a focus mark under forced colors on every ring', () => {
	const bad = Object.entries(sources).flatMap(([path, src]) => ringOnly(src).map((sel) => `${path}: ${sel}`));
	expect(bad).toEqual([]);
});
