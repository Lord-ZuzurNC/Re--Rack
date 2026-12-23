import { readFileSync } from 'node:fs';
import { runInNewContext } from 'node:vm';
import { expect, it } from 'vitest';

const inline = readFileSync('src/app.html', 'utf8').match(/<script>([\s\S]*?)<\/script\b[^>]*>/i)![1];

it.each([[null, true, 'latte'], [null, false, 'macchiato'], ['mocha', true, 'mocha'], ['latte', false, 'latte']])(
	'applies stored %s or OS light=%s before paint',
	(stored, matches, expected) => {
		const dataset: Record<string, string> = {};
		runInNewContext(inline, {
			document: { documentElement: { dataset } },
			localStorage: { getItem: () => stored, removeItem: () => {} },
			matchMedia: (query: string) => {
				expect(query).toBe('(prefers-color-scheme: light)');
				return { matches };
			}
		});
		expect(dataset.theme).toBe(expected);
	}
);
