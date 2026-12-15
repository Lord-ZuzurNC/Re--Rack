import { expect, it } from 'vitest';
import { ApiError } from './api';
import { askLabel, explain, invalidText, noun, placeName, retryDelay, tokenFrom } from './login';

it('gives actionable text without leaking server faults', () => {
	expect(explain(new ApiError(500, 'private detail'))).toMatch(/^The server ran into a problem/);
	expect(explain(new TypeError('Failed to fetch'))).toMatch(/^Can't reach/);
	expect(explain(new ApiError(400, 'invalid: email is required'))).toBe('Email is required.');
	expect(explain(new ApiError(401, 'unauthorized: invalid or expired token'))).toMatch(/^That token did not work/);
	expect(explain(new ApiError(401, 'unauthorized: account deactivated'))).toMatch(/^This account is deactivated/);
	expect(explain(new ApiError(401, 'unauthorized: account deactivated'), true)).toMatch(/^This account is deactivated/);
	expect(explain(new ApiError(401, 'unauthorized: invalid or expired token'), true)).toBe('This link was already used, is older than 15 minutes, or was replaced by a newer one.');
	expect(explain(new ApiError(500, 'x'), true)).toMatch(/^The server ran into a problem/);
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

it('names one thing per mode with one verb', () => {
	expect(noun('mail')).toBe('link');
	expect(noun(undefined)).toBe('link');
	expect(noun('log')).toBe('token');
	expect(askLabel(undefined)).toBe('Continue');
	expect(askLabel('mail')).toBe('Get a login link');
	expect(askLabel('log')).toBe('Get a login token');
	expect(askLabel('mail', true)).toBe('Get a new link');
	expect(askLabel('log', true)).toBe('Get a new token');
	expect(askLabel(undefined, true)).toBe('Get a new link');
});

it('takes the token out of a pasted link or line', () => {
	const raw = 'ab'.repeat(32);
	expect(tokenFrom(`  https://rerack.example/login/?token=${raw}  `)).toBe(raw);
	expect(tokenFrom(`Paste this login token:\n${raw.toUpperCase()}\n`)).toBe(raw);
	expect(tokenFrom(` ${raw} `)).toBe(raw);
	expect(tokenFrom(` x${raw} `)).toBe(`x${raw}`);
	expect(tokenFrom(` ${raw}0 `)).toBe(`${raw}0`);
	expect(tokenFrom('  typo  ')).toBe('typo');
});

it('names destinations the sidebar has no link for', () => {
	expect(placeName('/object/')).toBe('this item');
	expect(placeName('/rack/')).toBe('this rack');
	expect(placeName('/building/')).toBe('this building');
	expect(placeName('/about/')).toBe('About Re::Rack');
	expect(placeName('/nowhere/')).toBe('the page you asked for');
});
