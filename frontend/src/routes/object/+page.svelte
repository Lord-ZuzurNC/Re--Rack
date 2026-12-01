<script lang="ts">
	// An object's own page, /object/?kind=<kind>&id=<id> (DESIGN §10): a server, equipment,
	// power-supply or non-rack-equipment with its attributes, where it physically is (a link
	// to that rack or plan, and a form to move it), its project and tags, its power cables
	// and its reservation window. A rack's own page is /rack/. The server holds every rule:
	// the forms show its rejection as-is.
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError, getToken } from '#lib/api';
	import { heightU, newMountForm, placeFields, type Kind, type Placed } from '#lib/rack';
	import MountFields from '#lib/MountFields.svelte';
	import ItemInfo from '#lib/ItemInfo.svelte';
	import Ownership from '#lib/Ownership.svelte';
	import Cables from '#lib/Cables.svelte';
	import type { Owned, Project } from '#lib/ownership';
	import type { Cable, PowerItem } from '#lib/power';
	import { locate, OBJ_PATHS, PLACE_PATHS, placeHref, type Entry, type Obj, type ObjKind, type Places } from '#lib/scope';

	// Where each kind may sit (DESIGN §3), besides a rack for the rack-mounted ones.
	const HOLDERS: Record<string, string[]> = {
		server: ['rack', 'stock-area'],
		equipment: ['rack', 'stock-area'],
		'power-supply': ['rack', 'stock-area', 'power-socket'],
		'non-rack-equipment': ['table', 'stock-area']
	};
	const today = new Date().toISOString().slice(0, 10);

	const kind = $derived(page.url.searchParams.get('kind') as ObjKind);
	const id = $derived(Number(page.url.searchParams.get('id')));
	let item = $state<Obj | null>(null);
	let racks = $state<Obj[]>([]);
	let places = $state<Places>({});
	let projects = $state<Project[]>([]);
	let supplies = $state<PowerItem[]>([]);
	let cables = $state<Cable[]>([]);
	let error = $state('');

	// Move form.
	let moveTo = $state(''); // "<container kind>:<id>"
	let mv = $state(newMountForm());

	const entry = $derived(item && ({ kind, item } as Entry));
	const loc = $derived(entry ? locate(entry, [...racks.map((r): Entry => ({ kind: 'rack', item: r })), entry], places) : {});
	const moveRack = $derived(moveTo.startsWith('rack:') ? racks.find((r) => `rack:${r.id}` === moveTo) : undefined);

	async function run(fn: () => Promise<void>) {
		try {
			error = '';
			await fn();
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return goto('/login/');
			error = String(err);
		}
	}

	async function load() {
		const [it, rs, pl, pr, sp, cb] = await Promise.all([
			api<Obj>('GET', `${OBJ_PATHS[kind]}/${id}`),
			api<Obj[]>('GET', 'racks'),
			Promise.all(Object.entries(PLACE_PATHS).map(async ([k, path]) => [k, await api('GET', path)])),
			api<Project[]>('GET', 'projects'),
			api<PowerItem[]>('GET', 'power-supplies'),
			api<Cable[]>('GET', 'power-cables')
		]);
		[item, racks, places, projects, supplies, cables] = [it, rs, Object.fromEntries(pl), pr, sp, cb];
		moveTo = '';
		if (kind !== 'non-rack-equipment')
			mv = { ...newMountForm(), size: heightU({ kind, item: it } as Placed), depth: it.depth ?? 'half', rail: it.rail ?? 'front', mountMode: it.mount_mode ?? 'rack-u', uPosition: it.u_position ?? 1 };
	}

	// Another object's page is this same component with another query: load again.
	$effect(() => {
		if (!getToken()) return void goto('/login/');
		if (kind === 'rack') return void goto(`/rack/?id=${id}`, { replaceState: true });
		item = null;
		if (!(kind in HOLDERS)) return void (error = `Unknown object kind: ${kind}`);
		run(load);
	});

	function move(e: SubmitEvent) {
		e.preventDefault();
		const [parent_type, pid] = moveTo.split(':');
		const mount = kind === 'non-rack-equipment' ? {} : placeFields(kind as Kind, parent_type === 'rack' ? mv : null);
		run(async () => {
			await api('PUT', `${OBJ_PATHS[kind]}/${id}`, { ...item, parent_type, parent_id: Number(pid), ...mount });
			await load();
		});
	}
</script>

<svelte:head><title>{item?.name ?? 'Object'} - Re::Rack</title></svelte:head>

<main>
	{#if item && entry}
		<h1><span class="kind">{kind}</span> {item.name}</h1>
		<div class="grid">
			<section class="card" aria-label="Details">
				<h2>Details</h2>
				<ItemInfo {entry} {projects} {today} />
			</section>

			<section class="card" aria-label="Location">
				<h2>Location</h2>
				<p data-location>
					{#if loc.rack}
						Mounted in <a href={placeHref(loc)}>rack {loc.rack.name}</a>{#if loc.room}, room {loc.room.name}{/if}{#if loc.building}, {loc.building.name}{/if}.
					{:else if placeHref(loc)}
						{kind === 'non-rack-equipment' && item.parent_type === 'table' ? 'On' : 'In'}
						<a href={placeHref(loc)}>{item.parent_type} {loc.holder?.name}</a>{#if loc.room}, room {loc.room.name}{/if}, {loc.floor?.name}, {loc.building?.name}.
					{:else}
						In {item.parent_type} {loc.holder?.name ?? item.parent_id}.
					{/if}
				</p>
				<form onsubmit={move} aria-label="Move">
					<label>
						Move to
						<select required bind:value={moveTo}>
							<option value="" disabled>pick a target</option>
							{#each HOLDERS[kind] as h (h)}
								<optgroup label={h}>
									{#each h === 'rack' ? racks : (places[h] ?? []) as c (c.id)}
										<option value="{h}:{c.id}">{h} {c.name}{h === 'rack' ? ` (${(c as Obj).height}U, ${(c as Obj).shape})` : ''}</option>
									{/each}
								</optgroup>
							{/each}
						</select>
					</label>
					{#if moveRack}<MountFields kind={kind as Kind} bind:form={mv} rack={moveRack as { height: number; shape: string }} placeOnly />{/if}
					<button>Move</button>
				</form>
			</section>

			<section class="card" aria-label="Project and tags">
				<h2>Project and tags</h2>
				<p><Ownership path={OBJ_PATHS[kind]} item={item as Owned} {projects} {run} reload={load} /></p>
			</section>

			<section class="card" aria-label="Power">
				<h2>Power</h2>
				<p><Cables {kind} {item} {cables} {supplies} sockets={(places['power-socket'] ?? []) as unknown as { id: number; name: string; shared_socket: boolean }[]} {run} reload={load} /></p>
			</section>
		</div>
	{/if}

	{#if error}<p role="alert">{error}</p>{/if}
</main>

<style>
	.kind {
		text-transform: capitalize;
		color: var(--muted);
		font-weight: 500;
	}
	p {
		margin: 0 0 var(--space-3);
	}
</style>
