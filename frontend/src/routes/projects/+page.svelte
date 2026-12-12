<script lang="ts">
	import Load from '#lib/Load.svelte';
	import { loadTask } from '#lib/load.svelte';
	const task = <T,>(get: () => Promise<T>, apply: (data: T) => void) => loadTask(get, apply, () => { void goto('/login/'); });
	import { focusAfterRemove, restoreFocus } from '#lib/focus';
	// Projects (SPEC §4-5): one card each, with its team. Renaming, recolouring and deleting a
	// project, and granting, changing or removing roles on it, take an admin or that
	// project's project-manager: everyone else reads.
	import Icon from '#lib/Icon.svelte';
	import { onMount, tick } from 'svelte';
	import { goto } from '$app/navigation';
	import { api, ApiError, type ProjectDeleteBlocker } from '#lib/api';
	import { freeColor, PROJECT_COLORS, tagOf, type Project, type ProjectColor } from '#lib/ownership';
	import Bell from '#lib/Bell.svelte';
	import ColorPicker from '#lib/ColorPicker.svelte';
	import TagInput from '#lib/TagInput.svelte';
	import { COLORS, footprint, inScope, OBJ_PATHS, readFilter, scope, type Entry, type Obj, type ObjKind } from '#lib/scope';
	import { OBJECT_KINDS } from '#lib/nav';
	import { errorText, plural } from '#lib/text';
	import Callout from '#lib/Callout.svelte';
	import { type Membership } from '#lib/roles';
	import { ask, dismissForm, say } from '#lib/notice.svelte';

	type ProjectCard = Project & { project_code: string; tags: string[]; delete_blockers: ProjectDeleteBlocker[] | null };
	let projects = $state<ProjectCard[]>([]);
	interface Person { id: number; email: string; display_name: string; global_role: string; deactivated: boolean }
	const ROLES = ['engineer', 'system-engineer', 'project-manager'];
	const BLOCKER_INFO: Record<string, { name: string; many?: string; href?: string }> = {
		rack: { name: 'rack' },
		server: { name: 'server' },
		equipment: { name: 'equipment item' },
		'non-rack-equipment': { name: 'non-rack equipment item' },
		'power-supply': { name: 'power supply', many: 'power supplies' },
		'project-membership': { name: 'project role' },
		'milestone-event': { name: 'milestone event', href: '/calendar/' },
		request: { name: 'request', href: '/requests/' },
		report: { name: 'report', href: '/reports/' },
		'scheduled-report': { name: 'scheduled report', href: '/reports/' }
	};
	let me = $state<{ id: number; global_role: string } | null>(null);
	let people = $state<Person[]>([]);
	let memberships = $state<Membership[]>([]);
	const canManage = (projectId: number) =>
		me?.global_role === 'admin' || memberships.some((m) => m.account_id === me?.id && m.project_id === projectId && m.role === 'project-manager');
	const label = (id: number) => {
		const p = people.find((x) => x.id === id);
		return p ? p.display_name || p.email : `account ${id}`;
	};
	const team = (projectId: number) => memberships.filter((m) => m.project_id === projectId);
	// Who may join: an active, non-viewer account with no role on it yet.
	const joinable = (projectId: number) =>
		people.filter((x) => !x.deactivated && x.global_role !== 'viewer' && !team(projectId).some((m) => m.account_id === x.id));
	let joining = $state<Record<number, { accounts: number[]; role: string }>>({});
	let granting = $state<number | null>(null);
	let grantErrors = $state<Record<number, string[]>>({});
	const canCreate = $derived(me?.global_role === 'admin' || me?.global_role === 'tech');
	const colorUsers = (color: ProjectColor, except?: number) =>
		projects.filter((p) => p.color === color && p.id !== except).map((p) => p.project_name);
	const paletteUsed = $derived(PROJECT_COLORS.every((color) => projects.some((p) => p.color === color)));
	// tag and color: '' until the user picks one; meanwhile the tag is the name's, the color the first unused.
	let project = $state({ code: '', name: '', tag: '', tags: [] as string[], color: '' as ProjectColor | '' });
	const projectTag = $derived(project.tag || tagOf(project.name));
	const projectColor = $derived(project.color || freeColor(projects));
	let error = $state('');
	const loading = $derived(projectLoad.loading);
	let loaded = $state(false); // the first load came back: an empty list is truly empty
	let newError = $state(''); // the modal's own, shown inside it
	let newDialog: HTMLDialogElement;
	let entries = $state<Entry[]>([]);
	const usingCode = (code: string, except?: number) => projects.find((p) => p.project_code === code && p.id !== except);
	const newCodeOwner = $derived(usingCode(project.code));
	// A project's footprint is what its links open: the device-list rows under its project filter.
	const today = new Date().toISOString().slice(0, 10);
	const footprintOf = (id: number) => {
		const s = scope(entries, projects, readFilter(new URLSearchParams({ project: String(id) })), today);
		return footprint(entries.filter((e) => inScope(e, s)), today);
	};

	async function run(fn: () => Promise<void>, fail = (msg: string) => (error = msg)) {
		try {
			fail('');
			await fn();
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return goto('/login/');
			fail(errorText(err));
		}
	}

	const projectLoad = task(() => api<ProjectCard[]>('GET', 'projects'), (value) => { joining = Object.fromEntries(value.map((p) => [p.id, { accounts: [], role: 'engineer' }])); projects = value; loaded = true; });
	const accountLoad = task(() => api<{ id: number; global_role: string }>('GET', 'me'), (value) => { me = value; });
	const peopleLoad = task(() => api<Person[]>('GET', 'people'), (value) => { people = value; });
	const teamsLoad = task(() => api<Membership[]>('GET', 'project-memberships'), (value) => { memberships = value; });
	const inventoryLoads = (Object.keys(OBJ_PATHS) as ObjKind[]).map((kind) => ({
		kind,
		task: task(() => api<Obj[]>('GET', OBJ_PATHS[kind]), (value) => {
			entries = [...entries.filter((entry) => entry.kind !== kind), ...value.map((item) => ({ kind, item }))];
		})
	}));
	onMount(() => { void Promise.allSettled([projectLoad.run(), accountLoad.run(), peopleLoad.run(), teamsLoad.run(), ...inventoryLoads.map(({ task }) => task.run())]); });

	// A project's own tag is derived from its name (by the server too), unless the user edits
	// the live preview; tags are shared ones such as "acme" (never "internal": that one marks
	// objects only, never a project).
	const createProject = (e: SubmitEvent) => {
		e.preventDefault();
		if (newCodeOwner) return;
		const body = { project_code: project.code, project_name: project.name, tag: project.tag || undefined, color: projectColor, tags: project.tags };
		run(
			async () => {
				const created = await api<(typeof projects)[number]>('POST', 'projects', body);
				joining[created.id] = { accounts: [], role: 'engineer' };
				projects.push(created);
				project = { code: '', name: '', tag: '', tags: [], color: '' };
				newDialog.close();
				say(`Project ${created.project_name} created.`);
			},
			(msg) => (newError = msg)
		);
	};
	// An edited tag follows the project tag rule as it is typed: lowercase, a space is "_".
	const typedTag = (e: Event) => (e.currentTarget as HTMLInputElement).value.toLowerCase().replace(/\s/g, '_');
	const retag = (e: Event) => (project.tag = typedTag(e));

	// Editing a project's code, name and tag (SPEC §4): the server renames the relation tags
	// naming its old tag in the same save. A tag left as it was keeps following the name if it
	// did; a cleared one goes back to the name's.
	let dialog: HTMLDialogElement;
	let editing = $state<ProjectCard | null>(null);
	let edit = $state({ code: '', name: '', tag: '', tags: [] as string[], color: PROJECT_COLORS[0] as ProjectColor });
	let editColorField: HTMLSpanElement;
	let editError = $state('');
	let saving = $state(false);
	const editCodeOwner = $derived(usingCode(edit.code, editing?.id));
	let editInitial = '';
	let editOpener: HTMLElement | null = null;
	const cancelEdit = () => dismissForm(dialog, JSON.stringify(edit) !== editInitial, saving);
	const openEdit = async (p: ProjectCard, focusColor = false) => {
		editOpener = document.activeElement as HTMLElement | null;
		editing = p;
		edit = { code: p.project_code, name: p.project_name, tag: p.tag, tags: [...p.tags], color: p.color };
		editError = '';
		editInitial = JSON.stringify(edit);
		dialog.showModal();
		if (focusColor) {
			await tick();
			editColorField.querySelector('button')?.focus();
		}
	};
	const saveEdit = (e: SubmitEvent) => {
		e.preventDefault();
		if (!editing || editCodeOwner || saving) return;
		const { id } = editing;
		const { code, name, tag, tags, color } = edit;
		saving = true;
		run(async () => {
			const updated = await api<ProjectCard>('PUT', `projects/${id}`, { project_code: code, project_name: name, tag, tags, color });
			projects = projects.map((p) => p.id === id ? updated : p);
			dialog.close();
			say(`Project ${updated.project_name} saved.`);
		}, (msg) => (editError = msg)).finally(() => (saving = false));
	};

	// If another writer adds a reference after the card loaded, its refusal
	// refreshes the same reasons used to disable Delete.
	async function deleteProject(p: ProjectCard, button: HTMLButtonElement) {
		if (granting === p.id || p.delete_blockers?.length) return;
		const actions = Array.from(document.querySelectorAll<HTMLButtonElement>('[data-delete-project]:not(:disabled)'));
		if (!(await ask(`Delete project ${p.project_name}?`, 'This also removes its alert history and relation tags.'))) return;
		run(async () => {
			try {
				await api('DELETE', `projects/${p.id}`);
			} catch (err) {
				if (!(err instanceof ApiError) || !err.details?.delete_blockers) throw err;
				p.delete_blockers = err.details.delete_blockers;
				return;
			}
			projects = projects.filter((x) => x.id !== p.id);
			await tick();
			focusAfterRemove(actions, button, document.getElementById('projects-title'));
			say(`Project ${p.project_name} deleted.`);
		});
	}

	// A project's team: who holds which role on it.
	async function reloadTeam() {
		const [team, latest] = await Promise.all([api<Membership[]>('GET', 'project-memberships'), api<ProjectCard[]>('GET', 'projects')]);
		memberships = team;
		for (const p of projects) {
			const refreshed = latest.find((x) => x.id === p.id);
			if (refreshed) p.delete_blockers = refreshed.delete_blockers;
		}
	}
	const addMembers = (e: SubmitEvent, p: ProjectCard) => {
		e.preventDefault();
		if (granting !== null) return;
		const summary = (e.currentTarget as HTMLFormElement).closest('details')?.querySelector('summary');
		const j = joining[p.id];
		const accounts = joinable(p.id).filter((person) => j.accounts.includes(person.id));
		if (!accounts.length) return;
		const role = j.role;
		granting = p.id;
		grantErrors[p.id] = [];
		run(async () => {
			const results = await Promise.allSettled(accounts.map(({ id }) =>
				api<Membership>('POST', 'project-memberships', { account_id: id, project_id: p.id, role })
			));
			const added: Membership[] = [];
			const failed: number[] = [];
			const errors: string[] = [];
			for (const [i, result] of results.entries()) {
				if (result.status === 'fulfilled') {
					added.push(result.value);
				} else {
					if (result.reason instanceof ApiError && result.reason.status === 401) throw result.reason;
					const { id } = accounts[i];
					failed.push(id);
					errors.push(`${label(id)}: ${errorText(result.reason)}`);
				}
			}
			j.accounts = failed;
			grantErrors[p.id] = errors;
			// Keep confirmed grants visible even if refreshing the project fails.
			memberships = [...memberships, ...added];
			if (added.length) say(`Added ${plural(added.length, 'person', 'people')} to ${p.project_name} as ${role}.`);
			await reloadTeam();
		}).finally(() => {
			granting = null;
			if (document.activeElement === document.body) summary?.focus();
		});
	};
	const changeRole = (m: Membership, select: HTMLSelectElement) =>
		run(async () => {
			try {
				await api('PUT', `project-memberships/${m.id}`, { ...m, role: select.value });
				say(`${label(m.account_id)} is now ${select.value}.`);
			} finally {
				select.value = m.role; // a refused change puts it back; the reload shows a kept one
				await reloadTeam();
			}
		});
	async function removeMember(m: Membership, p: Project, button: HTMLButtonElement) {
		if (granting !== null) return;
		const actions = Array.from(document.querySelectorAll<HTMLButtonElement>(`[data-remove-member="${p.id}"]`));
		if (!(await ask(`Remove ${label(m.account_id)} from ${p.project_name}?`, `They lose their ${m.role} role on it; their requests and decisions stay.`, 'Remove'))) return;
		run(async () => {
			await api('DELETE', `project-memberships/${m.id}`);
			await reloadTeam();
			await tick();
			focusAfterRemove(actions, button, document.getElementById(`project-${p.id}`));
			say(`${label(m.account_id)} removed from ${p.project_name}.`);
		});
	}
