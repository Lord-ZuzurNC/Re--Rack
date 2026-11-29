import type { Point } from './geometry/grid';
import type { DragModifier, Quad } from './geometry/deformableQuad';

/** Maps the keys held during a corner drag to a drag mode. Ctrl wins over Shift. */
export const modifierOf = (e: { ctrlKey: boolean; shiftKey: boolean }): DragModifier =>
	e.ctrlKey ? 'ctrl' : e.shiftKey ? 'shift' : 'none';

/** An axis-aligned quad with its first corner at `origin`, corners in drawing order. */
export const rectQuad = ({ x, y }: Point, w: number, h: number): Quad => [
	{ x, y },
	{ x: x + w, y },
	{ x: x + w, y: y + h },
	{ x, y: y + h }
];

/** Konva's flat [x0, y0, x1, y1, ...] form of a point list. */
export const flat = (points: readonly Point[]): number[] => points.flatMap((p) => [p.x, p.y]);
