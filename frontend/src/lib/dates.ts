// The one way a date is shown as text: European DD/MM/YYYY (docs/DESIGN.md), never the
// API's ISO order. Date inputs keep the browser's own format; this is for everything else.

/**
 * An ISO day or timestamp (as the API sends it, UTC) as DD/MM/YYYY, with its HH:MM after
 * it when `time`; '' for none. Plain string work: the day the API wrote, no time-zone shift.
 */
export function formatDate(iso: string | null | undefined, time = false): string {
	if (!iso) return '';
	const [y, m, d] = iso.slice(0, 10).split('-');
	return `${d}/${m}/${y}` + (time ? ` ${iso.slice(11, 16)}` : '');
}

/** A month, as YYYY-MM or any ISO day in it, by its English name and year: "December 2026". */
export const formatMonth = (iso: string): string =>
	new Date(`${iso.slice(0, 7)}-01T00:00:00Z`).toLocaleString('en', { month: 'long', year: 'numeric', timeZone: 'UTC' });
