<script lang="ts">
	// "New object" from a list page (SPEC §10): a button opening a modal that creates one
	// object of the list's kinds, with only the fields that kind has. Where it goes is part
	// of the same form, since an object must sit somewhere (SPEC §3): a rack (then its
	// depth, rail and U position, SPEC §7), a stock-area, a table, a power-socket. The
	// server holds every rule; its rejection shows in the modal. Once created, the object's
	// own page opens. A rack (the Racks list) goes in an empty rack-space or a stock-area,
	// with its height and shape instead of the mount and power fields.
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { api } from '#lib/api';
	import Icon from '#lib/Icon.svelte';
	import MountFields from '#lib/MountFields.svelte';
	import { ownerFields, ownerLabel, type Project } from '#lib/ownership';
	import { POWER_UNITS, powerFields, type Unit } from '#lib/power';
	import { mountFields, newMountForm, type Kind, type RackSlot } from '#lib/rack';
	import { KIND_LABELS, HOLDERS, OBJ_PATHS, objectHref, RACK_HOLDERS, SHAPES, type ObjKind, type Obj, type Places } from '#lib/scope';
	import { errorText, named } from './text';
	import Callout from './Callout.svelte';
	import { say } from './notice.svelte';

	type NewKind = ObjKind;
	const holders = (k: NewKind) => (k === 'rack' ? RACK_HOLDERS : HOLDERS[k]);
	let {
		kinds,
		label,
		racks,
		places,
		projects,
		preset = null,
		trigger,
		checkPlacement,
		oncreated
	}: {
		kinds: NewKind[]; // what this list creates; one kind needs no picker
		label: string; // e.g. "rackable object"
		racks: Obj[];
		places: Places;
		projects: Project[];
		trigger?: string;
		checkPlacement?: (kind: Kind, mount: ReturnType<typeof newMountForm>) => { message: string; blocked: boolean; suggestedU?: number };
		oncreated?: (kind: NewKind, item: { id: number }) => Promise<void>;
		preset?: ({ where: string } & RackSlot) | null; // "Mount here" on a rack's free U (SPEC §7): opens on it
	} = $props();

	let dialog: HTMLDialogElement;
	let more = $state(false);
	// svelte-ignore state_referenced_locally: the list's kinds never change under an open page
	let kind = $state<NewKind>(kinds[0]);
	let name = $state('');
	let where = $state(''); // "<container kind>:<id>"
	let owner = $state(''); // '' takes the rack's project; see ownerFields
	let m = $state(newMountForm());
	let powerMode = $state('single');
	let powerValue = $state<number | null>(null);
	let powerUnit = $state<Unit>('W');
	let height = $state(42);
	let shape = $state('4-posts');
	let error = $state('');
	let busy = $state(false);

	function show() {
		if (preset) {
			more = false;
			where = preset.where;
			m.uPosition = preset.u;
			m.rail = preset.rail;
			m.depth = 'half';
			m.mountMode = 'rack-u';
		}
		dialog.showModal();
	}
	onMount(() => { if (preset && !trigger) show(); });

	const placement = $derived(checkPlacement?.(kind as Kind, m));
	const rack = $derived(where.startsWith('rack:') ? racks.find((r) => `rack:${r.id}` === where) : undefined);
	// Only a rack hands its project down to what is created in it.
	const position = $derived(kind === 'power-supply' && m.mountMode === '0u' ? 'on the frame' :
		`at U${m.uPosition ?? '…'} (${kind === 'power-supply' ? 'rear' : m.depth === 'full' ? 'both rails' : m.rail})`);
	const inherited = $derived(rack?.project_id ?? null);
	// A rack-space holds one rack: only the empty ones are offered.
	const targets = (h: string) =>
		h === 'rack' ? racks : h === 'rack-space' ? (places[h] ?? []).filter((s) => !racks.some((r) => r.parent_type === h && r.parent_id === s.id)) : (places[h] ?? []);

	function pickKind() {
		if (!holders(kind).includes(where.split(':')[0])) where = '';
	}

	async function create(e: SubmitEvent) {
		e.preventDefault();
		if (busy || placement?.blocked) return;
		const [parent_type, pid] = where.split(':');
		const body = {
			name,
			parent_type,
			parent_id: Number(pid),
			...ownerFields(owner),
			...(kind === 'rack'
				? { height, shape }
				: {
						...(kind !== 'non-rack-equipment' && mountFields(kind as Kind, m, !!rack)),
						...powerFields(kind, powerMode, powerValue, powerUnit)
					})
		};
		try {
			[error, busy] = ['', true];
			const item = await api<{ id: number }>('POST', OBJ_PATHS[kind], body);
			say(trigger ? `${name} mounted ${position}.` : `${name} created.`);
			if (oncreated) {
				dialog.close();
				name = '';
				await oncreated(kind, item);
			} else await goto(objectHref({ kind, item }));
		} catch (err) {
			error = errorText(err);
		} finally {
			busy = false;
		}
	}
