<script lang="ts">
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { api, ApiError, getToken } from '#lib/api';
	import Bell from '#lib/Bell.svelte';
	import { loadBuildings } from '#lib/buildings.svelte';
	import { buildingCounts, type Lists } from '#lib/inventory';

	let buildings = $state<{ id: number; name: string }[]>([]);
	let racks = $state<{ id: number; name: string; parent_type: string; parent_id: number }[]>([]);
	let lists = $state<Omit<Lists, 'racks'>>({ floors: [], rooms: [], stockAreas: [], rackSpaces: [] });
	const counts = $derived(buildingCounts({ ...lists, racks }));
	let name = $state('');
	let error = $state('');

	async function run(fn: () => Promise<void>) {
		try {
			error = '';
			await fn();
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return goto('/login/');
			error = String(err);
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
		});
	});

	const create = (e: SubmitEvent) => {
		e.preventDefault();
		run(async () => {
			buildings.push(await api('POST', 'buildings', { name }));
			name = '';
			await loadBuildings(); // the sidebar links it too
		});
	};
</script>

<svelte:head><title>Re::Rack</title></svelte:head>

<main>
	<h1>Inventory</h1>
	<Bell />
	<div class="grid">
		<section class="card" aria-label="Buildings">
			<h2>Buildings</h2>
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
						<tr><td colspan="5" class="muted">No building yet.</td></tr>
					{/each}
				</tbody>
			</table></div>
			<form onsubmit={create}>
				<label>New building <input required bind:value={name} /></label>
				<button>Create</button>
			</form>
			<p class="hint">Or make one from a template, see <a href="/templates/">Templates</a>.</p>
		</section>
		<section class="card" aria-label="Racks">
			<h2>Racks</h2>
			<ul class="list">
				{#each racks as r (r.id)}
					<li><a href="/rack/?id={r.id}">{r.name}</a> <span class="badge">{r.parent_type}</span></li>
				{:else}
					<li class="muted">No rack yet.</li>
				{/each}
			</ul>
		</section>
	</div>
	{#if error}<p role="alert">{error}</p>{/if}
</main>

<style>
	.grid {
		margin-bottom: var(--space-5);
	}
	.num {
		text-align: end;
		font-variant-numeric: tabular-nums;
	}
</style>
