<script lang="ts">
	import { PROJECT_COLORS, type ProjectColor } from '#lib/ownership';
	import { COLORS, INK_ON } from '#lib/scope';

	let { value, label, usedBy, allUsed, pick }: {
		value: ProjectColor;
		label: string;
		usedBy: (c: ProjectColor) => string[];
		allUsed: boolean;
		pick: (c: ProjectColor) => void;
	} = $props();

	const id = $props.id();
	let options = $state<HTMLDivElement>();
	let swatch = $state<HTMLButtonElement>();
	let focused = $state<ProjectColor>();
	const steps: Record<string, number> = { ArrowRight: 1, ArrowLeft: -1, ArrowDown: 1, ArrowUp: -1 };
	const owners = $derived(usedBy(value));

	function opened(e: ToggleEvent) {
		if (e.newState !== 'open' || !options || !swatch) return;
		const r = swatch.getBoundingClientRect();
		const left = Math.max(8, Math.min(r.left, document.documentElement.clientWidth - options.offsetWidth - 8));
		const top = r.bottom + 4 + options.offsetHeight <= window.innerHeight - 8
			? r.bottom + 4
			: Math.max(8, r.top - options.offsetHeight - 4);
		options.style.left = `${left}px`;
		options.style.top = `${top}px`;
		options.querySelector<HTMLButtonElement>('button[aria-checked="true"]')?.focus();
	}
	function browse(e: KeyboardEvent) {
		const step = steps[e.key];
		if (!step) return;
		e.preventDefault();
		const i = PROJECT_COLORS.indexOf(focused ?? value);
		const next = (i + step + PROJECT_COLORS.length) % PROJECT_COLORS.length;
		options?.querySelectorAll('button')[next]?.focus();
	}
	function choose(c: ProjectColor) {
		options?.hidePopover();
		swatch?.focus();
		if (c !== value) pick(c);
	}
</script>

<button type="button" class="current" bind:this={swatch} popovertarget={id}
	aria-label="{label}: {value.replace('-', ' ')}" aria-describedby={owners.length ? `${id}-warning` : undefined}>
	<span class="swatch" style="background: {COLORS[value]}" aria-hidden="true"></span>{value.replace('-', ' ')}
</button>
<span id="{id}-warning" class="warning" role="status">{owners.length ? `Colour also used by ${owners.join(', ')}.` : ''}</span>
<div {id} popover="auto" class="colors" role="radiogroup" tabindex="-1" aria-label={label} aria-describedby="{id}-keys"
	bind:this={options} onbeforetoggle={(e) => { if (e.newState === 'open') focused = value; }} ontoggle={opened} onkeydown={browse}>
	{#if allUsed}<p class="hint">All project colours are in use. Colours can be shared.</p>{/if}
	{#each PROJECT_COLORS as c (c)}
		{@const users = usedBy(c)}
		<button type="button" role="radio" aria-checked={c === value} tabindex={c === (focused ?? value) ? 0 : -1}
			onfocus={() => (focused = c)} onclick={() => choose(c)}>
			<span class="swatch" style="background: {COLORS[c]}; color: {INK_ON[c]}" aria-hidden="true">{c === value ? '✓' : ''}</span>
			<span>{c.replace('-', ' ')}{#if users.length}<span class="sr-only">, </span><small>Used by {users.join(', ')}</small>{/if}</span>
		</button>
	{/each}
	<span id="{id}-keys" hidden>Use arrow keys to browse colours. Press Enter or Space to choose.</span>
</div>

<style>
	.warning {
		color: var(--warning);
		overflow-wrap: anywhere;
	}
	.warning:empty {
		position: absolute;
	}
	.current {
		transition: none;
	}
	.current:focus-visible {
		outline-color: var(--accent-text);
	}
	.colors {
		position: fixed;
		inset: 0 auto auto 0;
		margin: 0;
		width: min(19rem, calc(100vw - 1rem));
		max-height: min(22rem, 55dvh);
		overflow-y: auto;
		padding: var(--space-2);
		border: 1px solid var(--border-strong);
		border-radius: var(--radius);
		background: var(--surface);
		color: var(--text);
	}
	.colors:popover-open {
		display: grid;
		gap: var(--space-1);
	}
	.colors p {
		margin: 0 0 var(--space-1);
	}
	.colors button {
		padding: var(--space-1) var(--space-2);
		min-width: 0;
		justify-content: flex-start;
		text-align: left;
		white-space: normal;
		overflow-wrap: anywhere;
		box-shadow: none;
		transition: none;
	}
	.colors button:focus-visible {
		outline-color: var(--accent-text);
	}
	.colors small {
		display: block;
		color: var(--muted);
	}
	.colors .swatch {
		display: grid;
		flex: none;
		place-items: center;
		width: 1.5em;
		height: 1.5em;
	}
</style>
