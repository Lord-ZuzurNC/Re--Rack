// A page's callout (its last-in-main error or status line, app.css: top-centre of the viewport)
// clears itself 5 s after it appears; a newer message in the meantime starts the 5 s again.
// Called once in a page's script: autoDismiss(() => error, () => (error = '')).
// Only the callout goes: `shown` should be the very condition the page renders it under.
export function autoDismiss(shown: () => unknown, clear: () => void, ms = 5000) {
	$effect(() => {
		if (!shown()) return;
		const timer = setTimeout(clear, ms);
		return () => clearTimeout(timer);
	});
}
