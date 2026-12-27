<script lang="ts">
	// Field check (rack page): a printable QR label of the rack's link, and a report of what
	// differs on site, with a read-only comparison of asset IDs. Nothing is sent or saved.
	import { onDestroy } from 'svelte';
	import { utcDay } from './dates';
	import { fieldReport, LIST_CHARS_MAX, NOTE_MAX, rackLink, reconcile, reportFile, type FieldItem } from './field';
	import { plural } from './text';

	let { rack, contents, where, ready }: { rack: { id: number; name: string }; contents: FieldItem[]; where: string; ready: boolean } = $props();

	const link = $derived(rackLink(location.origin, rack.id));
	let qr = $state('');
	let qrError = $state('');
	let note = $state('');
	let pasted = $state('');
	const result = $derived(ready && pasted.trim() ? reconcile(rack.id, contents, pasted) : null);

	async function showLabel(e: Event) {
		if (!(e.currentTarget as HTMLDetailsElement).open || qr) return;
		try {
			const { toDataURL } = await import('qrcode');
			qr = await toDataURL(link, { errorCorrectionLevel: 'M', margin: 4, width: 256 });
			qrError = '';
		} catch {
			qrError = 'The QR code could not be drawn. Print the link below instead.';
		}
	}

	// Only the label prints: the page hides the rest while this class is on.
	const unmark = () => document.documentElement.classList.remove('print-field-label');
	function printLabel() {
		document.documentElement.classList.add('print-field-label');
		addEventListener('afterprint', unmark, { once: true });
		print();
	}
	onDestroy(unmark);

	function download() {
		const text = fieldReport({ rack, where, link, at: new Date(), note, result });
		const a = document.createElement('a');
		a.href = URL.createObjectURL(new Blob([text], { type: 'text/plain;charset=utf-8' }));
		a.download = reportFile(rack.name, utcDay());
		a.click();
		setTimeout(() => URL.revokeObjectURL(a.href));
	}
</script>

{#snippet list(title: string, rows: string[])}
	{#if rows.length}
		<h3>{title} <span class="tabular">({rows.length})</span></h3>
		<ul>{#each rows as row, i (i)}<li class="mono">{row}</li>{/each}</ul>
	{/if}
{/snippet}

<section class="card" aria-labelledby="field-check">
	<h2 id="field-check">Field check</h2>
	<details ontoggle={showLabel}>
		<summary>Rack label</summary>
		<div class="label" data-field-label>
			{#if qr}<img src={qr} alt="QR code linking to rack {rack.name}" width="128" height="128" />{/if}
			<div>
				<p class="mono name">{rack.name}</p>
				<p class="mono url">{link}</p>
				<p>Scan with the phone camera to open this rack. Sign-in required.</p>
			</div>
		</div>
		{#if qrError}<p role="alert">{qrError}</p>{/if}
		<button type="button" onclick={printLabel} disabled={!qr && !qrError}>Print label</button>
	</details>
	<details>
		<summary>Report a difference</summary>
		<p class="hint">Nothing here changes the plan. Download the report and send it to support.</p>
		<div class="fields">
			<label>What differs
				<textarea bind:value={note} maxlength={NOTE_MAX} rows="3" placeholder="Item missing at U12, cable unlabelled…"></textarea>
			</label>
			<label>Asset IDs seen, one per line
				<textarea class="mono" bind:value={pasted} maxlength={LIST_CHARS_MAX} rows="5" spellcheck="false" autocomplete="off" disabled={!ready}></textarea>
			</label>
		</div>
		<!-- Always in the page, so a screen reader hears each new comparison. -->
		<p role="status" class:hint={!result} data-field-status>
			{#if !ready}The comparison waits for the rack contents.
			{:else if result}
				<span class="tabular">{result.matched.length}</span> matched,
				<span class="tabular">{result.missing.length}</span> missing,
				<span class="tabular">{result.unexpected.length}</span> unexpected,
				<span class="tabular">{plural(result.duplicates.length, 'duplicate')}</span>,
				<span class="tabular">{plural(result.errors.length, 'invalid line')}</span>,
				<span class="tabular">{result.unidentified.length}</span> without asset tag.
			{/if}
		</p>
		{#if result}
			<div class="result" data-field-result>
				{@render list('Missing: planned here, not seen', result.missing.map((e) => `${e.id} · ${e.item.item.name}`))}
				{@render list('Unexpected: seen, not planned here', result.unexpected)}
				{@render list('Duplicates', result.duplicates.map((d) => `${d.id} · ${d.count}× in the ${d.where === 'list' ? 'list' : 'plan'}`))}
				{@render list('Invalid lines', result.errors.map((e) => `line ${e.line} · ${e.text} · ${e.reason}`))}
				{@render list('No asset tag', result.unidentified.map((p) => p.item.name))}
				{#if result.ignored}<p class="hint"><span class="tabular">{plural(result.ignored, 'line')}</span> past the limit ignored.</p>{/if}
			</div>
		{:else if ready}<p class="hint">Asset IDs are read from tags such as <code>asset-SN1234</code> on the mounted items.</p>{/if}
		<button type="button" onclick={download} disabled={!note.trim() && !result}>Download report</button>
	</details>
</section>

<style>
	.card > h2 { margin-top: 0; }
	details + details { margin-top: var(--space-3); }
	details > :not(summary) { margin-top: var(--space-3); }
	/* The label is paper in every theme: it is printed and scanned. */
	.label {
		display: flex;
		flex-wrap: wrap;
		align-items: center;
		gap: var(--space-3);
		max-width: 24rem;
		padding: var(--space-3);
		background: var(--paper);
		color: var(--plan-paper-ink);
		border: 1px solid var(--paper-frame);
		border-radius: var(--radius-xs);
	}
	.label > div { flex: 1 1 10rem; min-width: 0; }
	.label p { margin: 0; }
	.name { font-size: 1.2em; }
	.url { font-size: 0.85em; overflow-wrap: anywhere; }
	.fields { display: flex; flex-wrap: wrap; gap: var(--space-3); }
	.fields label { flex: 1 1 18rem; display: grid; }
	.result ul { margin: 0; padding-left: var(--space-5); overflow-wrap: anywhere; }
	.result h3 { margin: var(--space-3) 0 var(--space-1); font-size: 0.95rem; }
	@media print {
		/* One page: each sibling off the path to the label goes; the path itself keeps flowing. */
		:global(html.print-field-label :has([data-field-label]) > :not([data-field-label], :has([data-field-label]))) { display: none; }
		/* The path's own boxes (page, shell, main, card) would add padding, frames and a dark fill. */
		:global(html.print-field-label :has([data-field-label])) {
			min-height: 0;
			max-width: none;
			margin: 0;
			padding: 0;
			border: 0;
			box-shadow: none;
			background: none;
		}
		:global(html.print-field-label) .label { margin: 0; break-inside: avoid; }
	}
</style>
