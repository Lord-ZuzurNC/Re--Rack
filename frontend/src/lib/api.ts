// Thin client for the Re::Rack JSON API. The browser sends the session cookie.

export interface ContainerBlocker {
	kind: string;
	id: number;
	name: string;
}

export interface ProjectDeleteBlocker {
	kind: string;
	count: number;
}

interface ErrorDetails {
	blockers?: ContainerBlocker[];
	delete_blockers?: ProjectDeleteBlocker[];
}

export class ApiError extends Error {
	constructor(
		readonly status: number,
		message: string,
		readonly details?: ErrorDetails
	) {
		super(message);
	}
}

const EXPIRED_KEY = 'rerack.expired';
const NEXT_KEY = 'rerack.next';
export const EMAIL_KEY = 'rerack.email';
const NEXT_TTL = 15 * 60 * 1000;

export function rememberNext(path: string): void {
	const value = `${Date.now() + NEXT_TTL}:${path}`;
	localStorage.setItem(NEXT_KEY, value);
}

export function nextDestination(explicit: string | null = null): string {
	let next = explicit;
	const stored = localStorage.getItem(NEXT_KEY);
	if (next === null && stored !== null) {
		const separator = stored.indexOf(':');
		if (Number(stored.slice(0, separator)) > Date.now()) next = stored.slice(separator + 1);
	}
	// URL parsers also strip tabs and newlines, so reject those before checking the prefix.
	return next?.startsWith('/') && next === next.trim() && !/^\/[/\\]|[\t\n\r]/.test(next) && !next.startsWith('/login/') ? next : '/';
}

export function takeNext(explicit: string | null = null): string {
	const next = nextDestination(explicit);
	localStorage.removeItem(NEXT_KEY);
	return next;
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
 * notes that an existing session expired.
 */
export async function api<T>(method: string, path: string, body?: unknown, requestHeaders?: Record<string, string>): Promise<T> {
	const headers = { ...requestHeaders };
	const csrf = /(?:^|; *)rerack_csrf=([^;]+)/.exec(document.cookie)?.[1];
	if (csrf && !['GET', 'HEAD', 'OPTIONS'].includes(method.toUpperCase())) headers['X-CSRF-Token'] = csrf;
	if (body !== undefined) headers['Content-Type'] = 'application/json';
	const res = await fetch(`/api/v1/${path}`, {
		method,
		credentials: 'same-origin',
		headers,
		body: JSON.stringify(body) // undefined for no body
	});
	if (res.status === 401 && csrf && !path.startsWith('auth/')) sessionStorage.setItem(EXPIRED_KEY, '1');
	if (!res.ok) {
		const err = await res.json().catch(() => ({}));
		throw new ApiError(res.status, err.error ?? `${res.status} ${res.statusText}`, err);
	}
	return res.status === 204 ? (undefined as T) : res.json();
}

/**
 * Asks the server to mail a login link for `email`. `delivery: 'log'` says it has no mail
 * server: the link is in its log. A 429 says one was just sent: wait.
 */
export const requestLink = (email: string): Promise<{ delivery?: 'log' }> =>
	api('POST', 'auth/request-link', { email });

/** Revokes the session and lets the server clear its cookies. */
export const logout = (): Promise<void> => api('POST', 'auth/logout');

/** Exchanges a login token for session cookies. */
export async function login(loginToken: string): Promise<void> {
	await api('POST', 'auth/verify', { token: loginToken });
}
