// The building editor's undo stack (SPEC §6, Undo): one step per saved change of a shape, the
// body it had before and the one it has after, so undoing or redoing is one PUT.

export type Body = Record<string, unknown>;
export interface Step {
	path: string;
	id: number;
	before: Body;
	after: Body;
}
export interface History {
	past: Step[];
	future: Step[];
}

/** How many steps are kept: the oldest goes first. */
export const LIMIT = 50;
const FIELDS = ['name', 'corners', 'x', 'y', 'orientation', 'parent_type', 'parent_id'];

/**
 * What a step keeps of a shape: its name and where it is, copied. Never its project or tags,
 * so undoing a move does not take back a hand-over made since.
 */
export const bodyOf = (item: object): Body => JSON.parse(JSON.stringify(Object.fromEntries(FIELDS.map((f) => [f, (item as Body)[f]]))));

/** `h` with `step` done: nothing left to redo. A step that changed nothing is not kept. */
export const record = (h: History, step: Step): History =>
	JSON.stringify(step.before) === JSON.stringify(step.after) ? h : { past: [...h.past, step].slice(-LIMIT), future: [] };

/** The step to take back and the history once it is; no step when there is none. */
export function undo(h: History): { step?: Step; history: History } {
	const step = h.past.at(-1);
	return step ? { step, history: { past: h.past.slice(0, -1), future: [...h.future, step] } } : { history: h };
}

/** The step to do again and the history once it is; no step when there is none. */
export function redo(h: History): { step?: Step; history: History } {
	const step = h.future.at(-1);
	return step ? { step, history: { past: [...h.past, step], future: h.future.slice(0, -1) } } : { history: h };
}
