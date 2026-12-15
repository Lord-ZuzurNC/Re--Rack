import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushSync } from 'svelte';
import { autoDismiss, dismissOutside } from './dismiss.svelte';

describe('autoDismiss', () => {
	let msg = $state('');
	let stop = () => {};
	beforeEach(() => {
		vi.useFakeTimers();
		msg = '';
		stop = $effect.root(() => autoDismiss(() => msg, () => (msg = '')));
		flushSync();
	});
	afterEach(() => {
		stop();
		vi.useRealTimers();
	});
	const set = (value: string) => {
		msg = value;
		flushSync();
	};

	it('clears a message 5 s after it appears, not before', () => {
		set('U5-U6 overlaps server db-1');
		vi.advanceTimersByTime(4999);
		expect(msg).toBe('U5-U6 overlaps server db-1');
		vi.advanceTimersByTime(1);
		expect(msg).toBe('');
	});
	it('starts no timer while nothing is shown', () => {
		expect(vi.getTimerCount()).toBe(0);
	});
	it('restarts the 5 s on a newer message', () => {
		set('first');
		vi.advanceTimersByTime(4000);
		set('second');
		vi.advanceTimersByTime(4000);
		expect(msg).toBe('second');
		expect(vi.getTimerCount()).toBe(1);
		vi.advanceTimersByTime(1000);
		expect(msg).toBe('');
	});
	it('suspends dismissal while interacting and resumes with the current delay', () => {
		stop();
		let paused = $state(false);
		stop = $effect.root(() => autoDismiss(() => msg, () => (msg = ''), () => paused ? null : 15000));
		set('undo');
		vi.advanceTimersByTime(14999);
		expect(msg).toBe('undo');
		paused = true;
		flushSync();
		expect(vi.getTimerCount()).toBe(0);
		paused = false;
		flushSync();
		vi.advanceTimersByTime(15000);
		expect(msg).toBe('');
	});
	it('takes another delay', () => {
		stop();
		stop = $effect.root(() => autoDismiss(() => msg, () => (msg = ''), 100));
		set('saved');
		vi.advanceTimersByTime(100);
		expect(msg).toBe('');
	});
});

describe('dismissOutside', () => {
	class TestNode {
		constructor(private readonly child?: TestNode) {}

		contains(node: TestNode) {
			return node === this || node === this.child;
		}
	}

	let anchor = $state<HTMLElement | null>(null);
	const inside = new TestNode();
	const host = new TestNode(inside);
	const outside = new TestNode();
	const close = vi.fn();
	let doc: EventTarget;
	let stop: () => void;

	function dispatch(type: string, target: EventTarget | TestNode = doc) {
		const event = new Event(type);
		Object.defineProperty(event, 'target', { value: target });
		doc.dispatchEvent(event);
	}

	function start() {
		stop = $effect.root(() => dismissOutside(() => anchor, close));
		flushSync();
	}

	beforeEach(() => {
		doc = new EventTarget();
		vi.stubGlobal('document', doc);
		vi.stubGlobal('Node', TestNode);
		close.mockClear();
		anchor = null;
	});

	afterEach(() => {
		stop();
		vi.unstubAllGlobals();
	});

	it('waits for an anchor before attaching listeners', () => {
		const addListener = vi.spyOn(doc, 'addEventListener');
		start();
		expect(addListener).not.toHaveBeenCalled();

		anchor = host as unknown as HTMLElement;
		flushSync();
		dispatch('pointerdown', outside);
		expect(close).toHaveBeenCalledOnce();
	});

	it.each(['pointerdown', 'focusin'])('dismisses on outside %s and removes its listener on teardown', (type) => {
		anchor = host as unknown as HTMLElement;
		start();

		dispatch(type, host);
		dispatch(type, inside);
		dispatch(type);
		expect(close).not.toHaveBeenCalled();

		dispatch(type, outside);
		expect(close).toHaveBeenCalledOnce();

		stop();
		stop = () => {};
		dispatch(type, outside);
		expect(close).toHaveBeenCalledOnce();
	});
});
