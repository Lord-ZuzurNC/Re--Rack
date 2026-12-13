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
	import { page } from '$app/state';
	import { api, ApiError, type ProjectDeleteBlocker } from '#lib/api';
	import { freeColor, PROJECT_COLORS, tagOf, type Project, type ProjectColor } from '#lib/ownership';
	import Bell from '#lib/Bell.svelte';
	import ColorPicker from '#lib/ColorPicker.svelte';
	import TagInput from '#lib/TagInput.svelte';
	import { COLORS, footprint, inScope, OBJ_PATHS, readFilter, reservationStatus, scope, type Entry, type Obj, type ObjKind } from '#lib/scope';
	import { OBJECT_KINDS } from '#lib/nav';
	import { errorText, plural } from '#lib/text';
	import Callout from '#lib/Callout.svelte';
	import { canPlan, type Membership } from '#lib/roles';
	import { formatDate, localDay } from '#lib/dates';
	import type { Milestone } from '#lib/milestones';
	import { projectMilestoneState } from '#lib/project-milestones';
	import { ask, dismissForm, say } from '#lib/notice.svelte';

	type ProjectCard = Project & { project_code: string; tags: string[]; delete_blockers: ProjectDeleteBlocker[] | null };
	let projects = $state<ProjectCard[]>([]);
	interface Person { id: number; email: string; display_name: string; global_role: string; deactivated: boolean }
	const ROLES = {
		engineer: 'Engineer',
		'system-engineer': 'System engineer',
		'project-manager': 'Project manager'
	};
	const roleName = (role: string) => ROLES[role as keyof typeof ROLES] ?? role;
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
		const name = p ? p.display_name || p.email : `Account ${id}`;
		return id === me?.id ? `${name} (you)` : name;
	};
	const team = (projectId: number) => memberships.filter((m) => m.project_id === projectId);
	// Who may join: an active, non-viewer account with no role on it yet.
	const joinable = (projectId: number) =>
		people.filter((x) => !x.deactivated && x.global_role !== 'viewer' && !team(projectId).some((m) => m.account_id === x.id));
	let joining = $state<Record<number, { accounts: number[]; role: string }>>({});
	let granting = $state<number | null>(null);
	let staged = $state<Record<number, string>>({});
	let peopleFilter = $state<Record<number, string>>({});
	let teamOpen = $state<Record<number, boolean>>({});
	let showClosed = $state(false);
	let search = $state('');
	let sort = $state<'name' | 'code'>('name');
	let milestones = $state<Milestone[]>([]);
	const linkedId = $derived(Number(page.url.searchParams.get('id')));
	const shown = $derived(projects.filter((p) => (!p.closed || showClosed || linkedId === p.id)
		&& (!linkedId || p.id === linkedId)
		&& `${p.project_name} ${p.project_code} ${p.tag}`.toLowerCase().includes(search.trim().toLowerCase()))
		.sort((a, b) => sort === 'code' ? a.project_code.localeCompare(b.project_code) : a.project_name.localeCompare(b.project_name)));
	let grantErrors = $state<Record<number, string[]>>({});
	const canCreate = $derived(me?.global_role === 'admin' || me?.global_role === 'tech');
	const colorUsers = (color: ProjectColor, except?: number) =>
		projects.filter((p) => p.color === color && p.id !== except).map((p) => p.project_name);
	const paletteUsed = $derived(PROJECT_COLORS.every((color) => projects.some((p) => p.color === color)));
	let error = $state('');
	const loading = $derived(projectLoad.loading);
	let loaded = $state(false);
	let entries = $state<Entry[]>([]);
	const usingCode = (code: string, except?: number) => projects.find((p) => p.project_code === code && p.id !== except);
	const today = localDay();
	const footprintOf = (id: number) => {
		const s = scope(entries, projects, readFilter(new URLSearchParams({ project: String(id) })), today);
		const owned = entries.filter((e) => inScope(e, s));
		const reservedUntil = owned.filter((e) => reservationStatus(e.item, today) === 'active')
			.map(({ item }) => item.reservation_to).sort().at(-1);
		return { ...footprint(owned, today), reservedUntil };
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

	const allProjects = () => api<ProjectCard[]>('GET', 'projects?include_closed=true');
	const projectLoad = task(allProjects, async (value) => {
		for (const p of value) joining[p.id] ??= { accounts: [], role: 'engineer' };
		projects = value;
		loaded = true;
		if (linkedId) {
			if (page.url.searchParams.get('team') === '1') teamOpen[linkedId] = true;
			await tick();
			document.getElementById(`project-${linkedId}`)?.focus();
		}
	});
	const accountLoad = task(() => api<{ id: number; global_role: string }>('GET', 'me'), (value) => { me = value; });
	const peopleLoad = task(() => api<Person[]>('GET', 'people'), (value) => { people = value; });
	const teamsLoad = task(() => api<Membership[]>('GET', 'project-memberships'), (value) => { memberships = value; });
	const milestonesLoad = task(() => api<Milestone[]>('GET', 'milestone-events'), (value) => { milestones = value; });
	const inventoryLoads = (Object.keys(OBJ_PATHS) as ObjKind[]).map((kind) => ({
		kind,
		task: task(() => api<Obj[]>('GET', OBJ_PATHS[kind]), (value) => {
			entries = [...entries.filter((entry) => entry.kind !== kind), ...value.map((item) => ({ kind, item }))];
		})
	}));
	onMount(() => { void Promise.allSettled([projectLoad.run(), accountLoad.run(), peopleLoad.run(), teamsLoad.run(), milestonesLoad.run(), ...inventoryLoads.map(({ task }) => task.run())]); });

	let dialog: HTMLDialogElement;
	let editing = $state<ProjectCard | null>(null);
	let draft = $state({ code: '', name: '', tag: '', tags: [] as string[], color: '' as ProjectColor | '' });
	const draftTag = $derived(draft.tag || tagOf(draft.name));
	const draftColor = $derived(draft.color || freeColor(projects));
	let colorField: HTMLSpanElement;
	let dialogError = $state('');
	let saving = $state(false);
	const codeOwner = $derived(usingCode(draft.code, editing?.id));
	let initial = '';
	let opener: HTMLElement | null = null;
	let savedNewId = 0;
	const cancel = () => dismissForm(dialog, JSON.stringify(draft) !== initial, saving);
	const openForm = async (p: ProjectCard | null, focusColor = false) => {
		opener = document.activeElement as HTMLElement | null;
		editing = p;
		savedNewId = 0;
		draft = p
			? { code: p.project_code, name: p.project_name, tag: p.tag === tagOf(p.project_name) ? '' : p.tag, tags: [...p.tags], color: p.color }
			: { code: '', name: '', tag: '', tags: [], color: '' };
		dialogError = '';
		initial = JSON.stringify(draft);
		dialog.showModal();
		if (focusColor) {
			await tick();
			colorField.querySelector('button')?.focus();
		}
	};
	function closedForm() {
		restoreFocus(savedNewId ? document.getElementById(`project-${savedNewId}`) : opener, document.getElementById('projects-title'));
		editing = null;
	}
	const save = (e: SubmitEvent) => {
		e.preventDefault();
		if (codeOwner || saving) return;
		const existing = editing;
		const body = { project_code: draft.code, project_name: draft.name, tag: draftTag, tags: draft.tags, color: draftColor };
		saving = true;
		run(async () => {
			const saved = await api<ProjectCard>(existing ? 'PUT' : 'POST', existing ? `projects/${existing.id}` : 'projects', body);
			if (existing) projects = projects.map((p) => p.id === saved.id ? saved : p);
			else {
				joining[saved.id] = { accounts: [], role: 'engineer' };
				projects.push(saved);
				teamOpen[saved.id] = true;
				search = '';
				if (linkedId) await goto('/projects/');
				savedNewId = saved.id;
			}
			dialog.close();
			say(`Project ${saved.project_name} ${existing ? 'saved' : 'created'}.`);
			if (!existing) await reloadTeam();
		}, (msg) => { if (dialog.open) dialogError = msg; else error = msg; }).finally(() => (saving = false));
	};

	const blockerLinks = (p: ProjectCard) => (p.delete_blockers ?? []).map((b) => {
		const info = BLOCKER_INFO[b.kind] ?? { name: b.kind };
		const href = b.kind === 'project-membership'
			? `/projects/?id=${p.id}&team=1`
			: `${info.href ?? '/device-list/'}?project=${p.id}&kind=${b.kind}`;
		return { href, label: plural(b.count, info.name, info.many) };
	});
	const explainDelete = (p: ProjectCard) => {
		const links = blockerLinks(p);
		return links.length
			? ask(`Delete project ${p.project_name}?`, 'Remove or reassign these references before deleting the project.', 'Delete', 'danger', { links, blocked: true })
			: ask(`Delete project ${p.project_name}?`, 'This also removes its alert history and the tags marking the racks it uses. This cannot be undone.');
	};
	async function deleteProject(p: ProjectCard) {
		if (granting === p.id || p.closed || !(await explainDelete(p))) return;
		const index = shown.findIndex(({ id }) => id === p.id);
		const nextId = (shown[index + 1] ?? shown[index - 1])?.id;
		run(async () => {
			try {
				await api('DELETE', `projects/${p.id}`);
			} catch (err) {
				if (!(err instanceof ApiError) || !err.details?.delete_blockers) throw err;
				p.delete_blockers = err.details.delete_blockers;
				await explainDelete(p);
				return;
			}
			projects = projects.filter((x) => x.id !== p.id);
			await tick();
			(document.getElementById(`project-${nextId}`) ?? document.getElementById('projects-title'))?.focus();
			say(`Project ${p.project_name} deleted.`);
		});
	}

	async function changeClosed(p: ProjectCard) {
		const closed = !p.closed;
		if (closed && !(await ask(`Close ${p.project_name}?`, 'Its requests, items and milestones become read-only until it is reopened.', 'Close project', 'default'))) return;
		await run(async () => {
			const updated = await api<ProjectCard>('PATCH', `projects/${p.id}/closed`, { closed });
			projects = projects.map((project) => project.id === p.id ? { ...project, ...updated, closed } : project);
			await tick();
			(document.getElementById(`project-${p.id}`) ?? document.getElementById('show-closed'))?.focus();
			say(`Project ${p.project_name} ${closed ? 'closed' : 'reopened'}.`);
		});
	}

	// A project's team: who holds which role on it.
	async function reloadTeam() {
		const [team, latest] = await Promise.all([api<Membership[]>('GET', 'project-memberships'), allProjects()]);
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
			if (added.length) say(`Added ${plural(added.length, 'person', 'people')} to ${p.project_name} as ${roleName(role)}.`);
			await reloadTeam();
		}).finally(() => {
			granting = null;
			if (document.activeElement === document.body) summary?.focus();
		});
	};
	function roleWarning(m: Membership) {
		if (m.role === 'project-manager' && team(m.project_id).filter((member) => member.role === 'project-manager').length === 1) {
			return 'This is the last project manager. Only an admin will be able to manage the project team.';
		}
		return m.account_id === me?.id ? 'Your permissions on this project will change.' : '';
	}
	async function changeRole(m: Membership) {
		const role = staged[m.id];
		if (!role || role === m.role || granting !== null) return;
		const warning = roleWarning(m);
		if (warning && !(await ask(`Change the role of ${label(m.account_id)}?`, warning, 'Save role', 'default'))) return;
		const change = async (current: Membership, next: string, undo?: () => void) => {
			granting = current.project_id;
			await run(async () => {
				await api('PUT', `project-memberships/${current.id}`, { ...current, role: next });
				memberships = memberships.map((member) => member.id === current.id ? { ...member, role: next } : member);
				delete staged[current.id];
				say(`${label(current.account_id)} now has the ${roleName(next)} role.`, undo);
				await reloadTeam();
			});
			granting = null;
		};
		await change(m, role, () => {
			const current = memberships.find((member) => member.id === m.id);
			if (current?.role === role && granting === null) void change(current, m.role);
		});
	}
	async function removeMember(m: Membership, p: Project, button: HTMLButtonElement) {
		if (granting !== null) return;
		const actions = Array.from(document.querySelectorAll<HTMLButtonElement>(`[data-remove-member="${p.id}"]`));
		const warning = roleWarning(m);
		const body = `${label(m.account_id)} will lose the ${roleName(m.role)} role. Existing requests and decisions stay.`;
		if (!(await ask(`Remove ${label(m.account_id)} from ${p.project_name}?`, warning ? `${body} ${warning}` : body, 'Remove'))) return;
		run(async () => {
			await api('DELETE', `project-memberships/${m.id}`);
			await reloadTeam();
			await tick();
			focusAfterRemove(actions, button, document.getElementById(`team-${p.id}`) ?? document.getElementById(`project-${p.id}`));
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
	<Load task={milestonesLoad} label="Milestones" />
	<div class="row projects">
		{#if canCreate}<button type="button" class="primary" data-new onclick={() => openForm(null)}><Icon name="plus" size={16} /> New project</button>{/if}
		{#if linkedId}
			<a href="/projects/">All projects</a>
		{:else}
			<label>Search projects <input type="search" bind:value={search} /></label>
			<label>Sort by <select bind:value={sort}><option value="name">Name</option><option value="code">Code</option></select></label>
			<label class="row"><input id="show-closed" type="checkbox" bind:checked={showClosed} /> Show closed</label>
		{/if}
	</div>
	<div class="sr-only" role="status">{loading ? 'Loading projects…' : !loaded || shown.length ? '' : 'No projects to show.'}</div>
	<ul class="grid cards" aria-label="Projects" aria-busy={loading}>
		{#each shown as p (p.id)}
			{@const f = footprintOf(p.id)}
			{@const list = `/device-list/?project=${p.id}`}
			{@const members = team(p.id)}
			{@const events = milestones.filter((event) => event.project_id === p.id).sort((a, b) => a.from.localeCompare(b.from))}
			{@const milestone = projectMilestoneState(events, today)}
			{@const manages = canManage(p.id)}
			<li class="card">
				<div class="head">
					<div class="identity">
						{#if manages && !p.closed}
							<button type="button" class="icon color-shortcut" aria-label="Change colour of {p.project_name}" title="Change colour of {p.project_name}"
								onclick={() => openForm(p, true)}><span class="swatch" style:background={COLORS[p.color]} aria-hidden="true"></span></button>
						{:else}
							<span class="color-slot"><span class="swatch" style:background={COLORS[p.color]} aria-hidden="true"></span></span>
						{/if}
						<h2 id="project-{p.id}" tabindex="-1"><span class="code mono">{p.project_code}</span> {p.project_name}{#if p.closed} <span class="badge">Closed</span>{/if}</h2>
					</div>
					{#if manages}
						<span class="row">
							{#if !p.closed}
								<button type="button" class="small" onclick={() => openForm(p)} aria-label="Edit {p.project_name}">Edit</button>
								<button type="button" class="danger icon" onclick={() => deleteProject(p)} aria-label="Delete {p.project_name}" title="Delete" aria-disabled={granting === p.id}><Icon name="trash" /></button>
							{/if}
						</span>
					{/if}
				</div>
				{#if milestone?.kind === 'frozen'}
					<p class="milestone-state tabular">Frozen: {milestone.milestone.name} · until {formatDate(milestone.milestone.to)}</p>
				{:else if milestone?.kind === 'next'}
					<p class="milestone-state tabular">Next: {milestone.milestone.name} in {plural(milestone.days, 'day')}</p>
				{/if}
				<div class="milestones">
					<h3>Milestones</h3>
					{#if events.length}
						<ul>
							{#each events as event (event.id)}
								<li><a href="/calendar/?project={p.id}&month={event.from.slice(0, 7)}&day={event.from.slice(0, 10)}">{event.name}</a> <span class="muted tabular">· {formatDate(event.from)} – {formatDate(event.to)}</span></li>
							{/each}
						</ul>
					{:else if !milestonesLoad.loading && !milestonesLoad.error}
						<p class="muted">No milestones yet.</p>
					{/if}
					{#if !p.closed && me && canPlan(me, memberships, p.id)}<a class="add-milestone" href="/calendar/?project={p.id}&add=milestone">Add milestone</a>{/if}
				</div>
				<p class="footprint tabular" data-footprint>
					{@render counted(plural(f.racks, 'rack'), f.racks, `${list}&kind=${OBJECT_KINDS.rack}`)},
					{@render counted(plural(f.rackable, 'rackable item'), f.rackable, `${list}&kind=${OBJECT_KINDS.rackable}`)},
					{@render counted(plural(f.other, 'non-rackable item'), f.other, `${list}&kind=${OBJECT_KINDS.notRackable}`)},
					{@render counted(f.reservedUntil ? `${f.reserved} reserved until ${formatDate(f.reservedUntil)}` : `${f.reserved} reserved`, f.reserved, `${list}&reservation=active`)}
				</p>
				<div class="tags">
					<p><span class="muted">Own tag</span> <code class="mono">{p.tag}</code></p>
					{#if p.tags.length}
						<p><span class="muted">Shared tags</span> {#each p.tags as t (t)}<code class="mono">{t}</code>{/each}</p>
					{/if}
				</div>

				{#if !teamOpen[p.id] || !manages || p.closed}
					<p class="people" data-team>
						{#each members as m (m.id)}<span><span class="who">{label(m.account_id)}</span> <span class="muted">{roleName(m.role)}</span></span>{:else}<span class="muted">Nobody holds a role on it yet.</span>{/each}
					</p>
				{/if}
				{#if manages && !p.closed}
					{@const eligible = joinable(p.id)}
					<details class="team" bind:open={teamOpen[p.id]}>
						<summary id="team-{p.id}">Manage the team for {p.project_name}</summary>
						<p class="hint" id="roles-{p.id}">Engineers file requests. System engineers can also decide requests and plan milestones. Project managers also manage the project and its team.</p>
						<ul>
							{#each members as m (m.id)}
								<li>
									<span class="who">{label(m.account_id)}</span>
									<select disabled={granting !== null} aria-label="Role of {label(m.account_id)} on {p.project_name}" aria-describedby="roles-{p.id}" value={staged[m.id] ?? m.role}
										onchange={(e) => { staged[m.id] = e.currentTarget.value; }}>
										{#each Object.entries(ROLES) as [role, name] (role)}<option value={role}>{name}</option>{/each}
									</select>
									<button type="button" class="small" disabled={granting !== null || !staged[m.id] || staged[m.id] === m.role} onclick={() => changeRole(m)} aria-label="Save role for {label(m.account_id)}">Save</button>
									<button type="button" class="danger icon" aria-disabled={granting !== null} data-remove-member={p.id} onclick={(e) => removeMember(m, p, e.currentTarget)} aria-label="Remove {label(m.account_id)} from {p.project_name}" title="Remove from the team"><Icon name="trash" /></button>
								</li>
							{/each}
						</ul>
						<p class="hint">Only active accounts that can hold project roles and are outside the team appear here.</p>
						{#if eligible.length}
							{@const j = joining[p.id]}
							{@const selected = eligible.filter((person) => j.accounts.includes(person.id)).length}
							{@const matching = eligible.filter((person) => `${person.display_name} ${person.email}`.toLowerCase().includes((peopleFilter[p.id] ?? '').trim().toLowerCase()))}
							<form class="join" aria-label="Add to the team of {p.project_name}" onsubmit={(e) => addMembers(e, p)}>
								<fieldset disabled={granting !== null}>
									<legend>People to add</legend>
									<label>Filter people <input type="search" bind:value={peopleFilter[p.id]} /></label>
									{#each matching as x (x.id)}
										<label><input type="checkbox" checked={j.accounts.includes(x.id)}
											onchange={(e) => { j.accounts = e.currentTarget.checked ? [...j.accounts, x.id] : j.accounts.filter((id) => id !== x.id); }} />
											{x.display_name || x.email}</label>
									{:else}<p class="hint">No people match the filter.</p>{/each}
								</fieldset>
								<label>Role <select disabled={granting !== null} bind:value={j.role} aria-describedby="roles-{p.id}">{#each Object.entries(ROLES) as [role, name] (role)}<option value={role}>{name}</option>{/each}</select></label>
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
				<div class="foot row">
					{#if !linkedId}<a href="/projects/?id={p.id}" aria-label="Open {p.project_name} on its own">Project link</a>{/if}
					{#if manages}
						<button type="button" class="small" onclick={() => changeClosed(p)}>{p.closed ? 'Reopen' : 'Close project'}</button>
					{/if}
					<details class="related">
						<summary>Related views</summary>
						<div class="row views">
							<a href="/tags/?q={encodeURIComponent(p.tag)}" aria-label="Browse tags for {p.project_name}">Browse tags</a>
							<a href="/global-visual/?project={p.id}" aria-label="Floor plan for {p.project_name}">Floor plan</a>
							<a href="/rack-view/?project={p.id}" aria-label="Rack view for {p.project_name}">Rack view</a>
						</div>
					</details>
				</div>
			</li>
		{:else}
			<li class="card empty">
				{#if loaded}
					{#if linkedId}
						<h2>Project unavailable</h2>
					{:else if projects.length || search}
						<h2>No projects match</h2>
					{:else}
						<h2>No projects yet</h2>
						<p>{canCreate ? 'Create a project to manage its team and milestones.' : 'Ask an admin or technician to create a project and grant you a role.'}</p>
					{/if}
				{:else}
					<p class="muted">{loading ? 'Loading…' : 'Could not load projects.'}</p>
				{/if}
			</li>
		{/each}
	</ul>
	{#snippet counted(label: string, count: number, href: string)}
		{#if count}<a {href}>{label}</a>{:else}<span>{label}</span>{/if}
	{/snippet}
	<dialog bind:this={dialog} oncancel={(e) => { e.preventDefault(); void cancel(); }} aria-labelledby="form-title" onclose={closedForm}>
		<form onsubmit={save} aria-labelledby="form-title">
			<h2 id="form-title">{editing ? `Edit ${editing.project_name}` : 'New project'}</h2>
			<label>Code <input class="mono" required bind:value={draft.code} aria-invalid={!!codeOwner} aria-describedby={codeOwner ? 'code-hint code-error' : 'code-hint'} /></label>
			<p class="hint" id="code-hint">Use a unique code, such as <code class="mono">NET-OPS</code>.</p>
			{#if codeOwner}<p id="code-error" role="alert">This code is used by {codeOwner.project_name}. Choose another code.</p>{/if}
			<label>Name <input required bind:value={draft.name} /></label>
			<label>
				Tag
				<input class="mono" value={draftTag} oninput={(e) => (draft.tag = e.currentTarget.value.toLowerCase().replace(/\s/g, '_'))} aria-describedby="tag-source" />
				<span class="hint" id="tag-source">{draft.tag ? 'Custom tag.' : 'From the name.'}{#if editing} Changing it also updates the tags that link racks and VM hosts to this project.{/if}</span>
			</label>
			{#if draft.tag}<button type="button" class="small" onclick={() => (draft.tag = '')}>Use tag from name</button>{/if}
			<TagInput bind:tags={draft.tags} label="Shared tags" projectTags={projects.map((p) => p.tag)} placeholder="e.g. network storage" describedby="tags-hint" />
			<p class="hint" id="tags-hint">Separate shared tags with spaces.</p>
			<span class="field" bind:this={colorField}><span class="caption">Colour</span>
				<ColorPicker label="Project colour" value={draftColor} usedBy={(c) => colorUsers(c, editing?.id)} allUsed={paletteUsed} pick={(c) => (draft.color = c)} />
			</span>
			{#if dialogError}<p role="alert">{dialogError}</p>{/if}
			<p class="row actions">
				<button disabled={!!codeOwner || saving}>{saving ? 'Saving…' : editing ? 'Save' : 'Add project'}</button>
				<button type="button" aria-disabled={saving} onclick={cancel}>Cancel</button>
			</p>
		</form>
	</dialog>
	<Callout bind:text={error} />
</main>

<style>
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
	.color-slot {
		display: grid;
		place-items: center;
		flex: none;
	}
	.color-shortcut .swatch, .color-slot .swatch {
		border: 1px solid var(--text);
		forced-color-adjust: none;
	}
	@media (forced-colors: active) {
		.color-shortcut .swatch, .color-slot .swatch { border-color: CanvasText; }
	}
	.color-shortcut {
		border: 1px solid var(--border-strong);
	}
	.milestone-state, .milestones :is(h3, p, ul) { margin: 0; }
	.milestone-state { font-weight: 650; }
	.milestones ul { padding-inline-start: var(--space-4); }
	.color-shortcut, .color-slot {
		min-width: 24px;
		min-height: 24px;
	}
	@media (pointer: coarse) {
		.color-shortcut, .color-slot {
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
		grid-template-columns: minmax(0, 1fr) auto auto;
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
	.related summary { cursor: pointer; }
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
	@media (pointer: coarse) {
		.add-milestone { display: inline-flex; align-items: center; min-height: 44px; }
	}
</style>
