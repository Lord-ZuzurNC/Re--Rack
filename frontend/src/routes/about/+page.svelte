<script lang="ts">
	import { getContext, onMount, tick } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api } from '#lib/api';
	import { APP_NAME, BUILT, COMMIT, isBeta, REPO_URL, VERSION } from '#lib/about';
	import { hasUnseenVersion, isFuture, isNewRelease, pickSince, releasesSince, visitBaseline } from '#lib/about-history';
	import { CHANGELOG, type Changes, type Release } from '#lib/changelog';
	import { formatDate } from '#lib/dates';
	import Icon from '#lib/Icon.svelte';
	import Logo from '#lib/Logo.svelte';
	import { say } from '#lib/notice.svelte';
	import type { Account } from '#lib/settings';
	import { plural } from '#lib/text';

	type Admin = { display_name: string; email: string };
	const account = getContext<() => Account>('account');
	const seeVersion = getContext<(id: number) => Promise<void>>('seeVersion');

	const KINDS: [keyof Changes, string][] = [['new', 'New'], ['changed', 'Changed'], ['fixed', 'Fixed'], ['removed', 'Removed']];
	const versionLine = `${APP_NAME} ${VERSION}${COMMIT ? ` (commit ${COMMIT})` : ''}`;
	// A new issue, the running version filled in: what a report needs first, nothing personal.
	const issueHref = `${REPO_URL}/issues/new?body=${encodeURIComponent(`Version: ${versionLine}\n\nWhat happened:\n\nWhat I expected:\n`)}`;
	let manual = $state('');
	let copyField = $state<HTMLInputElement>();
	async function selectCopy(value: string) {
		manual = value;
		await tick();
		copyField?.focus();
		copyField?.select();
	}

	async function copyVersion() {
		manual = '';
		try {
			await navigator.clipboard.writeText(versionLine);
			say('Version copied.');
		} catch {
			await selectCopy(versionLine);
		}
	}

	const earliest = '0.9.0b';
	const releases = CHANGELOG.filter((r) => !isFuture(earliest, r.version));
	// The seen version before this visit: what is new to the reader stays marked for the tab.
	let seen = $state('');
	let admins = $state<Admin[]>([]);
	let adminError = $state(false);
	let versionError = $state(false);
	let target = $derived(page.url.hash.slice(1));
	const fresh = $derived(releases.filter((r) => isNewRelease(r.version, VERSION, seen)));
	const sinceVisit = $derived(fresh.at(-1)?.version);
	const since = $derived(pickSince(releases, page.url.searchParams.get('since'), sinceVisit ?? earliest, target));
	const shown = $derived(releasesSince(releases, since));
	// A permalink to a release this changelog does not hold (before 0.9.0b, or unknown here).
	const missing = $derived(releases.some((r) => `v${r.version}` === target) ? '' : /^v(\d+\.\d+\.\d+[a-z]*)$/.exec(target)?.[1] ?? '');
	const hasRunningEntry = CHANGELOG.some((r) => r.version === VERSION);

	function loadAdmins() {
		adminError = false;
		api<Admin[]>('GET', 'support/admins').then(
			(list) => { admins = list; },
			() => { adminError = true; }
		);
	}

	onMount(() => {
		const current = account();
		const saved = current.last_seen_version ?? '';
		seen = visitBaseline(sessionStorage, `rerack.seen.${current.id}.${VERSION}`, saved);
		// Only ever forward: an older build never lowers what the account has seen.
		if (hasUnseenVersion(VERSION, saved)) void seeVersion(current.id).catch(() => { versionError = true; });
		loadAdmins();
	});

	$effect(() => {
		const id = target;
		if (!releases.some((r) => `v${r.version}` === id)) return;
		let current = true;
		async function scrollToRelease() {
			await tick();
			await document.fonts.ready;
			if (!current) return;
			const entry = document.getElementById(id);
			if (entry instanceof HTMLDetailsElement) entry.open = true;
			entry?.scrollIntoView();
		}
		void scrollToRelease();
		return () => { current = false; };
	});

	function setSince(version: string) {
		const url = new URL(page.url);
		url.searchParams.set('since', version);
		url.hash = '';
		void goto(url, { replaceState: true, keepFocus: true, noScroll: true });
	}

	async function copyRelease(version: string) {
		manual = '';
		const url = new URL(location.href);
		url.search = '';
		url.hash = `v${version}`;
		try {
			await navigator.clipboard.writeText(url.href);
			say('Release link copied.');
		} catch {
			await selectCopy(url.href);
		}
	}
</script>

