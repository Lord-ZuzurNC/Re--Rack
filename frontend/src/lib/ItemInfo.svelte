<script lang="ts">
	// An object's summary (SPEC §10), shown when hovering it and on its own page: name,
	// kind, project (with its color swatch), size, mount,
	// and reservation window.
	import { heightU, type Placed } from '#lib/rack';
	import { ownerLabel, splitTags, type Project } from '#lib/ownership';
	import { formatDate } from '#lib/dates';
	import { named } from '#lib/text';
	import { KIND_LABELS, projectColor, reservationStatus, type Entry } from '#lib/scope';
	import type { Milestone } from '#lib/milestones';

	// `own`: on the object's own page, only what no other card there says (size, reservation state).
	// `milestones`: today's milestone windows; the item's project's are listed. `rack`: the name of the rack it is mounted in.
	let { entry, projects, today, milestones = [], rack = '', own = false }: { entry: Entry; projects: Project[]; today: string; milestones?: Milestone[]; rack?: string; own?: boolean } = $props();
	const { kind, item } = $derived(entry);
	const tags = $derived(splitTags(item.tags));
	const onFrame = $derived(kind === 'power-supply' && item.mount_mode === '0u');
</script>

<dl data-info={item.name}>
	{#if !own}
		<dt>Name</dt>
		<dd class="mono">{item.name}</dd>
		<dt>Project</dt>
		<dd data-info-project><span class="swatch" style="background: {projectColor(item.project_id, projects)}"></span> {ownerLabel(item.project_id ?? null, projects)}</dd>
		<dt>Kind</dt>
		<dd data-info-kind>{KIND_LABELS[kind]}</dd>
	{/if}
	{#if kind !== 'rack' && kind !== 'non-rack-equipment'}
		<dt>Size</dt>
		<dd data-info-size>
			<!-- A 0U power-supply takes no U: its height would contradict its mount. -->
			{onFrame ? '0U' : `${heightU(entry as Placed)}U`}{item.depth ? `, ${item.depth} depth` : ''}{kind === 'power-supply' ? `, ${item.outlet_count} outlets, ${item.socket_type}` : ''}
		</dd>
	{/if}
	{#if !own}
		<dt>Mount</dt>
		<dd data-info-mount>
			{#if kind === 'rack'}{item.height}U, {item.shape?.replace('posts', 'post')}
			{:else if item.parent_type !== 'rack'}in {item.parent_type.replace('-', ' ')}
			{:else if item.u_position == null}{onFrame ? 'on the frame' : 'not placed'}
			{:else}<span class="mono">U{item.u_position}</span>{item.rail ? `, ${item.rail} rail` : kind === 'power-supply' ? ', rear rail' : ', both rails'}{/if}{#if rack}, <span class="mono" data-info-rack>{named('rack', rack)}</span>{/if}
		</dd>

	{/if}
	{#if !own || item.reservation_to}
	<dt>Reservation</dt>
	<dd data-info-reservation>
		{own ? '' : reservationStatus(item, today)}{#if item.reservation_to}{own ? '' : ': '}<span class="tabular">{formatDate(item.reservation_from) || '…'}</span> to <span class="tabular">{formatDate(item.reservation_to)}</span>{/if}
	</dd>
	{/if}
	{#each milestones.filter((m) => m.project_id === item.project_id) as m (m.id)}
		<dt>Milestone</dt>
		<dd data-info-milestone>{m.name}, until <span class="tabular">{formatDate(m.to)}</span></dd>
	{/each}
	{#if item.tags.length && !own}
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
