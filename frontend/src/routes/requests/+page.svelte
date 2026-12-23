<script lang="ts">
	import Load from '#lib/Load.svelte';
	import { loadTask } from '#lib/load.svelte';
	const task = <T,>(get: () => Promise<T>, apply: (data: T) => void) => loadTask(get, apply, () => { void goto('/login/'); });
	import { focusAfterRemove, restoreFocus } from '#lib/focus';
	import Icon from '#lib/Icon.svelte';
	import { onMount, tick, untrack } from 'svelte';
	import { afterNavigate, goto, replaceState } from '$app/navigation';
	import { pendingWarning } from '#lib/rack-planning';
	import { page } from '$app/state';
	import { api, ApiError } from '#lib/api';
	import Bell from '#lib/Bell.svelte';
	import type { Project } from '#lib/ownership';
	import { newMountForm, railsOf, slotBlocker, slotFromQuery, SOCKET_TYPES, type Item, type Kind, type Placed, type Rail } from '#lib/rack';
	import { leadsAny, type Me, type Membership } from '#lib/roles';
	import { freeRuns, OBJ_PATHS, objectHref, projectColor, type Obj, type ObjKind } from '#lib/scope';
	import RackFaces from '#lib/RackFaces.svelte';
	import type { IconName } from '#lib/icons';
	import { formatDate, utcDay } from '#lib/dates';
	import {
		approvalChoice, approvalConflicts, remainingSelection, batchConflict, decisionCards, runBatch, clash, conflicts, decisions, pendingSlots, filingProject, filterRequests, itemReservationRequest, itemReserveHref, pickedId,
		rackFilingProjects, rackPositionRequest, rackSpaceRequest, releaseOn, requestPage, requestWindow, slotOf,
		splitRequests, requestTarget, typeOf, TYPES, vmRequest, type Filing, type Request, type RequestSort
	} from '#lib/requests';
	import { errorText } from '#lib/text';
	import Callout from '#lib/Callout.svelte';
	import { ask, dismissForm, say, type AskFields } from '#lib/notice.svelte';

	type Choice = number | '';
	type Rack = Obj & { height: number; shape: string };
	type NamedPlace = { id: number; name: string };
	type Action = 'approve' | 'reject' | 'withdraw' | 'delete';

	const scopes = { toDecide: 'To decide', mine: 'Mine', all: 'All requests' } as const;
	const statuses = { pending: 'Pending', approved: 'Approved', rejected: 'Rejected' } as const;
	const actionLabels = { approve: 'Approve', reject: 'Reject', withdraw: 'Withdraw', delete: 'Delete' } as const;
	const actionProgress = { approve: 'Approving…', reject: 'Rejecting…', withdraw: 'Withdrawing…', delete: 'Deleting…' } as const;
	const typeLabels: Record<Request['type'], string> = {
		'rack-space': 'Rack space reservation',
		'rack-position': 'Rack position reservation',
		vm: 'VM hosting reservation',
		'item-reservation': 'Existing object reservation'
	};
	const typeIcons: Record<(typeof TYPES)[number], IconName> = { 'rack-space': 'rack', 'rack-position': 'server', vm: 'vm' };

	let me = $state(0);
	const leadsProjects = $derived(!!account && leadsAny(account, memberships));
	let requests = $state<Request[]>([]);
	let projects = $state<Project[]>([]);
	let fileable = $state<Project[]>([]);
	let racks = $state<Rack[]>([]);
	let rackSpaces = $state<NamedPlace[]>([]);
	let hosts = $state<NamedPlace[]>([]);
	let error = $state('');
	let loaded = $state(false);
	let loadFailed = $state(false);
	let scope = $state<keyof typeof scopes>('all');
	let status = $state<Request['status'] | ''>('');
	let project = $state<Choice>('');
	let sort = $state<RequestSort>('pending-first');
	let pageNumber = $state(1);
	let urlReady = $state(false);
	let selected = $state<number[]>([]);
	let expanded = $state<Record<number, boolean>>({});
	let rackItems = $state<Record<number, Placed[]>>({});
	let rackErrors = $state<Record<number, string>>({});
	let bulkBusy = $state(false);

	$effect(() => {
		if (!urlReady) return;
		const url = new URL(location.href);
		url.searchParams.set('scope', scope);
		for (const [k, v] of Object.entries({ status, project, page: pageNumber > 1 ? pageNumber : '' })) {
			if (v) url.searchParams.set(k, String(v));
			else url.searchParams.delete(k);
		}
		if (url.href !== location.href) replaceState(url, page.state);
	});
	let rowErrors = $state<Partial<Record<number, string>>>({});
	let rowActions = $state<Partial<Record<number, Action>>>({});
	let requestsLoad = 0;

	const rackFilter = $derived(Number(page.url.searchParams.get('for_rack')));
	const requestFilter = $derived(Number(page.url.searchParams.get('request')));
	const linked = $derived(requests.filter((r) =>
		(!rackFilter || r.rack_id === rackFilter) && (!requestFilter || r.id === requestFilter)));
	const scoped = $derived({ ...splitRequests(linked, me), all: linked });
	const filtered = $derived(filterRequests(scoped[scope], status, project, sort));
	const cards = $derived(scope === 'toDecide' ? decisionCards(filtered) : filtered.map((r) => [r]));
	const results = $derived(requestPage(cards, pageNumber));
	const rows = $derived(results.rows.flat());
	const peerOf = (id: number) => cards.find((card) => card.some((r) => r.id === id))?.find((r) => r.id !== id);
	const clashes = $derived(conflicts(requests));
	const projectName = (id: number) => projects.find((p) => p.id === id)?.project_name ?? `Project ${id}`;
	const projectFilters = $derived.by(() => {
		const ids = new Set(linked.map((r) => r.project_id));
		if (project !== '') ids.add(project);
		return [...ids].sort((a, b) => projectName(a).localeCompare(projectName(b)));
	});

	function chooseScope(next: keyof typeof scopes) {
		scope = next;
		selected = [];
		if (!availableStatuses(next).includes(status)) status = '';
		pageNumber = 1;
	}
	function availableStatuses(next: keyof typeof scopes) {
		return ['', ...Object.keys(statuses).filter((value) => scoped[next].some((r) => r.status === value))];
	}
	function clearFilters() {
		status = '';
		project = '';
		pageNumber = 1;
	}
	function emptyMessage() {
		if (!linked.length && requestFilter) return `Request #${requestFilter} was not found here.`;
		if (!linked.length && rackFilter) return 'No requests for this rack.';
		if ((requestFilter || rackFilter) && !scoped[scope].length) return 'No matching requests in this scope.';
		if (status || project) return 'No requests match these filters.';
		if (scope === 'mine') return 'You haven’t filed any requests.';
		if (scope === 'toDecide') {
			return leadsProjects ? 'You have no requests to decide.' : 'System engineers and project managers decide requests for their own projects.';
		}
		return 'No requests have been filed yet.';
	}

	let dialog: HTMLDialogElement;
	let type = $state<Request['type'] | ''>('');
	let filing = $state<Omit<Filing, 'projectId'> & { projectId: Choice }>({ projectId: '', name: '', from: '', to: '' });
	let filingError = $state('');
	let filingBusy = $state(false);
	let opening = $state(false);
	let filingButton = $state<HTMLButtonElement>();
	let filingOpener: HTMLElement | undefined;
	let today = $state('');
	let rackSpaceId = $state<Choice>('');
	let height = $state(42);
	let shape = $state('4-posts');
	let rackId = $state<Choice>('');
	let kind = $state<Kind>('server');
	let m = $state<Omit<ReturnType<typeof newMountForm>, 'uPosition'> & { uPosition?: number }>({ ...newMountForm(), uPosition: undefined });
	let contents = $state<Placed[]>([]);
	let rackLoad = 0;
	let rackReady = $state(false);
	const waitingForRack = $derived(type === 'rack-position' && !!rackId && !rackReady);
	let serverId = $state<Choice>('');
	let target = $state<{ kind: ObjKind; item: Obj } | null>(null);

	const freeRackSpaces = $derived(rackSpaces.filter((s) => !racks.some((r) => r.parent_type === 'rack-space' && r.parent_id === s.id)));
	const eligibleRacks = $derived(racks.filter((r) => rackFilingProjects(r, fileable).length));
	const internalRacks = $derived(eligibleRacks.filter((r) => r.tags.includes('internal')));
	const projectRacks = $derived(eligibleRacks.filter((r) => !r.tags.includes('internal')));
	const rack = $derived(eligibleRacks.find((r) => r.id === rackId));
	const filingProjects = $derived(type === 'rack-position' && rack ? rackFilingProjects(rack, fileable) : fileable);
	const twoPosts = $derived(rack?.shape === '2-posts');
	const typeReasons = $derived({
		'rack-space': freeRackSpaces.length ? '' : 'No empty rack spaces',
		'rack-position': eligibleRacks.length ? '' : 'No eligible racks',
		vm: hosts.length ? '' : 'No eligible VM host'
	});
	const openRuns = $derived.by(() => {
		const supply = kind === 'power-supply';
		if (!rack || (supply && (m.mountMode === '0u' || twoPosts))) return [];
		const rails: Rail[] = supply ? ['rear'] : twoPosts ? ['front'] : ['front', 'rear'];
		const full = !supply && m.depth === 'full';
		return rails.flatMap((rail) => freeRuns(rack.height, contents, [], full ? undefined : rail)
			.filter((run) => run.size >= m.size)
			.map((run) => ({ run, rail })));
	});
	const proposed = $derived.by(() => {
		const u = kind === 'power-supply' && m.mountMode === '0u' ? null : m.uPosition;
		if (u == null) return null;
		const item = { kind, item: { u_position: u, depth: m.depth, rail: m.rail } } as unknown as Placed;
		return { u, size: m.size, rails: railsOf(item), label: filing.name ? `Picked · ${filing.name}` : 'Picked' };
	});

	const occupied = $derived(proposed && slotBlocker(proposed, contents));
	const filingClashes = $derived.by(() => {
		const body = requestBody();
		return body ? requests.filter((r) => r.status === 'pending' && clash(body as unknown as Request, r)) : [];
	});
	const offRackRequests = (id: number, picked?: Request) => [
		...requests.filter((r) => r.id !== picked?.id && r.status === 'pending' && r.type === 'rack-position' &&
			r.rack_id === id && r.item_kind === 'power-supply' && r.item?.u_position == null).map((r) => `#${r.id} ${r.item?.name ?? ''}`),
		...(picked?.item_kind === 'power-supply' && picked.item?.u_position == null ? [`Picked · #${picked.id} ${picked.item?.name ?? ''}`] : [])
	];
	const pickedOffRack = $derived(kind === 'power-supply' && m.mountMode === '0u');
	$effect(() => {
		if (urlReady && status && !availableStatuses(scope).includes(status)) status = '';
	});
	const visibleSelection = $derived(rows.filter((r) => selected.includes(r.id) && r.status === 'pending' && r.can_approve));
	const conflictMessage = $derived(batchConflict(visibleSelection));
	const varyingProject = $derived(new Set(rows.map((r) => r.project_id)).size > 1);
	const varyingFiler = $derived(new Set(rows.map((r) => r.requester)).size > 1);

	async function loadRack(id: number) {
		const kinds = ['server', 'equipment', 'power-supply'] as const;
		const lists = await Promise.all(kinds.map((kind) => api<Item[]>('GET', OBJ_PATHS[kind]).then((items) => items.map((item) => ({ kind, item })))));
		return lists.flat().filter((p) => p.item.parent_type === 'rack' && p.item.parent_id === id);
	}
	async function showRack(r: Request) {
		const id = r.rack_id!;
		expanded[r.id] = !expanded[r.id];
		if (!expanded[r.id]) return;
		try {
			delete rackErrors[id];
			rackItems[id] = await loadRack(id);
		} catch (err) {
			reportError(err, (message) => (rackErrors[id] = message));
		}
	}

	// A project rack limits the filing project. A sole project is selected for any request type.
	$effect(() => {
		const choices = filingProjects;
		untrack(() => (filing.projectId = filingProject(filing.projectId, choices)));
	});
	// Only clear the release date when the start changes. The release input's own minimum
	// handles partially typed dates.
	$effect(() => {
		const from = filing.from;
		untrack(() => (filing.to = releaseOn(from, filing.to)));
	});

	function reportError(err: unknown, show: (message: string) => void) {
		if (err instanceof ApiError && err.status === 401) void goto('/login/');
		else show(errorText(err));
	}

	function pickRack(id: Choice) {
		rackId = id;
		rackReady = false;
		filingError = '';
		if (eligibleRacks.find((candidate) => candidate.id === id)?.shape === '2-posts') {
			m.depth = 'half';
			m.rail = 'front';
		}
		contents = [];
		const load = ++rackLoad;
		if (!id) return;
		void loadRack(id)
			.then((lists) => {
				if (load !== rackLoad) return;
				contents = lists;
				rackReady = true;
				if (dialog.open && m.uPosition != null) void tick().then(scrollToSlot);
			})
			.catch((err) => {
				if (load === rackLoad) reportError(err, (message) => (filingError = message));
			});
	}
	function scrollToSlot() {
		dialog.querySelector('[data-proposed^="Picked"]')?.scrollIntoView({ block: 'center' });
	}
	function pickSlot(u: number, rail: Rail) {
		m.uPosition = u;
		m.rail = rail;
	}

	const rackList = task(() => api<Rack[]>('GET', 'racks'), (value) => { racks = value; });
	const spaceList = task(() => api<NamedPlace[]>('GET', 'rack-spaces'), (value) => { rackSpaces = value; });
	const vmList = task(() => api<NamedPlace[]>('GET', 'servers?tag=internal'), (value) => { hosts = value; });
	const loadTargets = () => Promise.allSettled([rackList.run(), spaceList.run(), vmList.run()]);
	async function refreshRequests() {
		// A later write may finish while this snapshot is in flight. Its refresh takes priority.
		const load = ++requestsLoad;
		try {
			const list = await api<Request[]>('GET', 'requests');
			if (load === requestsLoad) {
				requests = list;
				const openRacks = new Set(list.flatMap((r) => expanded[r.id] && r.rack_id ? [r.rack_id] : []));
				for (const id of openRacks) {
					void loadRack(id).then((items) => {
						if (load === requestsLoad) rackItems[id] = items;
					}).catch((err) => {
						if (load === requestsLoad) reportError(err, (message) => (rackErrors[id] = message));
					});
				}
			}
		} catch (err) {
			if (load === requestsLoad) reportError(err, (message) => (error = message));
		}
	}

	let account = $state<Me>();
	let memberships = $state<Membership[]>([]);
	const meList = task(() => api<Me>('GET', 'me'), (value) => { account = value; me = value.id; });
	const roleList = task(() => api<Membership[]>('GET', 'project-memberships'), (value) => { memberships = value; });
	const requestList = task(() => api<Request[]>('GET', 'requests'), (value) => { requests = value; loaded = true; });
	const projectList = task(() => api<Project[]>('GET', 'projects'), (value) => { projects = value; });
	const fileableList = task(() => api<Project[]>('GET', 'me/projects'), (value) => { fileable = value; });
	function readQueueUrl() {
		const q = page.url.searchParams;
		const wanted = q.get('scope') as keyof typeof scopes;
		chooseScope(Object.hasOwn(scopes, wanted) ? wanted : requestFilter || rackFilter ? 'all' : leadsProjects || scoped.toDecide.length ? 'toDecide' : scoped.mine.length ? 'mine' : 'all');
		const wantedStatus = q.get('status') as Request['status'];
		status = availableStatuses(scope).includes(wantedStatus) ? wantedStatus : '';
		project = Number(q.get('project')) || '';
		pageNumber = Math.max(1, Math.floor(Number(q.get('page')) || 1));
	}
	afterNavigate(() => { if (urlReady) readQueueUrl(); });
	async function load() {
		await Promise.allSettled([meList.run(), roleList.run(), requestList.run(), projectList.run(), fileableList.run(), loadTargets()]);
		if (!urlReady) readQueueUrl();
		urlReady = true;
		loadFailed = !!requestList.error;
	}

	function resetForm() {
		type = '';
		filing = { projectId: filingProject('', fileable), name: '', from: '', to: '' };
		filingError = '';
		today = utcDay();
		rackSpaceId = '';
		height = 42;
		shape = '4-posts';
		rackId = '';
		kind = 'server';
		m = { ...newMountForm(), uPosition: undefined };
		contents = [];
		rackLoad++;
		serverId = '';
		target = null;
	}

	let filingInitial = '';
	const filingValues = () => JSON.stringify([type, filing, rackSpaceId, height, shape, rackId, kind, m, serverId]);
	const rackReturn = $derived.by(() => {
		const path = page.url.searchParams.get('return');
		return path === '/rack-view/' || path?.startsWith('/rack-view/?') ? path : null;
	});
	async function cancelFiling() {
		await dismissForm(dialog, filingValues() !== filingInitial, filingBusy);
		if (!dialog.open && rackReturn) await goto(rackReturn);
	}

	async function openFiling(q?: URLSearchParams, opener = filingButton) {
		if (opening) return;
		filingOpener = opener;
		opening = true;
		resetForm();
		try {
			if (q) {
				if (!await prefill(q)) return;
			} else await loadTargets();
			if (type !== 'item-reservation' && (!type || typeReasons[type])) {
				const available = TYPES.filter((t) => !typeReasons[t]);
				type = available.length === 1 ? available[0] : '';
			}
			await tick();
			filingInitial = filingValues();
			dialog.showModal();
			const field = dialog.querySelector<HTMLElement>('input[name="type"]:checked') ?? dialog.querySelector<HTMLElement>('input[name="type"]:not(:disabled), select:required:not(:disabled), input:required:not(:disabled)');
			field?.focus({ preventScroll: true });
			if (q?.has('u') && m.uPosition != null) scrollToSlot();
		} catch (err) {
			reportError(err, (message) => (error = message));
		} finally {
			opening = false;
		}
	}

	async function prefill(q: URLSearchParams): Promise<boolean> {
		type = typeOf(q);
		if (!type) return false;
		if (!fileable.length) {
			error = 'You need a project role to file a request.';
			return false;
		}
		if (type === 'rack-position') {
			pickRack(pickedId(q, 'rack', eligibleRacks) || '');
			if (rack && q.has('u')) {
				const slot = slotFromQuery(q);
				pickSlot(slot.u, twoPosts ? 'front' : slot.rail);
			}
		}
		if (type === 'vm') serverId = pickedId(q, 'server', hosts) || '';
		if (type === 'rack-space') {
			if (freeRackSpaces.length) rackSpaceId = pickedId(q, 'rack_space', freeRackSpaces) || '';
			else type = '';
		}
		if (type === 'item-reservation') {
			const k = q.get('kind') ?? '';
			if (!Object.hasOwn(OBJ_PATHS, k)) return false;
			const item = await api<Obj>('GET', `${OBJ_PATHS[k as ObjKind]}/${Number(q.get('id'))}`);
			if (!itemReserveHref(k, item, fileable)) {
				error = 'This object needs to belong to one of your projects and have no reservation window.';
				return false;
			}
			target = { kind: k as ObjKind, item };
			filing.projectId = item.project_id!;
		}
		return true;
	}

	onMount(() => {
		load().then(() => openFiling(new URLSearchParams(page.url.search))).catch((err) => {
			loadFailed = !loaded;
			reportError(err, (message) => (error = message));
		});
	});

	function requestBody() {
		if (filing.projectId === '') return null;
		const draft = { ...filing, projectId: filing.projectId };
		switch (type) {
			case 'rack-space': return rackSpaceId === '' ? null : rackSpaceRequest(draft, rackSpaceId, height, shape);
			case 'rack-position': {
				const zeroU = kind === 'power-supply' && m.mountMode === '0u';
				if (!rack || (m.uPosition == null && !zeroU)) return null;
				return rackPositionRequest(draft, rack.id, kind, { ...m, uPosition: m.uPosition ?? 0 });
			}
			case 'vm': return serverId === '' ? null : vmRequest(draft, serverId);
			case 'item-reservation': return target ? itemReservationRequest(draft, target.kind, target.item.id) : null;
			default: return null;
		}
	}

	async function file(e: SubmitEvent) {
		e.preventDefault();
		if (filingBusy || waitingForRack) return;
		const body = requestBody();
		if (!body) return;
		if (occupied) {
			filingError = 'Occupied slot. Pick an empty position before filing.';
			return;
		}
		filingBusy = true;
		filingError = '';
		try {
			// Pending requests can overlap. They are marked in the queue, and approval checks live occupancy.
			const over = filingClashes.map((r) => `#${r.id}`);
			if (over.length && !(await ask(pendingWarning(over), 'Your request and ' + over.join(', ') + ' will stay pending. The approver will choose which to approve.', 'File anyway', 'default'))) return;
			const made = await api<Request>('POST', 'requests', body);
			requests = [...requests, made];
			dialog.close();
			say(made.can_approve ? `#${made.id} filed. You can decide it in To decide.` : `#${made.id} filed. A system engineer or project manager of ${projectName(made.project_id)} can decide it.`);
			if (rackReturn) {
				await goto(rackReturn);
				return;
			}
			if (page.url.searchParams.get('return') === 'object') {
				const source = type === 'item-reservation' ? target : type === 'vm' && serverId !== '' ? { kind: 'server' as const, item: { id: serverId } } : null;
				if (source) {
					await goto(objectHref(source));
					return;
				}
			}
			clearFilters();
			chooseScope('mine');
			void refreshRequests();
		} catch (err) {
			reportError(err, (message) => (filingError = message));
		} finally {
			filingBusy = false;
		}
	}

	const describe = (r: Request) => [r.item?.name, requestTarget(r).name, slotOf(r), requestWindow(r)].filter(Boolean).join(' · ');
	async function decide(r: Request, verb: 'approve' | 'reject', button: HTMLButtonElement, confirmed?: AskFields, peer: Request | null | undefined = peerOf(r.id)) {
		if (rowActions[r.id] || !decisions(r).includes(verb)) return false;
		const actions = Array.from(document.querySelectorAll<HTMLButtonElement>(`[data-request-action="${button.dataset.requestAction}"]`));
		const paired = verb === 'approve' ? peer : undefined;
		const override = r.status !== 'pending';
		const action = override ? `Override and ${verb}` : actionLabels[verb];
		const choice = (ids: number[]) => approvalChoice(action, r.id, paired?.id, ids);
		delete rowErrors[r.id];
		try {
			const fields: AskFields = confirmed ?? { reason: verb === 'reject' };
			if (!confirmed) {
				const others = verb === 'approve' ? approvalConflicts(r, requests) : [];
				fields.choices = others.filter((o) => o.can_approve && o.id !== paired?.id).map((o) => ({ id: o.id, label: `Reject #${o.id} · ${describe(o)}` }));
				let consequence = '';
				if (verb === 'reject') {
					consequence = 'This rejection is final.';
					if (override) consequence += r.type === 'vm'
						? ' The server stops hosting the project’s VMs unless another approval still applies.'
						: r.type === 'item-reservation' ? ' The reservation window is removed.' : ' The item placed by the earlier approval is deleted.';
				} else if (override) consequence = 'The earlier rejection is replaced and the request is carried out as filed.';
				const title = others.length ? 'Confirm conflicting requests' : `${action} request #${r.id}?`;
				const details = [
					`${verb === 'approve' ? 'Approving' : 'Rejecting'} #${r.id} · ${describe(r)}`,
					paired && `Rejecting #${paired.id} · ${describe(paired)}`,
					consequence,
					...others.filter((o) => !o.can_approve).map((o) => `Blocks #${o.id} · ${describe(o)}`),
					fields.choices.length && 'Other conflicts stay pending but blocked unless you reject them.'
				].filter(Boolean);
				if (others.length) fields.choiceAction = (ids) => choice(ids).label;
				if (!(await ask(title, details.join('\n'), action, verb === 'reject' ? 'danger' : 'default', fields))) return false;
			}
			rowActions[r.id] = verb;
			const rejected = verb === 'approve' ? choice(fields.selected ?? []).reject_ids : [];
			const body = verb === 'reject' ? { reason: fields.reasonValue ?? '' } : { reject_ids: rejected };
			const updated = await api<Request>('POST', `requests/${r.id}/${verb}`, body);
			selected = remainingSelection(selected, r.id, rejected);
			requests = requests.map((current) => current.id === r.id ? updated : current);
			say(`#${r.id} ${statuses[updated.status].toLowerCase()}.`);
			await refreshRequests();
			await tick();
			if (!bulkBusy) focusAfterRemove(actions, button, document.getElementById('requests-title'));
			return true;
		} catch (err) {
			reportError(err, (message) => (rowErrors[r.id] = message));
			await refreshRequests();
			return false;
		} finally {
			delete rowActions[r.id];
		}
	}

	async function decideSelected(verb: 'approve' | 'reject', button: HTMLButtonElement) {
		if (bulkBusy || (verb === 'approve' && conflictMessage)) return;
		const batch = visibleSelection.filter((r) => decisions(r).includes(verb));
		if (!batch.length) return;
		bulkBusy = true;
		try {
			const fields: AskFields = { reason: verb === 'reject' };
			if (verb === 'reject' && !(await ask(
				`Reject ${batch.map((r) => `#${r.id}`).join(', ')}?`,
				`These rejections are final.\n${batch.map((r) => `#${r.id} · ${describe(r)}`).join('\n')}`, 'Reject selected', 'danger', fields
			))) return;
			// Keep the originally displayed pairing even if an earlier decision reshuffles cards.
			const peers = new Map(batch.map((row) => [row.id, peerOf(row.id)] as const));
			await runBatch(batch, async (row) => {
				const current = requests.find((r) => r.id === row.id);
				if (!current || current.status !== 'pending') return false;
				return decide(current, verb, button, verb === 'reject' ? fields : undefined, peers.get(row.id) ?? null);
			});
		} finally {
			bulkBusy = false;
			await tick();
			restoreFocus(button, document.getElementById('requests-title'));
		}
	}

	async function withdraw(r: Request, button: HTMLButtonElement) {
		if (rowActions[r.id]) return;
		const actions = Array.from(document.querySelectorAll<HTMLButtonElement>(`[data-request-action="${button.dataset.requestAction}"]`));
		const action = r.status === 'pending' ? 'withdraw' : 'delete';
		rowActions[r.id] = action;
		delete rowErrors[r.id];
		try {
			const body = r.status === 'pending'
				? `Request #${r.id} is deleted; nothing was reserved.`
				: `This permanently erases who filed and decided the request. This cannot be undone.${r.status === 'approved' ? ' The approval stays in effect.' : ''}`;
			if (!(await ask(`${actionLabels[action]} request #${r.id}?`, body, actionLabels[action]))) return;
			await api('DELETE', `requests/${r.id}`);
			requests = requests.filter((current) => current.id !== r.id);
			say(`#${r.id} ${action === 'withdraw' ? 'withdrawn' : 'deleted'}.`);
			await refreshRequests();
			await tick();
			focusAfterRemove(actions, button, document.getElementById('requests-title'));
		} catch (err) {
			reportError(err, (message) => (rowErrors[r.id] = message));
		} finally {
			delete rowActions[r.id];
		}
	}