<svelte:head><title>About - {APP_NAME}</title></svelte:head>

{#snippet newTab()}<span aria-hidden="true"> ↗</span><span class="sr-only"> (opens in a new tab)</span>{/snippet}

{#snippet release(r: Release)}
	<li>
		<details id="v{r.version}" class:target={target === `v${r.version}`} open={r.version === VERSION || fresh.includes(r)}>
			<summary>
				<h3 class="mono">{r.version}</h3>
				<time class="muted tabular" datetime={r.date}>{formatDate(r.date)}</time>
				{#if isNewRelease(r.version, VERSION, seen)}<span class="badge accent" data-fresh>New to you</span>{/if}
				{#if r.version === VERSION}<span class="badge" data-running>Running</span>{/if}
				{#if isFuture(r.version, VERSION)}<span class="badge">Not on this server yet</span>{/if}
				<span class="summary">{r.summary}</span>
			</summary>
			{#if r.changes}
				{#each KINDS as [k, label] (k)}
					{#if r.changes[k]?.length}
						<h4>{label}</h4>
						<ul data-changes={k}>{#each r.changes[k]! as line (line)}<li>{line}</li>{/each}</ul>
					{/if}
				{/each}
			{/if}
			<div class="release-actions">
				<a class="anchor mono" href="#v{r.version}">#v{r.version}</a>
				<button class="icon small" type="button" aria-label="Copy link to release {r.version}" title="Copy link" onclick={() => copyRelease(r.version)}><Icon name="link" /></button>
				<a class="anchor" href="{REPO_URL}/releases/tag/v{r.version}" rel="noopener noreferrer" target="_blank">Release notes{@render newTab()}</a>
			</div>
		</details>
	</li>
{/snippet}

<main>
	<header>
		<span class="logo"><Logo size={40} /></span>
		<div>
			<h1>About <span class="mono">Re<span class="sep">::</span>Rack</span></h1>
			<p data-about="name"><span class="muted tagline">Plan. Reserve. Deploy.</span> Rack and room space reservation, before delivery.</p>
		</div>
	</header>
	{#if manual}
		<label>Clipboard unavailable. Copy the selected text
			<input readonly bind:this={copyField} value={manual} />
		</label>
	{/if}
	<dl class="card">
		<dt>Version</dt>
		<dd class="prose" data-about="version">
			<span class="mono">{VERSION}</span>{#if COMMIT}, commit <a class="mono" data-about="commit" href="{REPO_URL}/commit/{COMMIT}" rel="noopener noreferrer" target="_blank">{COMMIT}{@render newTab()}</a>{/if}
			<button type="button" class="small" data-copy onclick={copyVersion}>Copy version</button>
			{#if !hasRunningEntry}<br /><span class="hint">This build has no matching changelog entry.</span>{/if}
			{#if isBeta(VERSION)}<br /><span class="hint">The b marks a beta release.</span>{/if}
		</dd>
		<dt>Built</dt>
		<dd class="prose" data-about="built"><time class="tabular" datetime={BUILT}>{formatDate(BUILT)}</time></dd>
		<dt>Source</dt>
		<dd class="prose">
			<a data-about="repo" href={REPO_URL} rel="noopener noreferrer" target="_blank">{APP_NAME} on GitHub{@render newTab()}</a>, under the
			<a href="{REPO_URL}/blob/main/LICENSE" rel="noopener noreferrer" target="_blank">MIT license{@render newTab()}</a>
		</dd>
		<dt>Credits</dt>
		<dd class="prose" data-about="credits">
			Set in <a href="/fonts/Inter-OFL.txt" rel="noopener noreferrer" target="_blank">Inter{@render newTab()}</a> and
			<a href="/fonts/JetBrainsMono-OFL.txt" rel="noopener noreferrer" target="_blank">JetBrains Mono{@render newTab()}</a> (SIL Open Font License), in the colours of
			<a href="https://catppuccin.com" rel="noopener noreferrer" target="_blank">Catppuccin{@render newTab()}</a> (MIT).
		</dd>
		<dt>Support</dt>
		<dd class="prose" data-about="support">
			{#if admins.length}
				Access, roles and this server's data: ask
				{#each admins as admin, i (admin.email)}{i ? ', ' : ''}<a href="mailto:{admin.email}">{admin.display_name || admin.email}</a>{/each}.
			{:else if adminError}
				Could not load this server's admins.
				<button type="button" class="small" onclick={loadAdmins}>Retry</button>
			{/if}
			Report <a href={issueHref} rel="noopener noreferrer" target="_blank">bugs in Re::Rack itself (public){@render newTab()}</a> on GitHub.
		</dd>
	</dl>
	<section class="card" aria-labelledby="changelog">
		<h2 id="changelog">Changelog</h2>
		{#if versionError}<p role="status">Could not mark this version as seen.</p>{/if}
		<p class="hint" data-about="visit">
			{#if !seen}
				First visit: this server runs {VERSION}.
			{:else if fresh.length}
				{plural(fresh.length, 'release')} since your last visit ({seen}).
				{#if since !== earliest}<a href="?since={earliest}#changelog">Show all releases</a>{/if}
			{:else}
				Nothing new since your last visit.
			{/if}
		</p>
		{#if missing}
			<p role="status">Release {missing} is not in this changelog. <a href="{REPO_URL}/releases/tag/v{missing}" rel="noopener noreferrer" target="_blank">Read it on GitHub{@render newTab()}</a></p>
		{/if}
		<label>Since
			<select value={since} onchange={(e) => setSince(e.currentTarget.value)}>
				<option value={earliest}>All releases</option>
				{#if sinceVisit}<option value={sinceVisit}>Since your last visit ({seen})</option>{/if}
				{#each releases.slice(0, -1) as r (r.version)}
					<option value={r.version}>{r.version} ({formatDate(r.date)})</option>
				{/each}
			</select>
		</label>
		<ol role="list" data-about="changelog">
			{#each shown as r (r.version)}{@render release(r)}{/each}
		</ol>
		<p><a class="anchor" href="{REPO_URL}/releases" rel="noopener noreferrer" target="_blank">Earlier history on GitHub{@render newTab()}</a></p>
	</section>
</main>

<style>
	main > :global(*) {
		max-width: 40rem;
	}
	/* The symbol beside the title, as on the login card: this page is the tool's own. */
	header {
		display: flex;
		align-items: center;
		gap: var(--space-4);
		margin-bottom: var(--space-5);
	}
	header h1 {
		margin-bottom: var(--space-1);
	}
	header p {
		margin: 0;
	}
	.tagline {
		display: block;
	}
	.logo {
		display: flex;
		color: var(--accent);
	}
	/* A phone's top bar already carries the symbol: one is enough (the layout's phone query). */
	@media (max-width: 45rem), (max-height: 30rem) {
		.logo {
			display: none;
		}
	}
	.sep {
		color: var(--accent);
	}
	/* A spec sheet: what on the left, its value on the right; stacked on a phone. */
	dl {
		display: grid;
		grid-template-columns: max-content 1fr;
		gap: var(--space-3) var(--space-5);
		align-items: baseline;
	}
	dd {
		margin: 0;
		max-width: 65ch;
	}
	@media (max-width: 30rem) {
		dl {
			grid-template-columns: 1fr;
			gap: var(--space-1);
		}
		dd {
			margin-bottom: var(--space-3);
		}
	}
	section {
		margin-top: var(--space-5);
	}
	[data-about='visit'] {
		margin: 0 0 var(--space-3);
	}
	ol {
		list-style: none;
		margin: var(--space-4) 0 0;
		padding: 0;
	}
	/* One fold per release, a rule between: the highlight of a permalinked one stays inside it. */
	ol > li + li {
		margin-top: var(--space-4);
		padding-top: var(--space-4);
		border-top: 1px solid var(--border);
	}
	details {
		scroll-margin-top: calc(var(--bar-h, 0px) + var(--space-4));
	}
	details.target {
		outline: 2px solid var(--accent-text);
		outline-offset: var(--space-1);
		border-radius: var(--radius-sm);
	}
	/* Closed, a release is one line: version, date, marks and its summary. */
	summary {
		cursor: pointer;
		min-height: 24px;
	}
	summary > * + * {
		margin-left: var(--space-2);
	}
	h3 {
		display: inline;
		margin: 0;
		font-size: 0.95rem;
		font-weight: 600;
		line-height: 1.25;
	}
	.summary {
		text-wrap: pretty;
	}
	.release-actions {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2);
		margin-top: var(--space-3);
	}
	/* New / Changed / Fixed / Removed: a sub-section of its release (Subtitle). */
	h4 {
		margin: var(--space-3) 0 var(--space-1);
		font-size: 0.95rem;
		font-weight: 600;
		line-height: 1.25;
	}
	ul {
		max-width: 65ch;
		margin: 0;
		padding-left: var(--space-5);
	}
	ul li {
		text-wrap: pretty;
	}
	ul li + li {
		margin-top: var(--space-1);
	}
</style>
