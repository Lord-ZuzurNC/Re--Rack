// Login errors, the server's per-address retry delay (SPEC §5), and the words of each mode.
import { ApiError } from './api';
import { errorText } from './text';

export type Mode = 'mail' | 'log' | undefined;

/** Why a login failed: a followed link and a typed token fail for different reasons. */
export function explain(err: unknown, link = false): string {
	if (err instanceof ApiError && err.status === 401) {
		if (err.message.includes('deactivated'))
			return 'This account is deactivated. Ask a Re::Rack admin to reactivate it.';
		if (link) return 'This link was already used, is older than 15 minutes, or was replaced by a newer one.';
		return 'That token did not work. It may be mistyped, already used, older than 15 minutes, or replaced by a newer one. Ask for a new one.';
	}
	return errorText(err);
}

export function retryDelay(err: unknown): number {
	if (!(err instanceof ApiError) || err.status !== 429) return 0;
	return Number(/wait (\d+) s/.exec(err.message)?.[1] ?? 60);
}

export const invalidText = (field: 'email' | 'token', logOnly = false): string =>
	field === 'email' ? 'Enter a full email address, like name@example.com.' :
		logOnly ? 'Paste the login token from the server log.' : 'Paste the login token from your link.';

/** What a login is called in each mode: a mailed link, or a token in the server log. */
export const noun = (mode: Mode): string => (mode === 'log' ? 'token' : 'link');

/** One verb for asking: "Continue" until the mode is known, it then names what comes. */
export const askLabel = (mode: Mode, again = false): string =>
	again ? `Get a new ${noun(mode)}` : mode ? `Get a login ${noun(mode)}` : 'Continue';

/** The token in what was pasted: a whole login link, the bare 64 hex digits, or as typed. */
export function tokenFrom(text: string): string {
	const pasted = text.trim();
	return /\b[0-9a-f]{64}\b/i.exec(pasted)?.[0].toLowerCase() ?? pasted;
}

// Pages the sidebar has no link for, named by what they show.
const PLACES: Record<string, string> = {
	'/about/': 'About Re::Rack',
	'/object/': 'this item',
	'/rack/': 'this rack',
	'/building/': 'this building'
};

/** The destination as words, never a raw path. */
export const placeName = (pathname: string): string => PLACES[pathname] ?? 'the page you asked for';
