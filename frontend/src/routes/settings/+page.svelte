<script lang="ts">
	// Settings (SPEC §13), as tabs: You, the logged-in account's alert preferences (SPEC
	// §11: which channels reach it); for an admin also Accounts and Permissions (project
	// roles; SPEC §5: only an admin manages accounts). A non-admin sees "You" alone and
	// never loads the admin data.
	import Icon from '#lib/Icon.svelte';
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError, getToken } from '#lib/api';
	import { autoDismiss } from '#lib/dismiss.svelte';
	import type { Project } from '#lib/ownership';
	import { projectColor } from '#lib/scope';
	import { formatDate } from '#lib/dates';
	import { prefsBody, prefsOf, tabOf, tabsFor, type Account, type Prefs, type Tab } from '#lib/settings';

	interface Membership {
		id: number;
		account_id: number;
		project_id: number;
		role: string;
	}
	const GLOBAL_ROLES = ['viewer', 'tech', 'admin'];
	// The accounts table shows a role as a chip (project swatch, tag, this abbreviation), so
	// many roles wrap as one dense row; the chip's title spells it out.
	const ROLE_ABBR: Record<string, string> = { engineer: 'ENG', 'system-engineer': 'SE', 'project-manager': 'PM' };

	let me = $state<Account | null>(null);
	let prefs = $state<Prefs>({ inApp: true, mail: true });
	let displayName = $state('');
	let accounts = $state<Account[]>([]);
	let memberships = $state<Membership[]>([]);
	let projects = $state<Project[]>([]);
	let newAccount = $state({ email: '', global_role: 'tech' });
	// The New user modal's second step: the account the server holds pending its code.
	let newDialog: HTMLDialogElement;
	let pending = $state<{ id: number; email: string } | null>(null);
	let code = $state('');
	let newError = $state('');
	let error = $state('');
	let saved = $state('');
	autoDismiss(() => error, () => (error = ''));
	autoDismiss(() => saved, () => (saved = ''));

	const admin = $derived(me?.global_role === 'admin');
	// One tab per concern, picked by ?tab= so a reload or a link keeps it (as global-visual).
	const tab = $derived(tabOf(page.url.searchParams.get('tab'), me));
	const pick = (t: Tab) => goto(t === 'you' ? '?' : `?tab=${t}`, { replaceState: true, keepFocus: true, noScroll: true });
	const projectName = (id: number) => projects.find((p) => p.id === id)?.project_name ?? `project ${id}`;
	const projectTag = (id: number) => projects.find((p) => p.id === id)?.tag ?? `#${id}`;

	async function run(fn: () => Promise<void>) {
		try {
			error = '';
			saved = '';
			await fn();
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return void goto('/login/');
			error = String(err instanceof Error ? err.message : err);
		}
	}
	const loadAdmin = async () => {
		[accounts, memberships, projects] = await Promise.all([api<Account[]>('GET', 'accounts'), api<Membership[]>('GET', 'project-memberships'), api<Project[]>('GET', 'projects')]);
	};
	onMount(() => {
		if (!getToken()) return void goto('/login/');
		run(async () => {
			me = await api<Account>('GET', 'me');
			prefs = prefsOf(me);
			displayName = me.display_name;
			if (admin) await loadAdmin();
		});
	});

	const savePrefs = (e: SubmitEvent) => {
		e.preventDefault();
		run(async () => {
			me = await api<Account>('PUT', 'me', { display_name: displayName, ...prefsBody(prefs) });
			prefs = prefsOf(me);
			displayName = me.display_name;
			saved = 'Alert preferences saved.';
		});
	};
	// As run, but the error shows in the modal; a 404 (expired, or out of attempts) goes
	// back to the first step.
	async function inModal(fn: () => Promise<void>) {
		try {
			newError = '';
			await fn();
		} catch (err) {
			if (err instanceof ApiError && err.status === 401) return void goto('/login/');
			if (err instanceof ApiError && err.status === 404) pending = null;
			newError = String(err instanceof Error ? err.message : err);
		}
	}
	const resetNew = () => {
		newAccount = { email: '', global_role: 'tech' };
		pending = null;
		code = '';
		newError = '';
	};
	const requestAccount = (e: SubmitEvent) => {
		e.preventDefault();
		inModal(async () => {
			pending = await api<{ id: number; email: string }>('POST', 'accounts', newAccount);
			code = '';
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
			saved = `Account ${pending!.email} created; its first login token was mailed.`;
			newDialog.close();
			await loadAdmin();
		});
	};
	const setRole = (a: Account, select: HTMLSelectElement) =>
		run(async () => {
			try {
				await api('PUT', `accounts/${a.id}`, { ...a, global_role: select.value });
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
			saved = active ? `${a.email} is active again: they can log in.` : `${a.email} is deactivated: they can no longer log in. Reactivate undoes it.`;
			await loadAdmin();
		});
	// Deleting is for an account with no history (the server says what it holds otherwise),
	// asked twice: the row's Delete, then its Confirm.
	let deleting = $state<number | null>(null);
	const deleteAccount = (a: Account) =>
		run(async () => {
			try {
				await api('DELETE', `accounts/${a.id}`);
				saved = `${a.email} deleted.`;
			} finally {
				deleting = null;
			}
			await loadAdmin();
		});
</script>

<svelte:head><title>Settings - Re::Rack</title></svelte:head>

<main>
	<h1>Settings</h1>
	{#if me}
		<nav aria-label="Settings sections" class="tabs">
			{#each tabsFor(me) as t (t.id)}
				<button aria-current={t.id === tab ? 'page' : undefined} onclick={() => pick(t.id)}>{t.label}</button>
			{/each}
		</nav>

		{#if tab === 'you'}
			<section class="card" aria-labelledby="prefs-title">
				<h2 id="prefs-title">Your account</h2>
				<p>Logged in as <strong>{me.display_name || me.email}</strong>{#if me.display_name}{' '}({me.email}){/if} <span class="badge accent">{me.global_role}</span></p>
				{#if me.global_role === 'viewer'}
					<p class="hint">A viewer receives no alert: alerts go to admins and to the role holders of the project concerned.</p>
				{:else}
					<form aria-label="Alert preferences" onsubmit={savePrefs}>
						<label>Display name <input maxlength="100" placeholder={me.email} bind:value={displayName} /></label>
						<p class="hint">Shown as requester or approver on reservation requests. Left empty, your email is shown.</p>
						<fieldset>
							<legend>Send me reservation, power and milestone alerts</legend>
							<label><input type="checkbox" bind:checked={prefs.inApp} /> In the app (notifications)</label>
							<label><input type="checkbox" bind:checked={prefs.mail} /> By mail, to {me.email}</label>
						</fieldset>
						<p class="hint">Login links and report mails are not alerts: they are always mailed.</p>
						<button>Save preferences</button>
					</form>
				{/if}
			</section>
		{:else if tab === 'accounts'}
			<section class="card" aria-labelledby="accounts-title">
				<div class="head">
					<h2 id="accounts-title">Accounts</h2>
					<button type="button" class="primary small" data-new onclick={() => newDialog.showModal()}><Icon name="plus" size={16} /> New user</button>
				</div>
				<div class="table-wrap"><table>
					<thead><tr><th>Email</th><th>Global role</th><th>Last login</th><th></th></tr></thead>
					<tbody>
						{#each accounts as a (a.id)}
							<tr data-account={a.email} class:off={a.deactivated}>
								<td><span class="email">{a.email}</span>{#if a.deactivated} <span class="badge">deactivated</span>{/if}{#if a.display_name}<br /><span class="muted">{a.display_name}</span>{/if}</td>
								<td>
									<select aria-label="Global role of {a.email}" value={a.global_role} disabled={a.id === me.id} onchange={(e) => setRole(a, e.currentTarget)}>
										{#each GLOBAL_ROLES as r (r)}<option>{r}</option>{/each}
									</select>
								</td>
								<td class="tabular">{a.last_login_at ? formatDate(a.last_login_at, true) : 'never'}</td>
								<td class="row-actions">
									{#if a.id !== me.id}
										{#if !a.deactivated}
											<button class="small" onclick={() => setActive(a, false)}>Deactivate</button>
										{:else if deleting === a.id}
											<button class="danger small" onclick={() => deleteAccount(a)}>Confirm delete {a.email}</button>
											<button class="small" onclick={() => (deleting = null)}>Keep</button>
										{:else}
											<button class="small" onclick={() => setActive(a, true)}>Reactivate</button>
											<button class="danger small" onclick={() => (deleting = a.id)}>Delete…</button>
										{/if}
									{/if}
								</td>
							</tr>
						{/each}
					</tbody>
				</table></div>
				<p class="hint">Deactivating an account stops its logins and keeps what it did (its requests, decisions and reports), so it stays named in them; Reactivate reopens it. Only an account with no history can be deleted. There is always at least one active admin.</p>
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
							<button class="primary">Mail a code</button>
							<button type="button" onclick={() => newDialog.close()}>Cancel</button>
						</p>
					</form>
				{:else}
					<form onsubmit={confirmAccount} aria-label="Confirm new user">
						<h2 id="new-user-title">Confirm {pending.email}</h2>
						<p class="hint">Enter the 6-digit code mailed to <strong>{pending.email}</strong>: ask its owner. It is valid 15 minutes, and 5 wrong codes cancel it.</p>
						<label>Code <input class="code tabular" required inputmode="numeric" autocomplete="one-time-code" pattern={'[0-9]{6}'} maxlength="6" bind:value={code} /></label>
						{#if newError}<p role="alert">{newError}</p>{/if}
						<p class="row actions">
							<button class="primary">Confirm</button>
							<button type="button" onclick={() => ((pending = null), (newError = ''))}>Back</button>
							<button type="button" onclick={() => newDialog.close()}>Cancel</button>
						</p>
					</form>
				{/if}
			</dialog>
		{:else if tab === 'permissions'}
			<section class="card" aria-labelledby="permissions-title">
				<h2 id="permissions-title">Project roles</h2>
				<p class="hint">Who holds which role, everywhere. Roles are granted and changed on each project, by an admin or that project's project-manager: see <a href="/projects/">Projects</a>.</p>
				<div class="table-wrap"><table>
					<thead><tr><th>Email</th><th>Project roles</th></tr></thead>
					<tbody>
						{#each accounts as a (a.id)}
							<tr data-account={a.email}>
								<td>{a.email}{#if a.display_name}<br /><span class="muted">{a.display_name}</span>{/if}</td>
								<td>
									<ul class="roles">
										{#each memberships.filter((m) => m.account_id === a.id) as m (m.id)}
											{@const full = `${m.role} of ${projectName(m.project_id)}`}
											<li class="badge" title={full}><span class="swatch" style="background: {projectColor(m.project_id, projects)}"></span><code>{projectTag(m.project_id)}</code> <abbr title={m.role}>{ROLE_ABBR[m.role] ?? m.role}</abbr></li>
										{:else}
											<li class="muted">none</li>
										{/each}
									</ul>
								</td>
							</tr>
						{/each}
					</tbody>
				</table></div>

			</section>
		{/if}
	{/if}
	{#if saved}<p role="status">{saved}</p>{/if}
	{#if error}<p role="alert">{error}</p>{/if}
</main>

<style>
	section h2 {
		margin-top: 0;
	}
	fieldset {
		flex-direction: column;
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
