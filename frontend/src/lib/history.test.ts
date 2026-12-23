import { describe, expect, it } from 'vitest';
import { editLabel, bodyOf, lifecycle, record, redo, restores, undo, type History, type Step } from './history';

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
	it('keeps every edit in the page session', () => {
		let h = empty;
		for (let n = 0; n < 100; n++) h = record(h, step(n));
		expect(h.past).toHaveLength(100);
		expect(h.past[0]).toEqual(step(0));
		expect(h.past.at(-1)).toEqual(step(99));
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

it('records a whole socket line as one create and redoes it after undo', () => {
	const socket = { id: 8, name: 'PS 1', x: 10, room_id: 4 };
	const step = lifecycle('power-sockets', 'create', 'add 2 sockets', [socket, { ...socket, id: 9, x: 20 }]);
	const h = record(empty, step);
	socket.x = 100;
	expect(h.past).toHaveLength(1);
	expect(step.entries?.map((e) => e.body.x)).toEqual([10, 20]);
	expect(step.id).toBe(8);
	expect(step.before).toEqual({});
	expect(step.after).toEqual({ entries: step.entries });
	const undone = undo(h);
	expect(restores(undone.step!, 'undo')).toBe(false);
	expect(restores(redo(undone.history).step!, 'redo')).toBe(true);
});

it('recreates a deleted object only when replaying backward and keeps an explanation when restoration is refused', () => {
	const room = { id: 4, name: 'Room 2', floor_id: 2 };
	const step = lifecycle('rooms', 'delete', 'delete Room 2', [room], 'Related records were removed.');
	expect(step.before).toEqual({ entries: [{ id: 4, body: { id: 4, name: 'Room 2', floor_id: 2 } }] });
	expect(step.after).toEqual({});
	expect(step.label).toBe('delete Room 2');
	expect(step.refusal).toBe('Related records were removed.');
	expect(restores(step, 'undo')).toBe(true);
	expect(restores(step, 'redo')).toBe(false);
	expect(record(empty, step).past).toEqual([step]);
});

it('captures an item type for undo and redo', () => {
	expect(bodyOf({ type: 'rack', name: 'R1' })).toEqual({ type: 'rack', name: 'R1' });
});

it('names edits using the old name and the accepted angle', () => {
	const before = { name: 'RS 4', orientation: 0 };
	expect(editLabel(before, { ...before, name: 'North' })).toBe('rename RS 4');
	expect(editLabel(before, { ...before, orientation: 45 })).toBe('rotate RS 4 to 45°');
	expect(editLabel(before, { ...before, x: 100 })).toBe('move RS 4');
	expect(editLabel({ name: 'P', type: 'A' }, { name: 'P', type: 'B' })).toBe('change type of P');
	expect(editLabel({ name: 'Room' }, { name: 'Room', corners: [] })).toBe('reshape Room');
});

it('replays typed rack edits in order and reports the accepted values', () => {
	const path = 'rack-spaces';
	const initial = { name: 'RS 4', x: 1200, orientation: 0 };
	const moved = { ...initial, x: 1500 };
	const turned = { ...moved, orientation: 45 };
	const steps = [initial, moved, turned, { ...turned, name: 'North' }];
	let h = empty;
	for (const [i, after] of steps.slice(1).entries()) {
		const before = steps[i];
		h = record(h, { path, id: 4, before, after, label: editLabel(before, after) });
	}
	for (const [i, label] of ['rename RS 4', 'rotate RS 4 to 45°', 'move RS 4'].entries()) {
		const result = undo(h);
		expect(result.step).toMatchObject({ label, before: steps[2 - i] });
		h = result.history;
	}
	expect(redo(h).step?.after).toEqual(moved);
});
