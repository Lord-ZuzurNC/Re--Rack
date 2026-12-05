<script lang="ts">
	// About (DESIGN §13): the tool's name, its repository and the running version.
	import { APP_NAME, REPO_URL, VERSION } from '#lib/about';

	// A build past its tag reads "0.4.4b-6-g938b0ef": the tag stays plain, the commits-past
	// suffix is shown muted.
	const [, tag, past] = VERSION.match(/^([^-]+)(-.+)?$/) ?? [, VERSION];
</script>

<svelte:head><title>About - {APP_NAME}</title></svelte:head>

<main>
	<h1>About {APP_NAME}</h1>
	<dl class="card">
		<dt>Tool</dt>
		<dd data-about="name">{APP_NAME}: rack and room space reservation, before delivery.</dd>
		<dt>Version</dt>
		<dd data-about="version" class="tabular">{tag}{#if past}<span class="muted past">{past}</span>{/if}</dd>
		<dt>Source</dt>
		<dd><a data-about="repo" href={REPO_URL} rel="noopener noreferrer" target="_blank">{REPO_URL}</a> (MIT license)</dd>
	</dl>
</main>

<style>
	dl {
		max-width: 40rem;
	}
	.past {
		font-size: smaller;
	}
	dd:last-child {
		margin-bottom: 0;
	}
</style>
