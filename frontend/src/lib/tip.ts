// Where a cursor tooltip goes (DESIGN §10): beside the pointer, never off-screen.

/**
 * The top-left corner of a `w`×`h` panel shown `gap` px below-right of the pointer at
 * (`x`, `y`) in a `vw`×`vh` viewport. With no room on a side it flips to the other side of
 * the pointer; a panel larger than the viewport is pinned to the top-left edge.
 */
export function tipPosition(x: number, y: number, w: number, h: number, vw: number, vh: number, gap = 16): { left: number; top: number } {
	const place = (at: number, size: number, max: number) => Math.max(0, at + gap + size <= max ? at + gap : Math.min(at - gap - size, max - size));
	return { left: place(x, w, vw), top: place(y, h, vh) };
}

/** Where a hover or focus event happened: the pointer, or the focused element's bottom-left corner. */
export function anchorOf(ev: Event): { x: number; y: number } {
	if (ev instanceof MouseEvent) return { x: ev.clientX, y: ev.clientY };
	const r = (ev.target as Element).getBoundingClientRect();
	return { x: r.left, y: r.bottom };
}
