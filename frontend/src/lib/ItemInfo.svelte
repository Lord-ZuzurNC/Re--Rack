<script lang="ts">
	// An object's summary (DESIGN §10), shown when hovering it and on its own page: name,
	// project and its color, size, mount, power (declared usage, or a power-supply's load
	// and alert) and its reservation window. `reserve` (its own page, not a hover) offers an
	// object with no window a "Make a reservation" link: an item-reservation request for it (reserveHref);
	// an internal server, VM hosting on it instead, whatever its own window (slotReserveHref).
	import { heightU, type Placed } from '#lib/rack';
	import { ownerLabel, splitTags, type Project } from '#lib/ownership';
	import { label } from '#lib/power';
	import { reserveHref, slotReserveHref } from '#lib/requests';
	import { formatDate } from '#lib/dates';
	import { projectColor, reservationStatus, type Entry } from '#lib/scope';

	let { entry, projects, today, reserve = false }: { entry: Entry; projects: Project[]; today: string; reserve?: boolean } = $props();
	const { kind, item } = $derived(entry);
	const tags = $derived(splitTags(item.tags));
</script>

<dl data-info={item.name}>
	<dt>Name</dt>
	<dd>{kind} {item.name}</dd>
	<dt>Project</dt>
	<dd data-info-project><span class="swatch" style="background: {projectColor(item.project_id, projects)}"></span> {ownerLabel(item.project_id ?? null, projects)}</dd>
	<dt>Color</dt>
	<dd><span class="swatch" style="background: {projectColor(item.project_id, projects)}"></span> {projects.find((p) => p.id === item.project_id)?.color ?? 'grey'} {projectColor(item.project_id, projects)}</dd>
	{#if kind !== 'rack' && kind !== 'non-rack-equipment'}
		<dt>Size</dt>
		<dd data-info-size>
			{heightU(entry as Placed)}U{item.depth ? `, ${item.depth} depth` : ''}{kind === 'power-supply' ? `, ${item.outlet_count} outlets, ${item.socket_type}` : ''}
		</dd>
	{/if}
	<dt>Mount</dt>
	<dd data-info-mount>
		{#if kind === 'rack'}{item.height}U, {item.shape}
		{:else if item.parent_type !== 'rack'}in {item.parent_type}
		{:else if item.u_position == null}{item.mount_mode === '0u' ? '0U, on the frame' : 'not placed'}
		{:else}<span class="mono">U{item.u_position}</span>{item.rail ? `, ${item.rail} rail` : kind === 'power-supply' ? ', rear rail' : ', both rails'}{/if}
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
		{reservationStatus(item, today)}{#if item.reservation_to}: {formatDate(item.reservation_from) || '…'} to {formatDate(item.reservation_to)}{/if}
		{#if reserve && slotReserveHref(kind, item)}<a href={slotReserveHref(kind, item)} data-reserve>Make a reservation</a>
		{:else if reserve && reservationStatus(item, today) === 'none' && reserveHref(kind, item.id)}<a href={reserveHref(kind, item.id)} data-reserve>Make a reservation</a>{/if}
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
		align-items: baseline;
		gap: var(--space-2) var(--space-4);
		color: var(--text);
	}
	dd {
		margin: 0;
	}
</style>
