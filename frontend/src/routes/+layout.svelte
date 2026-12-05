<script lang="ts">
	// The app shell (DESIGN §13): a collapsible left sidebar on every page but the login
	// one. Collapsed, it keeps each link as its icon alone. Whether it is collapsed is
	// remembered in this browser. Its building links reload on every navigation. Below the
	// Settings group: the theme picker, About, then Log out.
	import type { Snippet } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { clearToken, getToken } from '#lib/api';
	import { loadBuildings, sidebar } from '#lib/buildings.svelte';
	import Icon from '#lib/Icon.svelte';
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

	// The Catppuccin flavor (DESIGN §13), this browser's choice: app.html applies it before
	// first paint, picking one here applies it at once. The menu is a native popover (Escape
	// and a click outside close it), opened beside its button, growing upwards from its foot.
	const THEMES = [
		['latte', '🌻', 'Latte'],
		['frappe', '🪴', 'Frappé'],
		['macchiato', '🌺', 'Macchiato'],
		['mocha', '🌿', 'Mocha']
	] as const;
	let theme = $state(document.documentElement.dataset.theme ?? 'macchiato');
	const flavor = $derived(THEMES.find(([id]) => id === theme) ?? THEMES[2]);
	let themeButton = $state<HTMLElement>();
	let themeMenu = $state<HTMLElement>();
	const placeThemes = (e: ToggleEvent) => {
		if (e.newState !== 'open' || !themeButton || !themeMenu) return;
		const r = themeButton.getBoundingClientRect();
		themeMenu.style.left = `${r.right + 4}px`;
		themeMenu.style.bottom = `${innerHeight - r.bottom}px`;
	};
	const pickTheme = (t: string) => {
		theme = t;
		document.documentElement.dataset.theme = t;
		localStorage.setItem('rerack.theme', t);
		themeMenu?.hidePopover();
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
									<Icon name={item.icon} /><span class="label" class:sr-only={!open}>{item.label}</span>
								</a>
							</li>
						{/each}
					</ul>
				{/each}
				<button type="button" class="theme" bind:this={themeButton} popovertarget="themes" aria-label="Theme: {flavor[2]}, change" title={open ? undefined : `Theme: ${flavor[2]}`}>
					<span class="emoji" aria-hidden="true">{flavor[1]}</span><span class:sr-only={!open}>{flavor[2]}</span>
				</button>
				<div id="themes" popover="auto" class="themes" role="group" aria-label="Theme" bind:this={themeMenu} onbeforetoggle={placeThemes}>
					{#each THEMES as [id, emoji, name] (id)}
						<button type="button" aria-pressed={theme === id} onclick={() => pickTheme(id)}><span class="emoji" aria-hidden="true">{emoji}</span>{name}</button>
					{/each}
				</div>
				<a href="/about/" title={open ? undefined : 'About Re::Rack'} aria-current={page.url.pathname === '/about/' ? 'page' : undefined}>
					<Icon name="info" /><span class="label" class:sr-only={!open}>About Re::Rack</span>
				</a>
				<button type="button" class="logout" title={open ? undefined : 'Log out'} onclick={logout}>
					<Icon name="logout" /><span class:sr-only={!open}>Log out</span>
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
	.theme,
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
	.collapsed .theme,
	.collapsed .logout {
		justify-content: center;
		padding: 0.45rem;
	}
	a:hover,
	.theme:hover {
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
	.theme,
	.logout {
		border: none;
		background: none;
		box-shadow: none;
	}
	.logout {
		margin-top: auto;
		color: var(--muted);
	}
	/* A flavor's emoji stands where a link's icon does, at its width. */
	.emoji {
		flex: none;
		width: 18px;
		text-align: center;
		line-height: 1;
	}
	.themes {
		position: fixed;
		inset: auto;
		margin: 0;
		padding: var(--space-1);
		border: 1px solid var(--border);
		border-radius: var(--radius);
		background: var(--surface);
		box-shadow: var(--shadow-lg);
	}
	.themes:popover-open {
		display: flex;
		flex-direction: column;
	}
	.themes button {
		justify-content: flex-start;
		gap: var(--space-3);
		border: none;
		background: none;
		box-shadow: none;
		color: var(--text);
	}
	.themes button:hover {
		background: var(--surface-2);
	}
	.themes button[aria-pressed='true'] {
		background: var(--accent-soft);
		color: var(--accent-text);
		font-weight: 600;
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
