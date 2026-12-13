import { describe, expect, it } from 'vitest';
import { ApiError } from './api';
import { errorText, named, plural } from './text';

describe('plural', () => {
	it.each([
		[0, 'rack', undefined, '0 racks'],
		[1, 'rack', undefined, '1 rack'],
		[2, 'rack', undefined, '2 racks'],
		[1, 'entry', 'entries', '1 entry'],
		[3, 'entry', 'entries', '3 entries']
	])('%j %j %j -> %j', (n, one, many, want) => expect(plural(n, one, many)).toBe(want));
});

describe('errorText', () => {
	it.each([
		[new ApiError(409, 'conflict: U3-U5 overlaps server web-1'), 'U3-U5 overlaps server web-1.'],
		[new ApiError(403, 'forbidden: only an admin may delete a building.'), 'Only an admin may delete a building.'],
		[new ApiError(429, 'too many requests: a login link was just sent'), 'A login link was just sent.'],
		[new ApiError(400, 'bad request: invalid id "x"'), 'Invalid id "x".'],
		[new ApiError(403, 'forbidden'), "Your role doesn't allow this."],
		[new ApiError(404, 'not found'), 'This no longer exists. Reload the page to see what is there now.'],
		[new ApiError(409, 'conflict'), 'This clashes with something that changed meanwhile. Reload the page and try again.'],
		[new ApiError(400, 'bad request'), 'The server could not read this request. Reload the page and try again.'],
		[new ApiError(429, 'too many requests'), 'Too many tries in a row. Wait a minute, then try again.'],
		[new ApiError(418, '418 I\'m a teapot'), 'The server refused this (418). Reload the page and try again.'],
		[new ApiError(422, 'unprocessable'), 'The server refused this (422). Reload the page and try again.'],
		[new ApiError(500, 'internal error'), 'The server ran into a problem. Try again; if it keeps happening, report it from the About page.'],
		[new ApiError(503, 'conflict: x'), 'The server ran into a problem. Try again; if it keeps happening, report it from the About page.'],
		[new ApiError(409, 'Already said!'), 'Already said!'],
		[new ApiError(409, 'Two words here'), 'Two words here.'],
		[new TypeError('Failed to fetch'), "Can't reach the Re::Rack server. Check your connection, then try again."],
		[new Error('  pick a rack  '), 'Pick a rack.'],
		[new ApiError(409, 'conflict: reader@example.com already exists'), 'reader@example.com already exists.'],
		[new ApiError(409, 'conflict: invite for reader@example.com expired'), 'Invite for reader@example.com expired.'],
		['plain text?', 'Plain text?'],
		// Only a leading kind goes; a colon later in the sentence stays.
		[new ApiError(409, 'U3 is taken: pick another'), 'U3 is taken: pick another.'],
		// Lowercase but more than bare words: the server's own sentence, not a bare status.
		[new ApiError(409, 'rack R1 is full'), 'Rack R1 is full.'],
		// A full stop inside still ends with one.
		[new Error('see U3.5 first'), 'See U3.5 first.']
	])('%o -> %j', (err, want) => expect(errorText(err)).toBe(want));
});

describe('named', () => {
	it.each([
		['rack', 'R12', 'rack R12'],
		['rack', 'Rack 1', 'Rack 1'],
		['Rack', 'rack 1', 'rack 1'],
		['Rack', 'R12', 'Rack R12'],
		['table', 'Table 1', 'Table 1'],
		['rack', 'Racket', 'rack Racket'],
		['rack', 'my rack 1', 'rack my rack 1'],
		['power-supply', 'PDU-A', 'power supply PDU-A'],
		['rack-space', 'Rack space 3', 'Rack space 3'],
		['rack-space', 'Rack-space 3', 'Rack-space 3'],
		['rack-space', 'Rack_space 3', 'rack space Rack_space 3'],
		['non-rack-equipment', 'Non rack-equipment 3', 'Non rack-equipment 3'],
		['non-rack-equipment', 'KVM', 'non rack equipment KVM']
	])('%j %j -> %j', (kind, name, want) => expect(named(kind, name)).toBe(want));
});
