<script lang="ts">
	// The Re::Rack symbol: two brackets around a 2×2 grid, the lower-right square only
	// outlined, a space reserved for hardware not yet arrived. In the text color, so `color`
	// themes it. Decorative: the wordmark or a label beside it names the app.
	// At 24 px and below (the sidebar) the 100-unit geometry blurs its outline into a smudge, so
	// it is drawn on a 24-px grid instead: same layout, whole-pixel edges, a 1-px ring.
	let { size = 24 }: { size?: number } = $props();
</script>

{#if size <= 24}
	<svg viewBox="0 0 24 24" width={size} height={size} aria-hidden="true" fill="currentColor" fill-rule="evenodd" shape-rendering="crispEdges">
		<path d="M1 2h5v2h-3v16h3v2h-5z M23 2h-5v2h3v16h-3v2h5z M6 6h5v5h-5z M13 6h5v5h-5z M6 13h5v5h-5z M13 13h5v5h-5z M14 14v3h3v-3z" />
	</svg>
{:else}
	<svg viewBox="0 0 100 100" width={size} height={size} aria-hidden="true" fill="currentColor">
		<path d="M4 10 H27 V19 H13 V81 H27 V90 H4Z M96 10 H73 V19 H87 V81 H73 V90 H96Z" />
		<rect x="27" y="27" width="19" height="19" rx="1" />
		<rect x="54" y="27" width="19" height="19" rx="1" />
		<rect x="27" y="54" width="19" height="19" rx="1" />
		<rect x="55.5" y="55.5" width="16" height="16" rx="1" fill="none" stroke="currentColor" stroke-width="3" />
	</svg>
{/if}
