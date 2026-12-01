<script lang="ts">
	// "New object" from a list page (DESIGN §10): a button opening a modal that creates one
	// object of the list's kinds, with only the fields that kind has. Where it goes is part
	// of the same form, since an object must sit somewhere (DESIGN §3): a rack (then its
	// depth, rail and U position, DESIGN §7), a stock-area, a table, a power-socket. The
	// server holds every rule; its rejection shows in the modal. Once created, the object's
	// own page opens.
	import { goto } from '$app/navigation';
	import { api } from '#lib/api';
	import Icon from '#lib/Icon.svelte';
	import MountFields from '#lib/MountFields.svelte';
	import { ownerFields, ownerLabel, type Project } from '#lib/ownership';
	import { POWER_UNITS, powerFields, type Unit } from '#lib/power';
	import { mountFields, newMountForm, type Kind } from '#lib/rack';
	import { HOLDERS, OBJ_PATHS, objectHref, type Obj, type Places } from '#lib/scope';

	type NewKind = keyof typeof HOLDERS;
	let {
		kinds,
		label,
		racks,
		places,
		projects
	}: {
		kinds: NewKind[]; // what this list creates; one kind needs no picker
		label: string; // e.g. "rackable object"
		racks: Obj[];
		places: Places;
		projects: Project[];
	} = $props();

	let dialog: HTMLDialogElement;
	// svelte-ignore state_referenced_locally: the list's kinds never change under an open page
	let kind = $state<NewKind>(kinds[0]);
	let name = $state('');
	let where = $state(''); // "<container kind>:<id>"
	let owner = $state(''); // '' takes the rack's project; see ownerFields
	let m = $state(newMountForm());
	let powerMode = $state('single');
	let powerValue = $state<number | null>(null);
	let powerUnit = $state<Unit>('W');
	let error = $state('');
	let busy = $state(false);

	const rack = $derived(where.startsWith('rack:') ? racks.find((r) => `rack:${r.id}` === where) : undefined);
	// Only a rack hands its project down to what is created in it.
	const inherited = $derived(rack?.project_id ?? null);
	const targets = (h: string) => (h === 'rack' ? racks : (places[h] ?? []));

	function pickKind() {
		if (!HOLDERS[kind].includes(where.split(':')[0])) where = '';
	}

	async function create(e: SubmitEvent) {
		e.preventDefault();
		const [parent_type, pid] = where.split(':');
		const body = {
			name,
			parent_type,
			parent_id: Number(pid),
			...ownerFields(owner),
			...(kind !== 'non-rack-equipment' && mountFields(kind as Kind, m, !!rack)),
			...powerFields(kind, powerMode, powerValue, powerUnit)
		};
		try {
			[error, busy] = ['', true];
			const item = await api<{ id: number }>('POST', OBJ_PATHS[kind], body);
			await goto(objectHref({ kind, item }));
		} catch (err) {
			error = String(err);
		} finally {
			busy = false;
		}
	}
</script>

<button type="button" class="primary" data-new onclick={() => dialog.showModal()}><Icon name="plus" size={16} /> New {label}</button>

<dialog bind:this={dialog} aria-labelledby="new-object-title">
	<form onsubmit={create} aria-label="New {label}">
		<h2 id="new-object-title">New {label}</h2>
		{#if kinds.length > 1}
			<label>
				Kind
				<select bind:value={kind} onchange={pickKind}>
					{#each kinds as k (k)}<option>{k}</option>{/each}
				</select>
			</label>
		{/if}
		<label>Name <input required bind:value={name} /></label>
		<label>
			Where
			<select required bind:value={where}>
				<option value="" disabled>pick where it goes</option>
				{#each HOLDERS[kind] as h (h)}
					<optgroup label={h}>
						{#each targets(h) as c (c.id)}
							<option value="{h}:{c.id}">{h} {c.name}{h === 'rack' ? ` (${(c as Obj).height}U, ${(c as Obj).shape})` : ''}</option>
						{/each}
					</optgroup>
				{/each}
			</select>
		</label>
		{#if kind !== 'non-rack-equipment'}<MountFields kind={kind as Kind} bind:form={m} rack={rack as { height: number; shape: string } | undefined} mounted={!!rack} />{/if}
		<label>
			Project
			<select required={inherited === null} bind:value={owner}>
				<option value="" disabled={inherited === null}>{inherited === null ? 'pick a project' : `the rack's: ${ownerLabel(inherited, projects)}`}</option>
				{#each projects as p (p.id)}<option value={String(p.id)}>{p.project_name} ({p.tag})</option>{/each}
				<option value="internal">none, internal (admin only)</option>
			</select>
		</label>
		<label>Power input <select bind:value={powerMode}><option value="single">single (1 cable)</option><option value="redundant">redundant (1-2 cables)</option></select></label>
		<label>
			{kind === 'power-supply' ? 'Maximum draw' : 'Power usage'}
			<input type="number" min="0" step="any" placeholder="optional" bind:value={powerValue} />
		</label>
		<label>Unit <select bind:value={powerUnit}>{#each POWER_UNITS as u (u)}<option>{u}</option>{/each}</select></label>
		{#if error}<p role="alert">{error}</p>{/if}
		<p class="row actions">
			<button disabled={busy}>Create</button>
			<button type="button" onclick={() => dialog.close()}>Cancel</button>
		</p>
	</form>
</dialog>

<style>
	dialog {
		width: min(34rem, calc(100vw - 2rem));
		padding: var(--space-5);
		color: var(--text);
		background: var(--surface);
		border: 1px solid var(--border);
		border-radius: var(--radius-lg);
		box-shadow: var(--shadow-lg);
	}
	dialog::backdrop {
		background: rgb(0 0 0 / 0.5);
	}
	form {
		margin: 0;
	}
	h2 {
		margin-top: 0;
	}
	h2,
	.actions,
	[role='alert'] {
		flex-basis: 100%;
		margin-bottom: 0;
	}
</style>
