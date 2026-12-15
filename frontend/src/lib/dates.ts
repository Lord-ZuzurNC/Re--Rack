// The one way a date is shown as text: day, short English month, year ("6 Dec 2026",
// docs/SPEC.md), which no reader takes for another day. Date inputs keep the browser's own
// format; this is for everything else.

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];

/**
 * An ISO day or timestamp (as the API sends it, UTC) as "6 Dec 2026", with its HH:MM after
 * it when `time`; '' for none. Plain string work: the day the API wrote, no time-zone shift.
 */
export function formatDate(iso: string | null | undefined, time = false): string {
	if (!iso) return '';
	const [y, m, d] = iso.slice(0, 10).split('-');
	return `${+d} ${MONTHS[+m - 1]} ${y}` + (time ? ` ${iso.slice(11, 16)}` : '');
}

/**
 * A window said once: "13–17 Dec 2026" within a month, "28 Nov – 3 Dec 2026" within a year,
 * both dates in full across years, a single day alone.
 */
export function formatRange(from: string, to: string): string {
	const [a, b] = [formatDate(from), formatDate(to)];
	if (a === b) return a;
	const [day, month, year] = a.split(' ');
	if (!b.endsWith(` ${year}`)) return `${a} – ${b}`;
	return b.endsWith(` ${month} ${year}`) ? `${day}–${b}` : `${day} ${month} – ${b}`;
}

/** Whole days from `today` (YYYY-MM-DD) to the day of `iso`: 0 today, negative once past. */
export const daysUntil = (iso: string, today: string): number => Math.round((Date.parse(iso.slice(0, 10)) - Date.parse(today)) / 86_400_000);

/** Any ISO timestamp, whatever its offset, as its UTC "6 Dec 2026 14:05 UTC": what the PDFs print. */
export const formatUTC = (iso: string | null | undefined): string => (iso ? `${formatDate(new Date(iso).toISOString(), true)} UTC` : '');

/** A month, as YYYY-MM or any ISO day in it, by its English name and year: "December 2026". */
export const formatMonth = (iso: string): string =>
	new Date(`${iso.slice(0, 7)}-01T00:00:00Z`).toLocaleString('en', { month: 'long', year: 'numeric', timeZone: 'UTC' });

/** An ISO day in full, weekday first, as a screen reader should say it: "Monday 14 June 2027". */
export const formatDay = (iso: string): string =>
	`${new Date(`${iso.slice(0, 10)}T00:00:00Z`).toLocaleString('en', { weekday: 'long', timeZone: 'UTC' })} ${+iso.slice(8, 10)} ${formatMonth(iso)}`;

/** The reader's own calendar day (YYYY-MM-DD): theirs, not UTC's, which is a day off around midnight. */
export const localDay = (d = new Date()): string => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
