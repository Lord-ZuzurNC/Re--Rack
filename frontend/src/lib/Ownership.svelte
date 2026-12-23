<script lang="ts">
	// An entity's tags and, on an object, its project (SPEC §3-4), shown apart: one
	// project line, then shared-tag and relation-tag chips. "Edit" replaces the shared tags
	// and an object's project, through a PUT of the whole entity; relation tags are written
	// by approving a request (SPEC §6), so they are not in the field and are sent back as
	// they are. The server checks both, and the form says up front what it would refuse for
	// the reader's role and the chosen project (tagRefusal). A container has no project:
	// neither line nor field. `inherited` (a rack's item cards) is the project not worth
	// repeating: the line shows only for an item whose project differs from it.
	import { tick, untrack } from 'svelte';
	import { api } from '#lib/api';
	import { putFresh } from '#lib/put-fresh';
	import { projectColor } from '#lib/scope';
	import { ownerLabel, ownsProject, splitTags, tagRefusal, type Owned, type Project } from '#lib/ownership';
	import TagInput from '#lib/TagInput.svelte';
	import { say } from './notice.svelte';
	import type { StakesData } from './move';
	import Stakes from './Stakes.svelte';
	import Panel from './Panel.svelte';

	let {
		path,
		item,
		projects,
		inherited,
		editable = true,
		editName,
		run,
		reload,
		onDirty,
		onSaved,
		inlineCard = false,
		projectStakes
	}: {
		inlineCard?: boolean;
		editName?: string;
		projectStakes?: StakesData;
		path: string; // API resource, e.g. 'servers'
		item: Owned;
		projects: Project[];
		inherited?: number | null;
		editable?: boolean;
		run: (fn: () => Promise<void>) => Promise<void>; // the page's error handling
		onDirty?: (dirty: boolean) => void;
		onSaved?: (before: Owned, after: Owned) => void;
		reload: () => Promise<void>; // after a save
	} = $props();

	let editing = $state(false);
	let confirmation = $state<Stakes>();
	let projectId = $state('');
	let originalProject = $state<number | null>(null);
	let originalTags: string[];
	let tags = $state<string[]>([]);
	let globalRole = $state('');
	const object = $derived(ownsProject(path));
	const changingProject = $derived((projectId === '' ? null : Number(projectId)) !== originalProject);
	const needsConfirmation = $derived(inlineCard && changingProject && projectStakes);
	const split = $derived(splitTags(item.tags ?? []));
	// On the object's card the project line already says Internal: its tag is not repeated.
	const shownTags = $derived(split.shared.filter((t) => !inlineCard || t !== 'internal' || item.project_id != null));
	// The field holds the shared tags only; relation tags go back untouched.
	const sent = $derived([...tags, ...split.relations]);
	const refusal = $derived(tagRefusal(path, globalRole, item.tags ?? [], sent, projectId === '' ? null : Number(projectId)));

	$effect(() => {
		const changed = editing && JSON.stringify(tags) !== JSON.stringify(originalTags);
		const report = onDirty;
		if (changed && report) {
			untrack(() => report(true));
			return () => untrack(() => report(false));
		}
	});

	function edit() {
		originalProject = item.project_id ?? null;
		projectId = originalProject == null ? '' : String(originalProject);
		originalTags = [...split.shared];
		tags = [...originalTags];
		editing = true;
		if (!globalRole)
			run(async () => {
				globalRole = (await api<{ global_role: string }>('GET', 'me')).global_role;
			});
	}

	function save(e: SubmitEvent) {
		e.preventDefault();
		if (needsConfirmation && !confirmation?.validate()) return;
		const added = tags.filter((t) => !originalTags.includes(t));
		const removed = originalTags.filter((t) => !tags.includes(t));
		const project = object && changingProject ? { project_id: projectId === '' ? null : Number(projectId) } : {};
		run(async () => {
			let before!: Owned;
			const saved = await putFresh<Owned>(`${path}/${item.id}`, (fresh) => {
				before = fresh;
				return { ...project, tags: [...new Set([...fresh.tags.filter((t) => !removed.includes(t)), ...added])] };
			});
			onSaved?.(before, saved);
			editing = false;
			await reload();
			await focusEdit();
			say(object ? 'Project and tags saved.' : 'Tags saved.');
		});
	}
	// In the card, Edit is re-created on close (and the page remounts it on reload): find the new one.
	async function focusEdit() {
		await tick();
		if (inlineCard) document.querySelector<HTMLElement>('[data-edit="ownership"]')?.focus();
	}
	function close() {
		editing = false;
		void focusEdit();
	}
