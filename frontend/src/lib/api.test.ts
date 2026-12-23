import { afterEach, assert, beforeEach, describe, expect, it, vi } from 'vitest';
import { api, ApiError, EMAIL_KEY, nextDestination, login, logout, rememberNext, requestLink, takeExpired, takeNext } from './api';

const KEY = 'rerack.session';
let store: Map<string, string>;
let tab: Map<string, string>;
let fetchMock: ReturnType<typeof vi.fn>;

const reply = (status: number, body?: unknown, statusText = '') =>
	new Response(body === undefined ? null : JSON.stringify(body), { status, statusText });

beforeEach(() => {
	store = new Map();
	vi.stubGlobal('document', { cookie: '' });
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

describe('api', () => {
	it('forwards the editor undo token alongside CSRF on a protected delete', async () => {
		document.cookie = 'rerack_csrf=csrf-token';
		fetchMock.mockResolvedValue(reply(204));
		const headers = { 'X-Editor-Undo': 'undo-token' };
		await api('DELETE', 'rooms/1?editor_history=protect', undefined, headers);
		expect(fetchMock).toHaveBeenCalledWith('/api/v1/rooms/1?editor_history=protect', {
			method: 'DELETE',
			credentials: 'same-origin',
			headers: { 'X-Editor-Undo': 'undo-token', 'X-CSRF-Token': 'csrf-token' },
			body: undefined
		});
		expect(headers).toEqual({ 'X-Editor-Undo': 'undo-token' });
	});

	it('sends same-origin cookies, the CSRF header and JSON on writes', async () => {
		document.cookie = 'theme=latte;rerack_csrf=csrf-token; other=ok';
		fetchMock.mockResolvedValue(reply(201, { id: 7 }));
		await expect(api('POST', 'rooms', { name: 'R' })).resolves.toEqual({ id: 7 });
		expect(fetchMock).toHaveBeenCalledWith('/api/v1/rooms', {
			method: 'POST',
			credentials: 'same-origin',
			headers: { 'X-CSRF-Token': 'csrf-token', 'Content-Type': 'application/json' },
			body: '{"name":"R"}'
		});
	});

	it.each(['GET', 'HEAD', 'OPTIONS'])('omits the CSRF header on %s', async (method) => {
		document.cookie = 'rerack_csrf=csrf-token';
		fetchMock.mockResolvedValue(reply(200, []));
		await expect(api(method, 'rooms')).resolves.toEqual([]);
		expect(fetchMock).toHaveBeenCalledWith('/api/v1/rooms', { method, credentials: 'same-origin', headers: {}, body: undefined });
	});

	it('returns undefined for 204', async () => {
		fetchMock.mockResolvedValue(reply(204));
		await expect(api('DELETE', 'rooms/1')).resolves.toBeUndefined();
	});

	it("throws the server's error message with the status", async () => {
		document.cookie = 'theme=latte; rerack_csrf=csrf-token; other=ok';
		fetchMock.mockResolvedValue(reply(422, { error: 'invalid: corners must be exactly 4 points' }));
		const err = await api('PUT', 'rooms/1', {}).catch((e) => e);
		assert(err instanceof ApiError);
		expect(err.status).toBe(422);
		expect(err.message).toBe('invalid: corners must be exactly 4 points');
		expect(takeExpired()).toBe(false);
	});

	it('carries structured delete blockers through a conflict', async () => {
		const details = {
			error: 'conflict: it still has contents',
			blockers: [{ id: 2, kind: 'floor', name: 'Upper' }],
			delete_blockers: [{ kind: 'rack', count: 1 }]
		};
		fetchMock.mockResolvedValue(reply(409, details));
		await expect(api('DELETE', 'buildings/1')).rejects.toMatchObject({ status: 409, message: details.error, details });
	});

	it('falls back to the status line when the error body is not JSON', async () => {
		fetchMock.mockResolvedValue(new Response('boom', { status: 502, statusText: 'Bad Gateway' }));
		await expect(api('GET', 'rooms')).rejects.toThrow('502 Bad Gateway');
	});

	it('falls back to the status line when the error body has no message', async () => {
		fetchMock.mockResolvedValue(reply(500, {}, 'Internal Server Error'));
		await expect(api('GET', 'rooms')).rejects.toThrow('500 Internal Server Error');
	});
});

describe('login flow', () => {
	it('requests a link for the email', async () => {
		fetchMock.mockResolvedValue(reply(200, { status: 'sent' }));
		await requestLink('a@example.com');
		expect(fetchMock.mock.calls[0][0]).toBe('/api/v1/auth/request-link');
		expect(fetchMock.mock.calls[0][1]).toEqual({ method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' }, body: '{"email":"a@example.com"}' });
	});

	it('exchanges the login token and leaves session credentials to the browser', async () => {
		fetchMock.mockResolvedValue(reply(200, { expires_at: 'later' }));
		await expect(login('login-tok')).resolves.toBeUndefined();
		expect(fetchMock.mock.calls[0][0]).toBe('/api/v1/auth/verify');
		expect(fetchMock.mock.calls[0][1]).toMatchObject({ method: 'POST', body: '{"token":"login-tok"}' });
		expect(store.has(KEY)).toBe(false);
	});

	it('does not mark a refused login token as an expired session', async () => {
		document.cookie = 'rerack_csrf=old';
		fetchMock.mockResolvedValue(reply(401, { error: 'invalid or expired token' }));
		await expect(login('bad')).rejects.toThrow('invalid or expired token');
		expect(takeExpired()).toBe(false);
		expect(store.has(KEY)).toBe(false);
	});
});

describe('logout', () => {
	it('asks the server to end the cookie session with CSRF protection', async () => {
		document.cookie = 'rerack_csrf=csrf-token';
		fetchMock.mockResolvedValue(reply(204));
		await expect(logout()).resolves.toBeUndefined();
		expect(fetchMock).toHaveBeenCalledWith('/api/v1/auth/logout', {
			method: 'POST',
			credentials: 'same-origin',
			headers: { 'X-CSRF-Token': 'csrf-token' },
			body: undefined
		});
		fetchMock.mockRejectedValue(new TypeError('offline'));
		await expect(logout()).rejects.toThrow('offline');
	});
});

describe('back after login', () => {
	it('notes an expired session once, only when a session was sent', async () => {
		fetchMock.mockResolvedValue(reply(401, { error: 'unauthorized' }));
		await api('GET', 'me').catch(() => {});
		expect(takeExpired()).toBe(false); // logged out already: nothing expired
		document.cookie = 'theme=latte; rerack_csrf=csrf-token; other=ok';
		await api('GET', 'me').catch(() => {});
		expect(tab.has('rerack.expired')).toBe(true); // this tab only
		expect(takeExpired()).toBe(true);
		expect(takeExpired()).toBe(false);
	});

	it('returns to the remembered page of this app, once, else home', () => {
		rememberNext('/rack/?id=4');
		expect(localStorage.getItem('rerack.next')).toMatch(/^\d+:\/rack\/\?id=4$/); // a stored key: renaming it loses a pending return
		expect(EMAIL_KEY).toBe('rerack.email');
		expect(nextDestination()).toBe('/rack/?id=4');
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

it('shares the return path across tabs for exactly 15 minutes', () => {
	const now = vi.spyOn(Date, 'now').mockReturnValue(1000);
	try {
		rememberNext('/about/#v0.9.9b');
		tab.clear();
		now.mockReturnValue(900999);
		expect(nextDestination()).toBe('/about/#v0.9.9b');
		now.mockReturnValue(901000);
		expect(takeNext()).toBe('/');
		expect(store.has('rerack.next')).toBe(false);
	} finally {
		now.mockRestore();
	}
});
