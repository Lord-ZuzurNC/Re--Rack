<script lang="ts">
	// The app shell (DESIGN §13): a collapsible left sidebar on every page but the login
	// one. Collapsed, it keeps each link as its icon alone. Whether it is collapsed is
	// remembered in this browser. Its building links reload on every navigation. Pinned to its
	// foot, with no gap below: Report, Settings, the theme picker, About, then the account
	// (its name and role) and Log out.
	import type { Snippet } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, clearToken, getToken } from '#lib/api';
	import { loadBuildings, sidebar } from '#lib/buildings.svelte';
	import Icon from '#lib/Icon.svelte';
	import Logo from '#lib/Logo.svelte';
	import { BOTTOM, current, navGroups } from '#lib/nav';
	import type { Account } from '#lib/settings';
	import '../app.css';

	let { children }: { children: Snippet } = $props();
	const KEY = 'rerack.sidebar';
	let open = $state(localStorage.getItem(KEY) !== 'collapsed');
	const nav = $derived(navGroups(sidebar.buildings));
	const here = $derived(current(page.url, [...nav, ...BOTTOM]));

	$effect(() => {
		// A failure (401 included) is the page's to report: the sidebar keeps what it had.
		if (page.url.pathname !== '/login/' && getToken()) loadBuildings().catch(() => {});
	});

	// The signed-in account, fetched once per login (GET me, as Settings does); the account
	// line stays empty until it answers, and keeps empty on a failure (the page reports it).
	let me = $state<Account>();
	$effect(() => {
		if (page.url.pathname !== '/login/' && getToken() && !me)
			api<Account>('GET', 'me').then((a) => (me = a), () => {});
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
		me = undefined;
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
				<div class="brand"><span class="logo"><Logo /></span><span class="mono" class:sr-only={!open}>Re<span class="sep">::</span>Rack</span></div>
				<button type="button" class="toggle" aria-expanded={open} aria-controls="sidebar" aria-label={open ? 'Collapse menu' : 'Expand menu'} title={open ? 'Collapse menu' : 'Expand menu'} onclick={toggle}>
					{open ? '«' : '»'}
				</button>
			</div>
			{#snippet groups(list: typeof nav)}
				{#each list as g (g.title)}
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
			{/snippet}
			<nav id="sidebar" aria-label="Main">
				{@render groups(nav)}
				<div class="foot">
				{@render groups(BOTTOM)}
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
				<h2 class:sr-only={!open}>Account</h2>
				<div class="account">
					<span class="who" class:sr-only={!open}>{#if me}<span class="label">{me.display_name || me.email}</span> <span class="role">{me.global_role}</span>{/if}</span>
					<button type="button" class="logout" title="Log out" onclick={logout}>
						<Icon name="logout" /><span class="sr-only">Log out</span>
					</button>
				</div>
				</div>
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
		/* The sidebar's current width, so main's own overlays (its error/status callout) can
		   centre over the content pane instead of the whole window. */
		--aside-w: 15rem;
	}
	.shell:has(aside.collapsed) {
		--aside-w: calc(18px + 2 * 7px + 2 * var(--space-2) + 1px);
	}
	aside {
		flex: none;
		align-self: stretch;
		width: 15rem;
		border-right: 1px solid var(--border);
		background: var(--surface);
		/* Open and close slide: the width moves, clipped (not a scroll box, so .inner stays
		   sticky); under reduced motion it snaps, as the login → home glide stills (app.css). */
		overflow: clip;
		transition: width 200ms cubic-bezier(0.65, 0, 0.35, 1);
	}
	@media (prefers-reduced-motion: reduce) {
		aside {
			transition: none;
		}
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
	/* Open, laid out at full width from the start: the slide uncovers it, nothing reflows. */
	aside:not(.collapsed) .inner {
		width: calc(15rem - 1px); /* the aside's, its border off */
	}
	/* Collapsed: an icon rail, each link its icon alone (DESIGN §13). A fixed width, so the
	   slide has an end: an icon, a link's whole-pixel sides, .inner's sides, the border. */
	aside.collapsed {
		width: calc(18px + 2 * 7px + 2 * var(--space-2) + 1px);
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
	/* Collapsed: the symbol above the toggle, the wordmark hidden like every label. */
	.collapsed .top {
		flex-direction: column;
		padding: 0 0 var(--space-3);
	}
	.brand {
		display: flex;
		align-items: center;
		gap: var(--space-2);
		font-size: 1.05rem;
		line-height: 24px; /* the symbol's height: it sits on whole pixels */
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
	.sep {
		color: var(--accent);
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
	/* Whole-pixel sides keep the rail's width, so the centered symbol, on whole pixels. */
	.collapsed a,
	.collapsed .theme,
	.collapsed .logout {
		justify-content: center;
		padding: 0.45rem 7px;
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
	/* Report down to Log out: one block pushed to the sidebar's foot. */
	.foot {
		margin-top: auto;
	}
	.account {
		display: flex;
		align-items: center;
		gap: var(--space-2);
		padding-left: var(--space-3);
	}
	.collapsed .account {
		justify-content: center;
		padding-left: 0;
	}
	.who {
		display: flex;
		align-items: baseline;
		gap: var(--space-2);
		flex: 1;
		min-width: 0;
	}
	.role {
		flex: none;
		font-size: 0.8em;
		color: var(--muted);
	}
	.logout {
		width: auto;
		color: var(--danger);
	}
	.logout:hover {
		background: var(--danger-soft);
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
