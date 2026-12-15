import { expect, it } from 'vitest';
import { firstInvalid } from './firstInvalid';

// A form matches :invalid when one of its controls does, so only controls may be queried (RP.F1).
it('asks only for invalid controls, never the form itself', () => {
	const asked: string[] = [];
	const control = { id: 'count' };
	const dialog = { querySelector: (s: string) => (asked.push(s), control) } as unknown as HTMLDialogElement;
	expect(firstInvalid(dialog)).toBe(control);
	expect(asked).toEqual(['select:invalid, input:invalid, textarea:invalid']);
});
