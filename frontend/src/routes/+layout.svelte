<script lang="ts">
	// The app shell (SPEC §13): a collapsible left sidebar on every page but the login
	// one. Collapsed, it keeps each link as its icon alone. Whether it is collapsed is
	// remembered in this browser. Its building links reload on every navigation. Pinned to its
	// foot, with no gap below, under Account: Settings, the theme picker, About, then who is
	// signed in (name and role, the address in its title and read out) and Log out. On a phone (narrower than 45rem, as the building
	// editor's own narrow layout, or a phone on its side, under 30rem tall) it is a drawer instead, under a top bar's menu button,
	// closed again by any navigation, Escape or a tap beside it.
	import { setContext, tick, untrack, type Snippet } from 'svelte';
	import { afterNavigate, beforeNavigate, goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError, EMAIL_KEY, logout as endSession, rememberNext, takeNext } from '#lib/api';
	import { VERSION } from '#lib/about';
	import { hasUnseenVersion } from '#lib/about-history';
	import { loadBuildings, sidebar } from '#lib/buildings.svelte';
	import Icon from '#lib/Icon.svelte';
	import Logo from '#lib/Logo.svelte';
	import Confirm from '#lib/Confirm.svelte';
	import Callout from '#lib/Callout.svelte';
	import { autoDismiss } from '#lib/dismiss.svelte';
	import { notice } from '#lib/notice.svelte';
	import { BOTTOM, current, navGroups } from '#lib/nav';
	import type { Account } from '#lib/settings';
	import '../app.css';

	let { children }: { children: Snippet } = $props();
	let hovering = $state(false);
	let focused = $state(false);
	$effect(() => {
		if (!notice.undo) focused = false;
		if (!notice.text) hovering = false;
	});
	autoDismiss(() => notice.n && notice.text, () => (notice.text = ''),
		() => hovering || focused ? null : notice.undo ? 15000 : 5000);
	function undoNotice() {
		focused = hovering = false;
		const undo = notice.undo;
		notice.text = '';
		notice.undo = undefined;
		undo?.();
	}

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
			rememberNext(from.url.pathname + from.url.search + from.url.hash);
		loggingOut = false;
	});
	// Check the account before mounting protected pages. About checks again on each visit.
	let me = $state<Account>();
	setContext('account', () => me);
	setContext('updateAccount', (account: Account) => { me = account; });
	setContext('seeVersion', async (id: number) => {
		await api('PUT', 'me/last-seen-version', { version: VERSION });
		if (me?.id === id) me = { ...me, last_seen_version: VERSION };
	});
	let aboutReady = $state(false);
	const pathname = $derived(page.url.pathname);
	let error = $state('');
	$effect(() => {
		const path = pathname;
		aboutReady = false;
		error = '';
		if (path === '/login/') {
			me = undefined;
			return;
		}
		const about = path === '/about/';
		if (!about && untrack(() => me)) return;
		let current = true;
		api<Account>('GET', 'me').then((account) => {
			if (!current) return;
			me = account;
			if (about) aboutReady = true;
		}, (err) => {
			if (!current) return;
			if (err instanceof ApiError && err.status === 401) {
				const url = page.url;
				const next = url.pathname + url.search + url.hash;
				void goto(`/login/?next=${encodeURIComponent(next)}`, { replace: true });
			} else error = 'Could not verify your session. Reload the page to try again.';
		});
		return () => { current = false; };
	});

	$effect(() => {
		// The sidebar refreshes on navigation and keeps its list if a request fails.
		if (page.url.pathname !== '/login/' && me && (page.url.pathname !== '/about/' || aboutReady))
			loadBuildings().catch(() => {});
	});

	const PHONE = matchMedia('(max-width: 45rem), (max-height: 30rem)');
	let phone = $state(PHONE.matches);
	let drawer = $state(false);
	let menuButton = $state<HTMLButtonElement>();
	let closeButton = $state<HTMLButtonElement>();
	let drawerPanel = $state<HTMLElement>();

	$effect(() => {
		const change = (e: MediaQueryListEvent) => {
			phone = e.matches;
			if (!phone) void closeDrawer();
		};
		PHONE.addEventListener('change', change);
		return () => PHONE.removeEventListener('change', change);
	});
	async function openDrawer() {
		drawer = true;
		await tick();
		if (drawer) closeButton?.focus();
	}
	async function closeDrawer() {
		if (!drawer) return;
		if (themeMenu?.matches(':popover-open')) themeMenu.hidePopover();
		drawer = false;
		await tick();
		if (!drawer && phone) menuButton?.focus({ preventScroll: true });
	}
	afterNavigate(closeDrawer);
	const toggle = () => {
		open = !open;
		localStorage.setItem(KEY, open ? 'open' : 'collapsed');
	};
	const onkeydown = (e: KeyboardEvent) => {
		if (!drawer || e.defaultPrevented) return;
		if (e.key === 'Escape') {
			e.preventDefault();
			if (themeMenu?.matches(':popover-open')) {
				themeMenu.hidePopover();
				themeButton?.focus();
			} else void closeDrawer();
		} else if (e.key === 'Tab' && drawerPanel) {
			const controls = [...drawerPanel.querySelectorAll<HTMLElement>('a[href], button:not(:disabled)')]
				.filter((el) => el.getClientRects().length);
			const end = e.shiftKey ? controls[0] : controls.at(-1);
			if (document.activeElement === end) {
				e.preventDefault();
				(e.shiftKey ? controls.at(-1) : controls[0])?.focus();
			}
		}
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
		try {
			await endSession();
			loggingOut = true;
			localStorage.removeItem(EMAIL_KEY);
			takeNext('/');
			await goto('/login/?logged-out=1');
		} catch (err) {
			error = err instanceof ApiError ? err.message : 'Could not log out. Check your connection and try again.';
		}
	};
