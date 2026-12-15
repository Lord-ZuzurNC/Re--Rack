<script lang="ts">
	// A free-form tag field (SPEC §4): each tag is a chip. A space (or comma, Enter,
	// leaving the field) ends the word being typed and makes it a chip, so no tag ever holds
	// a space; Backspace on an empty field takes the last chip back for editing.
	import { api } from '#lib/api';
	import { nearTag, takeTags, type TagUse } from '#lib/ownership';

	let {
		tags = $bindable([]),
		label = 'Tags',
		placeholder = '',
		describedby,
		projectTags = [],
		allowInternal = false
	}: { tags: string[]; label?: string; placeholder?: string; describedby?: string; projectTags?: string[]; allowInternal?: boolean } = $props();

	const id = $props.id();
	let input: HTMLInputElement;
	let draft = $state('');
	let known = $state<string[]>([]);
	let requested = false;
	const catalog = $derived([...new Set([...known, ...projectTags])].sort());
	const suggestions = $derived(catalog.filter((tag) => !tags.includes(tag) && (allowInternal || tag !== 'internal')));
	const warnings = $derived([...new Set([...tags, draft])].flatMap((word) => {
		const match = nearTag(word, catalog);
		return match ? [{ word, match }] : [];
	}));

	async function discover() {
		if (requested) return;
		requested = true;
		try {
			const uses = await api<TagUse[]>('GET', 'tags');
			known = uses.map(({ tag }) => tag).filter((tag) => !tag.includes('::') && !tag.includes(','));
		} catch {
			requested = false; // suggestions are optional and can retry on focus
		}
	}

	const add = (more: string[]) => (tags = [...new Set([...tags, ...more])]);
	function remove(tag: string) {
		tags = tags.filter((t) => t !== tag);
		input.focus();
	}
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
			<span class="chip"><code class="mono">{t}</code><button type="button" aria-label="Remove tag {t}" title="Remove tag {t}" onclick={() => remove(t)}>×</button></span>
		{/each}
		<input {id} {placeholder} list="{id}-suggestions" aria-describedby={[describedby, `${id}-warning`].filter(Boolean).join(' ')}
			autocomplete="off" spellcheck="false" autocapitalize="off" bind:this={input} value={draft} onfocus={discover}
			oninput={(e) => { take(e.currentTarget.value); e.currentTarget.value = draft; }} onkeydown={key} onblur={() => take(`${draft} `)} />
	</span>
	<datalist id="{id}-suggestions">
		{#each suggestions as tag (tag)}<option value={tag}></option>{/each}
	</datalist>
	<span class="warnings" id="{id}-warning" role="status">
		{#each warnings as { word, match } (word)}
			<span><code class="mono">{word}</code> is similar to <code class="mono">{match}</code>.</span>
		{/each}
	</span>
</span>

<style>
	/* Caption above, then a box that looks like one input: the chips and the typing field. */
	.tag-input {
		display: inline-flex;
		flex-direction: column;
		min-width: 0;
		max-width: 100%;
	}
	.tag-input label {
		margin-bottom: var(--space-1);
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
		max-width: 100%;
		min-width: 0;
		border: 1px solid var(--border);
		border-radius: 999px;
		padding: 0 0 0 0.2em;
		background: var(--surface-2);
	}
	.chip code {
		border: none;
		background: none;
		padding: 0 0.2em;
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.chip button {
		border: none;
		background: none;
		box-shadow: none;
		padding: 0;
		flex: none;
		min-width: 24px;
		min-height: 24px;
		color: var(--muted);
	}
	@media (pointer: coarse) {
		.chip button {
			min-width: 44px;
			min-height: 44px;
		}
	}
	.warnings {
		display: grid;
		overflow-wrap: anywhere;
	}
	.warnings:not(:empty) {
		margin-top: var(--space-1);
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
		outline: 2px solid var(--accent-text);
		outline-offset: 1px;
		box-shadow: none;
	}
	.chip button:focus-visible {
		outline-color: var(--accent-text);
	}
	@media (pointer: coarse) {
		.chips input {
			min-height: 44px;
		}
	}
</style>
