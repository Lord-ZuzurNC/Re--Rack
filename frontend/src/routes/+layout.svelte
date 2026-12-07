<script lang="ts">
	// The app shell (SPEC §13): a collapsible left sidebar on every page but the login
	// one. Collapsed, it keeps each link as its icon alone. Whether it is collapsed is
	// remembered in this browser. Its building links reload on every navigation. Pinned to its
	// foot, with no gap below: Report, Settings, the theme picker, About, then the account
	// (its name and role) and Log out.
	import type { Snippet } from 'svelte';
	import { beforeNavigate, goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, getToken, logout as endSession, rememberNext } from '#lib/api';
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

	// Every page but the login one takes a session (About included): without one, log in,
	// then come back. A page sending the browser to log in (its call answered 401) is
	// remembered the same way; logging out is not, it starts over from home.
	let loggingOut = false;
	beforeNavigate(({ from, to }) => {
		if (to?.url.pathname === '/login/' && from && from.url.pathname !== '/login/' && !loggingOut)
			rememberNext(from.url.pathname + from.url.search);
		loggingOut = false;
	});
	$effect(() => {
		if (page.url.pathname !== '/login/' && !getToken()) goto('/login/');
	});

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

	// The Catppuccin flavor (SPEC §13), this browser's choice: app.html applies it before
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
	const logout = async () => {
		loggingOut = true;
		await endSession();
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
				<div class="brand"><span class="logo"><Logo /></span><span class="slide"><span class="mono">Re<span class="sep">::</span>Rack</span></span></div>
				<button type="button" class="toggle" aria-expanded={open} aria-controls="sidebar" aria-label={open ? 'Collapse menu' : 'Expand menu'} title={open ? 'Collapse menu' : 'Expand menu'} onclick={toggle}>
					{open ? '«' : '»'}
				</button>
			</div>
			{#snippet groups(list: typeof nav)}
				{#each list as g (g.title)}
					<h2>{g.title}</h2>
					<ul>
						{#each g.items as item (item.href)}
							<li>
								<a href={item.href} title={open ? undefined : item.label} aria-current={here === item.href ? 'page' : undefined}>
									<Icon name={item.icon} /><span class="slide"><span class="label">{item.label}</span></span>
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
					<span class="emoji" aria-hidden="true">{flavor[1]}</span><span class="slide"><span>{flavor[2]}</span></span>
				</button>
				<div id="themes" popover="auto" class="themes" role="group" aria-label="Theme" bind:this={themeMenu} onbeforetoggle={placeThemes}>
					{#each THEMES as [id, emoji, name] (id)}
						<button type="button" aria-pressed={theme === id} onclick={() => pickTheme(id)}><span class="emoji" aria-hidden="true">{emoji}</span>{name}</button>
					{/each}
				</div>
				<a href="/about/" title={open ? undefined : 'About Re::Rack'} aria-current={page.url.pathname === '/about/' ? 'page' : undefined}>
					<Icon name="info" /><span class="slide"><span class="label">About Re::Rack</span></span>
				</a>
				<h2>Account</h2>
				<div class="account">
					<span class="slide"><span class="who">{#if me}<span class="label">{me.display_name || me.email}</span> <span class="role">{me.global_role}</span>{/if}</span></span>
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
		   sticky), and everything inside moves with it on the same clock: icons glide to the
		   rail, labels slide behind them, headings fold. Under reduced motion it all snaps, as
		   the login → home glide stills (app.css). */
		--slide: 250ms ease;
		/* An open label's room: a link's width less its sides and its icon. */
		--room: calc(15rem - 1px - 4 * var(--space-3) - 18px);
		overflow: clip;
		transition: width var(--slide);
	}
	@media (prefers-reduced-motion: reduce) {
		aside {
			--slide: 0s;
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
		transition: padding var(--slide);
	}
	/* Open, laid out at full width from the start: the slide uncovers it, nothing reflows. */
	aside:not(.collapsed) .inner {
		width: calc(15rem - 1px); /* the aside's, its border off */
	}
	/* Collapsed: an icon rail, each link its icon alone (SPEC §13). A fixed width, so the
	   slide has an end: an icon, a link's whole-pixel sides, .inner's sides, the border. */
	aside.collapsed {
		width: calc(18px + 2 * 7px + 2 * var(--space-2) + 1px);
	}
	.collapsed .inner {
		padding: var(--space-4) var(--space-2);
	}
	/* The toggle is placed, not flowed, so it can glide from the brand's right to under the
	   symbol; the room it takes collapsed is padding (its height: font, padding, border). */
	.top {
		--toggle: calc(0.8em * 1.2 + 0.5rem + 2px);
		position: relative;
		display: flex;
		padding: 0 var(--space-2) var(--space-3);
		transition: padding var(--slide);
	}
	/* Collapsed: the symbol above the toggle, both centered on the rail (4px: (32 - 24) / 2),
	   the wordmark slid away like every label. */
	.collapsed .top {
		padding: 0 4px calc(var(--space-3) + var(--space-2) + var(--toggle));
	}
	.brand {
		display: flex;
		align-items: center;
		flex: 1;
		min-width: 0;
		font-size: 1.05rem;
		line-height: 24px; /* the symbol's height: it sits on whole pixels */
	}
	.brand .slide > span {
		padding-left: var(--space-2);
	}
	.logo {
		display: flex;
		flex: none;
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
		position: absolute;
		top: 12px; /* the brand line's middle */
		left: calc(100% - var(--space-2));
		translate: -100% -50%;
		padding: 0.25rem 0.5rem;
		font-size: 0.8em;
		color: var(--muted);
		box-shadow: none;
		transition:
			left var(--slide),
			top var(--slide),
			translate var(--slide),
			background 0.12s;
	}
	.collapsed .toggle {
		top: calc(24px + var(--space-2));
		left: 50%;
		translate: -50% 0;
	}
	nav {
		display: flex;
		flex-direction: column;
		flex: 1;
	}
	/* Collapsed, a heading folds to nothing (still read out), its group closing up. */
	h2 {
		height: 1lh;
		margin: var(--space-4) 0 var(--space-1);
		padding: 0 var(--space-3);
		overflow: hidden;
		white-space: nowrap;
		font-size: 0.7rem;
		font-weight: 650;
		text-transform: uppercase;
		letter-spacing: 0.08em;
		color: var(--muted);
		transition:
			height var(--slide),
			margin var(--slide);
	}
	.collapsed h2 {
		height: 0;
		margin-block: 0;
	}
	ul {
		margin: 0;
		padding: 0;
		list-style: none;
		transition: margin var(--slide);
	}
	.collapsed ul {
		margin-bottom: var(--space-3);
	}
	a,
	.theme,
	.logout {
		display: flex;
		align-items: center;
		width: 100%;
		padding: 0.45rem var(--space-3);
		border-radius: var(--radius-sm);
		color: var(--text);
		font-weight: 500;
		text-decoration: none;
		transition: padding var(--slide);
	}
	/* Whole-pixel sides keep the rail's width, so the symbol sits centered, on whole pixels. */
	.collapsed a,
	.collapsed .theme,
	.collapsed .logout {
		padding: 0.45rem 7px;
	}
	/* A label slides behind its icon: its clip starts at the icon's edge (the gap is the
	   text's own padding), and collapsing slides the text left out of it while the sidebar
	   narrows; expanding slides it back out. Its line folds as it goes, so a collapsed row is
	   its icon's height. The text stays in the link, read out, collapsed or not. */
	.slide {
		display: flex;
		align-items: center;
		flex: 1;
		min-width: 0;
		height: 1lh;
		overflow: hidden;
		transition: height var(--slide);
	}
	.slide > span {
		flex: none;
		max-width: var(--room);
		padding-left: var(--space-3);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
		transition: translate var(--slide);
	}
	.collapsed .slide {
		height: 0;
	}
	.collapsed .slide > span {
		translate: -100%;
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
		transition:
			padding var(--slide),
			background 0.12s;
	}
	/* Report down to Log out: one block pushed to the sidebar's foot. */
	.foot {
		margin-top: auto;
	}
	.account {
		display: flex;
		align-items: center;
		padding-left: var(--space-3);
		transition: padding var(--slide);
	}
	.collapsed .account {
		padding-left: 0;
	}
	/* The account line slides out of its own left edge; its gap to Log out is its padding. */
	.account .slide > span {
		max-width: calc(var(--room) - var(--space-3));
		padding: 0 var(--space-2) 0 0;
	}
	.who {
		display: flex;
		align-items: baseline;
		gap: var(--space-2);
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