</script>

{#if inlineCard}
	<div class="card-head"><h2>Project and tags</h2>{#if editable && !editing}<button type="button" class="small" data-edit="ownership" onclick={edit}>Edit</button>{/if}</div>
{/if}
{#if !inlineCard || !editing}
<span class="owner-line">
{#if object && item.project_id !== inherited}<span data-owner>Project: <span class="swatch" style="background: {projectColor(item.project_id, projects)}"></span> {inlineCard ? projects.find((p) => p.id === item.project_id)?.project_name ?? ownerLabel(item.project_id ?? null, []) : ownerLabel(item.project_id ?? null, projects)}</span>{/if}
{#if shownTags.length}<span data-tags>Tags: {#each shownTags as t (t)}<code>{t}</code> {/each}</span>{/if}
{#if split.relations.some((t) => !inlineCard || !t.endsWith('::vm'))}<span data-relations>Hosts for: {#each split.relations.filter((t) => !inlineCard || !t.endsWith('::vm')) as t (t)}<code>{t}</code> {/each}</span>{/if}
<!-- Stays in place while its form is open: closing gives it the focus back. -->
{#if editable && !inlineCard}<button type="button" class="small" aria-expanded={editing} onclick={() => (editing ? (editing = false) : edit())}>{object ? 'Edit project/tags' : editName ? `Edit ${editName} tags` : 'Edit tags'}</button>{/if}
</span>
{/if}
{#if editing}
	<Panel onclose={close}><form onsubmit={save} aria-label={object ? 'Project and tags' : 'Tags'} class="ownership" class:inlineCard>
		{#if object}
			<label>
				Project
				<select aria-label="Project" bind:value={projectId}>
					<option value="">{inlineCard ? 'No project (requires the internal tag)' : 'none (internal only)'}</option>
					{#each projects.filter((p) => !p.closed || p.id === item.project_id) as p (p.id)}<option value={String(p.id)}>{p.project_name}{inlineCard ? '' : ` (${p.tag})`}</option>{/each}
				</select>
			</label>
		{/if}
		<TagInput bind:tags projectTags={projects.map((p) => p.tag)} allowInternal={object && globalRole === 'admin'} placeholder="network storage" describedby={refusal ? `tag-refusal-${item.id}` : undefined} />
		{#if needsConfirmation}
			{#key JSON.stringify([projectId, needsConfirmation])}
				<Stakes data={needsConfirmation} bind:this={confirmation} />
			{/key}
		{/if}
		<span class="row" class:foot={inlineCard}>
			<button class="primary" class:small={!inlineCard} disabled={refusal !== ''}>Save</button>
			<button type="button" class:small={!inlineCard} onclick={close}>Cancel</button>
		</span>
		{#if refusal}<span class="warning" id="tag-refusal-{item.id}" role="status">{refusal}</span>{/if}
	</form></Panel>
{/if}

<style>

	.owner-line { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--space-2) var(--space-3); }
	/* Sits inline in its line, fields side by side. */
	.ownership {
		display: inline-flex;
		flex-wrap: wrap;
		align-items: flex-end;
		gap: var(--space-2);
		margin: var(--space-2) 0;
		padding: var(--space-3);
		border: 1px solid var(--border);
		border-radius: var(--radius);
		background: var(--surface-2);
		vertical-align: top;
	}
	.ownership [role='status'],
	.foot {
		flex-basis: 100%;
	}
	/* In the object's own card: no box of its own, the same foot as Details. */
	.ownership.inlineCard {
		display: flex;
		margin: 0;
		padding: 0;
		border: 0;
		background: none;
	}
</style>
