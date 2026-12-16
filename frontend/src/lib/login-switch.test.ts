import { expect, it } from 'vitest';
import { linkFailure, linkPrompt } from '#lib/login-switch';

it('asks for confirmation before replacing an active session', () => {
	const email = 'person@example.com';
	expect(linkPrompt({ email, display_name: 'Current user' })).toEqual({
		step: 'switch', signedInAs: 'Current user'
	});
	expect(linkPrompt({ email, display_name: '' })).toEqual({ step: 'switch', signedInAs: email });
});

it('checks the link immediately when there is no active session', () => {
	expect(linkPrompt(null)).toEqual({ step: 'checking-link' });
});

it('offers to stay in the current account when an explicit switch fails', () => {
	expect(linkFailure('switch', false)).toBe('stay');
	expect(linkFailure('switch', true)).toBe('stay');
});

it('continues when a link was already used to sign in, and offers a retry otherwise', () => {
	expect(linkFailure('checking-link', true)).toBe('continue');
	expect(linkFailure('checking-link', false)).toBe('retry');
});
