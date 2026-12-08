<script lang="ts">
	// An object's summary (SPEC §10), shown when hovering it and on its own page: name,
	// kind, project (with its color swatch), size, mount, power (declared usage, or a power-supply's load
	// and alert) and its reservation window. `reserve` (its own page, not a hover) offers an
	// object with no window a "Make a reservation" link: an item-reservation request for it (reserveHref);
	// not an internal server, whose VM hosting reservation is its page's head button (PageHead, slotReserveHref).
	import { heightU, type Placed } from '#lib/rack';
	import { ownerLabel, splitTags, type Project } from '#lib/ownership';
	import { label } from '#lib/power';
	import { reserveHref, slotReserveHref } from '#lib/requests';
	import { formatDate } from '#lib/dates';
	import { projectColor, reservationStatus, type Entry } from '#lib/scope';
	import type { Milestone } from '#lib/milestones';

	// `milestones`: today's milestone windows; the item's project's are listed.
	let { entry, projects, today, reserve = false, milestones = [] }: { entry: Entry; projects: Project[]; today: string; reserve?: boolean; milestones?: Milestone[] } = $props();
	const { kind, item } = $derived(entry);
	const tags = $derived(splitTags(item.tags));
</script>

<dl data-info={item.name}>
	<dt>Name</dt>
	<dd>{item.name}</dd>
	<dt>Project</dt>
	<dd data-info-project><span class="swatch" style="background: {projectColor(item.project_id, projects)}"></span> {ownerLabel(item.project_id ?? null, projects)}</dd>
	<dt>Kind</dt>
	<dd data-info-kind>{kind}</dd>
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
		{#if reserve && !slotReserveHref(kind, item) && reservationStatus(item, today) === 'none' && reserveHref(kind, item.id)}<a href={reserveHref(kind, item.id)} data-reserve>Make a reservation</a>{/if}
	</dd>
	{#each milestones.filter((m) => m.project_id === item.project_id) as m (m.id)}
		<dt>Milestone</dt>
		<dd data-info-milestone>{m.name}, until {formatDate(m.to)}</dd>
	{/each}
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
