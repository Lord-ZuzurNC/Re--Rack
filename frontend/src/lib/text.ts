// Words the whole UI shares: counted nouns and errors in plain sentences.
import { ApiError } from './api';

/** "1 rack", "3 racks", "0 racks"; `many` for an irregular plural ("1 entry", "2 entries"). */
export const plural = (n: number, one: string, many = `${one}s`): string => `${n} ${n === 1 ? one : many}`;

/**
 * A thing by its kind and name, "rack R12" (hyphens read as spaces), but the name alone when
 * it already starts with that kind: "Rack 1", never "rack Rack 1".
 */
export const named = (kind: string, name: string): string =>
	new RegExp(`^${kind.replace(/-/g, '[- ]')}\\b`, 'i').test(name) ? name : `${kind.replace(/-/g, ' ')} ${name}`;

/**
 * Any thrown thing as one sentence a person can act on. The server's own message loses its
 * kind prefix ("conflict: …") and gains a capital and a full stop; a network failure, a server
 * fault or a bare status says what happened and what to do next.
 */
export function errorText(err: unknown): string {
	if (err instanceof ApiError) {
		const said = err.message.replace(/^(?:[a-z]+ )*[a-z]+: /, '');
		if (err.status >= 500) return 'The server ran into a problem. Try again; if it keeps happening, report it from the About page.';
		if (said === err.message && /^(?:\d{3}\b|[a-z ]+$)/.test(said)) return BARE[err.status] ?? `The server refused this (${err.status}). Reload the page and try again.`;
		return sentence(said);
	}
	if (err instanceof TypeError) return "Can't reach the Re::Rack server. Check your connection, then try again.";
	return sentence(err instanceof Error ? err.message : String(err));
}

// A status the server sent without a reason of its own.
const BARE: Record<number, string> = {
	400: 'The server could not read this request. Reload the page and try again.',
	403: "Your role doesn't allow this.",
	404: 'This no longer exists. Reload the page to see what is there now.',
	409: 'This clashes with something that changed meanwhile. Reload the page and try again.',
	429: 'Too many tries in a row. Wait a minute, then try again.'
};

const sentence = (s: string): string => {
	const t = s.trim();
	// Stryker disable next-line Regex: one domain character after @ already tells an email apart
	const text = /^[^\s@]+@[^\s@]+/.test(t) ? t : t.charAt(0).toUpperCase() + t.slice(1);
	return text + (/[.!?]$/.test(t) ? '' : '.');
};
