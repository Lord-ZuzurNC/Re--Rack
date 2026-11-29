// Mutation testing for the pure TypeScript modules (not the Svelte pages).
/** @type {import('@stryker-mutator/api/core').PartialStrykerOptions} */
export default {
	testRunner: 'vitest',
	mutate: ['src/lib/**/*.ts', '!src/lib/**/*.test.ts'],
	reporters: ['clear-text', 'progress'],
	thresholds: { high: 100, low: 100, break: 100 }
};
