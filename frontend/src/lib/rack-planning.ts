import type { Kind, MountForm, Rail } from './rack';
import type { Proposal } from './requests';
import type { Run } from './scope';

export const formatURange = ({ from, to }: Pick<Run, 'from' | 'to'>): string =>
	from === to ? `U${from}` : `U${from}–U${to}`;

export const pendingAt = (slots: Proposal[], u: number, rail: Rail, size = 0.5): string[] =>
	slots.filter((slot) => slot.rails.includes(rail) && u < slot.u + slot.size && slot.u < u + size)
		.map((slot) => slot.label.split(' ')[0]);

export const pendingWarning = (ids: string[]): string => `This overlaps pending request${ids.length === 1 ? '' : 's'} ${ids.join(', ')}`;

/** The physical footprint of a new mount, independent of the rail that opened the dialog. */
export function mountSlot(kind: Kind, form: MountForm) {
	if (kind === 'power-supply' && form.mountMode === '0u') return null;
	const rails: Rail[] = kind === 'power-supply' ? ['rear'] :
		form.depth === 'full' ? ['front', 'rear'] : [form.rail as Rail];
	return { u: form.uPosition, size: form.size, rails };
}
