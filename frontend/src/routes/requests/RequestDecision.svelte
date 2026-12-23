<script module lang="ts">
	export type Action = 'approve' | 'reject' | 'withdraw' | 'delete';
	export const statuses = { pending: 'Pending', approved: 'Approved', rejected: 'Rejected' } as const;
	export const actionLabels = { approve: 'Approve', reject: 'Reject', withdraw: 'Withdraw', delete: 'Delete' } as const;
	const actionProgress = { approve: 'Approving…', reject: 'Rejecting…', withdraw: 'Withdrawing…', delete: 'Deleting…' } as const;
</script>

<script lang="ts">
	// A request's decision column: its status, what blocks it, who decided it and the actions on it.
	import { formatDate } from '#lib/dates';
	import { decisions, type Request } from '#lib/requests';

	let { r, action, bulkBusy, clashes, rows, error, ondecide, onwithdraw }: {
		r: Request;
		action: Action | undefined;
		bulkBusy: boolean;
		clashes: Map<number, number[]>;
		rows: Request[];
		error: string | undefined;
		ondecide: (verb: 'approve' | 'reject', button: HTMLButtonElement) => void;
		onwithdraw: (button: HTMLButtonElement) => void;
	} = $props();

	const remove = $derived(r.status === 'pending' ? 'withdraw' : 'delete');
</script>

<p><span class="badge" data-status={r.status}>{statuses[r.status]}</span></p>
{#if r.blocked_by}
	<p class="clash">Blocked by approved <a href="/requests/?request={r.blocked_by}">#{r.blocked_by}</a></p>
{:else if clashes.has(r.id)}
	<p class="clash" data-conflicts>Conflicts with {#each clashes.get(r.id)! as id, i (id)}{i ? ', ' : ''}<a href={rows.some((row) => row.id === id) ? `#request-${id}` : `/requests/?request=${id}`}>#{id}</a>{/each}</p>
{/if}
{#if r.rejection_reason}<p>Rejected: {r.rejection_reason}</p>{/if}
{#if r.approver}
	<p data-approver>{statuses[r.status]} by {r.approver}{#if r.decided_at}<span class="muted tabular">{' · '}{formatDate(r.decided_at)}</span>{/if}{' '}<span class="muted">({r.decided_by_role.replaceAll('-', ' ')})</span></p>
{/if}
{#if r.previous_decision}
	<p class="muted" data-previous-decision>Previously {r.previous_decision.status} by {r.previous_decision.approver} (system engineer){#if r.previous_decision.decided_at}<span class="tabular"> · {formatDate(r.previous_decision.decided_at)}</span>{/if}</p>
{/if}
{#if !r.can_approve && r.decision_reason}<p class="muted">{r.decision_reason}</p>{/if}
{#if r.can_approve || r.can_delete}
	<div class="row-actions">
		{#each decisions(r) as verb (verb)}
			{@const label = r.status === 'pending' ? actionLabels[verb] : `Override and ${verb}`}
			<button type="button" class:danger={verb === 'reject'} class:small={verb === 'reject'} aria-disabled={!!action || bulkBusy} data-request-action={verb} aria-label={`${action === verb ? actionProgress[verb] : label} request #${r.id}`} onclick={(e) => { if (!bulkBusy) ondecide(verb, e.currentTarget); }}>
				{action === verb ? actionProgress[verb] : label}
			</button>
		{/each}
		{#if r.can_delete}
			<button type="button" class="danger small" aria-disabled={!!action || bulkBusy} data-request-action="remove" aria-label={`${action === remove ? actionProgress[remove] : actionLabels[remove]} request #${r.id}`} onclick={(e) => { if (!bulkBusy) onwithdraw(e.currentTarget); }}>
				{action === remove ? actionProgress[remove] : actionLabels[remove]}
			</button>
		{/if}
	</div>
{/if}
{#if error}<p class="row-error" role="alert">{error}</p>{/if}

<style>
	/* Moved with the column from the page's .request-record rules. */
	p {
		margin: 0;
	}
	p + p,
	.row-actions {
		margin-block-start: var(--space-1);
	}
	[data-approver] { overflow-wrap: anywhere; }
	.row-actions {
		display: flex;
		align-items: center;
		flex-wrap: wrap;
		gap: var(--space-2); /* the page's later shared rule won over its max(8px, …) */
	}
	.clash {
		color: var(--warning);
		font-weight: 600;
		font-size: 0.85em;
	}
	/* p.row-error outranks p + p, as .request-record .row-error did. */
	p.row-error {
		color: var(--danger-text);
		margin-block-start: var(--space-2);
	}
</style>
