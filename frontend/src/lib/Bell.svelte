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
	<summary>Notifications <span class="tabular" data-unread>{unread}</span> unread</summary>
	<ul>
		{#each list as n (n.id)}
			<li class:read={n.read} data-notification={n.trigger}>
				<time datetime={n.created_at}>{n.created_at.slice(0, 16).replace('T', ' ')}</time>
				<strong>{n.trigger}</strong>: {n.message}
				{#if !n.read}<button onclick={() => markRead(n)}>Mark read</button>{/if}
			</li>
		{:else}
			<li>No notification.</li>
		{/each}
	</ul>
</details>

<style>
	.bell {
		margin: 0.5em 0;
	}
	.read {
		color: #666;
	}
	.tabular,
	time {
		font-variant-numeric: tabular-nums;
	}
</style>
