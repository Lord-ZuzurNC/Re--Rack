<script lang="ts">
	// Logging in (SPEC §5): ask for a login link by email, then open it, or paste its token
	// here. The link lands on this page as /login/?token=…, used at once and taken out of
	// the address bar. Once in, back to the page that sent here, else home.
	import { onMount, tick } from 'svelte';
	import { goto } from '$app/navigation';
	import { api, login, rememberNext, requestLink, takeExpired, takeNext } from '#lib/api';
	import { explain, invalidText } from '#lib/login';
	import Logo from '#lib/Logo.svelte';

	const EMAIL_KEY = 'rerack.email';
	let email = $state(localStorage.getItem(EMAIL_KEY) ?? '');
	let token = $state('');
	let step = $state<'email' | 'token'>('email');
	let busy = $state(false);
	let sending = $state(false); // another link is being asked for, from the token step
	let invalid = $state<'' | 'email' | 'token'>(''); // the field the browser refused, said in words below
	let error = $state('');
	let notice = $state('');
	let logOnly = $state(false); // no mail server: the link is in the app log
	let viaLink = $state(false); // reached from a login link, not this page's email form
	let emailInput = $state<HTMLInputElement>();
	let tokenInput = $state<HTMLInputElement>();
	let nextPath: string | null = null;

	// What was said about the last try no longer holds once the field changes.
	const edited = () => (error = notice = invalid = '');
	const refused = (field: 'email' | 'token') => {
		invalid = field;
		error = invalidText(field);
	};

	const showExpiry = () => {
		if (takeExpired()) notice = 'Your session expired. Log in again to continue where you were.';
	};
	onMount(() => {
		showExpiry();
		const params = new URLSearchParams(location.search);
		nextPath = params.get('next');
		if (nextPath !== null) rememberNext(nextPath); // a mailed link opened in this tab can return here
		const fromLink = params.get('token');
		if (fromLink) {
			history.replaceState(history.state, '', '/login/'); // the token is used once: keep it out of history
			[step, token, viaLink] = ['token', fromLink, true];
			return void signIn();
		}
		emailInput?.focus();
		let current = true;
		api('GET', 'me').then(() => {
			if (current && !busy) void goto(takeNext(nextPath), { replace: true });
		}, () => {
			if (current) showExpiry();
		});
		return () => { current = false; };
	});

	async function request(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		if (!emailInput?.validity.valid) {
			refused('email');
			emailInput?.focus();
			return;
		}
		busy = true;
		error = '';
		try {
			logOnly = (await requestLink(email.trim())).delivery === 'log';
			localStorage.setItem(EMAIL_KEY, email.trim());
			step = 'token';
			await tick();
			tokenInput?.focus();
		} catch (err) {
			error = explain(err);
		} finally {
			busy = false;
		}
	}

	// Another link for the same address, without leaving this step (one a minute: the server says so).
	async function resend() {
		if (busy || sending) return;
		sending = true;
		edited();
		try {
			logOnly = (await requestLink(email.trim())).delivery === 'log';
			notice = logOnly ? 'A new login token is in the server log; the earlier one no longer works.' : `A new link was sent to ${email.trim()}, if it has an account. The earlier one no longer works.`;
		} catch (err) {
			error = explain(err);
		} finally {
			sending = false;
		}
	}

	async function signIn() {
		busy = true;
		error = '';
		try {
			await login(token.trim());
			const next = takeNext(nextPath);
			// The one animated navigation (app.css): a browser without view transitions just goes.
			if (document.startViewTransition) await document.startViewTransition(() => goto(next)).updateCallbackDone;
			else await goto(next);
		} catch (err) {
			error = explain(err);
			busy = false;
		}
	}

	const verify = (e: SubmitEvent) => {
		e.preventDefault();
		if (!busy && !sending) void signIn();
	};

	async function otherAddress() {
		[step, viaLink] = ['email', false];
		token = '';
		edited();
		await tick();
		document.getElementById('email')?.focus();
	}
</script>

<svelte:head><title>Log in - Re::Rack</title></svelte:head>

