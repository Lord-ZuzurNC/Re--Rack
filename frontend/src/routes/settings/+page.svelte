<script lang="ts">
	// Settings (DESIGN §13), as tabs: You, the logged-in account's alert preferences (DESIGN
	// §11: which channels reach it); for an admin also Accounts, Permissions (project roles)
	// and Webhook (DESIGN §5: only an admin manages accounts; §11: only an admin sets a
	// webhook URL). A non-admin sees "You" alone and never loads the admin data.
	import Icon from '#lib/Icon.svelte';
	import { onMount } from 'svelte';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { api, ApiError, getToken } from '#lib/api';
	import { autoDismiss } from '#lib/dismiss.svelte';
	import type { Project } from '#lib/ownership';
	import { projectColor } from '#lib/scope';
	import { formatDate } from '#lib/dates';
	import { prefsBody, prefsOf, tabOf, tabsFor, withWebhook, type Account, type Prefs, type Tab } from '#lib/settings';

	interface Membership {
		id: number;
		account_id: number;
		project_id: number;
		role: string;
	}
	const GLOBAL_ROLES = ['viewer', 'tech', 'admin'];
	const PROJECT_ROLES = ['engineer', 'system-engineer', 'project-manager'];
	// The accounts table shows a role as a chip (project swatch, tag, this abbreviation), so
	// many roles wrap as one dense row; the chip's title spells it out.
	const ROLE_ABBR: Record<string, string> = { engineer: 'ENG', 'system-engineer': 'SE', 'project-manager': 'PM' };

	let me = $state<Account | null>(null);
	let prefs = $state<Prefs>({ inApp: true, mail: true, webhook: true });
	let displayName = $state('');
	let accounts = $state<Account[]>([]);
	let memberships = $state<Membership[]>([]);
	let projects = $state<Project[]>([]);
	let newAccount = $state({ email: '', global_role: 'tech' });
	let newRole = $state({ account_id: 0, project_id: 0, role: 'engineer' });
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
	const createAccount = (e: SubmitEvent) => {
		e.preventDefault();
		run(async () => {
			await api('POST', 'accounts', newAccount);
			saved = `Account ${newAccount.email} created; its first login token was mailed.`;
			newAccount = { email: '', global_role: 'tech' };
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
	const setWebhook = (a: Account, input: HTMLInputElement) =>
		run(async () => {
			try {
				await api('PUT', `accounts/${a.id}`, withWebhook(a, input.value));
			} finally {
				input.value = a.webhook_url;
				await loadAdmin();
			}
		});
	const deleteAccount = (a: Account) =>
		run(async () => {
			await api('DELETE', `accounts/${a.id}`);
			await loadAdmin();
		});
	const addRole = (e: SubmitEvent) => {
		e.preventDefault();
		run(async () => {
			await api('POST', 'project-memberships', newRole);
			await loadAdmin();
		});
	};
	const removeRole = (m: Membership) =>
		run(async () => {
			await api('DELETE', `project-memberships/${m.id}`);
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
							<label><input type="checkbox" bind:checked={prefs.webhook} /> To my webhook{me.webhook_url ? `, ${me.webhook_url}` : ' (none set)'}</label>
						</fieldset>
						<p class="hint">Each alert is sent as a JSON <code>POST</code> to the webhook URL. Only an admin sets that URL, in Settings, Webhook. Login links and report mails are not alerts: they are always mailed.</p>
						<button>Save preferences</button>
					</form>
				{/if}
			</section>
		{:else if tab === 'accounts'}
			<section class="card" aria-labelledby="accounts-title">
				<h2 id="accounts-title">Accounts</h2>
				<div class="table-wrap"><table>
					<thead><tr><th>Email</th><th>Global role</th><th>Last login</th><th></th></tr></thead>
					<tbody>
						{#each accounts as a (a.id)}
							<tr data-account={a.email}>
								<td>{a.email}{#if a.display_name}<br /><span class="muted">{a.display_name}</span>{/if}</td>
								<td>
									<select aria-label="Global role of {a.email}" value={a.global_role} disabled={a.id === me.id} onchange={(e) => setRole(a, e.currentTarget)}>
										{#each GLOBAL_ROLES as r (r)}<option>{r}</option>{/each}
									</select>
								</td>
								<td class="tabular">{a.last_login_at ? formatDate(a.last_login_at, true) : 'never'}</td>
								<td>{#if a.id !== me.id}<button class="danger icon" onclick={() => deleteAccount(a)} aria-label="Delete" title="Delete"><Icon name="trash" /></button>{/if}</td>
							</tr>
						{/each}
					</tbody>
				</table></div>
				<p class="hint">An account with project roles cannot be made a viewer or deleted: remove its roles first, in Permissions. Deleting an account also deletes the reports it created.</p>

				<form class="sub" aria-label="New account" onsubmit={createAccount}>
					<h3>New account</h3>
					<label>Email <input type="email" required bind:value={newAccount.email} /></label>
					<label>
						Global role
						<select bind:value={newAccount.global_role}>{#each GLOBAL_ROLES as r (r)}<option>{r}</option>{/each}</select>
					</label>
					<button>Create and mail a login token</button>
				</form>
			</section>
		{:else if tab === 'permissions'}
			<section class="card" aria-labelledby="permissions-title">
				<h2 id="permissions-title">Project roles</h2>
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
											<li class="badge" title={full}><span class="swatch" style="background: {projectColor(m.project_id, projects)}"></span><code>{projectTag(m.project_id)}</code> <abbr title={m.role}>{ROLE_ABBR[m.role] ?? m.role}</abbr><button class="danger" onclick={() => removeRole(m)} aria-label="Remove {full}" title="Remove {full}">×</button></li>
										{:else}
											<li class="muted">none</li>
										{/each}
									</ul>
								</td>
							</tr>
						{/each}
					</tbody>
				</table></div>
				<p class="hint">A viewer holds no project role.</p>

				<form class="sub" aria-label="New project role" onsubmit={addRole}>
					<h3>New project role</h3>
					<label>
						Account
						<select required bind:value={newRole.account_id}>
							<option value={0} disabled>pick an account</option>
							{#each accounts.filter((a) => a.global_role !== 'viewer') as a (a.id)}<option value={a.id}>{a.email}</option>{/each}
						</select>
					</label>
					<label>
						Project
						<select required bind:value={newRole.project_id}>
							<option value={0} disabled>pick a project</option>
							{#each projects as p (p.id)}<option value={p.id}>{p.project_name}</option>{/each}
						</select>
					</label>
					<label>
						Role
						<select bind:value={newRole.role}>{#each PROJECT_ROLES as r (r)}<option>{r}</option>{/each}</select>
					</label>
					<button>Add role</button>
				</form>
			</section>
		{:else if tab === 'webhook'}
			<section class="card" aria-labelledby="webhook-title">
				<h2 id="webhook-title">Webhook URLs</h2>
				<div class="table-wrap"><table>
					<thead><tr><th>Email</th><th>Webhook URL</th></tr></thead>
					<tbody>
						{#each accounts as a (a.id)}
							<tr data-account={a.email}>
								<td>{a.email}{#if a.display_name}<br /><span class="muted">{a.display_name}</span>{/if}</td>
								<td><input class="hook" type="url" placeholder="none" aria-label="Webhook URL of {a.email}" value={a.webhook_url} onchange={(e) => setWebhook(a, e.currentTarget)} /></td>
							</tr>
						{/each}
					</tbody>
				</table></div>
				<p class="hint">Each alert to an account that has not muted its webhook is sent as a JSON <code>POST</code> to this URL; a change is saved when the field loses focus. A webhook URL is set here only, never by its account: the server calls it, so whoever sets it chooses an address the server calls.</p>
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
	.hook {
		width: 100%;
		max-width: 36rem;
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
	.roles button {
		padding: 0 0.2em;
		border: none;
		background: none;
		box-shadow: none;
		color: var(--muted);
		line-height: 1;
	}
	.roles button:hover {
		color: var(--danger);
	}
	.sub {
		margin: 0;
		padding: var(--space-4);
		border: 1px solid var(--border);
		border-radius: var(--radius);
		background: var(--surface-2);
		align-content: flex-start;
	}
	.sub h3 {
		margin: 0;
	}
</style>
