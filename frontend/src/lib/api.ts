// Thin client for the Re::Rack JSON API. The session token lives in localStorage and is
// sent as a bearer token on every call.

const TOKEN_KEY = 'rerack.session';

export const getToken = (): string | null => localStorage.getItem(TOKEN_KEY);
export const clearToken = (): void => localStorage.removeItem(TOKEN_KEY);

export class ApiError extends Error {
	constructor(
		readonly status: number,
		message: string
	) {
		super(message);
	}
}

// Why and from where the login page was reached, for this tab only: it says the session
// expired, and returns there once logged in again.
const EXPIRED_KEY = 'rerack.expired';
const NEXT_KEY = 'rerack.next';

/** Remembers `path` (path + query) as where to go back after logging in. */
export const rememberNext = (path: string): void => sessionStorage.setItem(NEXT_KEY, path);

/** The explicit next path, or the remembered path when absent. Both stay on this app. */
export function takeNext(explicit: string | null = null): string {
	const next = explicit ?? sessionStorage.getItem(NEXT_KEY);
	sessionStorage.removeItem(NEXT_KEY);
	// URL parsers also strip tabs and newlines, so reject those before checking the prefix.
	return next?.startsWith('/') && next === next.trim() && !/^\/[/\\]|[\t\n\r]/.test(next) && !next.startsWith('/login/') ? next : '/';
}

/** Whether a session just ran out (a call answered 401), forgotten as it is read. */
export function takeExpired(): boolean {
	const expired = sessionStorage.getItem(EXPIRED_KEY) === '1';
	sessionStorage.removeItem(EXPIRED_KEY);
	return expired;
}

/**
 * Calls `/api/v1/<path>` and returns the parsed JSON body (undefined for 204).
 * A non-2xx reply throws an ApiError carrying the server's `error` message; a 401 also
 * forgets the stored session, since it is no longer valid, and notes that it expired.
 */
export async function api<T>(method: string, path: string, body?: unknown): Promise<T> {
	const headers: Record<string, string> = {};
	const token = getToken();
	if (token) headers.Authorization = `Bearer ${token}`;
	if (body !== undefined) headers['Content-Type'] = 'application/json';
	const res = await fetch(`/api/v1/${path}`, {
		method,
		headers,
		body: JSON.stringify(body) // undefined for no body
	});
	if (res.status === 401 && token) {
		clearToken();
		sessionStorage.setItem(EXPIRED_KEY, '1');
	}
	if (!res.ok) {
		const err = await res.json().catch(() => ({}));
		throw new ApiError(res.status, err.error ?? `${res.status} ${res.statusText}`);
	}
	return res.status === 204 ? (undefined as T) : res.json();
}

/**
 * Asks the server to mail a login link for `email`. `delivery: 'log'` says it has no mail
 * server: the link is in its log. A 429 says one was just sent: wait.
 */
export const requestLink = (email: string): Promise<{ delivery?: 'log' }> =>
	api('POST', 'auth/request-link', { email });

/** Ends the session on the server too, then forgets it here; a failure still forgets it. */
export async function logout(): Promise<void> {
	await api('POST', 'auth/logout').catch(() => {});
	clearToken();
}

/** Exchanges a login token for a session and stores the session token. */
export async function login(loginToken: string): Promise<void> {
	const { token } = await api<{ token: string }>('POST', 'auth/verify', { token: loginToken });
	localStorage.setItem(TOKEN_KEY, token);
}
