<script lang="ts">
	import { onMount, tick } from 'svelte';
	import { goto } from '$app/navigation';
	import { api, ApiError, EMAIL_KEY, login, nextDestination, rememberNext, requestLink, takeExpired, takeNext } from '#lib/api';
	import { askLabel, explain, invalidText, noun, placeName, retryDelay, tokenFrom, type Mode } from '#lib/login';
	import { linkFailure, linkPrompt, type LoginStep } from '#lib/login-switch';
	import { plural } from '#lib/text';
	import { BOTTOM, current, navGroups } from '#lib/nav';
	import Load from '#lib/Load.svelte';
	import { loadTask } from '#lib/load.svelte';
	import Logo from '#lib/Logo.svelte';

	// The token step survives a reload in this tab, so a token in hand can still be pasted.
	const STEP_KEY = 'rerack.login-step';
	const resumeToken = sessionStorage.getItem(STEP_KEY) === 'token';
	const savedEmail = localStorage.getItem(EMAIL_KEY) ?? '';
	let email = $state(savedEmail);
	let remembered = $state(Boolean(savedEmail));
	let token = $state('');
	let step = $state<LoginStep>('email');
	// A link opened while already signed in waits for a yes: someone else's link would swap sessions.
	let linkToken = '';
	let signedInAs = $state('');
	// A refused switch keeps the session it came from: offer to stay in it.
	let switchFailed = $state(false);
	let switchAction = $state<HTMLButtonElement>();
	let busy = $state(false);
	let error = $state('');
	let notice = $state('');
	let mode = $state<Mode>();
	let logOnly = $derived(mode === 'log');
	let emailInput = $state<HTMLInputElement>();
	let tokenInput = $state<HTMLInputElement>();
	let retryAction = $state<HTMLButtonElement>();
	let nextPath: string | null = null;
	let destination = $state('/');
	const destinations = [...navGroups([]), ...BOTTOM];
	const destinationName = $derived.by(() => {
		const url = new URL(destination, location.origin);
		const match = current(url, destinations);
		const label = destinations.flatMap((group) => group.items).find((item) => item.href === match)?.label;
		return (match.split('?')[0] === url.pathname && label) || placeName(url.pathname);
	});
	let time = $state(Date.now());
	let waits = $state<Record<string, number>>({});
	const address = $derived(email.trim());
	const normalizedEmail = $derived(address.toLowerCase());
	const seconds = $derived(Math.max(0, Math.ceil(((waits[normalizedEmail] ?? 0) - time) / 1000)));
	const waitText = $derived(`Wait ${plural(seconds, 'second')} before asking for another ${noun(mode)}.`);

	const edited = () => { error = notice = ''; };
	const showExpiry = () => {
		if (takeExpired()) notice = 'Your session expired. Log in again to continue where you were.';
	};
	const delivery = loadTask(
		() => api<{ mail: boolean }>('GET', 'auth/mail-mode'),
		({ mail }) => { mode = mail ? 'mail' : 'log'; },
		() => {}
	);
	$effect(() => {
		if (!seconds && notice.startsWith('Wait ')) notice = '';
	});
	$effect(() => {
		if (step === 'token') sessionStorage.setItem(STEP_KEY, step);
		else if (step === 'email') sessionStorage.removeItem(STEP_KEY);
	});
	onMount(() => {
		showExpiry();
		const params = new URLSearchParams(location.search);
		nextPath = params.get('next');
		if (nextPath !== null) rememberNext(nextPath);
		destination = nextDestination(nextPath);
		if (params.has('logged-out')) notice = 'You are logged out.';
		const fromLink = params.get('token');
		let mounted = true;
		async function checkSession() {
			if (document.hidden || busy || step === 'switch') return;
			try {
				await api('GET', 'me');
				if (!mounted || busy) return;
				// Signed in from another tab: this tab's pending token step is over too.
				sessionStorage.removeItem(STEP_KEY);
				await goto(takeNext(nextPath), { replace: true });
			} catch {
				if (mounted) showExpiry();
			}
		}
		void delivery.run();
		if (fromLink) {
			history.replaceState(history.state, '', '/login/');
			step = 'checking-link';
			void openLink(fromLink);
		} else {
			if (resumeToken) void haveToken();
			else emailInput?.focus();
			void checkSession();
		}
		document.addEventListener('visibilitychange', checkSession);
		const timer = window.setInterval(() => { time = Date.now(); }, 1000);
		return () => {
			mounted = false;
			document.removeEventListener('visibilitychange', checkSession);
			window.clearInterval(timer);
		};
	});

	async function openLink(fromLink: string) {
		const me = await api<{ display_name?: string; email: string }>('GET', 'me').catch(() => null);
		const prompt = linkPrompt(me);
		if (prompt.step === 'checking-link') return void signIn(fromLink);
		linkToken = fromLink;
		signedInAs = prompt.signedInAs;
		step = prompt.step;
		await tick();
		switchAction?.focus();
	}

	async function stay() {
		linkToken = '';
		await goto(takeNext(nextPath), { replace: true });
	}

	function wait(key: string, duration: number) {
		time = Date.now();
		waits[key] = time + duration * 1000;
	}

	async function send(e?: SubmitEvent) {
		e?.preventDefault();
		if (busy) return;
		// The wait keeps the button reachable (aria-disabled): pressing it says why nothing is sent.
		if (seconds) {
			notice = waitText;
			return;
		}
		const requesting = step === 'email';
		if (requesting && !emailInput?.validity.valid) {
			error = invalidText('email', logOnly);
			emailInput?.focus();
			return;
		}
		const key = normalizedEmail;
		busy = true;
		edited();
		try {
			mode = (await requestLink(address)).delivery === 'log' ? 'log' : 'mail';
			wait(key, 60);
			localStorage.setItem(EMAIL_KEY, address);
			remembered = true;
			token = '';
			step = 'token';
			if (!requesting) notice = logOnly ? 'A new login token is in the server log.' :
				`A new link was sent to ${address}, if it has an account.`;
			await tick();
			tokenInput?.focus();
		} catch (err) {
			const delay = retryDelay(err);
			if (delay) wait(key, delay);
			else error = explain(err);
		} finally {
			busy = false;
		}
	}

	async function signIn(fromLink?: string) {
		busy = true;
		edited();
		try {
			await login(fromLink ?? tokenFrom(token));
			sessionStorage.removeItem(STEP_KEY);
			const next = takeNext(nextPath);
			if (document.startViewTransition) await document.startViewTransition(() => goto(next)).updateCallbackDone;
			else await goto(next);
		} catch (err) {
			if (fromLink) {
				// A link opened twice, the first time already logged in: carry on where it led.
				// A refused switch says why instead: the visitor asked for the other account.
				const signedIn = step !== 'switch' && await api('GET', 'me').then(() => true, () => false);
				const recovery = linkFailure(step, signedIn);
				if (recovery === 'continue') {
					await goto(takeNext(nextPath), { replace: true });
					return;
				}
				error = explain(err, true);
				token = '';
				switchFailed = recovery === 'stay';
				step = 'failed-link';
				await tick();
				retryAction?.focus();
			} else {
				error = explain(err);
				if (err instanceof ApiError && err.status === 401) tokenInput?.focus();
			}
		} finally {
			busy = false;
		}
	}

	function verify(e: SubmitEvent) {
		e.preventDefault();
		if (busy) return;
		if (!token.trim()) {
			error = invalidText('token', logOnly);
			tokenInput?.focus();
			return;
		}
		void signIn();
	}

	async function haveToken() {
		step = 'token';
		edited();
		await tick();
		tokenInput?.focus();
	}

	async function otherAddress(clear = false) {
		if (clear) {
			localStorage.removeItem(EMAIL_KEY);
			remembered = false;
			email = '';
		}
		step = 'email';
		token = '';
		edited();
		await tick();
		// Selected, the address is replaced by typing over it.
		emailInput?.focus();
		emailInput?.select();
	}
