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
	.chips {
		display: inline-flex;
		flex-wrap: wrap;
		align-items: center;
		gap: 0.25em;
		margin-left: 0.25em;
	}
	.chip {
		display: inline-flex;
		align-items: center;
		border: 1px solid #bbb;
		border-radius: 0.25em;
		padding: 0 0 0 0.3em;
		background: #f2f2f2;
	}
	.chip button {
		border: none;
		background: none;
		padding: 0 0.3em;
		cursor: pointer;
	}
</style>