<main class="login">
	<div class="card">
		<div class="brand">
			<span class="logo"><Logo size={72} /></span>
			<span class="mono wordmark">Re<span class="sep">::</span>Rack</span>
			<span class="tagline">Plan. Reserve. Deploy.</span>
		</div>
		<!-- Both live regions are there from the start, so their first message is read out. -->
		<p role="status">{notice}</p>
		{#if step === 'email'}
			<h1>Log in with your work email</h1>
			<form novalidate onsubmit={request}>
				<label>Email <input id="email" type="email" name="email" autocomplete="email" required aria-invalid={invalid === 'email' ? 'true' : undefined} aria-describedby={invalid === 'email' ? 'email-error' : undefined} bind:this={emailInput} bind:value={email} oninput={edited} />{#if invalid === 'email'}<span id="email-error" class="field-error">{error}</span>{/if}</label>
				<button class="primary" aria-disabled={busy}>{busy ? 'Sending…' : 'Email me a login link'}</button>
			</form>
			<p class="hint">No password: each login uses a link that works once. No account yet? Ask a Re::Rack admin.</p>
		{:else}
			<h1>{viaLink ? 'Logging in with your link' : 'Check your email'}</h1>
			{#if viaLink}
				<p class="hint">The link carries a login token, shown below. If it did not work, <button type="button" class="link" onclick={otherAddress}>ask for a new link</button>.</p>
			{:else if logOnly}
				<p class="hint">This Re::Rack has no mail server yet, so nothing was mailed. Ask your Re::Rack admin for the login token: it is in the server log, after <q>paste this login token</q>.</p>
			{:else}
				<p class="hint">If <strong class="mono">{email}</strong> has an account, a login link is on its way. Open it on this device, or paste the token it holds below. It works once, for 15 minutes.</p>
			{/if}
			<form onsubmit={verify}>
				<label>Login token
					<input bind:this={tokenInput} class="mono" name="token" autocomplete="one-time-code" spellcheck="false" autocapitalize="off" required aria-invalid={invalid === 'token' ? 'true' : undefined} aria-describedby="login-error" bind:value={token} oninput={edited} oninvalid={() => refused('token')} />
				</label>
				<button class="primary" aria-disabled={busy || sending}>{busy ? 'Logging in…' : 'Log in'}</button>
			</form>
			{#if !viaLink}<p class="hint">Nothing after a minute? {#if !logOnly}Check your spam folder,{/if}{!logOnly ? ' ' : ''}<button type="button" class="link" aria-disabled={busy || sending} onclick={resend}>{sending ? 'Sending…' : logOnly ? 'Ask for a new token' : 'send a new link'}</button>, or <button type="button" class="link" onclick={otherAddress}>use another address</button>.</p>{/if}
		{/if}
		<p id="login-error" role="alert">{invalid === 'email' ? '' : error}</p>
	</div>
</main>

<style>
	.login {
		display: grid;
		place-items: center;
		min-height: 100vh;
		max-width: none;
		padding: var(--space-5);
	}
	.card {
		width: min(100%, 26rem);
		padding: var(--space-6);
		box-shadow: var(--shadow-lg);
	}
	/* The symbol, the wordmark (only its :: in the accent), the signature: centered. */
	.brand {
		display: flex;
		flex-direction: column;
		align-items: center;
		gap: var(--space-1);
		margin-bottom: var(--space-5);
		text-align: center;
	}
	.logo {
		display: flex;
		color: var(--accent);
	}
	/* The symbol that glides login → home (app.css); still, under reduced motion. */
	@media (prefers-reduced-motion: no-preference) {
		.logo {
			view-transition-name: rerack-logo;
		}
	}
	.wordmark {
		margin-top: var(--space-2); /* the symbol stands apart; wordmark and signature read as one */
		font-size: 2rem;
		line-height: 1.2;
	}
	.sep {
		color: var(--accent);
	}
	.tagline {
		color: var(--muted);
	}
	h1 {
		margin-bottom: var(--space-2);
	}
	form {
		flex-direction: column;
		align-items: stretch;
	}
	form + form {
		padding-top: var(--space-4);
		border-top: 1px solid var(--border);
	}
	form button {
		justify-content: center;
	}
	[role='status'],
	[role='alert'] {
		margin: var(--space-4) 0 0;
		overflow-wrap: anywhere;
	}
	[role='status'] {
		margin: 0 0 var(--space-4);
	}
	/* Waiting for their first message, the live regions take no room but stay rendered:
	   one that display:none hid would be new to a screen reader when it first speaks. */
	[role='status']:empty,
	[role='alert']:empty {
		position: absolute;
		width: 1px;
		height: 1px;
		margin: 0;
		padding: 0;
		border: 0;
		overflow: hidden;
		clip-path: inset(50%);
	}
	/* The refused field, its reason in words in the alert below. */
	input[aria-invalid='true'] {
		border-color: var(--danger);
	}
	.hint {
		margin: var(--space-3) 0 0;
		text-wrap: pretty;
	}
	/* A button that reads as a link: it changes this page, it opens no other. */
	button.link {
		display: inline;
		padding: 0;
		border: 0;
		background: none;
		color: var(--accent-text);
		font: inherit;
		text-decoration: underline;
		text-underline-offset: 0.2em;
		cursor: pointer;
	}
	button.link:disabled {
		color: var(--muted);
		cursor: default;
	}
	.hint strong {
		overflow-wrap: anywhere;
	}
</style>
