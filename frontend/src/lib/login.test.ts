import { describe, expect, it } from 'vitest';
import { ApiError } from './api';
import { explain, invalidText } from './login';

describe('explain', () => {
	it('says the server could not be reached for anything but its own refusal', () => {
		expect(explain(new TypeError('Failed to fetch'))).toBe('Re::Rack could not be reached. Check your connection, then try again.');
	});
	it('explains a token that did not work', () => {
		expect(explain(new ApiError(401, 'unauthorized: invalid or expired token'))).toBe(
			'That token did not work: it may be mistyped, already used, older than 15 minutes, or replaced by a newer one. Ask for a new one.'
		);
	});
	it('names a deactivated account', () => {
		expect(explain(new ApiError(401, 'unauthorized: account deactivated'))).toBe('This account is deactivated. Ask a Re::Rack admin to reactivate it.');
		// only a 401 is about the token or the account
		expect(explain(new ApiError(403, 'forbidden: account deactivated'))).toBe('Account deactivated');
	});
	it('says how long to wait for another link', () => {
		const msg = (s: string) => new ApiError(429, `too many requests: a login link was just sent to this address: wait ${s} before asking for another`);
		expect(explain(msg('42 s'))).toBe('A link was just sent. Wait 42 seconds before asking for another.');
		expect(explain(msg('1 s'))).toBe('A link was just sent. Wait 1 second before asking for another.');
		expect(explain(new ApiError(429, '429 Too Many Requests'))).toBe('A link was just sent. Wait a minute before asking for another.');
		// the wait is read from a 429 only
		expect(explain(new ApiError(400, 'invalid: wait 5 s'))).toBe('Wait 5 s');
	});
	it('drops the kind prefix, once, from the start, and capitalizes the rest', () => {
		expect(explain(new ApiError(400, 'invalid: email is required'))).toBe('Email is required');
		expect(explain(new ApiError(400, 'too many requests: slow down: please'))).toBe('Slow down: please');
		expect(explain(new ApiError(400, 'Email x: y'))).toBe('Email x: y');
		expect(explain(new ApiError(400, 'bad:thing'))).toBe('Bad:thing');
		expect(explain(new ApiError(400, 'no prefix'))).toBe('No prefix');
	});
});

describe('invalidText', () => {
	it('says what each field needs', () => {
		expect(invalidText('email')).toBe('Enter a full email address, like name@example.com.');
		expect(invalidText('token')).toBe('Paste the login token from your link.');
	});
});
