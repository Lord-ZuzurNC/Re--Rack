import { describe, expect, it } from 'vitest';
import { tipPosition } from './tip';

describe('tipPosition', () => {
	it.each<[string, number, number, { left: number; top: number }]>([
		['room below-right: beside the pointer', 100, 100, { left: 116, top: 116 }],
		['no room on the right: flips left of it', 900, 100, { left: 684, top: 116 }],
		['no room below: flips above it', 100, 700, { left: 116, top: 584 }],
		['bottom-right corner: flips both', 990, 790, { left: 774, top: 674 }],
		['exactly fits: stays below-right', 784, 684, { left: 800, top: 700 }]
	])('%s', (_, x, y, want) => {
		expect(tipPosition(x, y, 200, 100, 1000, 800)).toEqual(want);
	});
	it('never leaves the viewport, even when the panel is larger than it', () => {
		expect(tipPosition(50, 50, 400, 300, 300, 200)).toEqual({ left: 0, top: 0 });
		expect(tipPosition(150, 20, 200, 100, 300, 800)).toEqual({ left: 0, top: 36 });
	});
});
