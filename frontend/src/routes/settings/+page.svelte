<script lang="ts">
	import Load from '#lib/Load.svelte';
	import { loadSection, loadTask } from '#lib/load.svelte';
	const task = <T,>(get: () => Promise<T>, apply: (data: T) => void) => loadTask(get, apply, () => { void goto('/login/'); });
	// Settings separates personal preferences from the admin's People directory.
	import { getContext, onMount, tick } from 'svelte';
	import { beforeNavigate, goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError } from '#lib/api';
	import { ask, say } from '#lib/notice.svelte';
	import type { Project } from '#lib/ownership';
	import { projectColor } from '#lib/scope';
	import { formatUTC, formatDate } from '#lib/dates';
	import { dirty, GLOBAL_ROLE_HELP, prefsBody, prefsOf, PROJECT_ROLES, savedText, tabHref, tabOf, tabsFor, pendingAccountLine, peopleRows, projectRolesOf, inStatus, peopleCount, roleQuestion, PEOPLE_STATUSES, type Account, type PendingAccount as Pending, type PeopleStatus, type Prefs } from '#lib/settings';
	import { errorText } from '#lib/text';
	import Callout from '#lib/Callout.svelte';

	import type { Membership } from '#lib/roles';
	const updateAccount = getContext<(account: Account) => void>('updateAccount');
	const GLOBAL_ROLES = ['viewer', 'tech', 'admin'] as const;
	// A role shows as a chip (project swatch, tag, abbreviation), so many roles wrap as one
	// dense row; the chip's title spells it out, the legend under the table defines it.
	const abbr = (role: string) => PROJECT_ROLES.find((r) => r.id === role)?.abbr ?? role;

	let me = $state<Account | null>(null);
	let prefs = $state<Prefs>({ inApp: true, mail: true });
	let displayName = $state('');
	let accounts = $state<Account[]>([]);
	let invitations = $state<Pending[]>([]);
	let writing = $state<Partial<Record<number, boolean>>>({});
	let search = $state('');
	let byProject = $state<number | null>(null);
	let descending = $state(false);
	let status = $state<PeopleStatus>('all');
	const shown = $derived(peopleRows(accounts.filter((a) => inStatus(status, a)), search, descending, byProject,
		(person, id) => projectRolesOf(memberships, person.id).some((m) => m.project_id === id)));
	const pendingShown = $derived(inStatus(status, null) ? peopleRows(invitations, search, descending, byProject, () => false) : []);

	let memberships = $state<Membership[]>([]);
	let projects = $state<Project[]>([]);
	let newAccount = $state({ email: '', global_role: 'tech' as Account['global_role'] });
	// The Invite person modal's second step: the account the server holds pending its code.
	let newDialog = $state<HTMLDialogElement>(null!);
	let pending = $state<Pending | null>(null);
	let code = $state('');
	let newError = $state('');
	let newNote = $state(''); // a code mailed again, said in the modal until the next answer
	let error = $state('');

	const admin = $derived(me?.global_role === 'admin');
	// One tab per concern, picked by ?tab= so a reload or a link keeps it (as global-visual).
	const tab = $derived(tabOf(page.url.searchParams.get('tab'), me));
	// A ?tab= this account cannot open (or that names nothing) leaves the address bar too.
	$effect(() => {
		const asked = page.url.searchParams.get('tab');
		if (me && asked !== null && asked !== tab) goto(tabHref(tab), { replace: true, reset: false });
	});
	const unsaved = $derived(me !== null && dirty(me, displayName.trim(), prefs));
	// Leaving with unsaved changes asks first; a tab of this page keeps the draft, so does not.
	let leaving = false;
	beforeNavigate((nav) => {
		if (!unsaved || leaving || nav.to?.url.pathname === page.url.pathname) return;
		nav.cancel(); // closing or reloading: the browser asks itself
		const to = nav.to?.url;
		if (nav.willUnload || !to) return;
		ask('Leave without saving?', 'Your display name or alert changes are not saved.', 'Leave').then((yes) => {
			if (!yes) return;
			leaving = true;
			goto(to);
		});
	});
	const projectName = (id: number) => projects.find((p) => p.id === id)?.project_name ?? `project ${id}`;
	const projectTag = (id: number) => projects.find((p) => p.id === id)?.tag ?? `#${id}`;

	async function run(fn: () => Promise<void>) {
		try {
			error = '';
			await fn();
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return void goto('/login/');
			error = errorText(err);
		}
	}
	// Roles and projects are everyone's to read (the account sees its own); the accounts an admin's.
	const membershipsLoad = task(() => api<Membership[]>('GET', 'project-memberships'), (value) => { memberships = value; });
	const projectsLoad = task(() => api<Project[]>('GET', 'projects'), (value) => { projects = value; });
	const accountsLoad = task(() => api<Account[]>('GET', 'accounts'), (value) => { accounts = value; });
	const pendingLoad = task(() => api<Pending[]>('GET', 'accounts/pending'), (value) => { invitations = value; });
	const roles = { 'Project roles': membershipsLoad, 'Project names': projectsLoad };
	const peopleSection = loadSection({ Accounts: accountsLoad, 'Pending invitations': pendingLoad, ...roles });
	const meLoad = task(() => api<Account>('GET', 'me'), (value) => { me = value; prefs = prefsOf(value); displayName = value.display_name; });
	$effect(() => {
		if (tab === 'people' && admin) void Promise.allSettled([accountsLoad.run(), pendingLoad.run()]);
	});
	const loadAdmin = () => Promise.allSettled([membershipsLoad.run(), projectsLoad.run(), ...(admin ? [accountsLoad.run(), pendingLoad.run()] : [])]);
	onMount(() => { void Promise.allSettled([meLoad.run(), membershipsLoad.run(), projectsLoad.run()]); });

	let saving = $state(false);
	const savePrefs = (e: SubmitEvent) => {
		e.preventDefault();
		if (!unsaved || saving) return;
		saving = true;
		void run(async () => {
			const before = me!;
			me = await api<Account>('PUT', 'me', { display_name: displayName, ...(before.global_role === 'viewer' ? {} : prefsBody(prefs)) });
			updateAccount(me);
			say(savedText(me.display_name !== before.display_name, dirty(before, before.display_name, prefs)));
			prefs = prefsOf(me);
			displayName = me.display_name;
		}).finally(() => { saving = false; });
	};
	// As run, but the error shows in the modal; a 404 (expired, or out of attempts) goes
	// back to the first step.
	let inviteBusy = $state(false);
	const focusCode = () => newDialog.querySelector<HTMLInputElement>('[autocomplete="one-time-code"]')?.focus();
	async function inModal(fn: () => Promise<void>) {
		if (inviteBusy) return;
		inviteBusy = true;
		newError = '';
		try {
			await fn();
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return void goto('/login/');
			if (err instanceof ApiError && err.status === 404 && pending) {
				newAccount = { email: pending.email, global_role: pending.global_role };
				pending = null;
			}
			newError = errorText(err);
			newNote = '';
			void pendingLoad.run();
			await tick();
			if (pending) focusCode();
			else newDialog.querySelector<HTMLInputElement>('[type="email"]')?.focus();
		} finally {
			inviteBusy = false;
		}
	}
	const resetNew = () => {
		newAccount = { email: '', global_role: 'tech' };
		pending = null;
		code = '';
		newError = newNote = '';
	};
	const closeNew = () => { if (!inviteBusy) newDialog.close(); };
	const requestAccount = (e: SubmitEvent) => {
		e.preventDefault();
		void inModal(async () => {
			pending = await api<Pending>('POST', 'accounts', newAccount);
			void pendingLoad.run();
			code = '';
			await tick();
			focusCode();
		});
	};
	const resendCode = () => {
		void inModal(async () => {
			pending = await api<Pending>('POST', 'accounts', { email: pending!.email, global_role: pending!.global_role });
			void pendingLoad.run();
			code = '';
			newNote = 'A new code was mailed. The earlier one no longer works.';
			await tick();
			focusCode();
		});
	};
	const confirmAccount = (e: SubmitEvent) => {
		e.preventDefault();
		void inModal(async () => {
			const invite = pending!;
			try {
				await api('POST', 'accounts/confirm', { id: invite.id, code });
			} finally {
				code = '';
			}
			say(`${invite.email} can now log in: their account is created and a first login link mailed.`);
			newDialog.close();
			await loadAdmin();
			await tick();
			document.querySelector<HTMLElement>('[data-new]')?.focus();
		});
	};

	async function enterCode(invite: Pending) {
		resetNew();
		pending = invite;
		await tick();
		newDialog.showModal();
		newDialog.querySelector<HTMLInputElement>('[autocomplete="one-time-code"]')?.focus();
	}
	// After a row's write, focus goes back to that row's first action, else to the search field.
	async function focusRow(email: string) {
		await tick();
		(document.querySelector<HTMLElement>(`[data-account="${CSS.escape(email)}"] .row-actions button`) ?? document.getElementById('people-search'))?.focus();
	}
	async function revokeInvite(invite: Pending) {
		if (!(await ask(`Revoke the invitation of ${invite.email}?`, 'Its confirmation code stops working at once. Nothing else changes: no account was created yet.', 'Revoke invite', 'danger'))) return;
		await run(async () => {
			await api('DELETE', `accounts/pending/${invite.id}`);
			say(`Invitation of ${invite.email} revoked.`);
		});
		await pendingLoad.run();
		await focusRow('');
	}
	// The list may be stale (the person renamed themselves, muted alerts): read the account
	// as it is now and change only the one field, so nothing newer is written back.
	const putFresh = async (id: number, change: Partial<Account>) =>
		api('PUT', `accounts/${id}`, { ...(await api<Account>('GET', `accounts/${id}`)), ...change });
	// A global role applies as it is picked (SPEC §13): between viewer and tech at once, with
	// Undo; to or from admin after a question. Refused or cancelled, the select shows the role again.
	async function setRole(a: Account, role: Account['global_role'], select: HTMLSelectElement | null) {
		if (role === a.global_role) return;
		if (writing[a.id]) {
			if (select) select.value = a.global_role;
			return;
		}
		const person = a.display_name || a.email;
		const question = roleQuestion(person, a.global_role, role);
		if (question && !(await ask(question.title, question.body, question.action, 'default'))) {
			if (select) select.value = a.global_role;
			return;
		}
		writing[a.id] = true;
		error = '';
		try {
			await putFresh(a.id, { global_role: role });
			say(`${person} now has the global role ${role}.`, question ? undefined : () => { void setRole({ ...a, global_role: role }, a.global_role, null); });
			await loadAdmin();
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return void goto('/login/');
			error = errorText(err);
			if (select) select.value = a.global_role;
		} finally {
			writing[a.id] = false;
		}
	}
	// Deactivating closes an account and keeps its history; reactivating reopens it.
	const setActive = async (a: Account, active: boolean) => {
		if (!active && !(await ask(`Deactivate ${a.display_name || a.email}?`, 'Their history stays visible and their logins stop until you reactivate the account.', 'Deactivate', 'danger'))) return;
		await run(async () => {
			await putFresh(a.id, { deactivated: !active });
			say(active ? `${a.email} is active again: they can log in.` : `${a.email} is deactivated: they can no longer log in. Reactivate undoes it.`);
			await loadAdmin();
		});
		await focusRow(a.email);
	};
	// Deleting is for an account with no history (the server says what it holds otherwise).
	async function deleteAccount(a: Account) {
		if (!(await ask(`Delete the account ${a.email}?`, 'It cannot be reactivated afterwards; to keep who did what, the server only deletes an account with no history.'))) return;
		await run(async () => {
			await api('DELETE', `accounts/${a.id}`);
			say(`${a.email} deleted.`);
			await loadAdmin();
		});
		await focusRow(a.email);
	}
