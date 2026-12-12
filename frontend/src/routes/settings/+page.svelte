<script lang="ts">
	import Load from '#lib/Load.svelte';
	import { loadTask } from '#lib/load.svelte';
	const task = <T,>(get: () => Promise<T>, apply: (data: T) => void) => loadTask(get, apply, () => { void goto('/login/'); });
	// Settings (SPEC §13), as tabs: Your account, the logged-in account's name, roles and alert
	// preferences (SPEC §11: which channels reach it); for an admin also Accounts and Project
	// roles (SPEC §5: only an admin manages accounts). A non-admin sees its own account alone,
	// with no tab bar, and never loads the other accounts.
	import Icon from '#lib/Icon.svelte';
	import { onMount, tick } from 'svelte';
	import { beforeNavigate, goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError } from '#lib/api';
	import { ask, say } from '#lib/notice.svelte';
	import type { Project } from '#lib/ownership';
	import { projectColor } from '#lib/scope';
	import { formatDate } from '#lib/dates';
	import { dirty, GLOBAL_ROLE_HELP, prefsBody, prefsOf, PROJECT_ROLES, savedText, tabHref, tabOf, tabsFor, type Account, type Prefs } from '#lib/settings';
	import { errorText } from '#lib/text';
	import Callout from '#lib/Callout.svelte';

	interface Membership {
		id: number;
		account_id: number;
		project_id: number;
		role: string;
	}
	interface Pending {
		id: number;
		email: string;
		expires_at: string;
	}
	const GLOBAL_ROLES = ['viewer', 'tech', 'admin'] as const;
	// A role shows as a chip (project swatch, tag, abbreviation), so many roles wrap as one
	// dense row; the chip's title spells it out, the legend under the table defines it.
	const abbr = (role: string) => PROJECT_ROLES.find((r) => r.id === role)?.abbr ?? role;

	let me = $state<Account | null>(null);
	let prefs = $state<Prefs>({ inApp: true, mail: true });
	let displayName = $state('');
	let accounts = $state<Account[]>([]);
	let memberships = $state<Membership[]>([]);
	let projects = $state<Project[]>([]);
	let newAccount = $state({ email: '', global_role: 'tech' });
	// The New user modal's second step: the account the server holds pending its code.
	let newDialog = $state<HTMLDialogElement>(null!);
	let pending = $state<Pending | null>(null);
	let code = $state('');
	let newError = $state('');
	let newNote = $state(''); // a code mailed again, said in the modal
	let error = $state('');

	const admin = $derived(me?.global_role === 'admin');
	// One tab per concern, picked by ?tab= so a reload or a link keeps it (as global-visual).
	const tab = $derived(tabOf(page.url.searchParams.get('tab'), me));
	// A ?tab= this account cannot open (or that names nothing) leaves the address bar too.
	$effect(() => {
		const asked = page.url.searchParams.get('tab');
		if (me && asked !== null && asked !== tab) goto(tabHref(tab), { replace: true, reset: false });
	});
	const unsaved = $derived(me !== null && me.global_role !== 'viewer' && dirty(me, displayName, prefs));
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
	const meLoad = task(() => api<Account>('GET', 'me'), (value) => { me = value; prefs = prefsOf(value); displayName = value.display_name; if (admin) void accountsLoad.run(); });
	const loadAdmin = () => Promise.allSettled([membershipsLoad.run(), projectsLoad.run(), ...(admin ? [accountsLoad.run()] : [])]);
	onMount(() => { void Promise.allSettled([meLoad.run(), membershipsLoad.run(), projectsLoad.run()]); });

	const savePrefs = (e: SubmitEvent) => {
		e.preventDefault();
		run(async () => {
			const before = me!;
			me = await api<Account>('PUT', 'me', { display_name: displayName, ...prefsBody(prefs) });
			say(savedText(me.display_name !== before.display_name, dirty(before, before.display_name, prefs)));
			prefs = prefsOf(me);
			displayName = me.display_name;
		});
	};
	// As run, but the error shows in the modal; a 404 (expired, or out of attempts) goes
	// back to the first step.
	let mailBusy = $state(false);
	async function inModal(fn: () => Promise<void>) {
		try {
			newError = '';
			await fn();
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return void goto('/login/');
			if (err instanceof ApiError && err.status === 404) pending = null;
			newError = errorText(err);
		}
	}
	const resetNew = () => {
		newAccount = { email: '', global_role: 'tech' };
		pending = null;
		code = '';
		newError = newNote = '';
	};
	const requestAccount = (e: SubmitEvent) => {
		e.preventDefault();
		inModal(async () => {
			if (mailBusy) return;
			mailBusy = true;
			try {
				pending = await api<Pending>('POST', 'accounts', newAccount);
				code = '';
				newNote = `A code was mailed to ${pending.email}. Enter it to confirm the new user.`;
				await tick();
				newDialog.querySelector<HTMLInputElement>('[autocomplete="one-time-code"]')?.focus();
			} finally {
				mailBusy = false;
			}
		});
	};
	// Asking again for the same address starts over with a new code (the server drops the old one).
	const resendCode = () => {
		newNote = '';
		inModal(async () => {
			pending = await api<Pending>('POST', 'accounts', { email: pending!.email, global_role: newAccount.global_role });
			code = '';
			newNote = `A new code was mailed to ${pending.email}. The earlier one no longer works.`;
		});
	};
	const confirmAccount = (e: SubmitEvent) => {
		e.preventDefault();
		inModal(async () => {
			try {
				await api('POST', 'accounts/confirm', { id: pending!.id, code });
			} finally {
				code = '';
			}
			say(`Account ${pending!.email} created; its first login token was mailed.`);
			newDialog.close();
			await loadAdmin();
		});
	};
	const setRole = (a: Account, select: HTMLSelectElement) =>
		run(async () => {
			try {
				await api('PUT', `accounts/${a.id}`, { ...a, global_role: select.value });
				say(`${a.email} is now ${select.value === 'admin' ? 'an' : 'a'} ${select.value}.`);
			} finally {
				// A refused change puts the select back: reloading the same role would not.
				select.value = a.global_role;
				await loadAdmin();
			}
		});
	// Deactivating closes an account and keeps its history; reactivating reopens it.
	const setActive = (a: Account, active: boolean) =>
		run(async () => {
			await api('PUT', `accounts/${a.id}`, { ...a, deactivated: !active });
			say(active ? `${a.email} is active again: they can log in.` : `${a.email} is deactivated: they can no longer log in. Reactivate undoes it.`);
			await loadAdmin();
		});
	// Deleting is for an account with no history (the server says what it holds otherwise).
	async function deleteAccount(a: Account) {
		if (!(await ask(`Delete the account ${a.email}?`, 'It cannot be reactivated afterwards; to keep who did what, the server only deletes an account with no history.'))) return;
		run(async () => {
			await api('DELETE', `accounts/${a.id}`);
			say(`${a.email} deleted.`);
			await loadAdmin();
		});
	}
