<script lang="ts">
	// Projects (SPEC §4-5): one card each, with its team. Renaming, recolouring and deleting a
	// project, and granting, changing or removing roles on it, take an admin or that
	// project's project-manager: everyone else reads.
	import Icon from '#lib/Icon.svelte';
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { api, ApiError, type ProjectDeleteBlocker } from '#lib/api';
	import { freeColor, tagOf, type Project, type ProjectColor } from '#lib/ownership';
	import Bell from '#lib/Bell.svelte';
	import ColorPicker from '#lib/ColorPicker.svelte';
	import TagInput from '#lib/TagInput.svelte';
	import { COLORS, footprint, inScope, OBJ_PATHS, readFilter, scope, type Entry, type Obj, type ObjKind } from '#lib/scope';
	import { OBJECT_KINDS } from '#lib/nav';
	import { errorText, plural } from '#lib/text';
	import Callout from '#lib/Callout.svelte';
	import { ask, say } from '#lib/notice.svelte';

	type ProjectCard = Project & { project_code: string; tags: string[]; delete_blockers: ProjectDeleteBlocker[] | null };
	let projects = $state<ProjectCard[]>([]);
	interface Person { id: number; email: string; display_name: string; global_role: string; deactivated: boolean }
	interface Membership { id: number; account_id: number; project_id: number; role: string }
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
	let joining = $state<Record<number, { account_id: number; role: string }>>({});
	// tag and color: '' until the user picks one; meanwhile the tag is the name's, the color the first unused.
	let project = $state({ code: '', name: '', tag: '', tags: [] as string[], color: '' as ProjectColor | '' });
	const projectTag = $derived(project.tag || tagOf(project.name));
	const projectColor = $derived(project.color || freeColor(projects));
	let error = $state('');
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

	onMount(() => {
		run(async () => {
			const kinds = Object.keys(OBJ_PATHS) as ObjKind[];
			let objs: Entry[][];
			[projects, objs, me, people, memberships] = await Promise.all([
				api('GET', 'projects'),
				Promise.all(kinds.map((kind) => api<Obj[]>('GET', OBJ_PATHS[kind]).then((l) => l.map((item) => ({ kind, item }))))),
				api<{ id: number; global_role: string }>('GET', 'me'),
				api<Person[]>('GET', 'people'),
				api<Membership[]>('GET', 'project-memberships')
			]);
			entries = objs.flat();
			loaded = true;
			joining = Object.fromEntries(projects.map((p) => [p.id, { account_id: 0, role: 'engineer' }]));
		});
	});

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
				projects.push(created);
				joining[created.id] = { account_id: 0, role: 'engineer' };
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
	// Only main's callout clears itself: a refusal in the edit form stays next to it.
	let edit = $state({ code: '', name: '', tag: '' });
	const editCodeOwner = $derived(usingCode(edit.code, editing?.id));
	const openEdit = (p: (typeof projects)[number]) => {
		editing = p;
		edit = { code: p.project_code, name: p.project_name, tag: p.tag };
		error = '';
		dialog.showModal();
	};
	const saveEdit = (e: SubmitEvent) => {
		e.preventDefault();
		if (editCodeOwner) return;
		const p = editing!;
		run(async () => {
			Object.assign(p, await api('PUT', `projects/${p.id}`, { ...p, project_code: edit.code, project_name: edit.name, tag: edit.tag }));
			dialog.close();
			say(`Project ${p.project_name} saved.`);
		});
	};

	// A project's color stays editable, like its name.
	const recolor = (p: Project, color: ProjectColor) =>
		run(async () => {
			Object.assign(p, await api('PUT', `projects/${p.id}`, { ...p, color }));
			say(`${p.project_name}'s colour changed.`);
		});

	// If another writer adds a reference after the card loaded, its refusal
	// refreshes the same reasons used to disable Delete.
	async function deleteProject(p: ProjectCard) {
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
			say(`Project ${p.project_name} deleted.`);
		});
	}

	// A project's team: who holds which role on it.
	async function reloadTeam() {
		[memberships, projects] = await Promise.all([api<Membership[]>('GET', 'project-memberships'), api<ProjectCard[]>('GET', 'projects')]);
	}
	const addMember = (e: SubmitEvent, projectId: number) => {
		e.preventDefault();
		const j = joining[projectId];
		run(async () => {
			await api('POST', 'project-memberships', { account_id: j.account_id, project_id: projectId, role: j.role });
			joining[projectId] = { account_id: 0, role: 'engineer' };
			await reloadTeam();
			say(`${label(j.account_id)} joined as ${j.role}.`);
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
	async function removeMember(m: Membership, p: Project) {
		if (!(await ask(`Remove ${label(m.account_id)} from ${p.project_name}?`, `They lose their ${m.role} role on it; their requests and decisions stay.`, 'Remove'))) return;
		run(async () => {
			await api('DELETE', `project-memberships/${m.id}`);
			await reloadTeam();
			say(`${label(m.account_id)} removed from ${p.project_name}.`);
		});
	}
</script>

<svelte:head><title>Projects · Re::Rack</title></svelte:head>

<main>
	<h1>Projects</h1>
	<Bell />
	<p class="projects"><button type="button" class="primary" data-new onclick={() => { newError = ''; newDialog.showModal(); }}><Icon name="plus" size={16} /> New project</button></p>
	<ul class="grid cards" aria-label="Projects">
		{#each projects as p (p.id)}
			{@const f = footprintOf(p.id)}
			{@const list = `/device-list/?project=${p.id}`}
			{@const members = team(p.id)}
			{@const blocks = p.delete_blockers ?? []}
			<li class="card" style="border-top-color: {COLORS[p.color]}">
				<div class="head">
					<h3><span class="code">{p.project_code}</span> <span class="swatch" style="background: {COLORS[p.color]}"></span> {p.project_name}</h3>
					{#if canManage(p.id)}
						<span class="row">
							<button type="button" class="small" onclick={() => openEdit(p)} aria-label="Edit {p.project_name}">Edit</button>
							<button class="danger icon" onclick={() => deleteProject(p)} aria-label="Delete {p.project_name}" title="Delete" disabled={blocks.length > 0}
								aria-describedby={blocks.length ? `delete-blockers-${p.id}` : undefined}><Icon name="trash" /></button>
						</span>
					{/if}
				</div>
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
					<a href="/tags/?q={encodeURIComponent(p.tag)}">Browse tags</a>
				</div>
				<p class="footprint tabular" data-footprint>
					<a href="{list}&kind={OBJECT_KINDS.rack}">in {plural(f.racks, 'rack')}</a>,
					<a href="{list}&kind={OBJECT_KINDS.rackable}">{f.rackable} rackable</a>,
					<a href="{list}&kind={OBJECT_KINDS.notRackable}">{f.other} not rackable</a>,
					<a href="{list}&reservation=active">{f.reserved} reserved</a>
				</p>
				<!-- The team, read at a glance; its management folds under it. -->
				<p class="people" data-team>
					{#each members as m (m.id)}<span><span class="who">{label(m.account_id)}</span> <span class="muted">{m.role}</span></span>{:else}<span class="muted">Nobody holds a role on it yet.</span>{/each}
				</p>
				{#if canManage(p.id)}
				<details class="team">
					<summary>Manage the team</summary>
					<ul>
						{#each members as m (m.id)}
							<li>
								<span class="who">{label(m.account_id)}</span>
								<select aria-label="Role of {label(m.account_id)} on {p.project_name}" value={m.role} onchange={(e) => changeRole(m, e.currentTarget)}>
									{#each ROLES as r (r)}<option>{r}</option>{/each}
								</select>
								<button class="danger icon" onclick={() => removeMember(m, p)} aria-label="Remove {label(m.account_id)} from {p.project_name}" title="Remove from the team"><Icon name="trash" /></button>
							</li>
						{/each}
					</ul>
					{#if joinable(p.id).length && joining[p.id]}
						{@const j = joining[p.id]}
						<form class="join" aria-label="Add to the team of {p.project_name}" onsubmit={(e) => addMember(e, p.id)}>
							<select required aria-label="Person" bind:value={j.account_id}>
								<option value={0} disabled>add a person</option>
								{#each joinable(p.id) as x (x.id)}<option value={x.id}>{x.display_name || x.email}</option>{/each}
							</select>
							<select aria-label="Role" bind:value={j.role}>{#each ROLES as r (r)}<option>{r}</option>{/each}</select>
							<button>Add</button>
						</form>
					{/if}
				</details>
				{/if}
				<div class="foot">
					<span class="row views">
						<a href="/global-visual/?project={p.id}">Global visual</a>
						<a href="/rack-view/?project={p.id}">Rack view</a>
					</span>
					{#if canManage(p.id)}<ColorPicker label="Color of {p.project_name}" value={p.color} pick={(c) => recolor(p, c)} />{/if}
				</div>
			</li>
		{:else}
			<li class="muted">{loaded ? 'No project yet.' : 'Loading…'}</li>
		{/each}
	</ul>
	<dialog bind:this={dialog} aria-labelledby="edit-title" onclose={() => (editing = null)}>
		<form onsubmit={saveEdit} aria-label="Edit project">
			<h2 id="edit-title">Edit {editing?.project_name}</h2>
			<label>Code <input required bind:value={edit.code} aria-invalid={!!editCodeOwner} aria-describedby={editCodeOwner ? 'edit-code-error' : undefined} /></label>
			{#if editCodeOwner}<p id="edit-code-error" role="alert">This code is used by {editCodeOwner.project_name}. Choose another code.</p>{/if}
			<label>Name <input required bind:value={edit.name} /></label>
			<label>Tag <input class="tag-preview" value={edit.tag} oninput={(e) => (edit.tag = typedTag(e))} placeholder={tagOf(edit.name)} /></label>
			<p class="hint">Changing the tag renames its <code>::vm</code> and <code>::srv</code> relation tags too. Left empty, it follows the name.</p>
			{#if editing && error}<p role="alert">{error}</p>{/if}
			<p class="row actions">
				<button disabled={!!editCodeOwner}>Save</button>
				<button type="button" onclick={() => dialog.close()}>Cancel</button>
			</p>
		</form>
	</dialog>
	<dialog bind:this={newDialog} aria-labelledby="new-project-title">
		<form onsubmit={createProject} aria-label="New project">
			<h2 id="new-project-title">New project</h2>
			<label>Code <input required bind:value={project.code} aria-invalid={!!newCodeOwner} aria-describedby={newCodeOwner ? 'new-code-error' : undefined} /></label>
			{#if newCodeOwner}<p id="new-code-error" role="alert">This code is used by {newCodeOwner.project_name}. Choose another code.</p>{/if}
			<label>Name <input required bind:value={project.name} /></label>
			<label>
				Tag
				<input class="tag-preview" value={projectTag} oninput={retag} aria-describedby="tag-source" />
			</label>
			<span id="tag-source" class="hint">
				{#if project.tag}edited <button type="button" class="small" onclick={() => (project.tag = '')}>Back to the name's</button>{:else}from the name{/if}
			</span>
			<TagInput bind:tags={project.tags} label="Shared tags" projectTags={projects.map((p) => p.tag)} placeholder="network storage" />
			<span class="field"><span class="caption">Color</span> <ColorPicker label="Color" value={projectColor} pick={(c) => (project.color = c)} /></span>
			{#if newError}<p role="alert">{newError}</p>{/if}
			<p class="row actions">
				<button disabled={!!newCodeOwner}>Add project</button>
				<button type="button" onclick={() => newDialog.close()}>Cancel</button>
			</p>
		</form>
	</dialog>
	{#if !editing}<Callout bind:text={error} />{/if}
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
		grid-template-columns: repeat(auto-fill, minmax(19rem, 1fr));
		gap: var(--space-4);
	}
	/* The project's color as the card's header strip. */
	.cards > .card {
		border-top-width: 4px;
		padding: var(--space-4);
		display: flex;
		flex-direction: column;
		gap: var(--space-2);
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
	.head h3 {
		margin: 0;
		text-wrap: balance;
	}
	.code {
		display: block;
		font-family: var(--mono);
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
		overflow-wrap: anywhere;
	}
	.join {
		display: grid;
		grid-template-columns: 1fr auto;
		gap: var(--space-2);
		margin-top: var(--space-2);
	}
	.join select:first-child {
		grid-column: 1 / -1;
	}
	.foot {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-2);
		margin-top: auto;
	}
	.tag-preview {
		font-family: var(--mono);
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
		font-size: 0.85em;
		font-weight: 550;
		color: var(--muted);
	}
</style>
