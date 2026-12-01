<script lang="ts">
	// One icon of lib/icons.ts as an inline SVG in the text color (DESIGN §13). Decorative:
	// whatever carries it (a link's label, a button's aria-label) names it.
	import { ICONS, type IconName } from '#lib/icons';

	let { name, size = 18 }: { name: IconName; size?: number } = $props();
</script>

<svg viewBox="0 0 24 24" width={size} height={size} aria-hidden="true" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d={ICONS[name]} /></svg>
