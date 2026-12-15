// Where a cursor tooltip goes (SPEC §10): beside the pointer, never off-screen.

/**
 * The top-left corner of a `w`×`h` panel shown `gap` px below-right of the pointer at
 * (`x`, `y`) in a `vw`×`vh` viewport. With no room on a side it flips to the other side of
 * the pointer; a panel larger than the viewport is pinned to the top-left edge. `span`: the
 * width of what it is anchored beside (besideOf), starting at `x`: the panel goes past it, or
 * before it. If neither side fits, it uses the one with more room.
 */
export function tipPosition(x: number, y: number, w: number, h: number, vw: number, vh: number, gap = 16, span = 0): { left: number; top: number } {
	const place = (at: number, size: number, max: number, skip: number) =>
		Math.max(0, at + skip + gap + size <= max ? at + skip + gap : Math.min(at - gap - size, max - size));
	const after = x + span + gap;
	const towardRight = span > 0 && vw - after > x - gap;
	const normalLeft = place(x, w, vw, span);
	return {
		left: towardRight ? Math.max(normalLeft, Math.min(after, vw - w)) : normalLeft,
		top: place(y, h, vh, 0)
	};
}

/**
 * Beside the `frame` (a selector: a rack's figure) around the element an event fired on, so a
 * tooltip covers none of that rack: the frame's left edge and width, `gap` above the
 * element's top (tipPosition puts it back level). Null outside any such frame.
 */
export function besideOf(ev: Event, frame: string, gap = 16): { x: number; y: number; span: number } | null {
	const el = ev.currentTarget as Element;
	const box = el.closest(frame)?.getBoundingClientRect();
	return box ? { x: box.left, y: el.getBoundingClientRect().top - gap, span: box.width } : null;
}

/** Where a hover or focus event happened: the pointer, or the focused element's bottom-left corner. */
export function anchorOf(ev: Event): { x: number; y: number } {
	if (ev instanceof MouseEvent) return { x: ev.clientX, y: ev.clientY };
	const r = (ev.target as Element).getBoundingClientRect();
	return { x: r.left, y: r.bottom };
}

/** An open preview leaves Tab and Shift+Tab to the trigger's normal tab order. */
export const entersTip = (key: string, actionable: boolean, atTrigger: boolean): boolean =>
	actionable && atTrigger && key === 'ArrowDown';
