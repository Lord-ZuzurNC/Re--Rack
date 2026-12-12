import { expect, it, vi } from 'vitest';
import { focusAfterRemove, restoreFocus } from './focus';

const action = (isConnected = true) => ({ isConnected, focus: vi.fn() });
it('retains the active action when it survives', () => {
	const current = action();
	const fallback = action();
	focusAfterRemove([], current as unknown as HTMLElement, fallback as unknown as HTMLElement);
	expect(fallback.focus).not.toHaveBeenCalled();
});
it('chooses the next surviving action, then the previous, then the heading', () => {
	const [previous, removed, current, next, fallback] = [action(), action(false), action(false), action(), action()];
	const list = [previous, removed, current, removed, next] as unknown as HTMLElement[];
	const restore = () => focusAfterRemove(list, current as unknown as HTMLElement, fallback as unknown as HTMLElement);
	restore();
	expect(next.focus).toHaveBeenCalledOnce();
	expect(previous.focus).not.toHaveBeenCalled();
	next.isConnected = false;
	restore();
	expect(previous.focus).toHaveBeenCalledOnce();
	previous.isConnected = false;
	restore();
	expect(fallback.focus).toHaveBeenCalledOnce();
	focusAfterRemove([], current as unknown as HTMLElement, null);
});

it('restores a dialog opener while connected and otherwise the section heading', () => {
	const opener = action();
	const heading = action();
	const fallback = heading as unknown as HTMLElement;
	restoreFocus(opener as unknown as HTMLElement, fallback);
	expect(opener.focus).toHaveBeenCalledOnce();
	expect(heading.focus).not.toHaveBeenCalled();
	opener.isConnected = false;
	restoreFocus(opener as unknown as HTMLElement, fallback);
	restoreFocus(undefined, fallback);
	expect(heading.focus).toHaveBeenCalledTimes(2);
	restoreFocus(null, null);
});

it('prefers the action right after the removed one, then the nearest before it', () => {
	const [far, near, current, next] = [action(), action(), action(false), action()];
	const list = [far, near, current, next] as unknown as HTMLElement[];
	focusAfterRemove(list, current as unknown as HTMLElement, null);
	expect(next.focus).toHaveBeenCalledOnce();
	expect(near.focus).not.toHaveBeenCalled();
	next.isConnected = false;
	focusAfterRemove(list, current as unknown as HTMLElement, null);
	expect(near.focus).toHaveBeenCalledOnce();
	expect(far.focus).not.toHaveBeenCalled();
});

it('takes the first surviving action after the removed one, not the last', () => {
	const [current, next, later] = [action(false), action(), action()];
	focusAfterRemove([current, next, later] as unknown as HTMLElement[], current as unknown as HTMLElement, null);
	expect(next.focus).toHaveBeenCalledOnce();
	expect(later.focus).not.toHaveBeenCalled();
});
