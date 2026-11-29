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

/**
 * Calls `/api/v1/<path>` and returns the parsed JSON body (undefined for 204).
 * A non-2xx reply throws an ApiError carrying the server's `error` message; a 401 also
 * forgets the stored session, since it is no longer valid.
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
	if (res.status === 401) clearToken();
	if (!res.ok) {
		const err = await res.json().catch(() => ({}));
		throw new ApiError(res.status, err.error ?? `${res.status} ${res.statusText}`);
	}
	return res.status === 204 ? (undefined as T) : res.json();
}

/** Asks the server to mail (today: log) a login token for `email`. */
export const requestLink = (email: string): Promise<unknown> =>
	api('POST', 'auth/request-link', { email });

/** Exchanges a login token for a session and stores the session token. */
export async function login(loginToken: string): Promise<void> {
	const { token } = await api<{ token: string }>('POST', 'auth/verify', { token: loginToken });
	localStorage.setItem(TOKEN_KEY, token);
}