</script>

<svelte:head><title>Settings - Re::Rack</title></svelte:head>

{#snippet roleChips(accountId: number, labelledby: string)}
	<ul class="roles" aria-labelledby={labelledby}>
		{#each memberships.filter((m) => m.account_id === accountId) as m (m.id)}
			<li class="badge" title="{m.role} of {projectName(m.project_id)}"><span class="swatch" style="background: {projectColor(m.project_id, projects)}"></span><code>{projectTag(m.project_id)}</code> <abbr title={m.role}>{abbr(m.role)}</abbr></li>
		{:else}
			<li class="muted">none</li>
		{/each}
	</ul>
{/snippet}

<main>
	<Load task={meLoad} label="Account settings" />
	<Load task={membershipsLoad} label="Project roles" />
	<Load task={projectsLoad} label="Project names" />
	{#if admin}<Load task={accountsLoad} label="Accounts" />{/if}
	<h1>Settings</h1>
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
				<p>Logged in as <strong>{me.display_name || me.email}</strong>{#if me.display_name}{' '}({me.email}){/if} <span class="badge accent">{me.global_role}</span></p>
				<p class="hint">{GLOBAL_ROLE_HELP[me.global_role]}</p>
				{#if me.global_role !== 'viewer'}
					<h3 id="own-roles">Your project roles</h3>
					{@render roleChips(me.id, 'own-roles')}
				{/if}
				{#if me.global_role === 'viewer'}
					<p class="hint">A viewer receives no alert: alerts go to admins and to the role holders of the project concerned.</p>
				{:else}
					<form aria-label="Display name and alerts" onsubmit={savePrefs}>
						<label>Display name <input maxlength="100" placeholder={me.email} bind:value={displayName} /></label>
						<p class="hint">Shown as requester or approver on reservation requests. Left empty, your email is shown.</p>
						<fieldset>
							<legend>Send me reservation, power and milestone alerts</legend>
							<label><input type="checkbox" bind:checked={prefs.inApp} /> In the app (notifications)</label>
							<label><input type="checkbox" bind:checked={prefs.mail} /> By mail, to {me.email}</label>
						</fieldset>
						<p class="hint">Login links and report mails are not alerts: they are always mailed.</p>
						<p class="row"><button>Save</button>{#if unsaved}<span class="hint" data-unsaved>Unsaved changes</span>{/if}</p>
					</form>
				{/if}
			</section>
		{:else if tab === 'accounts'}
			<section class="card" aria-labelledby="accounts-title">
				<div class="head">
					<h2 id="accounts-title">Accounts</h2>
					<button type="button" class="primary small" data-new onclick={() => newDialog.showModal()}><Icon name="plus" size={16} /> New user</button>
				</div>
				<!-- svelte-ignore a11y_no_noninteractive_tabindex (Keyboard scrolling.) -->
				<div class="table-wrap" role="region" aria-labelledby="accounts-title" tabindex="0"><table class="stack" aria-labelledby="accounts-title">
					<thead><tr><th scope="col">Email</th><th scope="col">Global role</th><th scope="col">Last login</th><th scope="col"><span class="sr-only">Actions</span></th></tr></thead>
					<tbody>
						{#each accounts as a (a.id)}
							<tr data-account={a.email} class:off={a.deactivated}>
								<td data-label="Email"><span class="email">{a.email}</span>{#if a.deactivated} <span class="badge">deactivated</span>{/if}{#if a.display_name}<br /><span class="muted">{a.display_name}</span>{/if}</td>
								<td data-label="Global role">
									<select aria-label="Global role of {a.email}" aria-describedby={a.id === me.id ? 'own-row-why' : undefined} value={a.global_role} disabled={a.id === me.id} onchange={(e) => setRole(a, e.currentTarget)}>
										{#each GLOBAL_ROLES as r (r)}<option>{r}</option>{/each}
									</select>
									{#if a.id === me.id}<br /><span class="hint" id="own-row-why">Your own account: another admin changes or closes it.</span>{/if}
								</td>
								<td data-label="Last login" class="tabular">{a.last_login_at ? formatDate(a.last_login_at, true) : 'never'}</td>
								<td data-label="Actions" class="row-actions">
									{#if a.id !== me.id}
										{#if !a.deactivated}
											<button class="small" onclick={() => setActive(a, false)}>Deactivate</button>
										{:else}
											<button class="small" onclick={() => setActive(a, true)}>Reactivate</button>
											<button class="danger small" onclick={() => deleteAccount(a)} aria-label="Delete {a.email}">Delete…</button>
										{/if}
									{/if}
								</td>
							</tr>
						{/each}
					</tbody>
				</table></div>
				<p class="hint">Deactivating an account stops its logins and keeps what it did (its requests, decisions and reports), so it stays named in them; Reactivate reopens it. Only an account with no history can be deleted. There is always at least one active admin.</p>
				<details>
					<summary>What the global roles mean</summary>
					<dl class="legend">{#each GLOBAL_ROLES as r (r)}<dt>{r}</dt><dd>{GLOBAL_ROLE_HELP[r]}</dd>{/each}</dl>
				</details>
			</section>
			<dialog bind:this={newDialog} aria-labelledby="new-user-title" onclose={resetNew}>
				{#if !pending}
					<form onsubmit={requestAccount} aria-label="New user">
						<h2 id="new-user-title">New user</h2>
						<label>Email <input type="email" required bind:value={newAccount.email} /></label>
						<label>
							Global role
							<select bind:value={newAccount.global_role}>{#each GLOBAL_ROLES as r (r)}<option>{r}</option>{/each}</select>
						</label>
						<p class="hint">A 6-digit code is mailed to this address. The account is created once you enter it, in the next step.</p>
						{#if newError}<p role="alert">{newError}</p>{/if}
						<p class="row actions">
							<button class="primary" aria-disabled={mailBusy}>Mail a code</button>
							<button type="button" onclick={() => newDialog.close()}>Cancel</button>
						</p>
					</form>
				{:else}
					<form onsubmit={confirmAccount} aria-label="Confirm new user">
						<h2 id="new-user-title">Confirm {pending.email}</h2>
						<p class="hint">Enter the 6-digit code mailed to <strong>{pending.email}</strong>: ask its owner. It is valid until <time class="tabular" datetime={pending.expires_at}>{new Date(pending.expires_at).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}</time> (15 minutes), and 5 wrong codes cancel it.</p>
						<label>Code <input class="code tabular" required inputmode="numeric" autocomplete="one-time-code" pattern={'[0-9]{6}'} maxlength="6" bind:value={code} /></label>
						<p role="status">{newNote}</p>
						{#if newError}<p role="alert">{newError}</p>{/if}
						<p class="row actions">
							<button class="primary">Confirm</button>
							<button type="button" onclick={resendCode}>Mail a new code</button>
							<button type="button" onclick={() => ((pending = null), (newError = newNote = ''))}>Back</button>
							<button type="button" onclick={() => newDialog.close()}>Cancel</button>
						</p>
					</form>
				{/if}
			</dialog>
		{:else if tab === 'permissions'}
			<section class="card" aria-labelledby="permissions-title">
				<h2 id="permissions-title">Project roles</h2>
				<p class="hint">Who holds which role, everywhere. Roles are granted and changed on each project, by an admin or that project's project-manager: see <a href="/projects/">Projects</a>.</p>
				<!-- svelte-ignore a11y_no_noninteractive_tabindex (Keyboard scrolling.) -->
				<div class="table-wrap" role="region" aria-labelledby="permissions-title" tabindex="0"><table class="stack" aria-labelledby="permissions-title">
					<thead><tr><th scope="col">Email</th><th scope="col">Global role</th><th scope="col">Project roles</th></tr></thead>
					<tbody>
						{#each accounts as a (a.id)}
							<tr data-account={a.email}>
								<td data-label="Email">{a.email}{#if a.display_name}<br /><span class="muted">{a.display_name}</span>{/if}</td>
								<td data-label="Global role">{a.global_role}</td>
								<td data-label="Project roles">{@render roleChips(a.id, 'permissions-title')}</td>
							</tr>
						{/each}
					</tbody>
				</table></div>
				<details>
					<summary>What the project roles mean</summary>
					<dl class="legend">{#each PROJECT_ROLES as r (r.id)}<dt><abbr title={r.id}>{r.abbr}</abbr> {r.id}</dt><dd>{r.help}</dd>{/each}</dl>
				</details>
			</section>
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
		font-size: 1em;
	}
	details {
		margin-top: var(--space-3);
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
		max-width: 65ch;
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
		white-space: nowrap;
	}
	.row-actions button + button {
		margin-left: var(--space-1);
	}
	/* A deactivated account reads as set aside, its badge saying so in words. */
	tr.off .email {
		color: var(--muted);
	}
	.head {
		display: flex;
		align-items: center;
		justify-content: space-between;
		gap: var(--space-3);
		margin-bottom: var(--space-3);
	}
	.head h2 {
		margin-bottom: 0;
	}
	.code {
		width: 8ch;
		font-size: 1.25rem;
		letter-spacing: 0.2em;
	}
</style>
