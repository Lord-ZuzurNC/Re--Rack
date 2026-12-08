<script lang="ts">
	// Home: every building with its counts. An admin creates one here (SPEC §5): from a
	// template by default, or empty. /?new=<template id> opens that form with the template
	// picked (Templates' Use).
	import { onMount, tick } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError, getToken } from '#lib/api';
	import Bell from '#lib/Bell.svelte';
	import Icon from '#lib/Icon.svelte';
	import { loadBuildings } from '#lib/buildings.svelte';
	import { buildingCounts, type Lists } from '#lib/inventory';
	import type { BuildingTemplate } from '#lib/templates';
	import { errorText } from '#lib/text';
	import Callout from '#lib/Callout.svelte';
	import { say } from '#lib/notice.svelte';

	let buildings = $state<{ id: number; name: string }[]>([]);
	let racks = $state<{ id: number; name: string; parent_type: string; parent_id: number }[]>([]);
	let lists = $state<Omit<Lists, 'racks'>>({ floors: [], rooms: [], stockAreas: [], rackSpaces: [] });
	const counts = $derived(buildingCounts({ ...lists, racks }));
	let name = $state('');
	let admin = $state(false);
	let templates = $state<BuildingTemplate[]>([]);
	let start = $state<'template' | 'empty'>('template');
	let templateId = $state<number | null>(null);
	let busy = $state(false);
	let nameInput = $state<HTMLInputElement>();
	let error = $state('');
	let loaded = $state(false); // the first load came back: an empty list is truly empty
	let newError = $state(''); // the modal's own, shown inside it
	let dialog: HTMLDialogElement;

	async function run(fn: () => Promise<void>, fail = (msg: string) => (error = msg)) {
		try {
			fail('');
			await fn();
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return goto('/login/');
			fail(errorText(err));
		}
	}

	onMount(() => {
		if (!getToken()) return void goto('/login/');
		run(async () => {
			let floors, rooms, stockAreas, rackSpaces;
			[buildings, racks, floors, rooms, stockAreas, rackSpaces] = await Promise.all([
				api('GET', 'buildings'),
				api('GET', 'racks'),
				api('GET', 'floors'),
				api('GET', 'rooms'),
				api('GET', 'stock-areas'),
				api('GET', 'rack-spaces')
			]);
			lists = { floors, rooms, stockAreas, rackSpaces };
			loaded = true;
			admin = (await api<{ global_role: string }>('GET', 'me')).global_role === 'admin';
			if (!admin) return;
			templates = await api('GET', 'building-templates');
			const asked = Number(page.url.searchParams.get('new'));
			if (page.url.searchParams.has('new')) await openNew(templates.some((t) => t.id === asked) ? asked : null);
		});
	});

	// The form, fresh: the asked template, else the only one, else none picked yet.
	async function openNew(picked: number | null = null) {
		[name, newError] = ['', ''];
		templateId = picked ?? (templates.length === 1 ? templates[0].id : null);
		start = templates.length ? 'template' : 'empty';
		dialog.showModal();
		await tick();
		nameInput?.focus();
	}

	// From a template, the whole layout at once, then its editor; empty, just its row.
	const create = (e: SubmitEvent) => {
		e.preventDefault();
		if (busy) return;
		busy = true;
		run(
			async () => {
				const b = start === 'template'
					? await api<{ id: number; name: string }>('POST', `building-templates/${templateId}/apply`, { name: name.trim() })
					: await api<{ id: number; name: string }>('POST', 'buildings', { name: name.trim() });
				dialog.close();
				say(`Building ${b.name} created.`);
				await loadBuildings(); // the sidebar links it too
				if (start === 'template') return void (await goto(`/building/?id=${b.id}`));
				buildings.push(b);
			},
			(msg) => (newError = msg)
		).finally(() => (busy = false));
	};
</script>

<svelte:head><title>Re::Rack</title></svelte:head>

<main>
	<h1>Inventory</h1>
	<Bell />
	<div class="grid">
		<section class="card" aria-label="Buildings">
			<h2>Buildings</h2>
			{#if admin}
				<p class="row">
					<button type="button" class="primary" data-new onclick={() => openNew()}><Icon name="plus" size={16} /> New building</button>
				</p>
			{/if}
			<div class="table-wrap"><table>
				<thead><tr><th>Name</th><th class="num">Floors</th><th class="num">Rooms</th><th class="num">Stock</th><th class="num">Racks</th></tr></thead>
				<tbody>
					{#each buildings as b (b.id)}
						{@const c = counts(b.id)}
						<tr>
							<td><a href="/building/?id={b.id}">{b.name}</a></td>
							<td class="num">{c.floors}</td>
							<td class="num">{c.rooms}</td>
							<td class="num">{c.stock}</td>
							<td class="num" title="{c.racks} racks placed, {c.spaces} rack-spaces">{c.racks}/{c.spaces}</td>
						</tr>
					{:else}
						<tr><td colspan="5" class="muted">{loaded ? 'No building yet.' : 'Loading…'}</td></tr>
					{/each}
				</tbody>
			</table></div>
		</section>
	</div>
	<dialog bind:this={dialog} aria-labelledby="new-building-title">
		<form onsubmit={create} aria-label="New building">
			<h2 id="new-building-title">New building</h2>
			<fieldset class="start">
				<legend>Start from</legend>
				<label class="choice"><input type="radio" value="template" bind:group={start} disabled={!templates.length} /> A template</label>
				<label class="choice"><input type="radio" value="empty" bind:group={start} /> An empty plan</label>
			</fieldset>
			{#if start === 'template'}
				<label>
					Template
					<select required bind:value={templateId}>
						<option value={null} disabled>pick a template</option>
						{#each templates as t (t.id)}<option value={t.id}>{t.name}</option>{/each}
					</select>
				</label>
				<p class="hint">Its floors, rooms, rack-spaces and racks are created at once; the racks start unassigned (<code>internal</code>), to hand to a project afterwards. <a href="/templates/">See every template</a>.</p>
			{/if}
			<label>Name <input required maxlength="100" bind:this={nameInput} bind:value={name} /></label>
			{#if newError}<p role="alert">{newError}</p>{/if}
			<p class="row actions">
				<button class="primary" disabled={busy}>{busy ? 'Creating…' : 'Create building'}</button>
				<button type="button" onclick={() => dialog.close()}>Cancel</button>
			</p>
		</form>
	</dialog>
	<Callout bind:text={error} />
</main>

<style>
	.grid {
		margin-bottom: var(--space-5);
	}
	.start {
		display: flex;
		gap: var(--space-4);
		border: 0;
		padding: 0;
		margin: 0;
	}
	.start legend {
		padding: 0;
		margin-bottom: var(--space-2);
	}
	.choice {
		display: flex;
		align-items: center;
		gap: var(--space-2);
	}
	.num {
		text-align: end;
		font-variant-numeric: tabular-nums;
	}
</style>
