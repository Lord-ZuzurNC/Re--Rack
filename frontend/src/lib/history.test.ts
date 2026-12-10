import { describe, expect, it } from 'vitest';
import { bodyOf, LIMIT, record, redo, undo, type History, type Step } from './history';

const step = (n: number): Step => ({ path: 'tables', id: n, before: { x: n }, after: { x: n + 1 } });
const empty: History = { past: [], future: [] };

describe('bodyOf', () => {
	it('keeps the name and the place, nothing else', () => {
		const item = { id: 7, name: 'A', corners: [{ x: 1, y: 2 }], x: 3, y: 4, orientation: 90, parent_type: 'room', parent_id: 5, project_id: 9, tags: ['t'] };
		expect(bodyOf(item)).toEqual({ name: 'A', corners: [{ x: 1, y: 2 }], x: 3, y: 4, orientation: 90, parent_type: 'room', parent_id: 5 });
	});
	it('copies, and leaves out what the item lacks', () => {
		const item = { name: 'A', corners: [{ x: 1, y: 2 }] };
		const body = bodyOf(item);
		expect(body).toEqual(item);
		expect(body.corners).not.toBe(item.corners);
	});
});

describe('record', () => {
	it('adds the step and drops what could be redone', () => {
		expect(record({ past: [step(1)], future: [step(2)] }, step(3))).toEqual({ past: [step(1), step(3)], future: [] });
	});
	it('ignores a step that changed nothing', () => {
		const h = { past: [step(1)], future: [step(2)] };
		expect(record(h, { path: 'tables', id: 1, before: { corners: [{ x: 1, y: 2 }] }, after: { corners: [{ x: 1, y: 2 }] } })).toBe(h);
	});
	it('keeps the latest LIMIT steps', () => {
		let h = empty;
		for (let n = 0; n <= LIMIT; n++) h = record(h, step(n));
		expect(LIMIT).toBe(50);
		expect(h.past).toHaveLength(LIMIT);
		expect(h.past[0]).toEqual(step(1));
		expect(h.past.at(-1)).toEqual(step(LIMIT));
	});
});

describe('undo and redo', () => {
	it('undo hands back the last step and makes it redoable', () => {
		expect(undo({ past: [step(1), step(2), step(4)], future: [step(3)] })).toEqual({ step: step(4), history: { past: [step(1), step(2)], future: [step(3), step(4)] } });
	});
	it('redo hands back the last undone step', () => {
		expect(redo({ past: [step(1)], future: [step(3), step(5), step(2)] })).toEqual({ step: step(2), history: { past: [step(1), step(2)], future: [step(3), step(5)] } });
	});
	it('with nothing to do, the same history and no step', () => {
		expect(undo(empty)).toEqual({ history: empty });
		expect(undo(empty).history).toBe(empty);
		expect(redo(empty)).toEqual({ history: empty });
		expect(redo(empty).history).toBe(empty);
	});
});