</script>

<svelte:head><title>Log in - Re::Rack</title></svelte:head>

{#snippet waiting()}
	{#if seconds > 0}<p id="login-wait" class="hint" role="timer">{waitText}</p>{/if}
{/snippet}

<main class="login">
	<div class="card">
		<div class="brand">
			<span class="logo"><Logo size={72} /></span>
			<span class="mono wordmark">Re<span class="sep">::</span>Rack</span>
			<span class="tagline">Plan. Reserve. Deploy.</span>
		</div>
		<p role="status">{notice}</p>
		{#if step === 'email'}
			<h1>Log in with your work email</h1>
			{#if destination !== '/' || logOnly}
				<p class="hint">
					{#if destination !== '/'}Log in to open {destinationName}: you'll come back to it.{/if}
					{#if logOnly}Mail isn't configured: your login token goes to the server log.{/if}
				</p>
			{/if}
			<form novalidate onsubmit={send}>
				<label>Email
					<input id="email" type="email" name="email" autocomplete="email" required readonly={busy} aria-invalid={error ? 'true' : undefined} aria-describedby="login-error" bind:this={emailInput} bind:value={email} oninput={edited} />
				</label>
				<p id="login-error" role="alert">{error}</p>
				<button class="primary" aria-disabled={busy || seconds > 0} aria-describedby={seconds > 0 ? 'login-wait' : undefined}>{busy ? 'Sending…' : askLabel(mode)}</button>
				{@render waiting()}
				<Load task={delivery} label="How login links arrive" />
			</form>
			<div class="recovery">
				<button type="button" class="link" disabled={busy} onclick={haveToken}>I have a login token</button>
				{#if remembered}<button type="button" class="link" disabled={busy} onclick={() => otherAddress(true)}>Not you? Clear</button>{/if}
			</div>
			<p class="hint">{#if mode}{logOnly ? 'Each login uses a token that works once.' : 'No password: each login uses a link that works once.'}{' '}{/if}No account yet? Ask a Re::Rack admin.</p>
		{:else if step === 'checking-link'}
			<h1>Logging in with your link</h1>
		{:else if step === 'switch'}
			<h1>Switch to the account in this link?</h1>
			<p class="hint">You are signed in as <strong>{signedInAs}</strong>. Stay signed in to keep this session; the link stays unused.</p>
			<div class="choices">
				<button type="button" class="primary" bind:this={switchAction} aria-disabled={busy} onclick={() => { if (!busy) void signIn(linkToken); }}>{busy ? 'Working…' : 'Switch account'}</button>
				<button type="button" disabled={busy} onclick={stay}>Stay signed in</button>
			</div>
		{:else if step === 'failed-link'}
			<h1>This link did not work</h1>
			<p role="alert">{error}</p>
			{#if switchFailed}
				<button type="button" class="primary" bind:this={retryAction} disabled={busy} onclick={stay}>Stay signed in as {signedInAs}</button>
			{:else if remembered}
				<button type="button" class="primary" bind:this={retryAction} aria-disabled={busy || seconds > 0} aria-describedby={seconds > 0 ? 'login-wait' : undefined} onclick={() => send()}>{busy ? 'Sending…' : askLabel(mode, true)}</button>
				{@render waiting()}
				<button type="button" class="link" disabled={busy} onclick={() => otherAddress()}>Change address</button>
			{:else}
				<button type="button" class="primary" bind:this={retryAction} onclick={() => otherAddress()}>Enter your email again</button>
			{/if}
		{:else}
			<h1>{logOnly ? 'Get your login token' : 'Check your email'}</h1>
			<p id="token-hint" class="hint">
				{#if address}
					If <strong class="mono address">{#each address.split(/(?<=[@.])/) as part, i (i)}{part}<wbr />{/each}</strong>
					has an account,
					{#if logOnly}
						its login token is in the server log: <code>docker compose logs re-rack</code> on the server, or ask a Re::Rack admin.
					{:else}
						a login link is on its way. Open it on this device, or paste the link or the token it holds below.
					{/if}
				{:else}
					Paste the login token {logOnly ? 'from the server log' : 'from your login mail, or its whole link'}.
				{/if}
				It works once, for 15 minutes.
			</p>
			<form novalidate onsubmit={verify}>
				<label>Login token
					<input bind:this={tokenInput} class="mono" name="token" autocomplete="one-time-code" spellcheck="false" autocapitalize="off" required aria-invalid={error ? 'true' : undefined} aria-describedby="token-hint login-error" bind:value={token} oninput={edited} />
				</label>
				<p id="login-error" role="alert">{error}</p>
				<button class="primary" aria-disabled={busy}>{busy ? 'Working…' : 'Log in'}</button>
			</form>
			{#if !logOnly && address}<p class="hint">Check your spam folder if the link hasn't arrived.</p>{/if}
			<div class="recovery">
				{#if address}
					<button type="button" class="link" disabled={busy} aria-disabled={seconds > 0} aria-describedby={seconds > 0 ? 'login-wait' : undefined} onclick={() => send()}>{askLabel(mode, true)}</button>
					{@render waiting()}
					<button type="button" class="link" disabled={busy} onclick={() => otherAddress()}>Change address</button>
				{:else}
					<button type="button" class="link" disabled={busy} onclick={() => otherAddress()}>Enter your email</button>
				{/if}
			</div>
		{/if}
		<p role="status" class="sr-only">{#if seconds > 0 && step !== 'checking-link'}Please wait before asking for another {noun(mode)}.{/if}</p>
	</div>
</main>

<style>
	.login {
		display: grid;
		place-items: start center;
		min-height: 100vh;
		max-width: none;
		padding: var(--space-5);
		padding-top: max(var(--space-5), 15vh); /* a little above centre, steady as the steps change height */
	}
	.card {
		width: min(100%, 26rem);
		padding: var(--space-6);
		box-shadow: var(--shadow);
	}
	/* On a phone the page is the card: no frame around the only thing on it. */
	@media (max-width: 30rem) {
		.login {
			padding-top: var(--space-6);
		}
		.card {
			padding: 0;
			border: 0;
			background: none;
			box-shadow: none;
		}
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
	form button {
		justify-content: center;
	}
	[role='status'],
	[role='alert'] {
		margin: 0;
		overflow-wrap: anywhere;
	}
	[role='status'] {
		margin: 0 0 var(--space-4);
	}
	/* A failed link's reason, then its way out, a breath apart. */
	.card > [role='alert'] {
		margin-bottom: var(--space-4);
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
		font-size: inherit;
		text-wrap: pretty;
	}
	h1 + .hint {
		margin: 0 0 var(--space-3);
	}
	/* A button that reads as a link: it changes this page, it opens no other. */
	button.link {
		box-shadow: none;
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
	/* The address on its own line, broken after an @ or a dot before mid-word. */
	.address {
		display: block;
		overflow-wrap: break-word;
	}
	.choices {
		display: flex;
		flex-direction: column;
		gap: var(--space-2);
	}
	.choices button {
		justify-content: center;
	}
	.recovery {
		display: flex;
		flex-direction: column;
		align-items: start;
		margin-top: var(--space-2);
	}
</style>
