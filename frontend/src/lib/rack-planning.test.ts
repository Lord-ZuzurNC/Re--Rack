import { expect, test } from 'vitest';
import { formatURange, pendingAt, pendingWarning } from './rack-planning';

test('formats inclusive positions, including fractional starts', () => {
	expect(formatURange({ from: 4, to: 4 })).toBe('U4');
	expect(formatURange({ from: 4.5, to: 9 })).toBe('U4.5–U9');
});

test('marks each claim on the selected rail and respects its half-U boundaries', () => {
	const slots = [{ u: 4, size: 1.5, rails: ['front'], label: '#7 item' }];
	expect(pendingAt(slots, 3.5, 'front')).toEqual([]);
	expect(pendingAt(slots, 4, 'rear')).toEqual([]);
	expect(pendingAt(slots, 4, 'front')).toEqual(['#7']);
	expect(pendingAt(slots, 5, 'front')).toEqual(['#7']);
	expect(pendingAt(slots, 5.5, 'front')).toEqual([]);
	expect(pendingAt(slots, 3, 'front', 2)).toEqual(['#7']);
	expect(pendingAt(slots, 3, 'front', 1)).toEqual([]);
	expect(pendingWarning(['#7', '#8'])).toBe('This overlaps pending request #7, #8');
});
