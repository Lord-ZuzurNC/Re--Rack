<script lang="ts">
	// The in-app ("push", DESIGN §11) alerts of the logged-in account: a count of the
	// unread ones that opens the list, each markable as read.
	import { onMount } from 'svelte';
	import { api } from '#lib/api';

	interface Notification {
		id: number;
		trigger: string;
		message: string;
		read: boolean;
		created_at: string;
	}
	let list = $state<Notification[]>([]);
	const unread = $derived(list.filter((n) => !n.read).length);

	onMount(async () => {
		list = await api<Notification[]>('GET', 'notifications').catch(() => []);
	});
	const markRead = async (n: Notification) => Object.assign(n, await api<Notification>('POST', `notifications/${n.id}/read`));
</script>

<details class="bell" data-bell>
	<summary>
		<svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true"><path d="M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9M10.3 21a1.94 1.94 0 0 0 3.4 0" /></svg>
		Notifications <span class="count tabular" class:none={!unread} data-unread>{unread}</span> unread
	</summary>
	<ul>
		{#each list as n (n.id)}
			<li class:read={n.read} data-notification={n.trigger}>
				<div class="meta"><strong>{n.trigger}</strong> <time datetime={n.created_at}>{n.created_at.slice(0, 16).replace('T', ' ')}</time></div>
				<div>{n.message}</div>
				{#if !n.read}<button class="small" onclick={() => markRead(n)}>Mark read</button>{/if}
			</li>
		{:else}
			<li class="read">No notification.</li>
		{/each}
	</ul>
</details>

<style>
	/* Pinned to the top right of the page's main. */
	.bell {
		position: absolute;
		top: var(--space-6);
		right: var(--space-6);
		z-index: 10;
	}
	summary {
		display: inline-flex;
		align-items: center;
		gap: var(--space-2);
		padding: 0.45rem 0.8rem;
		list-style: none;
		cursor: pointer;
		font-weight: 550;
		background: var(--surface);
		border: 1px solid var(--border-strong);
		border-radius: 999px;
		box-shadow: var(--shadow-sm);
	}
	summary::-webkit-details-marker {
		display: none;
	}
	summary:hover {
		background: var(--surface-2);
	}
	svg {
		fill: none;
		stroke: currentColor;
		stroke-width: 2;
		stroke-linecap: round;
		stroke-linejoin: round;
	}
	.count {
		min-width: 1.4em;
		padding: 0 0.4em;
		border-radius: 999px;
		background: var(--danger);
		color: var(--on-accent);
		font-size: 0.8em;
		text-align: center;
	}
	.count.none {
		background: var(--surface-2);
		color: var(--muted);
	}
	ul {
		position: absolute;
		right: 0;
		top: calc(100% + var(--space-2));
		width: 24rem;
		max-height: 26rem;
		overflow-y: auto;
		margin: 0;
		padding: var(--space-2);
		list-style: none;
		background: var(--surface);
		border: 1px solid var(--border);
		border-radius: var(--radius);
		box-shadow: var(--shadow-lg);
	}
	li {
		display: grid;
		gap: var(--space-1);
		justify-items: start;
		padding: var(--space-3);
		border-radius: var(--radius-sm);
	}
	li + li {
		border-top: 1px solid var(--border);
	}
	.meta {
		display: flex;
		gap: var(--space-2);
		align-items: baseline;
	}
	time {
		color: var(--muted);
		font-size: 0.85em;
		font-variant-numeric: tabular-nums;
	}
	.read {
		color: var(--muted);
	}
</style>
