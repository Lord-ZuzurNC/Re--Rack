<script lang="ts">
	import { getContext, onMount, tick, untrack } from 'svelte';
	import { page } from '$app/state';
	import { api } from '#lib/api';
	import { APP_NAME, BUILT, COMMIT, isBeta, REPO_URL, VERSION } from '#lib/about';
	import { isFuture, isNewRelease, minorVersion, releaseGroups } from '#lib/about-history';
	import { CHANGELOG, type Changes, type Release } from '#lib/changelog';
	import { formatDate } from '#lib/dates';
	import Logo from '#lib/Logo.svelte';
	import { say } from '#lib/notice.svelte';
	import type { Account } from '#lib/settings';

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
	const runningMinor = minorVersion(VERSION);
	let since = $state(earliest);
	let seen = $state('');
	let admins = $state<Admin[]>([]);
	let adminError = $state(false);
	let versionError = $state(false);
	let target = $derived(page.url.hash.slice(1));
	let groups = $derived(releaseGroups(releases, since));
	const hasRunningEntry = CHANGELOG.some((r) => r.version === VERSION);

	onMount(() => {
		const current = account();
		seen = current.last_seen_version ?? '';
		if (seen !== VERSION) void seeVersion(current.id).catch(() => { versionError = true; });
		void api<Admin[]>('GET', 'support/admins').then(
			(list) => { admins = list; },
			() => { adminError = true; }
		);
	});

	$effect(() => {
		const id = target;
		const release = releases.find((r) => `v${r.version}` === id);
		if (!release) return;
		if (isFuture(untrack(() => since), release.version)) since = earliest;
		let current = true;
		async function scrollToRelease() {
			await tick();
			await document.fonts.ready;
			if (!current) return;
			const entry = document.getElementById(id);
			const fold = entry?.closest('details');
			if (fold) fold.open = true;
			entry?.scrollIntoView();
		}
		void scrollToRelease();
		return () => { current = false; };
	});

	async function copyRelease(version: string) {
		manual = '';
		const url = new URL(location.href);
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
	<li id="v{r.version}" class:target={target === `v${r.version}`}>
		<h3 class="mono">{r.version}</h3>
		<time class="muted tabular" datetime={r.date}>{formatDate(r.date)}</time>
		{#if r.version === VERSION}<span class="badge accent" data-running>Running</span>{/if}
		{#if isFuture(r.version, VERSION)}<span class="badge">Not on this server yet</span>{/if}
		{#if isNewRelease(r.version, VERSION, seen)}<span class="badge" data-fresh>New since your last visit</span>{/if}
		<div class="release-actions">
			<button class="small" type="button" aria-label="Copy link to release {r.version}" onclick={() => copyRelease(r.version)}>Copy link</button>
			<a class="anchor" href="{REPO_URL}/releases/tag/v{r.version}" rel="noopener noreferrer" target="_blank">Release notes{@render newTab()}</a>
		</div>
		<p>{r.summary}</p>
		{#if r.changes}
			{#each KINDS as [k, label] (k)}
				{#if r.changes[k]?.length}
					<h4>{label}</h4>
					<ul data-changes={k}>{#each r.changes[k]! as line (line)}<li>{line}</li>{/each}</ul>
				{/if}
			{/each}
		{/if}
	</li>
{/snippet}

<main>
	<header>
		<span class="logo"><Logo size={40} /></span>
		<div>
			<h1>About <span class="mono">Re<span class="sep">::</span>Rack</span></h1>
			<p data-about="name"><span class="muted">Plan. Reserve. Deploy.</span> Rack and room space reservation, before delivery.</p>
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
				Instance admins: {admins.map((admin) => admin.display_name || admin.email).join(', ')}.
			{:else if adminError}
				Could not load instance admins.
			{/if}
			Report <a href={issueHref} rel="noopener noreferrer" target="_blank">bugs in Re::Rack itself (public){@render newTab()}</a> on GitHub.
		</dd>
	</dl>
	<section class="card" aria-labelledby="changelog">
		<h2 id="changelog">Changelog</h2>
		{#if versionError}<p role="status">Could not mark this version as seen.</p>{/if}
		<label>Since
			<select bind:value={since}>
				{#each releases as release (release.version)}
					<option value={release.version}>{release.version}</option>
				{/each}
			</select>
		</label>
		<div data-about="changelog">
			{#each groups as [minor, entries] (minor)}
				<details open={minor === runningMinor}>
					<summary>{minor} releases</summary>
					<ol role="list">
						{#each entries as r (r.version)}{@render release(r)}{/each}
					</ol>
				</details>
			{/each}
		</div>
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
	.logo {
		display: flex;
		color: var(--accent);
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
		margin-top: 1.5rem;
	}
	ol {
		list-style: none;
		margin: 0;
		padding: 0;
	}
	ol > li + li,
	details {
		margin-top: 1.25rem;
		padding-top: 1.25rem;
		border-top: 1px solid var(--border);
	}
	summary {
		cursor: pointer;
		min-height: 24px;
		font-weight: 600;
	}
	details ol {
		margin-top: 1.25rem;
	}
	/* A release: its version the heading, on one line with its date and marks. */
	h3 {
		display: inline;
		margin: 0;
		font-size: 0.95rem;
		font-weight: 600;
		line-height: 1.25;
	}
	ol > li {
		scroll-margin-top: calc(var(--bar-h, 0px) + var(--space-4));
	}
	ol > li.target {
		outline: 2px solid var(--accent-text);
		outline-offset: var(--space-2);
	}
	.release-actions {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-2);
		margin-top: var(--space-2);
	}
	/* New / Changed / Fixed / Removed: a small heading over its list. */
	h4 {
		margin: var(--space-3) 0 var(--space-1);
		font-size: max(11px, 0.78em);
		font-weight: 650;
		text-transform: uppercase;
		letter-spacing: 0.04em;
		color: var(--muted);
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
	li > time {
		margin-left: 0.5rem;
	}
	li p {
		max-width: 65ch;
		margin: 0.25rem 0 0;
		text-wrap: pretty;
	}
	@media (max-width: 30rem) {
		main :is(a, button, summary) {
			display: inline-flex;
			align-items: center;
			min-height: 2.25rem;
		}
		summary {
			display: list-item;
		}
	}
	@media (pointer: coarse) {
		main :is(a, button, summary) {
			min-height: 44px;
		}
	}
</style>
