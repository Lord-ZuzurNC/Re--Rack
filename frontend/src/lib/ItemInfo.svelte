<script lang="ts">
	// What hovering an object shows (DESIGN §10): name, project and its color, plus what the
	// rack page already says of it: mount, power (declared usage, or a power-supply's load and
	// alert) and its reservation window.
	import { heightU, type Placed } from '#lib/rack';
	import { ownerLabel, splitTags, type Project } from '#lib/ownership';
	import { label } from '#lib/power';
	import { projectColor, reservationStatus, type Entry } from '#lib/scope';

	let { entry, projects, today }: { entry: Entry; projects: Project[]; today: string } = $props();
	const { kind, item } = $derived(entry);
	const tags = $derived(splitTags(item.tags));
</script>

<dl data-info={item.name}>
	<dt>Name</dt>
	<dd>{kind} {item.name}</dd>
	<dt>Project</dt>
	<dd data-info-project>{ownerLabel(item.project_id ?? null, projects)}</dd>
	<dt>Color</dt>
	<dd><span class="swatch" style="background: {projectColor(item.project_id, projects)}"></span> {projects.find((p) => p.id === item.project_id)?.color ?? 'grey'} {projectColor(item.project_id, projects)}</dd>
	<dt>Mount</dt>
	<dd>
		{#if kind === 'rack'}{item.height}U, {item.shape}
		{:else if item.parent_type !== 'rack'}in {item.parent_type}
		{:else if item.u_position == null}0U, on the frame
		{:else}U{item.u_position}, {heightU(entry as Placed)}U{item.depth ? `, ${item.depth}` : ''}{item.rail ? `, ${item.rail} rail` : ''}{/if}
	</dd>
	{#if kind !== 'rack'}
		<dt>Power</dt>
		<dd data-info-power>
			{item.power_mode ?? 'single'};
			{#if kind === 'power-supply'}
				load {item.load_watts} W{item.maximum_watts != null ? ` / ${item.maximum_watts} W` : ''}{#if item.power_alert}, <strong>power alert</strong>{/if}
			{:else}
				usage {item.power_usage ? label(item.power_usage) : 'not declared'}
			{/if}
		</dd>
	{/if}
	<dt>Reservation</dt>
	<dd data-info-reservation>
		{reservationStatus(item, today)}{#if item.reservation_to}: {item.reservation_from?.slice(0, 10) ?? '…'} to {item.reservation_to.slice(0, 10)}{/if}
	</dd>
	{#if item.tags.length}
		<dt>Tags</dt>
		<dd>{[...tags.shared, ...tags.relations].join(', ')}</dd>
	{/if}
</dl>

<style>
	dl {
		display: grid;
		grid-template-columns: auto 1fr;
		gap: 0 0.75em;
		margin: 0;
	}
	dd {
		margin: 0;
	}
	.swatch {
		display: inline-block;
		width: 0.9em;
		height: 0.9em;
		vertical-align: middle;
	}
</style>
