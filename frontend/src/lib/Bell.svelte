<script lang="ts">
	// The in-app ("push", SPEC §11) alerts of the logged-in account: the bell and a bare
	// count of the unread ones, opening the list. Each is markable as read and deletable (×);
	// the list's head marks all read or deletes all read. Only ever this account's own.
	import { onDestroy, onMount, tick } from 'svelte';
	import { later } from '#lib/later';
	import { notice, say } from '#lib/notice.svelte';
	import { api } from '#lib/api';
	import { formatUTC } from '#lib/dates';
	import { KIND_LABELS, objectHref, type ObjKind } from '#lib/scope';
	import { errorText, plural } from '#lib/text';

	let { inline = false, popoverId }: { inline?: boolean; popoverId?: string } = $props();
	const generatedId = $props.id();
	const id = $derived(popoverId ?? generatedId);

	const alerts: Record<string, { title: string; tone: string }> = {
		'power-alert': { title: 'Power overload', tone: 'urgent' },
		'reservation-expired': { title: 'Reservation expired', tone: 'urgent' },
		'reservation-near-expiration': { title: 'Reservation ending soon', tone: 'warning' },
		'milestone-advance': { title: 'Milestone reminder', tone: 'info' }
	};

	interface Notification {
		id: number;
		trigger: string;
		object_kind: string;
		object_id: number;
		milestone_url?: string;
		message: string;
		read: boolean;
		created_at: string;
	}
	let list = $state<Notification[]>([]);
	const unread = $derived(list.filter((n) => !n.read).length);

	const destination = (n: Notification) => {
		if (n.milestone_url) return { text: 'Open calendar', href: n.milestone_url };
		if (n.object_kind === 'request') return { text: 'Open requests', href: '/requests/' };
		if (!Object.hasOwn(KIND_LABELS, n.object_kind)) return;
		const kind = n.object_kind as ObjKind;
		return { text: `Open ${KIND_LABELS[kind].toLowerCase()}`, href: objectHref({ kind, item: { id: n.object_id } }) };
	};
	let error = $state('');
	let busy = $state(false);
	let loaded = $state(false);
	let available = $state(false);
	const act = async (fn: () => Promise<void>) => {
		if (busy) return;
		const focused = document.activeElement;
		try {
			busy = true;
			error = '';
			await fn();
		} catch (err) {
			error = errorText(err);
		} finally {
			busy = false;
			await tick();
			if (open && focused && menu && (!focused.isConnected || focused.matches(':disabled'))) menu.focus();
		}
	};
	onMount(() => {
		void act(async () => { list = await api<Notification[]>('GET', 'notifications'); available = true; }).finally(() => (loaded = true));
	});
	const markRead = (n: Notification) => act(async () => {
		const saved = await api<Notification>('POST', `notifications/${n.id}/read`);
		n.read = saved.read;
	});
	// A deletion waits for a change of mind: the rows leave the list at once, the server is
	// told when the Undo notice has had its time, or when this page is left.
	// shortcut: a tab closed within those 15s keeps the notification, add a keepalive flush on pagehide if that matters.
	let pending: { flush: () => void } | undefined;
	function discard(gone: Notification[]) {
		if (busy || !gone.length) return;
		pending?.flush();
		const ids = new Set(gone.map((n) => n.id));
		const before = [...list];
		list = list.filter((n) => !ids.has(n.id));
		const restore = () => {
			const kept = new Set(list.map((n) => n.id));
			list = before.filter((n) => kept.has(n.id) || ids.has(n.id));
		};
		const undo = () => {
			job.cancel();
			pending = undefined;
			restore();
		};
		const job = later(() => {
			pending = undefined;
			if (notice.undo === undo) notice.undo = undefined; // too late to take back
			void Promise.all([...ids].map((id) => api('DELETE', `notifications/${id}`))).catch((err) => {
				error = errorText(err);
				restore();
			});
		}, 15000);
		pending = job;
		say(gone.length === 1 ? 'Notification deleted.' : `${plural(gone.length, 'notification')} deleted.`, undo);
	}
	onDestroy(() => pending?.flush());
	const remove = (n: Notification) => discard([n]);
	const markAllRead = () => act(async () => {
		await api('POST', 'notifications/read');
		for (const n of list) n.read = true;
	});
	const deleteAllRead = () => discard(list.filter((n) => n.read));

	// The list is a native popover, like the sidebar's theme menu: Escape or a click outside
	// closes it. It opens under its button, right-aligned with it.
	let button = $state<HTMLElement>();
	let menu = $state<HTMLElement>();
	let open = $state(false);
	const place = (e: ToggleEvent) => {
		if (e.newState !== 'open' || !button || !menu) return;
		const r = button.getBoundingClientRect();
		menu.style.top = `${r.bottom + 8}px`;
		menu.style.right = `max(var(--space-3), ${innerWidth - r.right}px)`;
		menu.style.maxHeight = `min(26rem, calc(100dvh - ${r.bottom + 8}px - var(--space-3)))`;
	};
	const dismissOnBlur = (e: FocusEvent) => {
		if (e.relatedTarget instanceof Node && !menu?.contains(e.relatedTarget)) menu?.hidePopover();
	};
	const toggled = (e: ToggleEvent) => {
		open = e.newState === 'open';
		if (open) menu?.focus();
	};
