// The login page's refusals, as sentences its reader can act on (SPEC §5).
import { ApiError } from './api';
import { plural } from './text';

/** The server's refusal, readable: its "kind: " prefix dropped, a bad token or a link asked too soon explained. */
export function explain(err: unknown): string {
	if (!(err instanceof ApiError)) return 'Re::Rack could not be reached. Check your connection, then try again.';
	const text = err.message.replace(/^[a-z ]+: /, '');
	if (err.status === 401 && !text.includes('deactivated'))
		return 'That token did not work: it may be mistyped, already used, older than 15 minutes, or replaced by a newer one. Ask for a new one.';
	if (err.status === 401) return 'This account is deactivated. Ask a Re::Rack admin to reactivate it.';
	if (err.status === 429) {
		// One link a minute per address: the server says how long is left.
		const secs = /wait (\d+) s/.exec(text)?.[1];
		return `A link was just sent. Wait ${secs ? plural(Number(secs), 'second') : 'a minute'} before asking for another.`;
	}
	return text.charAt(0).toUpperCase() + text.slice(1);
}

/** What a field the browser found invalid needs, in words. */
export const invalidText = (field: 'email' | 'token'): string =>
	field === 'email' ? 'Enter a full email address, like name@example.com.' : 'Paste the login token from your link.';
