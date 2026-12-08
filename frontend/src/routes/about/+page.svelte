<script lang="ts">
	// About (SPEC §13): the tool's name, its repository and the running version, then the
	// changelog, newest release first.
	import { APP_NAME, COMMIT, REPO_URL, VERSION } from '#lib/about';
	import { CHANGELOG } from '#lib/changelog';
	import { formatDate } from '#lib/dates';
</script>

<svelte:head><title>About - {APP_NAME}</title></svelte:head>

<main>
	<h1>About <span class="mono">Re<span class="sep">::</span>Rack</span></h1>
	<dl class="card">
		<dt>Tool</dt>
		<dd data-about="name">{APP_NAME}: rack and room space reservation, before delivery.</dd>
		<dt>Version</dt>
		<dd data-about="version"><span class="mono">{VERSION}</span>{#if COMMIT}{' '}<span class="muted commit" data-about="commit">commit {COMMIT}</span>{/if}</dd>
		<dt>Source</dt>
		<dd><a data-about="repo" href={REPO_URL} rel="noopener noreferrer" target="_blank">{REPO_URL}</a> (MIT license)</dd>
	</dl>
	<section class="card" aria-labelledby="changelog">
		<h2 id="changelog">Changelog</h2>
		<ol data-about="changelog">
			{#each CHANGELOG as r (r.version)}
				<li>
					<span class="mono tabular">{r.version}</span>
					<time class="muted tabular" datetime={r.date}>{formatDate(r.date)}</time>
					<p>{r.summary}</p>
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
	li + li {
		margin-top: 0.75rem;
	}
	time {
		margin-left: 0.5rem;
	}
	li p {
		margin: 0.25rem 0 0;
		text-wrap: pretty;
	}
</style>
