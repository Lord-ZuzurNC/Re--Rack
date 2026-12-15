// An action that waits for a change of mind: Undo cancels it, leaving the page flushes it.

/** Runs `commit` once, after `ms`, unless cancelled first; `flush` runs it now if it has not run. */
export function later(commit: () => void, ms: number): { cancel: () => void; flush: () => void } {
	let pending = true;
	const run = () => {
		if (!pending) return;
		cancel();
		commit();
	};
	const timer = setTimeout(run, ms);
	const cancel = () => {
		pending = false;
		clearTimeout(timer);
	};
	return { cancel, flush: run };
}
