<script lang="ts">
	// The fields of a server, equipment or power-supply that depend on its kind (SPEC §7),
	// shared by every form that creates or moves one. Depth is `full` (the whole rack depth,
	// both rails: only a U position to pick) or `half` (one rail's depth: then which rail).
	// `mounted` is whether it goes in a rack, `rack` that rack when known (its limits);
	// `placeOnly` leaves out what a move cannot change (height, depth, outlets); `fixedPlace`,
	// what only a move changes (rail, U position, mount), for editing an object where it is
	// (`pickRail`: but a full-depth one going half picks the rail it keeps).
	import { SOCKET_TYPES, type Kind, type MountForm } from '#lib/rack';

	let {
		kind,
		form = $bindable(),
		rack = null,
		mounted = true,
		placeOnly = false,
		fixedPlace = false,
		pickRail = false,
		section = 'all',
		invalidEdit = ''
	}: {
		kind: Kind;
		form: MountForm;
		rack?: { height: number; shape: string } | null;
		mounted?: boolean;
		placeOnly?: boolean;
		fixedPlace?: boolean;
		pickRail?: boolean; // a full-depth item edited in place: going half needs a rail
		section?: 'height' | 'more' | 'all';
		invalidEdit?: string;
	} = $props();
	const twoPosts = $derived(mounted && rack?.shape === '2-posts');
</script>

{#if !placeOnly && section !== 'more'}
	<label>Height (U) <input id={fixedPlace ? 'object-height' : undefined} aria-invalid={invalidEdit === 'object-height' || undefined} aria-describedby={invalidEdit === 'object-height' ? 'object-height-error' : undefined} type="number" required min="1" max={kind === 'server' ? 5 : undefined} step="1" bind:value={form.size} />{#if invalidEdit === 'object-height'}<span class="field-error" id="object-height-error">Enter a whole number {kind === 'server' ? 'from 1 to 5' : 'of at least 1'}.</span>{/if}</label>
{/if}
{#if section !== 'height'}
{#if kind === 'power-supply'}
	{#if !placeOnly}
		<label>Outlets <input id={fixedPlace ? 'object-outlets' : undefined} aria-invalid={invalidEdit === 'object-outlets' || undefined} aria-describedby={invalidEdit === 'object-outlets' ? 'object-outlets-error' : undefined} type="number" required min="1" bind:value={form.outlets} />{#if invalidEdit === 'object-outlets'}<span class="field-error" id="object-outlets-error">Enter at least one outlet.</span>{/if}</label>
		<label>Socket type <select aria-label="Socket type" bind:value={form.socketType}>{#each SOCKET_TYPES as t (t)}<option>{t}</option>{/each}</select></label>
	{/if}
	{#if mounted && !fixedPlace}
		<label>Mount <select aria-label="Mount" bind:value={form.mountMode}><option value="rack-u">rear rail, at a U position</option><option value="0u">0U, on the frame</option></select></label>
	{/if}
{:else}
	{#if !placeOnly}
		<label>
			Depth
			<select aria-label="Depth" bind:value={form.depth}>
				<option value="half">half (front or rear)</option>
				<option value="full" disabled={twoPosts}>full (front and rear)</option>
			</select>
		</label>
	{/if}
	{#if mounted && form.depth === 'half' && (!fixedPlace || pickRail)}
		<label>Rail <select aria-label="Rail" bind:value={form.rail}><option>front</option><option disabled={twoPosts}>rear</option></select></label>
	{/if}
{/if}
{#if mounted && !fixedPlace && (kind !== 'power-supply' || form.mountMode === 'rack-u')}
	<label>U position <input class="mono tabular" type="number" required min="1" max={rack ? rack.height - form.size + 1 : undefined} step="0.5" bind:value={form.uPosition} /></label>
{/if}
{/if}