</script>

<svelte:head><title>Projects · Re::Rack</title></svelte:head>

<main>
	<Load task={projectLoad} label="Projects" />
	<Load task={accountLoad} label="Project permissions" />
	<Load task={peopleLoad} label="People" />
	<Load task={teamsLoad} label="Project teams" />
	{#each inventoryLoads as { kind, task } (kind)}<Load {task} label={OBJ_PATHS[kind]} />{/each}
	<h1 id="projects-title" tabindex="-1">Projects</h1>
	<Bell />
	{#if canCreate && projects.length}
		<p class="projects">{@render newButton()}</p>
	{/if}
	<div class="sr-only" role="status">{loading ? 'Loading projects…' : !loaded || projects.length ? '' : 'No projects yet.'}</div>
	<ul class="grid cards" aria-label="Projects" aria-busy={loading}>
		{#each projects as p (p.id)}
			{@const f = footprintOf(p.id)}
			{@const list = `/device-list/?project=${p.id}`}
			{@const members = team(p.id)}
			{@const blocks = p.delete_blockers ?? []}
			<li class="card">
				<div class="head">
					<div class="identity">
						{#if canManage(p.id)}
							<button type="button" class="icon color-shortcut" aria-label="Change colour of {p.project_name}" title="Change colour of {p.project_name}"
								onclick={() => openEdit(p, true)}><span class="swatch" style="background: {COLORS[p.color]}" aria-hidden="true"></span></button>
						{:else}
							<span class="swatch" style="background: {COLORS[p.color]}" aria-hidden="true"></span>
						{/if}
						<h2 id="project-{p.id}" tabindex="-1"><span class="code mono">{p.project_code}</span> {p.project_name}</h2>
					</div>
					{#if canManage(p.id)}
						<span class="row">
							<button type="button" class="small" onclick={() => openEdit(p)} aria-label="Edit {p.project_name}">Edit</button>
							<button class="danger icon" data-delete-project onclick={(e) => deleteProject(p, e.currentTarget)} aria-label="Delete {p.project_name}" title="Delete" disabled={blocks.length > 0} aria-disabled={granting === p.id || blocks.length > 0}
								aria-describedby={blocks.length ? `delete-blockers-${p.id}` : undefined}><Icon name="trash" /></button>
						</span>
					{/if}
				</div>
				<p class="footprint tabular" data-footprint>
					<a href="{list}&kind={OBJECT_KINDS.rack}">{plural(f.racks, 'rack')}</a>,
					<a href="{list}&kind={OBJECT_KINDS.rackable}">{f.rackable} rackable</a>,
					<a href="{list}&kind={OBJECT_KINDS.notRackable}">{f.other} not rackable</a>,
					<a href="{list}&reservation=active">{f.reserved} reserved</a>
				</p>
				{#if canManage(p.id) && blocks.length}
					<div id="delete-blockers-{p.id}" class="delete-blockers">
						<p role="status">To delete this project, remove or reassign these references first.</p>
						<ul>
							{#each blocks as b (b.kind)}
								{@const info = BLOCKER_INFO[b.kind] ?? { name: b.kind }}
								<li>
									{#if b.kind === 'project-membership'}
										{plural(b.count, info.name, info.many)} (Manage the team)
									{:else}
										<a href={info.href ?? list}>{plural(b.count, info.name, info.many)}</a>
									{/if}
								</li>
							{/each}
						</ul>
					</div>
				{/if}
				<div class="tags">
					<p><span class="muted">Own tag</span> <code class="mono">{p.tag}</code></p>
					{#if p.tags.length}
						<p><span class="muted">Shared tags</span> {#each p.tags as t (t)}<code class="mono">{t}</code>{/each}</p>
					{/if}
					<a href="/tags/?q={encodeURIComponent(p.tag)}" aria-label="Browse tags for {p.project_name}">Browse tags</a>
				</div>

				<!-- The team, read at a glance; its management folds under it. -->
				<p class="people" data-team>
					{#each members as m (m.id)}<span><span class="who">{label(m.account_id)}</span> <span class="muted">{m.role}</span></span>{:else}<span class="muted">Nobody holds a role on it yet.</span>{/each}
				</p>
				{#if canManage(p.id)}
				{@const eligible = joinable(p.id)}
				<details class="team">
					<summary>Manage the team</summary>
					<ul>
						{#each members as m (m.id)}
							<li>
								<span class="who">{label(m.account_id)}</span>
								<select disabled={granting !== null} aria-label="Role of {label(m.account_id)} on {p.project_name}" value={m.role} onchange={(e) => changeRole(m, e.currentTarget)}>
									{#each ROLES as r (r)}<option>{r}</option>{/each}
								</select>
								<button class="danger icon" aria-disabled={granting !== null} data-remove-member={p.id} onclick={(e) => removeMember(m, p, e.currentTarget)} aria-label="Remove {label(m.account_id)} from {p.project_name}" title="Remove from the team"><Icon name="trash" /></button>
							</li>
						{/each}
					</ul>
					{#if eligible.length}
						{@const j = joining[p.id]}
						{@const selected = eligible.filter((person) => j.accounts.includes(person.id)).length}
						<form class="join" aria-label="Add to the team of {p.project_name}" onsubmit={(e) => addMembers(e, p)}>
							<fieldset disabled={granting !== null}>
								<legend>People to add</legend>
								{#each eligible as x (x.id)}
									<label><input type="checkbox" checked={j.accounts.includes(x.id)}
										onchange={(e) => { j.accounts = e.currentTarget.checked ? [...j.accounts, x.id] : j.accounts.filter((id) => id !== x.id); }} />
										{x.display_name || x.email}</label>
								{/each}
							</fieldset>
							<label>Role <select disabled={granting !== null} bind:value={j.role}>{#each ROLES as r (r)}<option>{r}</option>{/each}</select></label>
							<button class="tabular" disabled={granting !== null || !selected}>
								{granting === p.id ? 'Adding…' : selected ? `Add ${plural(selected, 'person', 'people')}` : 'Add to team'}
							</button>
						</form>
					{/if}
					{#if grantErrors[p.id]?.length}
						<p role="alert">Some roles could not be granted. Review these people before trying again.</p>
						<ul>
							{#each grantErrors[p.id] as message}<li>{message}</li>{/each}
						</ul>
					{/if}
				</details>
				{/if}
				<div class="foot">
					<span class="row views">
						<a href="/global-visual/?project={p.id}" aria-label="Floor plan for {p.project_name}">Floor plan</a>
						<a href="/rack-view/?project={p.id}" aria-label="Rack view for {p.project_name}">Rack view</a>
					</span>
				</div>
			</li>
		{:else}
			<li class="card empty">
				{#if loaded}
					<h2>No projects yet</h2>
					{#if canCreate}
						<p>Create a project, then open Manage the team on its card to assign roles.</p>
						{@render newButton()}
					{:else}
						<p>Ask an admin or tech to create a project and grant you a role.</p>
					{/if}
				{:else}
					<p class="muted">{loading ? 'Loading…' : 'Could not load projects.'}</p>
				{/if}
			</li>
		{/each}
	</ul>
	{#snippet newButton()}
		<button type="button" class="primary" data-new onclick={() => { newError = ''; newDialog.showModal(); }}><Icon name="plus" size={16} /> New project</button>
	{/snippet}
	<dialog bind:this={dialog} oncancel={(e) => { e.preventDefault(); void cancelEdit(); }} aria-labelledby="edit-title" onclose={() => { restoreFocus(editOpener, document.getElementById('projects-title')); editing = null; }}>
		<form onsubmit={saveEdit} aria-label="Edit project">
			<h2 id="edit-title">Edit {editing?.project_name}</h2>
			<label>Code <input class="mono" required bind:value={edit.code} aria-invalid={!!editCodeOwner} aria-describedby={editCodeOwner ? 'edit-code-error' : undefined} /></label>
			{#if editCodeOwner}<p id="edit-code-error" role="alert">This code is used by {editCodeOwner.project_name}. Choose another code.</p>{/if}
			<label>Name <input required bind:value={edit.name} /></label>
			<label>Tag <input class="mono" value={edit.tag} oninput={(e) => (edit.tag = typedTag(e))} placeholder={tagOf(edit.name)} /></label>
			<p class="hint">Changing the tag renames its <code>::vm</code> and <code>::srv</code> relation tags too. Left empty, it follows the name.</p>
			<TagInput bind:tags={edit.tags} label="Shared tags" projectTags={projects.map((p) => p.tag)} placeholder="network storage" describedby="edit-tags-hint" />
			<p class="hint" id="edit-tags-hint">Separate shared tags with spaces.</p>
			<span class="field" bind:this={editColorField}><span class="caption">Colour</span>
				<ColorPicker label="Project colour" value={edit.color} usedBy={(c) => colorUsers(c, editing?.id)} allUsed={paletteUsed} pick={(c) => (edit.color = c)} />
			</span>
			{#if editError}<p role="alert">{editError}</p>{/if}
			<p class="row actions">
				<button aria-disabled={!!editCodeOwner || saving}>{saving ? 'Saving…' : 'Save'}</button>
				<button type="button" aria-disabled={saving} onclick={cancelEdit}>Cancel</button>
			</p>
		</form>
	</dialog>
	<dialog bind:this={newDialog} aria-labelledby="new-project-title">
		<form onsubmit={createProject} aria-label="New project">
			<h2 id="new-project-title">New project</h2>
			<label>Code <input class="mono" required bind:value={project.code} aria-invalid={!!newCodeOwner} aria-describedby={newCodeOwner ? 'new-code-hint new-code-error' : 'new-code-hint'} /></label>
			<p class="hint" id="new-code-hint">Use a unique code, such as <code class="mono">NET-OPS</code>.</p>
			{#if newCodeOwner}<p id="new-code-error" role="alert">This code is used by {newCodeOwner.project_name}. Choose another code.</p>{/if}
			<label>Name <input required bind:value={project.name} /></label>
			<label>
				Tag
				<input class="mono" value={projectTag} oninput={retag} aria-describedby="tag-source" />
			</label>
			<span id="tag-source" class="hint">
				{#if project.tag}edited <button type="button" class="small" onclick={() => (project.tag = '')}>Back to the name's</button>{:else}from the name{/if}
			</span>
			<TagInput bind:tags={project.tags} label="Shared tags" projectTags={projects.map((p) => p.tag)} placeholder="network storage" describedby="new-tags-hint" />
			<p class="hint" id="new-tags-hint">Separate shared tags with spaces.</p>
			<span class="field"><span class="caption">Colour</span>
				<ColorPicker label="Project colour" value={projectColor} usedBy={colorUsers} allUsed={paletteUsed} pick={(c) => (project.color = c)} />
			</span>
			{#if newError}<p role="alert">{newError}</p>{/if}
			<p class="row actions">
				<button disabled={!!newCodeOwner}>Add project</button>
				<button type="button" onclick={() => newDialog.close()}>Cancel</button>
			</p>
		</form>
	</dialog>
	<Callout bind:text={error} />
</main>

<style>
	.delete-blockers p {
		margin: 0;
	}
	.delete-blockers ul {
		margin: var(--space-1) 0;
		padding-left: var(--space-5);
	}
	.projects {
		margin-bottom: var(--space-5);
	}
	.cards {
		list-style: none;
		padding: 0;
		margin: 0 0 var(--space-5);
		grid-template-columns: repeat(auto-fill, minmax(min(19rem, 100%), 1fr));
		gap: var(--space-4);
	}
	.cards > .card {
		padding: var(--space-4);
		display: flex;
		flex-direction: column;
		gap: var(--space-2);
	}
	.empty {
		align-items: flex-start;
	}
	.empty :is(h2, p) {
		margin: 0;
	}
	.head {
		display: flex;
		align-items: flex-start;
		justify-content: space-between;
		gap: var(--space-2);
	}
	.head .row {
		flex-wrap: nowrap; /* Edit and Delete stay side by side however long the name */
	}
	.head h2 {
		margin: 0;
		overflow-wrap: anywhere;
	}
	.identity {
		display: flex;
		align-items: center;
		min-width: 0;
		gap: var(--space-1);
	}
	.identity > .swatch {
		flex: none;
	}
	.color-shortcut {
		min-width: 24px;
		min-height: 24px;
	}
	@media (pointer: coarse) {
		.color-shortcut {
			min-width: 44px;
			min-height: 44px;
		}
	}
	.code {
		display: block;
		font-size: 0.8em;
		font-weight: 600;
		color: var(--muted);
	}
	.tags {
		min-width: 0;
	}
	.tags p {
		margin: 0 0 var(--space-1);
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-1);
	}
	.tags code {
		min-width: 0;
		max-width: 100%;
		overflow-wrap: anywhere;
	}
	/* Its counts, each a link to its rows, then who holds a role on it. */
	.footprint {
		margin: 0;
		font-weight: 600;
	}
	.people {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-1) var(--space-3);
		margin: 0;
	}
	.people .who {
		font-weight: 550;
	}
	.views {
		font-size: 0.9em;
	}
	.team summary {
		cursor: pointer;
		font-weight: 550;
	}
	.team ul {
		list-style: none;
		margin: var(--space-2) 0;
		padding: 0;
		display: grid;
		gap: var(--space-1);
	}
	/* A member: the person's name over their role, the role select taking the width. */
	.team li {
		display: grid;
		grid-template-columns: 1fr auto;
		align-items: center;
		gap: var(--space-1) var(--space-2);
	}
	.team .who {
		grid-column: 1 / -1;
	}
	.who, .team li {
		overflow-wrap: anywhere;
	}
	.join {
		display: grid;
		grid-template-columns: 1fr auto;
		gap: var(--space-2);
		margin-top: var(--space-2);
	}
	.join fieldset {
		grid-column: 1 / -1;
		display: grid;
		min-width: 0;
		overflow-wrap: anywhere;
	}
	.join input:focus-visible {
		outline: 2px solid var(--accent-text);
		outline-offset: 2px;
	}
	.foot {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-2);
		margin-top: auto;
	}
	/* "edited / from the name" sits level with the Tag field it explains. */
	#tag-source {
		align-self: center;
	}
	/* The color picker is a button, not a labelable field: its caption looks like a label. */
	.field {
		display: inline-flex;
		flex-direction: column;
		align-items: flex-start;
		gap: var(--space-1);
	}
	.caption {
		font-size: max(11px, 0.85em);
		font-weight: 550;
		color: var(--muted);
	}
</style>
