/** Capture the ordered actions before a write changes the rendered rows. */
export function focusAfterRemove(actions: HTMLElement[], current: HTMLElement, fallback: HTMLElement | null): void {
	if (current.isConnected) return;
	const index = actions.indexOf(current);
	const next = actions.slice(index + 1).find((action) => action.isConnected);
	// No connected action after it, so the last connected one is the nearest before it.
	const previous = actions.findLast((action) => action.isConnected);
	(next ?? previous ?? fallback)?.focus();
}

/** Restore focus to the dialog opener or a heading if that opener was removed. */
export function restoreFocus(opener: HTMLElement | null | undefined, fallback: HTMLElement | null): void {
	(opener?.isConnected ? opener : fallback)?.focus();
}
