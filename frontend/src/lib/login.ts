// Login errors and the server's per-address retry delay (SPEC §5).
import { ApiError } from './api';
import { errorText } from './text';

export function explain(err: unknown): string {
	if (err instanceof ApiError && err.status === 401) {
		if (err.message.includes('deactivated'))
			return 'This account is deactivated. Ask a Re::Rack admin to reactivate it.';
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
