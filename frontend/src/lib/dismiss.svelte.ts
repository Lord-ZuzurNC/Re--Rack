// A passing message (the layout's save confirmation, notice.svelte.ts say) clears itself 5 s
// after it appears; a newer one in the meantime starts the 5 s again. Errors never use it:
// they stay until dismissed (Callout.svelte). `shown` is the condition the message renders under.
export function autoDismiss(shown: () => unknown, clear: () => void, ms = 5000) {
	$effect(() => {
		if (!shown()) return;
		const timer = setTimeout(clear, ms);
		return () => clearTimeout(timer);
	});
}
