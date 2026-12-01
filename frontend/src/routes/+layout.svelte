<script lang="ts">
	// The app shell (DESIGN §13): a collapsible left sidebar on every page but the login
	// one. Collapsed, it keeps each link as its icon alone. Whether it is collapsed is
	// remembered in this browser. Its building links reload on every navigation.
	import type { Snippet } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { clearToken, getToken } from '#lib/api';
	import { loadBuildings, sidebar } from '#lib/buildings.svelte';
	import { ICONS, type IconName } from '#lib/icons';
	import { current, navGroups } from '#lib/nav';

	let { children }: { children: Snippet } = $props();
	const KEY = 'rerack.sidebar';
	let open = $state(localStorage.getItem(KEY) !== 'collapsed');
	const nav = $derived(navGroups(sidebar.buildings));
	const here = $derived(current(page.url, nav));

	$effect(() => {
		// A failure (401 included) is the page's to report: the sidebar keeps what it had.
		if (page.url.pathname !== '/login/' && getToken()) loadBuildings().catch(() => {});
	});

	const toggle = () => {
		open = !open;
		localStorage.setItem(KEY, open ? 'open' : 'collapsed');
	};
	const logout = () => {
		clearToken();
		goto('/login/');
	};
</script>

{#snippet icon(name: IconName)}
	<svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d={ICONS[name]} /></svg>
{/snippet}

{#if page.url.pathname === '/login/'}
	{@render children()}
{:else}
	<div class="shell">
		<aside class:collapsed={!open}>
			<button type="button" class="toggle" aria-expanded={open} aria-controls="sidebar" aria-label={open ? 'Collapse menu' : 'Expand menu'} title={open ? 'Collapse menu' : 'Expand menu'} onclick={toggle}>
				{open ? '«' : '»'}
			</button>
			<nav id="sidebar" aria-label="Main">
				{#each nav as g (g.title)}
					<h2 class:sr-only={!open}>{g.title}</h2>
					<ul>
						{#each g.items as item (item.href)}
							<li>
								<a href={item.href} title={open ? undefined : item.label} aria-current={here === item.href ? 'page' : undefined}>
									{@render icon(item.icon)}<span class:sr-only={!open}>{item.label}</span>
								</a>
							</li>
						{/each}
					</ul>
				{/each}
				<button type="button" class="logout" title={open ? undefined : 'Log out'} onclick={logout}>
					{@render icon('logout')}<span class:sr-only={!open}>Log out</span>
				</button>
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
		padding: 0.5em 0.4em;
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
	a,
	.logout {
		display: inline-flex;
		align-items: center;
		gap: 0.4em;
	}
	svg {
		flex: none;
	}
	a[aria-current='page'] {
		font-weight: bold;
	}
	.collapsed a[aria-current='page'] {
		outline: 2px solid currentColor;
		outline-offset: 1px;
	}
	.collapsed ul {
		margin-bottom: 0.6em;
	}
	.logout {
		margin-top: 1.5em;
	}
	.sr-only {
		position: absolute;
		width: 1px;
		height: 1px;
		overflow: hidden;
		clip-path: inset(50%);
		white-space: nowrap;
	}
</style>
