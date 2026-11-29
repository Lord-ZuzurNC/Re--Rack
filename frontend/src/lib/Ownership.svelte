<script lang="ts">
	// An item's owning project and its tags (DESIGN §3-4), shown apart: one owner line,
	// then shared-tag and relation-tag chips. "Edit" sets or clears the explicit project
	// and replaces the tags, through a PUT of the whole item; the server checks the tags,
	// and the form says up front what it would refuse for the reader's role and the chosen
	// project (tagRefusal).
	import { api } from '#lib/api';
	import { ownerLabel, parseTags, splitTags, tagRefusal, type Owned, type Project } from '#lib/ownership';

	let {
		path,
		item,
		projects,
		run,
		reload
	}: {
		path: string; // API resource, e.g. 'servers'
		item: Owned;
		projects: Project[];
		run: (fn: () => Promise<void>) => Promise<void>; // the page's error handling
		reload: () => Promise<void>; // what the item's containees inherit may have changed
	} = $props();

	let editing = $state(false);
	let projectId = $state('');
	let tagInput = $state('');
	let globalRole = $state('');
	const split = $derived(splitTags(item.tags ?? []));
	const refusal = $derived(tagRefusal(path, globalRole, item.tags ?? [], parseTags(tagInput), projectId === '' ? null : Number(projectId)));

	function edit() {
		projectId = item.project_id === null ? '' : String(item.project_id);
		tagInput = (item.tags ?? []).join(', ');
		editing = true;
		if (!globalRole)
			run(async () => {
				globalRole = (await api<{ global_role: string }>('GET', 'me')).global_role;
			});
	}

	function save(e: SubmitEvent) {
		e.preventDefault();
		const body = { ...item, project_id: projectId === '' ? null : Number(projectId), tags: parseTags(tagInput) };
		run(async () => {
			await api('PUT', `${path}/${item.id}`, body);
			editing = false;
			await reload();
		});
	}
</script>

<span data-owner>Project: {ownerLabel(item.effective_project, projects)}</span>
{#if split.shared.length}<span data-tags>Tags: {#each split.shared as t (t)}<code>{t}</code> {/each}</span>{/if}
{#if split.relations.length}<span data-relations>Hosts for: {#each split.relations as t (t)}<code>{t}</code> {/each}</span>{/if}
{#if !editing}
	<button type="button" onclick={edit}>Edit project/tags</button>
{:else}
	<form onsubmit={save} aria-label="Project and tags" style="display: inline">
		<label>
			Project
			<select bind:value={projectId}>
				<option value="">inherit from container</option>
				{#each projects as p (p.id)}<option value={String(p.id)}>{p.project_name} ({p.tag})</option>{/each}
			</select>
		</label>
		<label>Tags <input placeholder="internal, acme::vm" aria-describedby={refusal ? `tag-refusal-${item.id}` : undefined} bind:value={tagInput} /></label>
		<button disabled={refusal !== ''}>Save</button>
		<button type="button" onclick={() => (editing = false)}>Cancel</button>
		{#if refusal}<span id="tag-refusal-{item.id}" role="status">{refusal}</span>{/if}
	</form>
{/if}
