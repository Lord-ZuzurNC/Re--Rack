<script lang="ts">
	import { goto } from '$app/navigation';
	import { login, requestLink } from '#lib/api';
	import Logo from '#lib/Logo.svelte';

	let email = $state('');
	let token = $state('');
	let message = $state('');

	async function request(e: SubmitEvent) {
		e.preventDefault();
		try {
			await requestLink(email);
			message = 'Login token sent. No mail server yet: find it in `docker compose logs re-rack`.';
		} catch (err) {
			message = String(err);
		}
	}

	async function verify(e: SubmitEvent) {
		e.preventDefault();
		try {
			await login(token.trim());
			// The one animated navigation (app.css): a browser without view transitions just goes.
			if (document.startViewTransition) await document.startViewTransition(() => goto('/')).updateCallbackDone;
			else await goto('/');
		} catch (err) {
			message = String(err);
		}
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
		<h1>Log in</h1>
		<p class="hint">Get a one-time login token by mail, then paste it below.</p>
		<form onsubmit={request}>
			<label>Email <input type="email" required bind:value={email} /></label>
			<button>Send login token</button>
		</form>
		<form onsubmit={verify}>
			<label>Login token <input type="password" autocomplete="one-time-code" required bind:value={token} /></label>
			<button>Log in</button>
		</form>
		{#if message}<p role="status">{message}</p>{/if}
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
	button {
		justify-content: center;
	}
	[role='status'] {
		margin-bottom: 0;
		overflow-wrap: anywhere;
	}
</style>
