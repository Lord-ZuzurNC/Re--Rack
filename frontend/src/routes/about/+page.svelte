<script lang="ts">
	// About (SPEC §13): the tool's name, its repository and the running version (copied in
	// one click, its commit linked), where to report a problem, then the changelog, newest
	// release first, each linked to its GitHub release for the developer detail.
	import { APP_NAME, COMMIT, REPO_URL, VERSION } from '#lib/about';
	import { CHANGELOG, type Changes } from '#lib/changelog';
	import { formatDate } from '#lib/dates';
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
</script>

<svelte:head><title>About - {APP_NAME}</title></svelte:head>

<main>
	<h1>About <span class="mono">Re<span class="sep">::</span>Rack</span></h1>
	<dl class="card">
		<dt>Tool</dt>
		<dd data-about="name">{APP_NAME}: rack and room space reservation, before delivery.</dd>
		<dt>Version</dt>
		<dd data-about="version">
			<span class="mono">{VERSION}</span>{#if COMMIT}{' '}<a class="muted commit" data-about="commit" href="{REPO_URL}/commit/{COMMIT}" rel="noopener noreferrer" target="_blank">commit {COMMIT}</a>{/if}
			<button type="button" class="small" data-copy onclick={copyVersion}>Copy version</button>
		</dd>
		<dt>Source</dt>
		<dd><a data-about="repo" href={REPO_URL} rel="noopener noreferrer" target="_blank">{REPO_URL}</a> (MIT license)</dd>
		<dt>Support</dt>
		<dd data-about="support">Something wrong or missing? <a href={issueHref} rel="noopener noreferrer" target="_blank">Report a problem</a> on GitHub, the version filled in, or tell your Re::Rack admin.</dd>
	</dl>
	<section class="card" aria-labelledby="changelog">
		<h2 id="changelog">Changelog</h2>
		<ol data-about="changelog">
			{#each CHANGELOG as r (r.version)}
				<li>
					<a class="mono tabular" href="{REPO_URL}/releases/tag/v{r.version}" rel="noopener noreferrer" target="_blank" title="Release notes on GitHub">{r.version}</a>
					<time class="muted tabular" datetime={r.date}>{formatDate(r.date)}</time>
					<p>{r.summary}</p>
					{#if r.changes}
						{#each KINDS as [k, label] (k)}
							{#if r.changes[k]?.length}
								<h3>{label}</h3>
								<ul data-changes={k}>{#each r.changes[k]! as line (line)}<li>{line}</li>{/each}</ul>
							{/if}
						{/each}
					{/if}
				</li>
			{/each}
		</ol>
	</section>
</main>

<style>
	main > :global(*) {
		max-width: 40rem;
		margin-inline: auto;
	}
	h1,
	dl {
		text-align: center;
	}
	.sep {
		color: var(--accent);
	}
	.commit {
		font-size: smaller;
	}
	dd:last-child {
		margin-bottom: 0;
	}
	section {
		margin-top: 1.5rem;
	}
	ol {
		list-style: none;
		margin: 0;
		padding: 0;
	}
	ol > li + li {
		margin-top: 1.25rem;
		padding-top: 1.25rem;
		border-top: 1px solid var(--border);
	}
	/* New / Changed / Fixed / Removed: a small heading over its list. */
	h3 {
		margin: var(--space-3) 0 var(--space-1);
		font-size: 0.8em;
		text-transform: uppercase;
		letter-spacing: 0.05em;
		color: var(--muted);
	}
	ul {
		margin: 0;
		padding-left: var(--space-5);
	}
	ul li + li {
		margin-top: var(--space-1);
	}
	time {
		margin-left: 0.5rem;
	}
	li p {
		margin: 0.25rem 0 0;
		text-wrap: pretty;
	}
</style>
