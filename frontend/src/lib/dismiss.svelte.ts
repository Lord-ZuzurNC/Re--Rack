// A newer message restarts its delay. A reactive delay can return null to pause
// dismissal while a reader is interacting with the notice.
export function autoDismiss(shown: () => unknown, clear: () => void, ms: number | (() => number | null) = 5000) {
	$effect(() => {
		if (!shown()) return;
		const delay = typeof ms === 'number' ? ms : ms();
		if (delay === null) return;
		const timer = setTimeout(clear, delay);
		return () => clearTimeout(timer);
	});
}

/** Close a disclosure when focus or a pointer moves outside its anchor cell. */
export function dismissOutside(anchor: () => HTMLElement | null, close: () => void) {
	$effect(() => {
		const host = anchor();
		if (!host) return;
		const dismiss = (event: Event) => {
			if (event.target instanceof Node && !host.contains(event.target)) close();
		};
		document.addEventListener('pointerdown', dismiss);
		document.addEventListener('focusin', dismiss);
		return () => {
			document.removeEventListener('pointerdown', dismiss);
			document.removeEventListener('focusin', dismiss);
		};
	});
}
