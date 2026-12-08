import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { api, ApiError, clearToken, getToken, login, logout, rememberNext, requestLink, takeExpired, takeNext } from './api';

const KEY = 'rerack.session';
let store: Map<string, string>;
let tab: Map<string, string>;
let fetchMock: ReturnType<typeof vi.fn>;

const reply = (status: number, body?: unknown, statusText = '') =>
	new Response(body === undefined ? null : JSON.stringify(body), { status, statusText });

beforeEach(() => {
	store = new Map();
	vi.stubGlobal('localStorage', {
		getItem: (k: string) => store.get(k) ?? null,
		setItem: (k: string, v: string) => store.set(k, v),
		removeItem: (k: string) => store.delete(k)
	});
	tab = new Map();
	vi.stubGlobal('sessionStorage', {
		getItem: (k: string) => tab.get(k) ?? null,
		setItem: (k: string, v: string) => tab.set(k, v),
		removeItem: (k: string) => tab.delete(k)
	});
	fetchMock = vi.fn();
	vi.stubGlobal('fetch', fetchMock);
});
afterEach(() => vi.unstubAllGlobals());

describe('token storage', () => {
	it('reads and clears the stored session', () => {
		expect(getToken()).toBeNull();
		store.set(KEY, 'abc');
		expect(getToken()).toBe('abc');
		clearToken();
		expect(store.has(KEY)).toBe(false);
	});
});

describe('api', () => {
	it('sends the bearer token and a JSON body, and returns the parsed reply', async () => {
		store.set(KEY, 'sess');
		fetchMock.mockResolvedValue(reply(201, { id: 7 }));
		await expect(api('POST', 'rooms', { name: 'R' })).resolves.toEqual({ id: 7 });
		expect(fetchMock).toHaveBeenCalledWith('/api/v1/rooms', {
			method: 'POST',
			headers: { Authorization: 'Bearer sess', 'Content-Type': 'application/json' },
			body: '{"name":"R"}'
		});
	});

	it('sends no auth header or body when there is neither', async () => {
		fetchMock.mockResolvedValue(reply(200, []));
		await expect(api('GET', 'rooms')).resolves.toEqual([]);
		expect(fetchMock).toHaveBeenCalledWith('/api/v1/rooms', { method: 'GET', headers: {}, body: undefined });
	});

	it('returns undefined for 204', async () => {
		fetchMock.mockResolvedValue(reply(204));
		await expect(api('DELETE', 'rooms/1')).resolves.toBeUndefined();
	});

	it("throws the server's error message with the status", async () => {
		store.set(KEY, 'sess');
		fetchMock.mockResolvedValue(reply(422, { error: 'invalid: corners must be exactly 4 points' }));
		const err = await api('PUT', 'rooms/1', {}).catch((e) => e);
		expect(err).toBeInstanceOf(ApiError);
		expect(err.status).toBe(422);
		expect(err.message).toBe('invalid: corners must be exactly 4 points');
		expect(getToken()).toBe('sess');
	});

	it('falls back to the status line when the error body is not JSON', async () => {
		fetchMock.mockResolvedValue(new Response('boom', { status: 502, statusText: 'Bad Gateway' }));
		await expect(api('GET', 'rooms')).rejects.toThrow('502 Bad Gateway');
	});

	it('falls back to the status line when the error body has no message', async () => {
		fetchMock.mockResolvedValue(reply(500, {}, 'Internal Server Error'));
		await expect(api('GET', 'rooms')).rejects.toThrow('500 Internal Server Error');
	});

	it('forgets the session on 401', async () => {
		store.set(KEY, 'stale');
		fetchMock.mockResolvedValue(reply(401, { error: 'unauthorized' }));
		await expect(api('GET', 'rooms')).rejects.toMatchObject({ status: 401 });
		expect(getToken()).toBeNull();
	});
});

describe('login flow', () => {
	it('requests a link for the email', async () => {
		fetchMock.mockResolvedValue(reply(200, { status: 'sent' }));
		await requestLink('a@example.com');
		expect(fetchMock.mock.calls[0][0]).toBe('/api/v1/auth/request-link');
		expect(fetchMock.mock.calls[0][1]).toMatchObject({ method: 'POST', body: '{"email":"a@example.com"}' });
	});

	it('exchanges the login token and stores the session token', async () => {
		fetchMock.mockResolvedValue(reply(200, { token: 'sess', expires_at: 'later' }));
		await login('login-tok');
		expect(fetchMock.mock.calls[0][0]).toBe('/api/v1/auth/verify');
		expect(fetchMock.mock.calls[0][1]).toMatchObject({ method: 'POST', body: '{"token":"login-tok"}' });
		expect(store.get(KEY)).toBe('sess');
	});

	it('stores nothing when the token is refused', async () => {
		fetchMock.mockResolvedValue(reply(401, { error: 'invalid or expired token' }));
		await expect(login('bad')).rejects.toThrow('invalid or expired token');
		expect(store.has(KEY)).toBe(false);
	});
});

describe('logout', () => {
	it('ends the session on the server, then forgets it, even when the server is unreachable', async () => {
		store.set(KEY, 'sess');
		fetchMock.mockResolvedValue(reply(204));
		await logout();
		expect(fetchMock).toHaveBeenCalledWith('/api/v1/auth/logout', expect.objectContaining({ method: 'POST' }));
		expect(getToken()).toBeNull();
		store.set(KEY, 'sess');
		fetchMock.mockRejectedValue(new TypeError('offline'));
		await logout();
		expect(getToken()).toBeNull();
	});
});

describe('back after login', () => {
	it('notes an expired session once, only when a session was sent', async () => {
		fetchMock.mockResolvedValue(reply(401, { error: 'unauthorized' }));
		await api('GET', 'me').catch(() => {});
		expect(takeExpired()).toBe(false); // logged out already: nothing expired
		store.set(KEY, 'sess');
		await api('GET', 'me').catch(() => {});
		expect(getToken()).toBeNull();
		expect(tab.has('rerack.expired')).toBe(true); // this tab only
		expect(takeExpired()).toBe(true);
		expect(takeExpired()).toBe(false);
	});

	it('returns to the remembered page of this app, once, else home', () => {
		rememberNext('/rack/?id=4');
		expect(tab.get('rerack.next')).toBe('/rack/?id=4'); // this tab only
		expect(takeNext()).toBe('/rack/?id=4');
		expect(takeNext()).toBe('/');
		rememberNext('/a//b'); // a doubled slash further on is still this app
		expect(takeNext()).toBe('/a//b');
		for (const away of ['//evil.example/x', '/\\evil.example', 'https://evil.example/', 'rack/', '/login/?next=/x']) {
			rememberNext(away);
			expect(takeNext()).toBe('/');
		}
	});
});

it.each([
	['/about/', '/about/'],
	['/rack/?id=4#faces', '/rack/?id=4#faces'],
	['', '/'],
	['//evil.example/', '/'],
	['/\\evil.example/', '/'],
	['/\t/evil.example/', '/'],
	['/\n\\evil.example/', '/'],
	[' /about/', '/'],
	['/about/ ', '/'],
	['https://evil.example/', '/'],
	['/login/', '/']
])('uses explicit next %j with priority over the remembered path', (next, want) => {
	rememberNext('/devices/');
	expect(takeNext(next)).toBe(want);
	expect(takeNext(null)).toBe('/');
});
