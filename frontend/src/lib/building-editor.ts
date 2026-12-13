import type { Point } from './geometry/grid';

export const segmentLength = (a: Point, b: Point) => Math.hypot(b.x - a.x, b.y - a.y);
export const translateOrigin = (p: Point, from: Point, to: Point = { x: 0, y: 0 }): Point =>
	({ x: (p.x - from.x) + to.x, y: (p.y - from.y) + to.y });

export function resizeWallSide(points: readonly Point[], index: number, length: number, closed: boolean): readonly Point[] {
	const next = closed ? (index + 1) % points.length : index + 1;
	const a = points[index];
	const b = points[next];
	if (!a || !b || !Number.isFinite(length) || length < 100) return points;
	const scale = length / segmentLength(a, b);
	return points.map((p, i) => i === next ? { x: a.x + (b.x - a.x) * scale, y: a.y + (b.y - a.y) * scale } : p);
}

export function nextName(prefix: string, items: readonly { name: string }[]): string {
	const names = new Set(items.map(({ name }) => name.trim().toLowerCase()));
	let n = 1;
	while (names.has(`${prefix.toLowerCase()} ${n}`)) n++;
	return `${prefix} ${n}`;
}

export function cornerName(point: Point, points: readonly Point[], index: number): string {
	const center = points.reduce((c, p) => ({ x: c.x + p.x / points.length, y: c.y + p.y / points.length }), { x: 0, y: 0 });
	return `${point.y <= center.y ? 'Upper' : 'Lower'} ${point.x <= center.x ? 'left' : 'right'} · Corner ${index + 1}`;
}
