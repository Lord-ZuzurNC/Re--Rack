<script lang="ts">
	// A free-form tag field (DESIGN §4): each tag is a chip. A space (or comma, Enter,
	// leaving the field) ends the word being typed and makes it a chip, so no tag ever holds
	// a space; Backspace on an empty field takes the last chip back for editing.
	import { takeTags } from '#lib/ownership';

	let {
		tags = $bindable([]),
		label = 'Tags',
		placeholder = '',
		describedby
	}: { tags: string[]; label?: string; placeholder?: string; describedby?: string } = $props();

	const id = $props.id();
	let draft = $state('');

	const add = (more: string[]) => (tags = [...tags, ...more.filter((t) => !tags.includes(t))]);
	function take(text: string) {
		const { tags: done, rest } = takeTags(text);
		add(done);
		draft = rest;
	}
	function key(e: KeyboardEvent) {
		if (e.key === 'Enter' && draft !== '') {
			e.preventDefault(); // commits the word, does not submit the form yet
			take(`${draft} `);
		} else if (e.key === 'Backspace' && draft === '' && tags.length) {
			e.preventDefault();
			draft = tags.at(-1)!;
			tags = tags.slice(0, -1);
		}
	}
</script>

<span class="tag-input">
	<label for={id}>{label}</label>
	<span class="chips">
		{#each tags as t (t)}
			<span class="chip"><code>{t}</code><button type="button" aria-label="Remove tag {t}" onclick={() => (tags = tags.filter((x) => x !== t))}>×</button></span>
		{/each}
		<input {id} {placeholder} aria-describedby={describedby} autocomplete="off" bind:value={draft} oninput={() => take(draft)} onkeydown={key} onblur={() => take(`${draft} `)} />
	</span>
</span>

<style>
	/* Caption above, then a box that looks like one input: the chips and the typing field. */
	.tag-input {
		display: inline-flex;
		flex-direction: column;
		gap: var(--space-1);
		font-size: 0.85em;
		font-weight: 550;
		color: var(--muted);
	}
	.chips {
		display: inline-flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-1);
		min-height: 2.25rem;
		padding: 0.2rem 0.3rem;
		border: 1px solid var(--border-strong);
		border-radius: var(--radius-sm);
		background: var(--surface);
		box-shadow: var(--shadow-sm);
		font-size: 14px;
		font-weight: 400;
		color: var(--text);
	}
	.chips:focus-within {
		border-color: var(--accent);
		box-shadow: var(--ring);
	}
	.chip {
		display: inline-flex;
		align-items: center;
		border: 1px solid var(--border);
		border-radius: 999px;
		padding: 0 0 0 0.2em;
		background: var(--surface-2);
	}
	.chip code {
		border: none;
		background: none;
		padding: 0 0.2em;
	}
	.chip button {
		border: none;
		background: none;
		box-shadow: none;
		padding: 0 0.45em;
		color: var(--muted);
	}
	.chip button:hover {
		color: var(--danger);
	}
	.chips input {
		flex: 1;
		min-width: 6em;
		height: auto;
		min-height: 0;
		padding: 0.2rem;
		border: none;
		box-shadow: none;
		background: none;
	}
	.chips input:focus-visible {
		box-shadow: none;
	}
</style>
