import { afterEach, describe, expect, it, vi } from 'vitest';
import { entersTip, anchorOf, besideOf, tipPosition } from './tip';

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

describe('tipPosition beside an anchor `span` wide', () => {
	it('goes past the anchor when there is room', () => {
		expect(tipPosition(100, 100, 200, 100, 1000, 800, 16, 50)).toEqual({ left: 166, top: 116 });
		expect(tipPosition(634, 100, 200, 100, 1000, 800, 16, 150)).toEqual({ left: 800, top: 116 }); // exactly fits
	});
	it('counts the room before the anchor up to the gap, not past it', () => {
		// right of the anchor: 526 - (200 + 100 + 16) = 210; before it: 200 - 16 = 184
		expect(tipPosition(200, 0, 300, 10, 526, 800, 16, 100).left).toBe(226);
	});
	it('uses the roomier side when an anchored panel fits on neither side', () => {
		expect(tipPosition(150, 100, 430, 100, 640, 800, 16, 100)).toEqual({ left: 210, top: 116 });
		expect(tipPosition(295, 100, 430, 100, 640, 800, 16, 100)).toEqual({ left: 0, top: 116 });
		expect(tipPosition(220, 100, 300, 100, 540, 800, 16, 100)).toEqual({ left: 0, top: 116 });
		expect(tipPosition(100, 100, 550, 100, 600, 800)).toEqual({ left: 0, top: 116 });
	});
	it('goes before the anchor without it, and never skips the span downwards', () => {
		expect(tipPosition(635, 100, 200, 100, 1000, 800, 16, 150)).toEqual({ left: 419, top: 116 });
	});
});

describe('besideOf', () => {
	const on = (frame: { left: number; width: number } | null) => {
		const el = { closest: (sel: string) => (sel === '[data-rack]' && frame ? { getBoundingClientRect: () => frame } : null), getBoundingClientRect: () => ({ left: 40, top: 300 }) };
		const ev = new Event('focus');
		Object.defineProperty(ev, 'currentTarget', { value: el });
		return ev;
	};
	it("is the frame's left edge and width, a gap above the element", () => {
		expect(besideOf(on({ left: 20, width: 380 }), '[data-rack]')).toEqual({ x: 20, y: 284, span: 380 });
		expect(besideOf(on({ left: 20, width: 380 }), '[data-rack]', 10)).toEqual({ x: 20, y: 290, span: 380 });
	});
	it('is null outside any frame', () => {
		expect(besideOf(on(null), '[data-rack]')).toBeNull();
		expect(besideOf(on({ left: 20, width: 380 }), '.other')).toBeNull();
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

it('leaves Tab traversal native and enters actions only on Down from the open trigger', () => {
	expect(entersTip('Tab', true, true)).toBe(false);
	expect(entersTip('Enter', true, true)).toBe(false);
	expect(entersTip('ArrowDown', false, true)).toBe(false);
	expect(entersTip('ArrowDown', true, false)).toBe(false);
	expect(entersTip('ArrowDown', true, true)).toBe(true);
});
