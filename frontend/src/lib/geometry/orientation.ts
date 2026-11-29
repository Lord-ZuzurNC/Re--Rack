/**
 * Normalizes an angle in degrees to [0, 360). Any angle is accepted; no snapping.
 * A non-finite input (NaN, Infinity) yields NaN.
 */
export function normalizeAngleDeg(deg: number): number {
	return ((deg % 360) + 360) % 360;
}