</script>

<div class="bell" class:inline data-bell>
	<button type="button" bind:this={button} popovertarget={id} aria-controls={id} aria-expanded={open} aria-label={available ? `Notifications, ${unread} unread` : 'Notifications'}>
		<svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true"><path d="M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9M10.3 21a1.94 1.94 0 0 0 3.4 0" /></svg>
		{#if available}<span class="count tabular" class:none={!unread} data-unread>{unread}</span>{/if}
	</button>
	<div class="sr-only" role="status">{!loaded ? 'Loading notifications…' : error ? '' : list.length ? `${plural(unread, 'unread notification')}.` : 'No notifications yet.'}</div>
	<div {id} class="panel" popover="auto" role="region" aria-labelledby={`${id}-title`} tabindex="-1" bind:this={menu} onbeforetoggle={place} ontoggle={toggled} onfocusout={dismissOnBlur}>
		<h2 id={`${id}-title`}>Notifications</h2>
		<div class="actions">
			<button class="small" aria-disabled={busy} disabled={!unread} onclick={markAllRead}>Mark all read</button>
			<button class="small" aria-disabled={busy} disabled={unread === list.length} onclick={deleteAllRead}>Delete all read</button>
		</div>
		{#if error}<p role="alert">{error}</p>{/if}
		<ul aria-busy={busy || !loaded}>
			{#each list as n (n.id)}
				{@const alert = Object.hasOwn(alerts, n.trigger) ? alerts[n.trigger] : { title: 'Alert', tone: 'info' }}
				{@const link = destination(n)}
				<li class:read={n.read} data-notification={n.trigger}>
					<div class="meta">
						<strong data-tone={alert.tone}>{alert.title}</strong>
						{#if !n.read}<span class="badge">Unread</span>{/if}
						<button type="button" class="icon danger dismiss" aria-disabled={busy} aria-label="Delete notification: {n.message}" title="Delete" onclick={() => remove(n)}>×</button>
					</div>
					<time datetime={n.created_at}>{formatUTC(n.created_at)}</time>
					<div>{n.message.charAt(0).toUpperCase() + n.message.slice(1)}</div>
					<div class="row">
						{#if link}<a href={link.href} aria-label="{link.text}: {n.message}" onclick={() => menu?.hidePopover()}>{link.text}</a>{/if}
						{#if !n.read}<button type="button" class="small" aria-disabled={busy} aria-label="Mark read: {n.message}" onclick={() => markRead(n)}>Mark read</button>{/if}
					</div>
				</li>
			{:else}
				{#if !error}<li class="read">{!loaded ? 'Loading notifications…' : 'No notifications yet.'}</li>{/if}
			{/each}
		</ul>
	</div>
</div>

<style>
	/* Pinned to the top right of the page's main. */
	.bell {
		position: absolute;
		top: var(--space-6);
		right: var(--space-6);
		z-index: 10;
	}
	.bell.inline {
		position: static;
	}
	.bell > button {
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
		box-shadow: none;
		transition: none;
	}
	.bell > button:hover {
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
		background: var(--accent-soft);
		color: var(--accent-text);
		font-size: 0.8em;
		text-align: center;
	}
	.count.none {
		background: var(--surface-2);
		color: var(--muted);
	}
	@media (max-width: 45rem), (max-height: 30rem) {
		.bell {
			top: var(--space-4);
			right: var(--space-4);
		}
	}
	.panel {
		position: fixed;
		inset: auto;
		color: var(--text);
		width: min(24rem, calc(100vw - 2 * var(--space-3)));
		max-height: 26rem;
		overflow-y: auto;
		margin: 0;
		padding: var(--space-2);
		background: var(--surface);
		border: 1px solid var(--border);
		border-radius: var(--radius);
		box-shadow: var(--shadow-lg);
		outline-offset: -2px;
	}
	.panel h2 {
		margin: var(--space-2) var(--space-1);
	}
	.panel button {
		box-shadow: none;
		transition: none;
	}
	li:not(.read) [data-tone='urgent'] {
		color: var(--danger);
	}
	li:not(.read) [data-tone='warning'] {
		color: var(--warning);
	}
	.actions {
		display: flex;
		gap: var(--space-2);
		justify-content: flex-end;
		flex-wrap: wrap;
		padding: var(--space-1) var(--space-1) var(--space-2);
		border-bottom: 1px solid var(--border);
	}
	ul {
		margin: 0;
		padding: 0;
		list-style: none;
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
		width: 100%;
		gap: var(--space-2);
		align-items: baseline;
		flex-wrap: wrap;
	}
	time {
		color: var(--muted);
		font-size: 0.85em;
		font-variant-numeric: tabular-nums;
	}
	.dismiss {
		margin-left: auto;
		padding: 0 0.4rem;
		line-height: 1.2;
		min-width: 24px;
	}
	@media (pointer: coarse) {
		.dismiss {
			min-width: 44px;
			min-height: 44px;
		}
	}
	.read {
		color: var(--muted);
	}
</style>
