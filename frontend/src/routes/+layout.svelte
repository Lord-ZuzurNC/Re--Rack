<script lang="ts">
	// The app shell (DESIGN §13): a collapsible left sidebar on every page but the login
	// one. Whether it is collapsed is remembered in this browser.
	import type { Snippet } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { clearToken } from '#lib/api';
	import { current, NAV } from '#lib/nav';

	let { children }: { children: Snippet } = $props();
	const KEY = 'rerack.sidebar';
	let open = $state(localStorage.getItem(KEY) !== 'collapsed');
	const here = $derived(current(page.url.pathname));

	const toggle = () => {
		open = !open;
		localStorage.setItem(KEY, open ? 'open' : 'collapsed');
	};
	const logout = () => {
		clearToken();
		goto('/login/');
	};
</script>

{#if page.url.pathname === '/login/'}
	{@render children()}
{:else}
	<div class="shell">
		<aside class:collapsed={!open}>
			<button type="button" class="toggle" aria-expanded={open} aria-controls="sidebar" onclick={toggle}>
				{open ? '« Hide menu' : '» Menu'}
			</button>
			<nav id="sidebar" aria-label="Main" hidden={!open}>
				{#each NAV as g (g.title)}
					<h2>{g.title}</h2>
					<ul>
						{#each g.items as item (item.href)}
							<li><a href={item.href} aria-current={here === item.href ? 'page' : undefined}>{item.label}</a></li>
						{/each}
					</ul>
				{/each}
				<button type="button" onclick={logout}>Log out</button>
			</nav>
		</aside>
		<div class="content">{@render children()}</div>
	</div>
{/if}

<style>
	.shell {
		display: flex;
		align-items: flex-start;
		min-height: 100vh;
	}
	aside {
		position: sticky;
		top: 0;
		flex: none;
		width: 13em;
		min-height: 100vh;
		padding: 0.5em 0.75em;
		box-sizing: border-box;
		border-right: 1px solid #ccc;
		background: #f6f6f6;
	}
	aside.collapsed {
		width: auto;
	}
	.content {
		flex: 1;
		min-width: 0;
		padding: 0 1em;
	}
	h2 {
		margin: 1em 0 0.25em;
		font-size: 0.85em;
		text-transform: uppercase;
		letter-spacing: 0.05em;
		color: #555;
	}
	ul {
		margin: 0;
		padding: 0;
		list-style: none;
	}
	li {
		margin: 0.2em 0;
	}
	a[aria-current='page'] {
		font-weight: bold;
	}
	nav > button {
		margin-top: 1.5em;
	}
</style>
