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
	import '../app.css';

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
			<div class="inner">
			<div class="top">
				{#if open}<div class="brand"><span class="logo" aria-hidden="true">R</span>Re::Rack</div>{/if}
				<button type="button" class="toggle" aria-expanded={open} aria-controls="sidebar" aria-label={open ? 'Collapse menu' : 'Expand menu'} title={open ? 'Collapse menu' : 'Expand menu'} onclick={toggle}>
					{open ? '«' : '»'}
				</button>
			</div>
			<nav id="sidebar" aria-label="Main">
				{#each nav as g (g.title)}
					<h2 class:sr-only={!open}>{g.title}</h2>
					<ul>
						{#each g.items as item (item.href)}
							<li>
								<a href={item.href} title={open ? undefined : item.label} aria-current={here === item.href ? 'page' : undefined}>
									{@render icon(item.icon)}<span class="label" class:sr-only={!open}>{item.label}</span>
								</a>
							</li>
						{/each}
					</ul>
				{/each}
				<button type="button" class="logout" title={open ? undefined : 'Log out'} onclick={logout}>
					{@render icon('logout')}<span class:sr-only={!open}>Log out</span>
				</button>
			</nav>
			</div>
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
		flex: none;
		align-self: stretch;
		width: 15rem;
		border-right: 1px solid var(--border);
		background: var(--surface);
	}
	/* The panel spans the page's height, its contents stay in view while it scrolls. */
	.inner {
		position: sticky;
		top: 0;
		display: flex;
		flex-direction: column;
		height: 100vh;
		overflow-y: auto;
		padding: var(--space-4) var(--space-3);
	}
	/* Collapsed: an icon rail, each link its icon alone (DESIGN §13). */
	aside.collapsed {
		width: auto;
	}
	.collapsed .inner {
		padding: var(--space-4) var(--space-2);
	}
	.top {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-2);
		padding: 0 var(--space-2) var(--space-3);
	}
	.collapsed .top {
		justify-content: center;
		padding: 0 0 var(--space-3);
	}
	.brand {
		display: flex;
		align-items: center;
		gap: var(--space-2);
		font-weight: 700;
		font-size: 1.05rem;
		letter-spacing: -0.01em;
	}
	.logo {
		display: grid;
		place-items: center;
		width: 1.75rem;
		height: 1.75rem;
		border-radius: 8px;
		background: var(--accent);
		color: var(--on-accent);
		font-size: 0.9rem;
	}
	.toggle {
		padding: 0.25rem 0.5rem;
		font-size: 0.8em;
		color: var(--muted);
		box-shadow: none;
	}
	nav {
		display: flex;
		flex-direction: column;
		flex: 1;
	}
	h2 {
		margin: var(--space-4) 0 var(--space-1);
		padding: 0 var(--space-3);
		font-size: 0.7rem;
		font-weight: 650;
		text-transform: uppercase;
		letter-spacing: 0.08em;
		color: var(--muted);
	}
	ul {
		margin: 0;
		padding: 0;
		list-style: none;
	}
	.collapsed ul {
		margin-bottom: var(--space-3);
	}
	a,
	.logout {
		display: flex;
		align-items: center;
		gap: var(--space-3);
		width: 100%;
		padding: 0.45rem var(--space-3);
		border-radius: var(--radius-sm);
		color: var(--text);
		font-weight: 500;
		text-decoration: none;
	}
	.collapsed a,
	.collapsed .logout {
		justify-content: center;
		padding: 0.45rem;
	}
	a:hover {
		background: var(--surface-2);
	}
	a[aria-current='page'] {
		background: var(--accent-soft);
		color: var(--accent-text);
		font-weight: 600;
	}
	/* Building names are data: a long one is cut, its full text stays in the link. */
	.label {
		min-width: 0;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}
	svg {
		flex: none;
		opacity: 0.85;
	}
	.logout {
		margin-top: auto;
		border: none;
		background: none;
		box-shadow: none;
		color: var(--muted);
	}
	.content {
		flex: 1;
		min-width: 0;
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