</script>

<svelte:head><title>Requests · Re::Rack</title></svelte:head>

<main>
	<Load task={rackList} label="Racks" />
	<Load task={spaceList} label="Rack spaces" />
	<Load task={vmList} label="VM hosts" />
	<Load task={meList} label="Account" />
	<Load task={roleList} label="Project roles" />
	<Load task={requestList} label="Requests" />
	<Load task={projectList} label="Projects" />
	<Load task={fileableList} label="Available projects" />
	<Bell />
	<h1 id="requests-title" tabindex="-1">Requests</h1>
	<p>
		{#if fileable.length}
			<button type="button" class="primary" data-new bind:this={filingButton} aria-disabled={opening} onclick={(e) => openFiling(undefined, e.currentTarget)}><Icon name="plus" size={16} /> {opening ? 'Checking availability…' : 'File request'}</button>
		{:else if loaded}
			<span class="muted">A project role is required to file a request.</span>
		{/if}
	</p>

	<section class="card queue" aria-label="Reservation requests">
		{#if loaded}
			{#if rackFilter || requestFilter}
				<p class="row">{requestFilter ? `Request #${requestFilter}` : `Requests for ${racks.find((rack) => rack.id === rackFilter)?.name ?? `rack #${rackFilter}`}`}
					<a href={rackFilter && requestFilter ? `/requests/?for_rack=${rackFilter}` : '/requests/?scope=all'}>{requestFilter && rackFilter ? 'All requests for this rack' : 'All requests'}</a>
				</p>
			{/if}
			<nav class="tabs" aria-label="Request scope">
				{#each Object.entries(scopes) as [key, label] (key)}
					{@const tab = key as keyof typeof scopes}
					<button type="button" aria-current={scope === tab ? 'page' : undefined} onclick={() => chooseScope(tab)}>
						{label} <span class="tabular muted">({scoped[tab].filter((r) => (!status || r.status === status) && (!project || r.project_id === project)).length})</span>
					</button>
				{/each}
			</nav>
			<div class="list-filters" role="group" aria-label="Filter and sort requests">
				<label>Status
					<select bind:value={status} onchange={() => { pageNumber = 1; selected = []; }}>
						<option value="">All statuses</option>
						{#each Object.entries(statuses).filter(([value]) => availableStatuses(scope).includes(value)) as [value, label] (value)}<option {value}>{label}</option>{/each}
					</select>
				</label>
				<label>Project
					<select bind:value={project} onchange={() => { pageNumber = 1; selected = []; }}>
						<option value="">All projects</option>
						{#each projectFilters as id (id)}<option value={id}>{projectName(id)}</option>{/each}
					</select>
				</label>
				<label>Sort
					<select bind:value={sort} onchange={() => { pageNumber = 1; selected = []; }}>
						<option value="pending-first">Pending first</option>
						<option value="newest">Newest filed</option>
						<option value="oldest">Oldest filed</option>
					</select>
				</label>
			</div>

			{#if results.rows.length}
				{#if visibleSelection.length}
					<div class="row bulk" aria-label="Selected requests">
						<button type="button" disabled={bulkBusy || !!conflictMessage || !visibleSelection.some((r) => !r.blocked_by)} onclick={(e) => decideSelected('approve', e.currentTarget)}>Approve selected</button>
						<button type="button" class="danger" disabled={bulkBusy} onclick={(e) => decideSelected('reject', e.currentTarget)}>Reject selected</button>
						{#if conflictMessage}<span class="clash" role="status">{conflictMessage}</span>{/if}
					</div>
				{/if}
				{#if !varyingProject || !varyingFiler}
					<p class="muted">{#if !varyingProject}<span class="swatch" style="background: {projectColor(rows[0].project_id, projects)}"></span> {projectName(rows[0].project_id)}{/if}{!varyingProject && !varyingFiler ? ' · ' : ''}{!varyingFiler ? `Filed by ${rows[0].requester}` : ''}</p>
				{/if}
				<ul class="requests" role="list" aria-label={scopes[scope]}>
					{#each results.rows as card (card[0].id)}
						<li class:pair={card.length === 2}>
							{#if card.length === 2}<strong>Choose one · Approving either request rejects the other.</strong>{/if}
							{#each card as r (r.id)}
								{@const slot = slotOf(r)}
								{@const destination = requestTarget(r)}
								{@const action = rowActions[r.id]}
								{@const remove = r.status === 'pending' ? 'withdraw' : 'delete'}
								<div id="request-{r.id}" class="request-record" aria-busy={!!action}>
									<div class="request-summary">
										{#if r.status === 'pending' && r.can_approve}
											<label class="row"><input type="checkbox" value={r.id} bind:group={selected} disabled={bulkBusy} /><span class="sr-only">Select #{r.id}</span></label>
										{/if}
										<h2 class="request-title"><span class="mono muted">#{r.id}</span> {typeLabels[r.type]}</h2>
										<p data-target><span class="mono">{destination.name}</span></p>
										{#if r.item?.name || slot}
											<p data-item>
												{#if r.item?.name}<span>{r.type === 'vm' ? 'VMs' : r.item_kind.replaceAll('-', ' ')} <span class="mono">{r.item.name}</span></span>{/if}
												{#if slot}<span class="muted tabular" data-slot>{slot}</span>{/if}
											</p>
										{/if}
										{#if r.type === 'rack-position' && r.rack_id && racks.find((candidate) => candidate.id === r.rack_id)}
											<button type="button" class="small rack-toggle" aria-label={`${expanded[r.id] ? 'Hide' : 'Show'} rack for #${r.id}`} aria-expanded={!!expanded[r.id]} aria-controls={expanded[r.id] ? `rack-for-${r.id}` : undefined} onclick={() => showRack(r)}>{expanded[r.id] ? 'Hide rack' : 'Show rack'}</button>
										{/if}
									</div>
									<div class="request-project">
										{#if varyingProject}<p><span class="swatch" style="background: {projectColor(r.project_id, projects)}"></span> <strong>{projectName(r.project_id)}</strong></p>{/if}
										{#if varyingFiler}<p class="muted" data-requester>Filed by {r.requester}</p>{/if}
										<p class="muted">Filed <span class="tabular">{formatDate(r.created_at)}</span></p>
										<p class="muted tabular window">{requestWindow(r)}</p>
									</div>
									<div class="request-decision">
										<p><span class="badge" data-status={r.status}>{statuses[r.status]}</span></p>
										{#if r.blocked_by}
											<p class="clash">Blocked by approved <a href="/requests/?request={r.blocked_by}">#{r.blocked_by}</a></p>
										{:else if clashes.has(r.id)}
											<p class="clash" data-conflicts>Conflicts with {#each clashes.get(r.id)! as id, i (id)}{i ? ', ' : ''}<a href={rows.some((row) => row.id === id) ? `#request-${id}` : `/requests/?request=${id}`}>#{id}</a>{/each}</p>
										{/if}
										{#if r.rejection_reason}<p>Rejected: {r.rejection_reason}</p>{/if}
										{#if r.approver}
											<p data-approver>{statuses[r.status]} by {r.approver}{#if r.decided_at}<span class="muted tabular">{' · '}{formatDate(r.decided_at)}</span>{/if}{' '}<span class="muted">({r.decided_by_role.replaceAll('-', ' ')})</span></p>
										{/if}
										{#if r.previous_decision}
											<p class="muted" data-previous-decision>Previously {r.previous_decision.status} by {r.previous_decision.approver} (system engineer){#if r.previous_decision.decided_at}<span class="tabular"> · {formatDate(r.previous_decision.decided_at)}</span>{/if}</p>
										{/if}
										{#if !r.can_approve && r.decision_reason}<p class="muted">{r.decision_reason}</p>{/if}
										{#if r.can_approve || r.can_delete}
											<div class="row-actions">
												{#each decisions(r) as verb (verb)}
													{@const label = r.status === 'pending' ? actionLabels[verb] : `Override and ${verb}`}
													<button type="button" class:danger={verb === 'reject'} class:small={verb === 'reject'} aria-disabled={!!action || bulkBusy} data-request-action={verb} aria-label={`${action === verb ? actionProgress[verb] : label} request #${r.id}`} onclick={(e) => { if (!bulkBusy) void decide(r, verb, e.currentTarget); }}>
														{action === verb ? actionProgress[verb] : label}
													</button>
												{/each}
												{#if r.can_delete}
													<button type="button" class="danger small" aria-disabled={!!action || bulkBusy} data-request-action="remove" aria-label={`${action === remove ? actionProgress[remove] : actionLabels[remove]} request #${r.id}`} onclick={(e) => { if (!bulkBusy) void withdraw(r, e.currentTarget); }}>
														{action === remove ? actionProgress[remove] : actionLabels[remove]}
													</button>
												{/if}
											</div>
										{/if}
										{#if rowErrors[r.id]}<p class="row-error" role="alert">{rowErrors[r.id]}</p>{/if}
									</div>
									{#if r.type === 'rack-position' && r.rack_id && racks.find((candidate) => candidate.id === r.rack_id)}
										{#if expanded[r.id]}
											<div class="preview" id="rack-for-{r.id}">
												{#if rackErrors[r.rack_id]}<p role="alert">{rackErrors[r.rack_id]}</p>
												{:else if rackItems[r.rack_id]}
													<RackFaces rack={racks.find((candidate) => candidate.id === r.rack_id)!} contents={rackItems[r.rack_id]} {projects} preview requestPreview offProposed={offRackRequests(r.rack_id, r)}
														proposed={[...pendingSlots(requests.filter((other) => other.id !== r.id), r.rack_id), ...pendingSlots([{ ...r, status: 'pending' }], r.rack_id).map((p) => ({ ...p, label: `Picked · ${p.label}` }))]} />
												{:else}<p role="status">Loading rack…</p>{/if}
											</div>
										{/if}
									{/if}
								</div>
							{/each}
						</li>
					{/each}
				</ul>
				{#if results.pages > 1}
					<nav class="pagination" aria-label="Request pages">
						<button type="button" class="small" aria-disabled={results.page === 1} onclick={() => { if (results.page > 1) pageNumber = results.page - 1; selected = []; }}>Previous</button>
						<span class="tabular muted" role="status">Page {results.page} of {results.pages}</span>
						<button type="button" class="small" aria-disabled={results.page === results.pages} onclick={() => { if (results.page < results.pages) pageNumber = results.page + 1; selected = []; }}>Next</button>
					</nav>
				{/if}
			{:else}
				<div class="queue-empty">
					<p class="muted" role="status">{emptyMessage()}</p>
					{#if status || project}<button type="button" class="small" onclick={clearFilters}>Clear filters</button>{/if}
				</div>
			{/if}
		{:else if loadFailed}
			<p class="muted">Requests couldn’t be loaded.</p>
		{:else}
			<p class="muted" role="status">Loading requests…</p>
		{/if}
	</section>

	<dialog class="filing-dialog" bind:this={dialog} aria-labelledby="reserve-title" oncancel={(event) => { event.preventDefault(); void cancelFiling(); }} onclose={() => { rackLoad++; restoreFocus(filingOpener, document.getElementById('requests-title')); filingOpener = undefined; }}>
		<form onsubmit={file} aria-label="File request">
			<div class="filing-body">
				<h2 id="reserve-title">File request</h2>
				<Load task={rackList} label="Racks" />
				<Load task={spaceList} label="Rack spaces" />
				<Load task={vmList} label="VM hosts" />
				{#if type === 'item-reservation'}
					<p data-target>Reserve the existing {target?.kind} <strong>{target?.item.name}</strong>.</p>
				{:else}
					<fieldset class="types" aria-label="Type">
						{#each TYPES as t (t)}
							{@const reason = typeReasons[t]}
							<label>
								<input type="radio" name="type" value={t} bind:group={type} disabled={!!reason} aria-describedby={reason ? `no-${t}` : undefined} />
								<Icon name={typeIcons[t]} size={28} />{typeLabels[t]}
								{#if reason}<small id="no-{t}">{reason}</small>{/if}
							</label>
						{/each}
					</fieldset>
					{#if !hosts.length}<p class="hint"><a href="/device-list/?tag=internal">View internal devices</a>.</p>{/if}
				{/if}
				{#snippet projectField()}
					<label>
						Project
						<select required bind:value={filing.projectId}>
							<option value="" disabled>Choose a project</option>
							{#each filingProjects as p (p.id)}<option value={p.id}>{p.project_name}</option>{/each}
						</select>
					</label>
				{/snippet}
				{#snippet named(label: string)}
					<div class="fields"><label>{label} <input required bind:value={filing.name} /></label></div>
				{/snippet}
				{#snippet dates()}
					<div class="fields">
						<label>Reserve from <input type="date" min={today} max={filing.to || undefined} bind:value={filing.from} /></label>
						<label>Release on <input type="date" min={filing.from || undefined} required={filing.from !== '' || type === 'item-reservation'} bind:value={filing.to} /></label>
					</div>
				{/snippet}
				{#if type === 'rack-space'}
					{@render named('Rack name')}
					<div class="fields">
						<label>
							Rack-space
							<select required bind:value={rackSpaceId}>
								<option value="" disabled>Choose an empty rack space</option>
								{#each freeRackSpaces as s (s.id)}<option value={s.id}>{s.name}</option>{/each}
							</select>
						</label>
						{@render projectField()}
					</div>
					<div class="fields">
						<label>Rack height (U) <input type="number" required min="6" max="48" bind:value={height} /></label>
						<label>Shape <select bind:value={shape}><option>2-posts</option><option>4-posts</option></select></label>
					</div>
					{@render dates()}
				{:else if type === 'rack-position'}
					<div class="fields">
						<label>
							Rack
							<select required bind:value={() => rackId, pickRack}>
								<option value="" disabled>Choose a rack</option>
								{#if projectRacks.length}
									<optgroup label="Your projects">
										{#each projectRacks as r (r.id)}<option value={r.id}>{r.name}</option>{/each}
									</optgroup>
								{/if}
								{#if internalRacks.length}
									<optgroup label="Internal racks">
										{#each internalRacks as r (r.id)}<option value={r.id}>{r.name}</option>{/each}
									</optgroup>
								{/if}
							</select>
						</label>
					</div>
					{#if waitingForRack}
						{#if !filingError}<p role="status">Loading rack…</p>{/if}
					{:else if rack}
						<div class="preview" data-rack-preview>
							<p class="hint">Numbered outlines show pending requests. Faded labels show items on the opposite rail. Pick an empty U or choose an available range below.</p>
							{#if occupied}<p class="row-error">Occupied slot. Pick an empty position.</p>{/if}
							{#if filingClashes.length}<p class="clash">{pendingWarning(filingClashes.map((r) => `#${r.id}`))}</p>{/if}
							{#if proposed || pickedOffRack}<button type="button" onclick={scrollToSlot}>Show picked slot</button>{/if}
							<RackFaces {rack} {contents} {projects} preview requestPreview offProposed={[...offRackRequests(rack.id), ...(pickedOffRack ? ['Picked · 0U on the frame'] : [])]} proposed={[...pendingSlots(requests, rack.id), ...(proposed ? [proposed] : [])]} ongap={pickSlot} {openRuns} onrun={pickSlot} />
						</div>
					{/if}
					<div class="fields">
						<label>Position <input class="mono tabular" type="number" required min="1" max={rack ? rack.height - m.size + 1 : undefined} step="0.5" disabled={kind === 'power-supply' && m.mountMode === '0u'} bind:value={m.uPosition} /></label>
						<label>Object name <input required bind:value={filing.name} /></label>
						{@render projectField()}
					</div>
					{@render dates()}
					<details class="mount-details">
						<summary>Mounting details · {kind} · {m.size}U</summary>
						<div class="fields">
							<label>
								Kind
								<select bind:value={kind}>
									<option value="server">Server</option>
									<option value="equipment">Equipment</option>
									<option value="power-supply">Power supply</option>
								</select>
							</label>
						</div>
						<div class="fields">
							<label>Height (U) <input type="number" required min="1" max={kind === 'server' ? 5 : undefined} step="1" bind:value={m.size} /></label>
							{#if kind === 'power-supply'}<label>Mount <select bind:value={m.mountMode}><option value="rack-u">rear rail, at a U position</option><option value="0u">0U, on the frame</option></select></label>{/if}
						</div>
						<div class="fields">
							<label>
								Depth
								<select disabled={kind === 'power-supply'} bind:value={m.depth}>
									<option value="half">half (front or rear)</option>
									<option value="full" disabled={twoPosts}>full (front and rear)</option>
								</select>
							</label>
							<label>Rail <select disabled={kind === 'power-supply' || m.depth === 'full'} bind:value={m.rail}><option>front</option><option disabled={twoPosts}>rear</option></select></label>
							{#if kind === 'power-supply'}
								<label>Outlets <input type="number" required min="1" bind:value={m.outlets} /></label>
								<label>Socket type <select bind:value={m.socketType}>{#each SOCKET_TYPES as t (t)}<option>{t}</option>{/each}</select></label>
							{/if}
						</div>
					</details>
				{:else if type === 'vm'}
					{@render named('VM name')}
					<div class="fields">
						<label>
							Server
							<select required bind:value={serverId}>
								<option value="" disabled>Choose an internal server</option>
								{#each hosts as h (h.id)}<option value={h.id}>{h.name}</option>{/each}
							</select>
						</label>
						{@render projectField()}
					</div>
					{#if !hosts.length}<p class="hint">No internal servers are available for VM hosting.</p>{/if}
					{@render dates()}
					<p class="hint">The project's workload runs as VMs on that server: nothing is placed. Approving it marks the server as hosting the project's VMs; the window is the time that hosting is meant for, alerted on as it nears its end like any reservation.</p>
				{:else if type === 'item-reservation' && filing.projectId !== ''}
					<p>Project <span class="swatch" style="background: {projectColor(filing.projectId, projects)}"></span> {projectName(filing.projectId)}</p>
					{@render dates()}
					<p class="hint">Nothing is created or moved: approving it sets this window on the object itself.</p>
				{/if}
				{#if filingError}<p class="row-error" role="alert">{filingError}</p>{/if}
			</div>
			<p class="row actions">
				<button aria-disabled={!type || filingBusy || waitingForRack || !!occupied}>{filingBusy ? 'Filing…' : 'File request'}</button>
				<button type="button" aria-disabled={filingBusy} onclick={cancelFiling}>Cancel</button>
			</p>
		</form>
	</dialog>

	<Callout bind:text={error} />
</main>

<style>
	.row-actions { gap: max(8px, var(--space-2)); }
	[data-approver] { overflow-wrap: anywhere; }
	.queue {
		container-type: inline-size;
	}
	.list-filters {
		display: flex;
		flex-wrap: wrap;
		gap: var(--space-2) var(--space-4);
		margin-block-end: var(--space-4);
	}
	.list-filters label {
		min-width: 0;
		max-width: 100%;
	}
	.list-filters select {
		max-width: 16rem;
		width: 100%;
	}
	.requests {
		margin: 0;
		padding: 0;
		list-style: none;
		border-block: 1px solid var(--border);
	}
	.request-record {
		display: grid;
		grid-template-columns: minmax(0, 1fr) minmax(12rem, 0.9fr) minmax(0, 1.2fr);
		gap: var(--space-3) var(--space-4);
		padding-block: var(--space-4);
		overflow-wrap: anywhere;
	}
	.pair {
		padding: var(--space-3);
		border: 1px solid var(--warning-line);
		border-radius: var(--radius);
		background: var(--warning-soft);
	}
	.requests > li + li, .request-record + .request-record {
		border-top: 1px solid var(--border);
	}
	.request-title {
		margin: 0;
		font-size: 0.95rem;
		text-wrap: initial;
	}
	.request-title > span {
		margin-inline-end: var(--space-1);
	}
	.request-record p {
		margin: 0;
	}
	.request-record p + p,
	.request-title + p,
	.row-actions {
		margin-block-start: var(--space-1);
	}
	[data-item] {
		display: flex;
		flex-wrap: wrap;
		gap: 0 var(--space-2);
	}
	.window {
		white-space: nowrap;
	}
	.row-actions,
	.pagination,
	.queue-empty {
		display: flex;
		align-items: center;
		flex-wrap: wrap;
		gap: var(--space-2);
	}
	.pagination {
		justify-content: flex-end;
		margin-top: var(--space-4);
	}
	.queue-empty p {
		margin: 0;
	}
	.clash {
		color: var(--warning);
		font-weight: 600;
		font-size: 0.85em;
	}
	.row-error {
		color: var(--danger-text);
	}
	.request-record .row-error {
		margin-block-start: var(--space-2);
	}
	@container (max-width: 40rem) {
		.request-record {
			grid-template-columns: minmax(0, 1fr);
		}
		.request-project {
			display: flex;
			flex-wrap: wrap;
			gap: var(--space-1) var(--space-3);
		}
		.request-project p + p {
			margin: 0;
		}
		.window {
			white-space: normal;
		}
	}
	.rack-toggle { margin-block-start: var(--space-2); }
	.bulk { margin-block-end: var(--space-3); }
	.filing-dialog { padding: 0; overflow: hidden; }
	.filing-dialog form {
		display: grid;
		grid-template-rows: minmax(0, 1fr) auto;
		max-height: calc(100dvh - var(--space-6));
	}
	.filing-body { overflow-y: auto; padding: var(--space-5); }
	.filing-body > :where(.fields, fieldset, .preview) { margin-block-end: var(--space-3); }
	form > .actions {
		margin: 0;
		padding: var(--space-2) var(--space-5);
		border-top: 1px solid var(--border);
		background: var(--surface);
	}

	.preview {
		flex-basis: 100%;
		grid-column: 1 / -1;
	}
	/* The modal's fields, one row each as the type lays them out, the row's fields evenly wide. */
	.fields {
		flex-basis: 100%;
		display: grid;
		grid-auto-flow: column;
		grid-auto-columns: 1fr;
		gap: var(--space-3) var(--space-4);
	}
	.fields :where(input, select) {
		width: 100%;
		min-width: 0;
	}
	@media (max-width: 30rem) {
		.fields {
			grid-auto-flow: row;
		}
	}
	/* The type picker: one segmented control, three zones of icon and label, a radio each. */
	.types {
		display: grid;
		grid-template-columns: repeat(3, 1fr);
		gap: 0;
		padding: 0;
		overflow: hidden;
	}
	.types label {
		flex-direction: column;
		justify-content: center;
		gap: var(--space-2);
		padding: var(--space-3) var(--space-2);
		text-align: center;
		text-wrap: balance;
		color: var(--muted);
		font-weight: 550;
		font-size: 0.85em;
		cursor: pointer;
	}
	.types small { font-size: max(11px, 0.875em); color: var(--text); }
	.mount-details .fields { margin-block-start: var(--space-3); }
	.types label + label {
		border-left: 1px solid var(--border);
	}
	.types label:has(:disabled) {
		background: var(--surface-2);
		cursor: default;
	}
	.types label:not(:has(:disabled)):hover {
		color: var(--text);
		background: var(--surface-2);
	}
	.types label:has(:checked) {
		color: var(--accent-text);
		background: var(--accent-soft);
	}
	.types label:has(:focus-visible) {
		box-shadow: inset var(--ring);
		outline: 2px solid transparent; /* shown in forced colors, which drop the ring */
		outline-offset: -2px;
	}
	.types input {
		position: absolute;
		opacity: 0;
		pointer-events: none;
	}
</style>
