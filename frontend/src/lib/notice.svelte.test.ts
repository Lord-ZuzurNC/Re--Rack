import { describe, expect, it, vi } from 'vitest';
import { ask, asking, dismissForm, notice, say, type AskFields } from './notice.svelte';

// First, before any call changes them.
describe('at start', () => {
	it('nothing is said or asked', () => {
		expect(notice).toEqual({ text: '', n: 0, undo: undefined });
		expect(asking.q).toBeNull();
	});
});

describe('say', () => {
	it('sets the text and counts each call, the same text included', () => {
		const n = notice.n;
		say('Saved.');
		say('Saved.');
		expect(notice).toEqual({ text: 'Saved.', n: n + 2, undo: undefined });
	});
});

it('lets the latest saved action provide or clear an Undo callback', () => {
	const undo = vi.fn();
	say('Role saved.', undo);
	notice.undo?.();
	expect(undo).toHaveBeenCalledOnce();
	say('Another change saved.');
	expect(notice.undo).toBeUndefined();
});

describe('ask', () => {
	it('writes the reason and selected choices back to the caller on confirmation', async () => {
		const fields: AskFields = { reason: true, choices: [{ id: 7, label: 'Server' }] };
		const result = ask('Approve request?', '', 'Approve', 'default', fields);
		asking.q!.answer(true, 'Capacity available', [7]);
		expect(await result).toBe(true);
		expect(fields).toMatchObject({ reasonValue: 'Capacity available', selected: [7] });
	});
	it('holds the question until answered, with Delete by default', async () => {
		const p = ask('Delete rack R1?', 'Its 3 items go to stock.');
		expect(asking.q).toMatchObject({ title: 'Delete rack R1?', body: 'Its 3 items go to stock.', action: 'Delete' });
		asking.q!.answer(true);
		expect(await p).toBe(true);
	});
	it('defaults to no body', () => {
		void ask('Delete it?');
		expect(asking.q!.body).toBe('');
		asking.q!.answer(false);
	});
	it('a newer question answers the older one no', async () => {
		const first = ask('One?', '', 'Remove');
		expect(asking.q!.action).toBe('Remove');
		const second = ask('Two?');
		expect(await first).toBe(false);
		asking.q!.answer(true);
		expect(await second).toBe(true);
	});
});

describe('ask tone', () => {
	it('is danger unless the caller says otherwise', () => {
		void ask('Delete it?');
		expect(asking.q!.tone).toBe('danger');
		asking.q!.answer(false);
		void ask('Approve #2?', '', 'Approve', 'default');
		expect(asking.q!.tone).toBe('default');
		asking.q!.answer(false);
	});
});

describe('dismissForm', () => {
	const dialog = () => ({ close: vi.fn() }) as unknown as HTMLDialogElement & { close: ReturnType<typeof vi.fn> };
	it('closes a clean form at once', async () => {
		asking.q = null;
		const d = dialog();
		await dismissForm(d, false);
		expect(d.close).toHaveBeenCalledOnce();
		expect(asking.q).toBeNull();
	});
	it('does nothing while busy', async () => {
		const d = dialog();
		await dismissForm(d, false, true);
		expect(d.close).not.toHaveBeenCalled();
	});
	it('asks before discarding a dirty form, and keeps it on Cancel', async () => {
		const d = dialog();
		const kept = dismissForm(d, true);
		expect(asking.q).toMatchObject({ title: 'Discard changes?', body: 'What you entered in this form is not saved.', action: 'Discard', tone: 'danger', fields: { cancel: 'Keep editing' } });
		asking.q!.answer(false);
		await kept;
		expect(d.close).not.toHaveBeenCalled();
		asking.q = null;
		const gone = dismissForm(d, true);
		asking.q!.answer(true);
		await gone;
		expect(d.close).toHaveBeenCalledOnce();
		asking.q = null;
	});
});
