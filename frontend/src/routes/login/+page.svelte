<script lang="ts">
	import { goto } from '$app/navigation';
	import { login, requestLink } from '#lib/api';

	let email = $state('');
	let token = $state('');
	let message = $state('');

	async function request(e: SubmitEvent) {
		e.preventDefault();
		try {
			await requestLink(email);
			message = 'Login token sent. No mail server yet: find it in `docker compose logs app`.';
		} catch (err) {
			message = String(err);
		}
	}

	async function verify(e: SubmitEvent) {
		e.preventDefault();
		try {
			await login(token.trim());
			await goto('/');
		} catch (err) {
			message = String(err);
		}
	}
</script>

<svelte:head><title>Log in - Re::Rack</title></svelte:head>

<main>
	<h1>Log in</h1>
	<form onsubmit={request}>
		<label>Email <input type="email" required bind:value={email} /></label>
		<button>Send login token</button>
	</form>
	<form onsubmit={verify}>
		<label>Login token <input required bind:value={token} /></label>
		<button>Log in</button>
	</form>
	{#if message}<p role="status">{message}</p>{/if}
</main>