</script>

<svelte:window {onkeydown} />

{#if page.url.pathname === '/login/'}
	{@render children()}
{:else if !me || (page.url.pathname === '/about/' && !aboutReady)}
	<main>
		{#if !error}<p role="status">Checking your session…</p>{/if}
		<Callout bind:text={error} />
	</main>
{:else}
	<a class="skip" href="#content" inert={drawer}>Skip to content</a>
	<div class="shell" class:phone>
		<header class="phonebar" inert={drawer}>
			<button type="button" class="menu" bind:this={menuButton} aria-expanded={drawer} aria-controls="drawer" aria-haspopup="dialog" onclick={openDrawer}>
				<Icon name="menu" /><span class="sr-only">Menu</span>
			</button>
			<a class="phonebrand" href="/"><span class="logo"><Logo /></span><span class="mono">Re<span class="sep">::</span>Rack</span></a>
		</header>
		{#if phone && drawer}<button type="button" class="scrim" tabindex="-1" aria-label="Close menu" onclick={closeDrawer}></button>{/if}
		<aside id="drawer" bind:this={drawerPanel} role={phone ? 'dialog' : undefined} aria-modal={phone && drawer ? true : undefined} aria-label={phone ? 'Menu' : undefined} class:collapsed={!open && !phone} class:drawer-open={drawer} inert={phone && !drawer}>
			<div class="inner">
			<div class="top">
				<div class="brand"><span class="logo"><Logo /></span><span class="slide"><span class="mono">Re<span class="sep">::</span>Rack</span></span></div>
				{#if phone}
					<button type="button" class="toggle" aria-label="Close menu" title="Close menu" bind:this={closeButton} onclick={closeDrawer}><Icon name="close" /></button>
				{:else}
					<button type="button" class="toggle" aria-expanded={open} aria-controls="sidebar" aria-label={open ? 'Collapse menu' : 'Expand menu'} title={open ? 'Collapse menu' : 'Expand menu'} onclick={toggle}>
						<Icon name="chevron" />
					</button>
				{/if}
			</div>
			{#snippet groups(list: typeof nav)}
				{#each list as g (g.title)}
					<p class="group" aria-hidden="true">{g.title}</p>
					<ul aria-label={g.title}>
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
				<div class="scroll">{@render groups(nav)}</div>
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
				<a class="about-link" href="/about/" title={open ? undefined : 'About Re::Rack'} aria-current={page.url.pathname === '/about/' ? 'page' : undefined}>
					<Icon name="info" /><span class="slide"><span class="label">About Re::Rack</span></span>
					{#if hasUnseenVersion(VERSION, me.last_seen_version ?? '')}
						<span class="about-dot" aria-hidden="true"></span><span class="sr-only">New version</span>
					{/if}
				</a>
				</div>
			</nav>
				<div class="account" role="group" aria-label="Signed in">
					<span class="slide"><span class="who">{#if me}<span class="label" title={me.display_name ? `${me.display_name} (${me.email})` : me.email}>{me.display_name || me.email}</span>{#if me.display_name}<span class="sr-only">{me.email}</span>{/if} <span class="role">{me.global_role}</span>{/if}</span></span>
					<button type="button" class="logout" title="Log out {me?.email}" onclick={logout}>
						<Icon name="logout" /><span class="sr-only">Log out</span>
					</button>
				</div>
			</div>
		</aside>
		<div class="content" id="content" tabindex="-1" inert={drawer}>
			<Callout bind:text={error} />
			<div class="toast" role="status"
				class:queue-toast={page.route.id === '/requests'}
				class:editor-toast={page.route.id === '/building'}
				onpointerenter={() => hovering = true} onpointerleave={() => hovering = false}
				onfocusin={() => focused = true} onfocusout={() => focused = false}>
				{#if notice.text}
					<p>{notice.text}
						{#if notice.undo}
							<button type="button" class="small" onclick={undoNotice}>Undo</button>
						{/if}
					</p>
				{/if}
			</div>
			{@render children()}
		</div>
	</div>
	<Confirm />
{/if}

<style>
	.queue-toast { position: static; }
	.editor-toast {
		top: calc(var(--bar-h, 0px) + var(--space-2));
		bottom: auto;
		justify-content: end;
		padding-inline: var(--space-3);
	}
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
		--toggle: 28px;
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
	.collapsed .toggle :global(svg) { rotate: 180deg; }
	.toggle {
		position: absolute;
		top: 12px; /* the brand line's middle */
		left: calc(100% - var(--space-2));
		translate: -100% -50%;
		padding: 0.25rem;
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
	nav, .scroll {
		display: flex;
		flex-direction: column;
		flex: 1;
		min-height: 0;
	}
	.scroll {
		overflow-y: auto;
	}
	/* A group's title (its list is named by aria-label, so the page's own h1 is the first
	   heading). Collapsed, it folds to nothing, its group closing up. */
	.group {
		flex: none;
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
	.collapsed .group {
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
	aside :global(svg) {
		flex: none;
		opacity: 0.85;
	}
	.theme,
	.logout {
		gap: 0;
		border: none;
		background: none;
		box-shadow: none;
		transition:
			padding var(--slide),
			background 0.12s;
	}
	/* Keep the account and Log out visible while the links scroll. */
	.foot {
		flex: none;
	}
	.account {
		display: flex;
		flex: none;
		border-top: 1px solid var(--border);
		padding-top: var(--space-1);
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

	/* The phone: a top bar over the page, the sidebar an overlay drawer sliding in from the
	   left at its open width, the page taking the whole width. */
	.about-link {
		position: relative;
	}
	.about-dot {
		position: absolute;
		top: var(--space-1);
		right: var(--space-1);
		pointer-events: none;
		width: var(--space-2);
		height: var(--space-2);
		border-radius: 50%;
		background: var(--accent-text);
	}
	.phonebar,
	.scrim {
		display: none;
	}
	.phone {
		flex-direction: column;
		align-items: stretch;
		--aside-w: 0px;
		--bar-h: 3.25rem;
	}
	.phone .phonebar {
		position: sticky;
		top: 0;
		z-index: 30;
		display: flex;
		align-items: center;
		gap: var(--space-2);
		height: var(--bar-h);
		padding: 0 var(--space-3);
		border-bottom: 1px solid var(--border);
		background: var(--surface);
	}
	.phonebar .menu {
		width: auto;
		padding: var(--space-2);
		border: none;
		background: none;
		box-shadow: none;
		color: var(--text);
	}
	.phonebrand {
		width: auto;
		gap: var(--space-2);
		padding: var(--space-2);
		font-size: 1.05rem;
		font-weight: 500;
	}
	.phonebrand:hover {
		background: none;
	}
	.phone .scrim {
		display: block;
		position: fixed;
		inset: 0;
		z-index: 40;
		padding: 0;
		border: none;
		border-radius: 0;
		background: var(--scrim);
		box-shadow: none;
	}
	.phone aside {
		position: fixed;
		inset: 0 auto 0 0;
		z-index: 50;
		width: min(15rem, 85vw);
		--room: calc(min(15rem, 85vw) - 1px - 4 * var(--space-3) - 18px);
		box-shadow: var(--shadow-lg);
		translate: -100%;
		visibility: hidden;
		transition:
			translate var(--slide),
			visibility 0s var(--slide);
	}
	.phone aside.drawer-open {
		translate: 0;
		visibility: visible;
		transition: translate var(--slide);
	}
	.phone aside .inner {
		width: auto;
		height: 100dvh;
	}
	/* Each link a full thumb's height on a touch screen. */
	@media (pointer: coarse) {
		.top { --toggle: 44px; }
		.collapsed .inner { padding-inline: 2px; }
		.collapsed :is(a, .theme, .logout) { padding-inline: 13px; }
		aside :is(a, .theme, .logout),
		.phonebar :is(.menu, .phonebrand) {
			min-height: 44px;
		}
	}
</style>
