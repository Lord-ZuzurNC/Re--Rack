<script lang="ts" generics="T">
	import { onDestroy, tick, type Snippet } from 'svelte';
	import { entersTip, tipPosition } from '#lib/tip';

	type Anchor = { x: number; y: number; span?: number };
	type Trigger = { value: T; at: Anchor; source: EventTarget; bounds?: HTMLElement; row?: HTMLElement };
	let { id, children, interactive = false, planPreview = false, bottomSheet = false }: {
		id: string; interactive?: boolean; planPreview?: boolean; bottomSheet?: boolean; children: Snippet<[T, boolean]>;
	} = $props();
	let pointer = $state.raw<Trigger | null>(null);
	let focus = $state.raw<Trigger | null>(null);
	let panel = $state.raw<Trigger | null>(null);
	let leaveTimer: ReturnType<typeof setTimeout>;
	const active = $derived(focus ?? panel ?? pointer);
	const actionable = $derived(interactive || (planPreview && !!panel));
	const sheet = $derived(actionable && bottomSheet);

	export function dismiss() {
		clearTimeout(leaveTimer);
		pointer = focus = panel = null;
	}

	export function show(value: T, at: Anchor, source: EventTarget, keyboard = false, bounds?: HTMLElement) {
		if (planPreview && panel) return;
		const trigger = { value, at, source, bounds };
		if (keyboard) focus = trigger;
		else {
			clearTimeout(leaveTimer);
			pointer = trigger;
		}
	}

	export function leave(source: EventTarget, keyboard = false) {
		if (keyboard) {
			if (focus?.source === source) focus = null;
		} else if (pointer?.source === source) {
			if (planPreview) {
				pointer = null;
				return;
			}
			// Give the pointer time to cross the gap between the trigger and the panel.
			clearTimeout(leaveTimer);
			leaveTimer = setTimeout(() => (pointer = null), 400);
		}
	}

	export async function open(value: T, at: Anchor, source: HTMLElement, options: { bounds?: HTMLElement; row?: HTMLElement } = {}) {
		if (options.row && panel?.source === source) return;
		dismiss();
		panel = { value, at, source, ...options };
		if (options.row) return;
		const opened = panel;
		await tick();
		if (panel === opened) element?.querySelector<HTMLElement>('a, button')?.focus({ preventScroll: true });
	}

	export function close() {
		const source = actionable && element?.contains(document.activeElement) ? active?.source : null;
		// Restore focus while the panel still owns it, so a focus trigger cannot reopen it.
		if (source instanceof HTMLElement) source.focus({ preventScroll: true });
		dismiss();
	}

	onDestroy(() => clearTimeout(leaveTimer));

	let element = $state<HTMLDivElement>();
	let w = $state(0);
	let h = $state(0);
	let vw = $state(0);
	let vh = $state(0);
	let bounds = $state<DOMRect>();
	let row = $state<DOMRect>();
	let sourceRect = $state<DOMRect>();
	$effect(() => {
		if (!planPreview || !active) return;
		const current = active;
		const measure = () => {
			bounds = current.bounds?.getBoundingClientRect();
			row = (current.row?.closest('.table-wrap') ?? current.row)?.getBoundingClientRect();
			sourceRect = current.source instanceof HTMLElement ? current.source.getBoundingClientRect() : undefined;
		};
		measure();
		window.addEventListener('scroll', measure, true);
		window.addEventListener('resize', measure);
		return () => {
			window.removeEventListener('scroll', measure, true);
			window.removeEventListener('resize', measure);
		};
	});
	// Scroll only the preview, never the surrounding page. Reposition after layout
	// settles, including when a passive hover becomes an interactive preview.
	$effect(() => {
		if (!planPreview || !active || !element || !h) return;
		const panel = element;
		const frame = requestAnimationFrame(() => {
			const unit = panel.querySelector<HTMLElement>('[data-preview-unit]')?.dataset.previewUnit;
			const target = panel.querySelector<HTMLElement>(`[data-unit="${unit}"]`);
			const header = panel.querySelector<HTMLElement>('[data-preview-header]')?.offsetHeight ?? 0;
			panel.scrollTop = target ? panel.scrollTop + target.getBoundingClientRect().top
				- panel.getBoundingClientRect().top - (panel.clientHeight + header) / 2 : 0;
		});
		return () => cancelAnimationFrame(frame);
	});
	// Leave room below the last trigger so even a bottom-row item can scroll above the sheet.
	$effect(() => {
		if (!sheet || planPreview || !active || !h || !(active.source instanceof HTMLElement)) return;
		const source = active.source;
		const previous = document.body.style.paddingBottom;
		document.body.style.paddingBottom = h + 'px';
		const overlap = source.getBoundingClientRect().bottom + h + 8 - vh;
		if (overlap > 0) window.scrollBy(0, overlap);
		return () => { document.body.style.paddingBottom = previous; };
	});
	const placement = $derived.by((): { left: number; top: number; maxWidth?: number; maxHeight?: number } | null => {
		if (!active || sheet) return null;
		const { x, y, span } = active.at;
		if (active.bounds && bounds) {
			const left = Math.max(bounds.left, 0);
			const top = Math.max(bounds.top, 0);
			const maxWidth = Math.max(0, Math.min(bounds.right, vw) - left);
			const maxHeight = Math.max(0, Math.min(bounds.bottom, vh) - top);
			const p = tipPosition(x - left, y - top, w, h, maxWidth, maxHeight);
			return { left: p.left + left, top: p.top + top, maxWidth, maxHeight };
		}
		if (active.row && row && sourceRect) {
			const gap = 8;
			const fitsRight = row.right + gap + w <= vw;
			const fitsLeft = row.left - gap >= w;
			if (fitsRight || fitsLeft) {
				return {
					left: fitsRight ? row.right + gap : row.left - gap - w,
					top: Math.max(0, Math.min(sourceRect.top, vh - h))
				};
			}
			const trigger = active.row.getBoundingClientRect();
			const below = Math.max(0, vh - trigger.bottom - gap);
			const above = Math.max(0, trigger.top - gap);
			return {
				left: Math.max(0, Math.min(sourceRect.left, vw - w)),
				top: below >= above ? Math.max(0, trigger.bottom + gap) : Math.max(0, Math.min(vh - h, trigger.top - gap - h)),
				maxHeight: Math.max(above, below)
			};
		}
		return tipPosition(x, y, w, h, vw, vh, 16, span);
	});
