// Mutation testing for the pure geometry library only.
/** @type {import('@stryker-mutator/api/core').PartialStrykerOptions} */
export default {
	testRunner: 'vitest',
	mutate: ['src/lib/geometry/**/*.ts', '!src/lib/geometry/**/*.test.ts'],
	reporters: ['clear-text', 'progress'],
	thresholds: { high: 100, low: 100, break: 100 }
};
