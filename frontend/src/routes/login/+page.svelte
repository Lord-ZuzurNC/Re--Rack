<script lang="ts">
	// Logging in (SPEC §5): ask for a login link by email, then open it, or paste its token
	// here. The link lands on this page as /login/?token=…, used at once and taken out of
	// the address bar. Once in, back to the page that sent here, else home.
	import { onMount, tick } from 'svelte';
	import { goto } from '$app/navigation';
	import { api, ApiError, login, rememberNext, requestLink, takeExpired, takeNext } from '#lib/api';
	import Logo from '#lib/Logo.svelte';

	const EMAIL_KEY = 'rerack.email';
	let email = $state(localStorage.getItem(EMAIL_KEY) ?? '');
	let token = $state('');
	let step = $state<'email' | 'token'>('email');
	let busy = $state(false);
	let error = $state('');
	let notice = $state('');
	let logOnly = $state(false); // no mail server: the link is in the app log
	let viaLink = $state(false); // reached from a login link, not this page's email form
	let tokenInput = $state<HTMLInputElement>();
	let nextPath: string | null = null;

	// The server's refusal, readable: its "kind: " prefix dropped, a bad token explained.
	function explain(err: unknown): string {
		if (!(err instanceof ApiError)) return 'Re::Rack could not be reached. Check your connection, then try again.';
		const text = err.message.replace(/^[a-z ]+: /, '');
		if (err.status === 401 && !text.includes('deactivated'))
			return 'That token did not work: it may be mistyped, already used, older than 15 minutes, or replaced by a newer one. Ask for a new one.';
		if (err.status === 401) return 'This account is deactivated. Ask a Re::Rack admin to reactivate it.';
		return text.charAt(0).toUpperCase() + text.slice(1);
	}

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
		let current = true;
		api('GET', 'me').then(() => {
			if (current && !busy) void goto(takeNext(nextPath), { replaceState: true });
		}, () => {
			if (current) showExpiry();
		});
		return () => { current = false; };
	});

	async function request(e: SubmitEvent) {
		e.preventDefault();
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
		signIn();
	};

	async function otherAddress() {
		[step, viaLink] = ['email', false];
		token = error = '';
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
		{#if notice}<p role="status">{notice}</p>{/if}
		{#if step === 'email'}
			<h1>Log in with your work email</h1>
			<form onsubmit={request}>
				<label>Email <input id="email" type="email" name="email" autocomplete="email" required bind:value={email} /></label>
				<button class="primary" disabled={busy}>{busy ? 'Sending…' : 'Email me a login link'}</button>
			</form>
			<p class="hint">No password: each login uses a link that works once. No account yet? Ask a Re::Rack admin.</p>
		{:else}
			<h1>{viaLink ? 'Logging in with your link' : 'Check your email'}</h1>
			{#if viaLink}
				<p class="hint">The link carries a login token, shown below. If it did not work, <button type="button" class="link" onclick={otherAddress}>ask for a new link</button>.</p>
			{:else if logOnly}
				<p class="hint">This Re::Rack has no mail server yet: the login token is in its log, on the line that reads <q>usable once</q>.</p>
			{:else}
				<p class="hint">If <strong class="mono">{email}</strong> has an account, a login link is on its way. Open it on this device, or paste the token it holds below. It works once, for 15 minutes.</p>
			{/if}
			<form onsubmit={verify}>
				<label>Login token
					<input bind:this={tokenInput} class="mono" name="token" autocomplete="one-time-code" spellcheck="false" autocapitalize="off" required bind:value={token} />
				</label>
				<button class="primary" disabled={busy}>{busy ? 'Logging in…' : 'Log in'}</button>
			</form>
			{#if !viaLink}<p class="hint">Nothing after a minute? Check your spam folder, or <button type="button" class="link" onclick={otherAddress}>use another address</button>.</p>{/if}
		{/if}
		{#if error}<p role="alert">{error}</p>{/if}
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
		gap: var(--space-2);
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
	.hint strong {
		overflow-wrap: anywhere;
	}
</style>