</script>

<svelte:window bind:innerWidth={vw} bind:innerHeight={vh} onkeydown={(e) => {
	if (!active) return;
	if (e.key === 'Escape') {
		close();
	} else if (entersTip(e.key, actionable, e.target === active.source)) {
		const action = element?.querySelector<HTMLElement>(planPreview ? 'a, button' : 'a');
		if (!action) return;
		e.preventDefault();
		panel = active;
		action.focus();
	}
}} onpointerdown={(e) => {
	if (planPreview && panel && !element?.contains(e.target as Node) && panel.source !== e.target) dismiss();
}} />

<div {id} bind:this={element} class="tip" data-table-preview={active?.row ? true : undefined} class:plan-preview={planPreview} class:passive={planPreview && !actionable} class:sheet
	role={actionable ? 'dialog' : 'tooltip'} aria-label={actionable ? (planPreview ? 'Rack preview' : 'Item details') : undefined}
	hidden={!active || placement?.maxHeight === 0} bind:offsetWidth={w} bind:offsetHeight={h}
	style:left={placement ? `${placement.left}px` : undefined}
	style:top={placement ? (planPreview ? `${placement.top}px` : `max(${placement.top}px, var(--bar-h, 0px))`) : undefined}
	style:max-width={placement?.maxWidth !== undefined ? `${placement.maxWidth}px` : undefined}
	style:max-height={placement?.maxHeight !== undefined ? `${placement.maxHeight}px` : undefined}
	onpointerenter={() => {
		if (planPreview) return;
		clearTimeout(leaveTimer);
		panel = active;
	}}
	onpointerleave={() => {
		if (planPreview) return;
		if (!interactive || !element?.contains(document.activeElement)) panel = null;
		if (pointer) leave(pointer.source);
	}}
	onfocusout={(e) => {
		if (planPreview && e.relatedTarget === active?.source) return;
		if (actionable && !element?.contains(e.relatedTarget as Node | null)) {
			if (planPreview) dismiss();
			else panel = null;
		}
	}}>
	{#if active}{@render children(active.value, actionable)}{/if}
</div>

<style>
	.tip {
		position: fixed;
		z-index: 20;
		width: max-content;
		max-width: 100vw;
		max-height: calc(100dvh - var(--bar-h, 0px));
		overflow: auto;
		padding: var(--space-3);
		background: var(--surface);
		border: 1px solid var(--border);
		border-radius: var(--radius);
		box-shadow: var(--shadow-lg);
	}
	.plan-preview:not(.sheet) { width: min(27rem, 100vw); }
	.passive {
		pointer-events: none;
	}
	.sheet {
		inset: auto 0 0;
		width: auto;
		max-height: 42svh;
		border-radius: var(--radius) var(--radius) 0 0;
		padding-bottom: max(var(--space-3), env(safe-area-inset-bottom));
	}
</style>
