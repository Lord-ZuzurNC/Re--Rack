<script lang="ts">
	// About (SPEC §13): what is running (version, commit, build date, copied in one click),
	// where its source and a problem report go, then the changelog, newest release first:
	// the running one marked, those new since this reader's last visit marked, the older
	// ones folded. Each links to its GitHub release for the developer detail.
	import { onMount } from 'svelte';
	import { APP_NAME, BUILT, COMMIT, isBeta, REPO_URL, VERSION } from '#lib/about';
	import { CHANGELOG, clauses, foldAt, newSince, type Changes, type Release } from '#lib/changelog';
	import { formatDate } from '#lib/dates';
	import Logo from '#lib/Logo.svelte';
	import { say } from '#lib/notice.svelte';

	const KINDS: [keyof Changes, string][] = [['new', 'New'], ['changed', 'Changed'], ['fixed', 'Fixed'], ['removed', 'Removed']];
	const versionLine = `${APP_NAME} ${VERSION}${COMMIT ? ` (commit ${COMMIT})` : ''}`;
	// A new issue, the running version filled in: what a report needs first, nothing personal.
	const issueHref = `${REPO_URL}/issues/new?body=${encodeURIComponent(`Version: ${versionLine}\n\nWhat happened:\n\nWhat I expected:\n`)}`;
	async function copyVersion() {
		try {
			await navigator.clipboard.writeText(versionLine);
			say('Version copied.');
		} catch {
			say(`Copy refused by the browser: ${versionLine}`);
		}
	}

	// The newest release this browser has shown: what is above it is new to its reader.
	const SEEN_KEY = 'rerack.lastSeenVersion';
	const seen = localStorage.getItem(SEEN_KEY);
	const fresh = newSince(CHANGELOG, seen);
	const shown = foldAt(CHANGELOG, seen);
	const earlier = CHANGELOG.slice(shown);
	// A link to a folded release (#v0.5.0b) opens the fold it is in.
	let open = $state(earlier.some((r) => location.hash === `#v${r.version}`));
	onMount(() => {
		localStorage.setItem(SEEN_KEY, CHANGELOG[0].version);
		if (location.hash) document.getElementById(location.hash.slice(1))?.scrollIntoView();
	});
</script>

<svelte:head><title>About - {APP_NAME}</title></svelte:head>

{#snippet newTab()}<span aria-hidden="true"> ↗</span><span class="sr-only"> (opens in a new tab)</span>{/snippet}

{#snippet release(r: Release)}
	{@const parts = r.changes ? [] : clauses(r.summary)}
	<li id="v{r.version}">
		<h3><a class="mono" href="{REPO_URL}/releases/tag/v{r.version}" rel="noopener noreferrer" target="_blank">{r.version}<span class="sr-only"> release notes on GitHub</span>{@render newTab()}</a></h3>
		<time class="muted tabular" datetime={r.date}>{formatDate(r.date)}</time>
		{#if r.version === VERSION}<span class="badge accent" data-running>Running</span>{/if}
		{#if fresh.includes(r.version)}<span class="badge" data-fresh>New since your last visit</span>{/if}
		<a class="muted anchor" href="#v{r.version}" aria-label="Link to release {r.version} on this page">#</a>
		{#if parts.length > 1}
			<ul>{#each parts as part (part)}<li>{part}</li>{/each}</ul>
		{:else}
			<p>{r.summary}</p>
		{/if}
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
	<dl class="card">
		<dt>Version</dt>
		<dd data-about="version">
			<span class="mono">{VERSION}</span>{#if COMMIT}, commit <a class="mono" data-about="commit" href="{REPO_URL}/commit/{COMMIT}" rel="noopener noreferrer" target="_blank">{COMMIT}{@render newTab()}</a>{/if}
			<button type="button" class="small" data-copy onclick={copyVersion}>Copy version</button>
			{#if isBeta(VERSION)}<br /><span class="hint">The b marks a beta release.</span>{/if}
		</dd>
		<dt>Built</dt>
		<dd data-about="built"><time class="tabular" datetime={BUILT}>{formatDate(BUILT)}</time></dd>
		<dt>Source</dt>
		<dd>
			<a data-about="repo" href={REPO_URL} rel="noopener noreferrer" target="_blank">{APP_NAME} on GitHub{@render newTab()}</a>, under the
			<a href="{REPO_URL}/blob/main/LICENSE" rel="noopener noreferrer" target="_blank">MIT license{@render newTab()}</a>
		</dd>
		<dt>Credits</dt>
		<dd data-about="credits">
			Set in <a href="/fonts/Inter-OFL.txt" target="_blank">Inter{@render newTab()}</a> and
			<a href="/fonts/JetBrainsMono-OFL.txt" target="_blank">JetBrains Mono{@render newTab()}</a> (SIL Open Font License), in the colours of
			<a href="https://catppuccin.com" rel="noopener noreferrer" target="_blank">Catppuccin{@render newTab()}</a> (MIT).
		</dd>
		<dt>Support</dt>
		<dd data-about="support">Something wrong or missing? <a href={issueHref} rel="noopener noreferrer" target="_blank">Report a problem{@render newTab()}</a> on GitHub, the version filled in, or tell your Re::Rack admin.</dd>
	</dl>
	<section class="card" aria-labelledby="changelog">
		<h2 id="changelog">Changelog</h2>
		<ol role="list" data-about="changelog">
			{#each CHANGELOG.slice(0, shown) as r (r.version)}{@render release(r)}{/each}
		</ol>
		{#if earlier.length}
			<details bind:open>
				<summary>Earlier releases (<span class="tabular">{earlier.length}</span>)</summary>
				{#if earlier.some((r) => !r.changes)}<p class="hint">Notes from before 0.9.0b were written for developers.</p>{/if}
				<ol role="list" data-about="earlier">
					{#each earlier as r (r.version)}{@render release(r)}{/each}
				</ol>
			</details>
		{/if}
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
		font-weight: 600;
	}
	details ol {
		margin-top: 1.25rem;
	}
	/* A release: its version the heading, on one line with its date and marks. */
	h3 {
		display: inline;
		margin: 0;
		font-size: 1rem;
	}
	.anchor {
		margin-left: var(--space-2);
	}
	/* New / Changed / Fixed / Removed: a small heading over its list. */
	h4 {
		margin: var(--space-3) 0 var(--space-1);
		font-size: 0.8em;
		font-weight: 600;
		text-transform: uppercase;
		letter-spacing: 0.05em;
		color: var(--muted);
	}
	ul {
		max-width: 65ch;
		margin: 0;
		padding-left: var(--space-5);
	}
	h3 ~ ul:not([data-changes]) {
		margin-top: var(--space-1);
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
</style>
