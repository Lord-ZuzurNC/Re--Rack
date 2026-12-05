<script lang="ts">
	// About (DESIGN §13): the tool's name, its repository and the running version.
	import { APP_NAME, COMMIT, REPO_URL, VERSION } from '#lib/about';
</script>

<svelte:head><title>About - {APP_NAME}</title></svelte:head>

<main>
	<h1>About <span class="mono">Re<span class="sep">::</span>Rack</span></h1>
	<dl class="card">
		<dt>Tool</dt>
		<dd data-about="name">{APP_NAME}: rack and room space reservation, before delivery.</dd>
		<dt>Version</dt>
		<dd data-about="version" class="tabular">{VERSION}{#if COMMIT}{' '}<span class="muted commit" data-about="commit">commit {COMMIT}</span>{/if}</dd>
		<dt>Source</dt>
		<dd><a data-about="repo" href={REPO_URL} rel="noopener noreferrer" target="_blank">{REPO_URL}</a> (MIT license)</dd>
	</dl>
</main>

<style>
	.sep {
		color: var(--accent);
	}
	dl {
		max-width: 40rem;
	}
	.commit {
		font-size: smaller;
	}
	dd:last-child {
		margin-bottom: 0;
	}
</style>
