import { expect, it } from 'vitest';
import { ApiError } from './api';
import { explain, invalidText, retryDelay } from './login';

it('gives actionable text without leaking server faults', () => {
	expect(explain(new ApiError(500, 'private detail'))).toMatch(/^The server ran into a problem/);
	expect(explain(new TypeError('Failed to fetch'))).toMatch(/^Can't reach/);
	expect(explain(new ApiError(400, 'invalid: email is required'))).toBe('Email is required.');
	expect(explain(new ApiError(401, 'unauthorized: invalid or expired token'))).toMatch(/^That token did not work/);
	expect(explain(new ApiError(401, 'unauthorized: account deactivated'))).toMatch(/^This account is deactivated/);
	expect(explain(new ApiError(403, 'forbidden: account deactivated'))).toBe('Account deactivated.');
});

it('extracts the address cooldown only from rate-limit responses', () => {
	expect(retryDelay(new ApiError(429, 'wait 42 s before asking'))).toBe(42);
	expect(retryDelay(new ApiError(429, 'slow down'))).toBe(60);
	expect(retryDelay(new ApiError(400, 'wait 42 s before asking'))).toBe(0);
	expect(retryDelay(new TypeError('offline'))).toBe(0);
});

it('describes the correct field and token source', () => {
	expect(invalidText('email')).toBe('Enter a full email address, like name@example.com.');
	expect(invalidText('token')).toBe('Paste the login token from your link.');
	expect(invalidText('token', true)).toBe('Paste the login token from the server log.');
});