</script>

<svelte:head><title>Settings - Re::Rack</title></svelte:head>

{#snippet roleChips(accountId: number, full = false)}
	<ul class="roles" aria-label="Project roles">
		{#each projectRolesOf(memberships, accountId) as m (m.id)}
			<li class="badge" title="{m.role} of {projectName(m.project_id)}"><span class="swatch" style="background: {projectColor(m.project_id, projects)}"></span><code>{projectTag(m.project_id)}</code> {#if full}{m.role.replaceAll('-', ' ')}{:else}<abbr title={m.role}>{abbr(m.role)}</abbr>{/if}</li>
		{:else}
			<li class="muted">none</li>
		{/each}
	</ul>
{/snippet}

<main>
	<h1>Settings</h1>
	<Load task={meLoad} label="Account settings" />
	{#if me}
		{@const tabs = tabsFor(me)}
		{#if tabs.length > 1}
			<!-- Links, so a tab can be copied or opened apart; in place, focus stays on the one taken. -->
			<nav aria-label="Settings sections" class="tabs">
				{#each tabs as t (t.id)}
					<a href={tabHref(t.id)} data-sveltekit-reset="false" data-sveltekit-replacestate aria-current={t.id === tab ? 'page' : undefined}>{t.label}</a>
				{/each}
			</nav>
		{/if}

		{#if tab === 'you'}
			<section class="card" aria-labelledby="prefs-title">
				<h2 id="prefs-title">Your account</h2>
				<Load label="Project roles" tasks={roles} />
				<p>Logged in as <strong>{me.display_name || me.email}</strong>{#if me.display_name}{' '}({me.email}){/if} <span class="badge">{me.global_role}</span></p>
				<p class="hint">{GLOBAL_ROLE_HELP[me.global_role]}</p>
				{#if me.global_role !== 'viewer'}
					<h3 id="own-roles">Your project roles</h3>
					{@render roleChips(me.id, true)}
				{/if}
				{#if me.global_role === 'viewer'}
					<p class="hint">A viewer receives no alert: alerts go to admins and to the role holders of the project concerned.</p>
				{/if}
					<form aria-label="Display name and alerts" onsubmit={savePrefs}>
						<label>Display name <input maxlength="100" bind:value={displayName} /></label>
						<p class="hint">Shown as requester or approver on reservation requests. Left empty, your email is shown.</p>
						{#if me.global_role !== 'viewer'}
						<fieldset>
							<legend>Send me reservation, power and milestone alerts</legend>
							<label><input type="checkbox" bind:checked={prefs.inApp} /> In the app (notifications)</label>
							<label><input type="checkbox" bind:checked={prefs.mail} /> By mail, to {me.email}</label>
						</fieldset>
						<p class="hint">Login links and report mails are not alerts: they are always mailed.</p>
						{#if !prefs.inApp && !prefs.mail}<p class="warning">Both alert channels are off. You will receive no alerts.</p>{/if}
						{/if}
						<p class="row"><button disabled={!unsaved} aria-disabled={saving}>Save</button><span class:warning={unsaved} role="status" data-unsaved={unsaved || undefined}>{unsaved ? 'Unsaved changes' : 'Nothing to save.'}</span></p>
					</form>
				<p class="hint">Change the theme with the Theme picker at the foot of the menu.</p>
			</section>
		{:else if tab === 'people'}
			<section class="card" aria-labelledby="accounts-title">
				<div class="card-head">
					<h2 id="accounts-title">People</h2>
					<button type="button" class="primary small" data-new onclick={() => newDialog.showModal()}>Invite person</button>
				</div>
				<div class="row filters">
					<label>Find by name or email <input id="people-search" type="search" bind:value={search} /></label>
					<label>Status <select bind:value={status}>{#each PEOPLE_STATUSES as st (st.id)}<option value={st.id}>{st.label}</option>{/each}</select></label>
					<label>Project <select bind:value={byProject}><option value={null}>All projects</option>{#each projects as p (p.id)}<option value={p.id}>{p.project_name}</option>{/each}</select></label>
					<button class="small phone-sort" type="button" onclick={() => (descending = !descending)}>Name {descending ? 'Z→A' : 'A→Z'}</button>
					<span class="people-count" role="status">{peopleCount(shown.length, accounts.length)}{#if invitations.length}{' · '}{invitations.length === 1 ? '1 pending invitation' : `${invitations.length} pending invitations`}{/if}</span>
				</div>
				<!-- svelte-ignore a11y_no_noninteractive_tabindex (Keyboard scrolling.) -->
				<div class="table-wrap" role="region" aria-labelledby="accounts-title" tabindex="0"><table class="stack" aria-labelledby="accounts-title">
					<thead><tr><th scope="col" aria-sort={descending ? 'descending' : 'ascending'}><button type="button" onclick={() => (descending = !descending)}><span class="arrow" aria-hidden="true">{descending ? '▼' : '▲'}</span> Name</button></th><th scope="col">Global role</th><th scope="col">Project roles</th><th scope="col">Last login</th><th scope="col"><span class="sr-only">Actions</span></th></tr></thead>
					<tbody>
						{#if peopleSection.loading || peopleSection.error}
							<tr><td colspan="5"><Load task={peopleSection} label="People" /></td></tr>
						{/if}
						{#if pendingShown.length}
							<tr class="group"><th colspan="5" scope="rowgroup">Pending invitations ({pendingShown.length})</th></tr>
						{/if}
						{#each pendingShown as invite (invite.id)}
							<tr>
								<td data-label="Invited" class="email">{invite.email} <span class="badge accent">{pendingAccountLine(invite.expires_at)}</span></td>
								<td data-label="Global role">{invite.global_role}</td>
								<td data-label="Project roles"></td>
								<td data-label="Last login"></td>
								<td data-label="Actions" class="row-actions">
									<div class="row">
										<button class="small" onclick={() => enterCode(invite)} aria-label="Enter the code of {invite.email}">Enter code</button>
										<button class="small danger" onclick={() => revokeInvite(invite)} aria-label="Revoke the invitation of {invite.email}">Revoke invite</button>
									</div>
								</td>
							</tr>
						{/each}
						{#if pendingShown.length && shown.length}
							<tr class="group"><th colspan="5" scope="rowgroup">People ({shown.length})</th></tr>
						{/if}
						{#each shown as a (a.id)}
							{@const disabledWhy = a.id === me.id ? 'Another admin can change your role.' : a.deactivated ? 'Reactivate this account to change its role.' : ''}
							{@const held = projectRolesOf(memberships, a.id).length}
							<tr data-account={a.email} class:off={a.deactivated}>
								<td data-label="Name"><span class="email">{a.display_name || a.email}</span>{#if a.deactivated}{' '}<span class="badge">deactivated</span>{/if}{#if a.display_name}<br /><span class="email muted">{a.email}</span>{/if}</td>
								<td data-label="Global role">
									<select aria-label="Global role of {a.display_name || a.email}" aria-describedby={disabledWhy ? `role-why-${a.id}` : undefined} value={a.global_role} disabled={!!disabledWhy} onchange={(e) => setRole(a, e.currentTarget.value as Account['global_role'], e.currentTarget)}>
										{#each GLOBAL_ROLES as r (r)}<option value={r} disabled={r === 'viewer' && held > 0 && a.global_role !== 'viewer'}>{r}{#if r === 'viewer' && held > 0 && a.global_role !== 'viewer'}{' '}(remove their project roles first){/if}</option>{/each}
									</select>
									{#if disabledWhy}<p class="hint" id="role-why-{a.id}">{disabledWhy}</p>{/if}
								</td>
								<td data-label="Project roles">{@render roleChips(a.id)}</td>
								<td data-label="Last login" class="tabular last-login">{a.last_login_at ? formatDate(a.last_login_at, true) : 'never'}</td>
								<td data-label="Actions" class="row-actions">
									{#if a.id !== me.id}
										<div class="row">
											{#if !a.deactivated}
												<button class="small" onclick={() => setActive(a, false)} aria-label="Deactivate {a.email}">Deactivate</button>
											{:else}
												<button class="small" onclick={() => setActive(a, true)} aria-label="Reactivate {a.email}">Reactivate</button>
											{/if}
											{#if a.deactivated || !a.last_login_at}
												<button class="danger small" onclick={() => deleteAccount(a)} aria-label="Delete {a.email}">Delete…</button>
											{/if}
										</div>
									{/if}
								</td>
							</tr>
						{/each}
						{#if !shown.length && !pendingShown.length && !peopleSection.loading && !peopleSection.error}
							<tr><td colspan="5">No people match these filters.</td></tr>
						{/if}
					</tbody>
				</table></div>
				<p class="hint">A global role applies as soon as it is picked; giving or taking admin asks first. A viewer holds no project role.</p>
				<p class="hint">Deactivating an account stops its logins and keeps what it did (its requests, decisions and reports), so it stays named in them; Reactivate reopens it. Only an account with no history can be deleted, at once if it never logged in. There is always at least one active admin.</p>
				<details>
					<summary>What the global roles mean</summary>
					<dl class="legend">{#each GLOBAL_ROLES as r (r)}<dt>{r}</dt><dd>{GLOBAL_ROLE_HELP[r]}</dd>{/each}</dl>
				</details>
				<details>
					<summary>What the project roles mean</summary>
					<dl class="legend">{#each PROJECT_ROLES as r (r.id)}<dt>{r.abbr} {r.id.replaceAll('-', ' ')}</dt><dd>{r.help}</dd>{/each}</dl>
					<p class="hint">Manage project roles on each project in <a href="/projects/">Projects</a>.</p>
				</details>
			</section>
			<dialog bind:this={newDialog} aria-labelledby="new-user-title" onclose={resetNew} oncancel={(e) => { if (inviteBusy) e.preventDefault(); }}>
				{#if !pending}
					<form onsubmit={requestAccount} aria-label="Invite a person">
						<h2 id="new-user-title">Invite a person</h2>
						<label>Email <input type="email" required bind:value={newAccount.email} /></label>
						<label>
							Global role
							<select bind:value={newAccount.global_role}>{#each GLOBAL_ROLES as r (r)}<option>{r}</option>{/each}</select>
						</label>
						<p class="hint">{GLOBAL_ROLE_HELP[newAccount.global_role]}</p>
						<p class="hint">A 6-digit code is mailed to this address. Their account is created once you enter it, in the next step.</p>
						{#if newError}<p role="alert">{newError}</p>{/if}
						<p class="row actions">
							<button class="primary" aria-disabled={inviteBusy}>Mail a code</button>
							<button type="button" aria-disabled={inviteBusy} onclick={closeNew}>Cancel</button>
						</p>
					</form>
				{:else}
					<form onsubmit={confirmAccount} aria-label="Confirm the invitation">
						<h2 id="new-user-title">Confirm {pending.email}</h2>
						<p class="hint">Ask this person for the 6-digit code they were mailed. It works until <time class="tabular" datetime={pending.expires_at}>{formatUTC(pending.expires_at)}</time>; 5 wrong codes cancel the invitation.</p>
						<label>Code <input class="code tabular" required inputmode="numeric" autocomplete="one-time-code" pattern={'[0-9]{6}'} maxlength="6" aria-invalid={!!newError} aria-describedby={newError ? 'code-error' : undefined} bind:value={code} /></label>
						<p role="status">{newNote}</p>
						{#if newError}<p id="code-error" role="alert">{newError}</p>{/if}
						<p class="row actions">
							<button class="primary" aria-disabled={inviteBusy}>Confirm</button>
							<button type="button" aria-disabled={inviteBusy} onclick={resendCode}>Mail a new code</button>
							<button type="button" aria-disabled={inviteBusy} onclick={() => { if (!inviteBusy) { newAccount = { email: pending!.email, global_role: pending!.global_role }; pending = null; newError = newNote = ''; } }}>Back</button>
							<button type="button" aria-disabled={inviteBusy} onclick={closeNew}>Cancel</button>
						</p>
					</form>
				{/if}
			</dialog>

		{/if}
	{/if}
	<Callout bind:text={error} />
</main>

<style>
	section h2 {
		margin-top: 0;
	}
	fieldset {
		flex-direction: column;
	}
	/* The alerts question is body text, not a caption. */
	legend {
		font-size: inherit;
	}
	h3 {
		margin: var(--space-3) 0 var(--space-1);
	}
	details {
		margin-top: var(--space-3);
	}
	/* A sort header: the overline's own type, borderless; the sorted column in Mauve. */
	th button {
		font: inherit;
		text-transform: inherit;
		letter-spacing: inherit;
		color: inherit;
		background: none;
		border: none;
		box-shadow: none;
		padding: 0;
	}
	th[aria-sort='ascending'] button,
	th[aria-sort='descending'] button {
		color: var(--accent-text);
	}
	summary {
		cursor: pointer;
		color: var(--muted);
	}
	.legend {
		margin-top: var(--space-2);
	}
	/* The modal's status line waits rendered, so its first message is read out, and takes no room. */
	[role='status']:empty {
		position: absolute;
		width: 1px;
		height: 1px;
		padding: 0;
		border: 0;
		overflow: hidden;
		clip-path: inset(50%);
	}
	.legend dd {
		max-width: 50ch;
	}
	td {
		vertical-align: top;
	}
	.roles {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-1);
		margin: 0;
		padding: 0;
		list-style: none;
		max-width: 22rem;
	}
	.roles code {
		font-size: inherit;
		border: none;
		background: none;
		padding: 0;
	}
	.roles abbr {
		text-decoration: none;
	}
	.row-actions {
		white-space: normal;
	}
	.row-actions .row {
		flex-wrap: wrap;
		gap: var(--space-1);
	}
	.last-login {
		white-space: nowrap;
	}
	/* A group's heading row inside the one table: invitations first, then people. */
	tr.group th {
		text-align: start;
		background: var(--surface-2);
	}
	.people-count {
		align-self: center;
	}
	/* A deactivated account reads as set aside, its badge saying so in words. */
	tr.off .email {
		color: var(--muted);
	}
	.filters { flex-wrap: wrap; align-items: end; margin-block: var(--space-3); }
	.email { overflow-wrap: anywhere; }
	.phone-sort { display: none; }
	@media (max-width: 45rem) {
		.phone-sort { display: inline-flex; }
		tr.group th { display: block; }
	}
	/* 50ch of Inter holds about 65 characters. */
	p.hint { max-width: 50ch; }
	.warning { color: var(--warning); }
	.code {
		width: 8ch;
		font-size: 1.25rem;
		letter-spacing: 0.2em;
	}
</style>
