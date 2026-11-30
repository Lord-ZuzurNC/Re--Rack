<script lang="ts">
	// About (DESIGN §13): the tool's name, its repository and the running version.
	import { APP_NAME, REPO_URL, VERSION } from '#lib/about';
</script>

<svelte:head><title>About - {APP_NAME}</title></svelte:head>

<main>
	<h1>About {APP_NAME}</h1>
	<dl>
		<dt>Tool</dt>
		<dd data-about="name">{APP_NAME}: rack and room space reservation, before delivery.</dd>
		<dt>Version</dt>
		<dd data-about="version" class="tabular">{VERSION}</dd>
		<dt>Source</dt>
		<dd><a data-about="repo" href={REPO_URL} rel="noopener noreferrer" target="_blank">{REPO_URL}</a> (MIT license)</dd>
	</dl>
</main>

<style>
	dt {
		font-weight: bold;
		margin-top: 0.5em;
	}
	dd {
		margin-left: 0;
	}
	.tabular {
		font-variant-numeric: tabular-nums;
	}
</style>
