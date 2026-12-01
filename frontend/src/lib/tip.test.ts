import { afterEach, describe, expect, it, vi } from 'vitest';
import { anchorOf, tipPosition } from './tip';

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
	it('pins to the far edge for an anchor past it (a focused element scrolled off)', () => {
		expect(tipPosition(1100, 900, 200, 100, 1000, 800)).toEqual({ left: 800, top: 700 });
	});
});

describe('anchorOf', () => {
	// Node has Event but no MouseEvent: a stand-in carrying the pointer position.
	class MouseEvent extends Event {
		constructor(readonly clientX: number, readonly clientY: number) {
			super('mouseover');
		}
	}
	afterEach(() => vi.unstubAllGlobals());

	it('is the pointer for a mouse event', () => {
		vi.stubGlobal('MouseEvent', MouseEvent);
		expect(anchorOf(new MouseEvent(12, 34))).toEqual({ x: 12, y: 34 });
	});
	it("is the focused element's bottom-left corner otherwise", () => {
		vi.stubGlobal('MouseEvent', MouseEvent);
		const target = { getBoundingClientRect: () => ({ left: 5, top: 10, right: 50, bottom: 30 }) };
		const ev = new Event('focusin');
		Object.defineProperty(ev, 'target', { value: target });
		expect(anchorOf(ev)).toEqual({ x: 5, y: 30 });
	});
});
