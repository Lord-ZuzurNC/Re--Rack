import { expect, test } from 'vitest';
import { fitsSlot, nearestSlot, newMountForm, type Placed } from './rack';
import { formatURange, mountSlot, pendingAt, pendingWarning } from './rack-planning';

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
	expect(pendingWarning(['#7', '#8'])).toBe('This overlaps pending requests #7, #8');
});

test('a power supply checks the rear even from a front pick, unless mounted on the frame', () => {
	const form = { ...newMountForm(), uPosition: 3, size: 2 };
	const contents = [{ kind: 'server', item: { rail: 'rear', size: 1, u_position: 4 } }] as Placed[];
	const rear = mountSlot('power-supply', form)!;
	expect(rear).toEqual({ u: 3, size: 2, rails: ['rear'] });
	expect(fitsSlot(rear, 12, contents)).toBe(false);
	expect(nearestSlot(rear, 12, contents)).toBe(2);
	expect(mountSlot('power-supply', { ...form, mountMode: '0u' })).toBeNull();
	expect(mountSlot('server', form)?.rails).toEqual(['front']);
	expect(mountSlot('server', { ...form, mountMode: '0u' })?.rails).toEqual(['front']);
	expect(mountSlot('equipment', { ...form, rail: 'rear' })?.rails).toEqual(['rear']);
	expect(mountSlot('equipment', { ...form, depth: 'full' })?.rails).toEqual(['front', 'rear']);
	expect(pendingWarning(['#7'])).toBe('This overlaps pending request #7');
});