</script>

<button type="button" data-new data-mount={trigger ? true : undefined} onclick={show}>{#if trigger}{trigger}{:else}<Icon name="plus" size={16} /> New {label}{/if}</button>

<!-- Escape waits for the POST: its answer still navigates or reports into this dialog. -->
<dialog bind:this={dialog} aria-labelledby="new-object-title" aria-busy={busy} oncancel={(e) => { if (busy) e.preventDefault(); }}>
	<form onsubmit={create} aria-label="New {label}">
		<h2 id="new-object-title">{#if trigger}Mount in {rack?.name} {position}{:else}New {label}{/if}</h2>
		{#if kinds.length > 1}
			<label>
				Kind
				<select bind:value={kind} onchange={pickKind}>
					{#each kinds as k (k)}<option value={k}>{KIND_LABELS[k]}</option>{/each}
				</select>
			</label>
		{/if}
		<label>Name <input required bind:value={name} /></label>
		{#if !trigger}
		<label>
			Where
			<select required bind:value={where}>
				<option value="" disabled>pick where it goes</option>
				{#each holders(kind) as h (h)}
					<optgroup label={h}>
						{#each targets(h) as c (c.id)}
							<option value="{h}:{c.id}">{named(h, c.name)}{h === 'rack' ? ` (${(c as Obj).height}U, ${(c as Obj).shape})` : ''}</option>
						{/each}
					</optgroup>
				{/each}
			</select>
		</label>
		{/if}
		{#if kind === 'rack'}
			<label>Height (U) <input type="number" required min="6" max="48" bind:value={height} /></label>
			<label>Shape <select bind:value={shape}>{#each SHAPES as sh (sh)}<option>{sh}</option>{/each}</select></label>
		{:else if kind !== 'non-rack-equipment'}<MountFields section={trigger ? 'height' : 'all'} kind={kind as Kind} bind:form={m} rack={rack as { height: number; shape: string } | undefined} mounted={!!rack} />{/if}
		<label>
			Project
			<select required={inherited === null} bind:value={owner}>
				<option value="" disabled={inherited === null}>{inherited === null ? 'pick a project' : `the rack's: ${ownerLabel(inherited, projects)}`}</option>
				{#each projects as p (p.id)}<option value={String(p.id)}>{p.project_name} ({p.tag})</option>{/each}
				<option value="internal">none, internal (admin only)</option>
			</select>
		</label>
		{#snippet powerInputs()}
		{#if kind !== 'rack'}
		<label>Power input <select bind:value={powerMode}><option value="single">single (1 cable)</option><option value="redundant">redundant (1-2 cables)</option></select></label>
		<label>
			{kind === 'power-supply' ? 'Maximum draw' : 'Power draw'}
			<input type="number" min="0" step="any" placeholder="optional" bind:value={powerValue} />
		</label>
		<label>Unit <select bind:value={powerUnit}>{#each POWER_UNITS as u (u)}<option>{u}</option>{/each}</select></label>
		{/if}
		{/snippet}
		{#if trigger}
			{#if kind === 'power-supply' && m.mountMode === 'rack-u'}
				<p>Power supplies use the rear rail. Choose More to mount on the frame instead.</p>
			{/if}
			<details bind:open={more}>
				<summary>More</summary>
				<div class="row">
					<MountFields section="more" kind={kind as Kind} bind:form={m} rack={rack as { height: number; shape: string }} />
					{@render powerInputs()}
				</div>
			</details>
		{:else}
			{@render powerInputs()}
		{/if}
		{#if placement?.message}<p class="warning" role="status">{placement.message}</p>{/if}
		{#if placement?.suggestedU !== undefined}
			<button type="button" onclick={() => (m.uPosition = placement!.suggestedU!)}>Use U{placement.suggestedU}</button>{/if}
		<Callout bind:text={error} />
		<p class="row actions">
			<button disabled={busy || placement?.blocked}>{busy ? 'Creating…' : 'Create'}</button>
			<button type="button" disabled={busy} onclick={() => dialog.close()}>Cancel</button>
		</p>
	</form>
</dialog>

<style>
	details { flex-basis: 100%; min-width: 0; }
	details .row { margin-top: var(--space-2); }
	.warning { color: var(--warning-text); background: var(--warning-soft); padding: var(--space-2); }
</style>
