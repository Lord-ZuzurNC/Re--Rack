// The building editor's page-session undo stack (SPEC §6).

export type Body = Record<string, unknown>;
export interface Step {
	label?: string;
	operation?: 'origin' | 'create' | 'delete' | 'tags' | 'draft';
	entries?: Entry[];
	refusal?: string;
	path: string;
	id: number;
	before: Body;
	after: Body;
}
export interface History {
	past: Step[];
	future: Step[];
}

const FIELDS = ['type', 'name', 'corners', 'x', 'y', 'orientation', 'parent_type', 'parent_id'];

/**
 * What a step keeps of a shape: its name and where it is, copied. Never its project or tags,
 * so undoing a move does not take back a hand-over made since.
 */
export const bodyOf = (item: object): Body => JSON.parse(JSON.stringify(Object.fromEntries(FIELDS.map((f) => [f, (item as Body)[f]]))));

/** `h` with `step` done: nothing left to redo. A step that changed nothing is not kept. */
export const record = (h: History, step: Step): History =>
	JSON.stringify(step.before) === JSON.stringify(step.after) ? h : { past: [...h.past, step], future: [] };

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

export interface Entry {
	id: number;
	body: Body;
}

export function lifecycle(path: string, operation: 'create' | 'delete', label: string, items: readonly (object & { id: number })[], refusal?: string): Step {
	const entries = items.map((item) => ({ id: item.id, body: JSON.parse(JSON.stringify(item)) }));
	return { path, id: entries[0].id, operation, label, entries, refusal, before: operation === 'delete' ? { entries } : {}, after: operation === 'create' ? { entries } : {} };
}

export const restores = (step: Step, way: 'undo' | 'redo') =>
	way === 'undo' ? step.operation === 'delete' : step.operation === 'create';

export function editLabel(before: Body, after: Body): string {
	if (before.name !== after.name) return 'rename ' + before.name;
	if (before.orientation !== after.orientation) return `rotate ${before.name} to ${after.orientation}°`;
	if (before.type !== after.type) return 'change type of ' + before.name;
	return (after.corners ? 'reshape ' : 'move ') + before.name;
}
