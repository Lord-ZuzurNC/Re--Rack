// The sidebar (SPEC §13): the buildings that exist, the objects by kind, projects and tags,
// templates, Views, Planning, then, pinned to its foot, Report, Settings, the theme picker, About
// and the account with Log out, so every page is reachable from it. Buildings are data, so the
// groups are built from the list the layout loads.
import type { IconName } from './icons';

export interface NavItem {
	href: string;
	label: string;
	icon: IconName;
}
export interface NavGroup {
	title: string;
	items: NavItem[];
}

/** device-list's kind lists behind the Objects links (SPEC §3, §10). */
export const OBJECT_KINDS = {
	rack: 'rack',
	rackable: 'server,equipment,power-supply', // anything mounted in a rack, 0U power-supplies too
	notRackable: 'non-rack-equipment'
};

const STATIC: NavGroup[] = [
	{
		title: 'Objects',
		items: [
			{ href: `/device-list/?kind=${OBJECT_KINDS.rack}`, label: 'Racks', icon: 'rack' },
			{ href: `/device-list/?kind=${OBJECT_KINDS.rackable}`, label: 'Rackable', icon: 'server' },
			{ href: `/device-list/?kind=${OBJECT_KINDS.notRackable}`, label: 'Not-Rackable', icon: 'desktop' }
		]
	},
	{
		title: 'Projects',
		items: [
			{ href: '/projects/', label: 'Projects', icon: 'project' },
			{ href: '/tags/', label: 'Tags', icon: 'tag' }
		]
	},
	// One kind of template for now; more kinds (a rack's, a room's...) may come later.
	{ title: 'Templates', items: [{ href: '/templates/', label: 'Building', icon: 'template' }] },
	{
		title: 'Views',
		items: [
			{ href: '/global-visual/', label: 'Floor plan', icon: 'map' },
			{ href: '/rack-view/', label: 'Rack view', icon: 'columns' },
			{ href: '/device-list/', label: 'Device list', icon: 'list' }
		]
	},
	{
		title: 'Planning',
		items: [
			{ href: '/requests/', label: 'Requests', icon: 'inbox' },
			{ href: '/calendar/', label: 'Calendar', icon: 'calendar' }
		]
	}
];

/** The sidebar's word for device-list's URL `kind` (Racks, Rackable, Not-Rackable), '' for any other: that list's title. */
export const kindTitle = (kind: string): string => STATIC[0].items.find((i) => i.href.endsWith(`?kind=${kind}`))?.label ?? '';

/** The groups at the sidebar's foot, above the theme picker, About and the account. */
export const BOTTOM: NavGroup[] = [
	{ title: 'Report', items: [{ href: '/reports/', label: 'Reports', icon: 'report' }] },
	{ title: 'Settings', items: [{ href: '/settings/', label: 'Account and alerts', icon: 'settings' }] }
];

/** The sidebar: one link per building into its editor, the home page (where one is added) first. */
export const navGroups = (buildings: { id: number; name: string }[]): NavGroup[] => [
	{
		title: 'Buildings',
		items: [
			{ href: '/', label: 'All buildings', icon: 'home' },
			...buildings.map((b): NavItem => ({ href: `/building/?id=${b.id}`, label: b.name, icon: 'building' }))
		]
	},
	...STATIC
];

// Pages reached from another one rather than from the sidebar: a building with no link of
// its own (not loaded yet) belongs to the home page, a rack's page to the Racks list, any
// other object's page to the list of its kind (Rackable or Not-Rackable).
const list = (kinds: string) => `/device-list/?kind=${kinds}`;
const PARENT: Record<string, (url: URL) => string> = {
	'/building/': () => '/',
	'/rack/': () => list(OBJECT_KINDS.rack),
	'/object/': (url) => list(url.searchParams.get('kind') === OBJECT_KINDS.notRackable ? OBJECT_KINDS.notRackable : OBJECT_KINDS.rackable)
};

const pathOf = (url: URL) => (url.pathname.endsWith('/') ? url.pathname : `${url.pathname}/`);

/** The page `url` was drilled into from (its Back link, Back.svelte), '' for a page with none. */
export const parentOf = (url: URL): string => PARENT[pathOf(url)]?.(url) ?? '';

/**
 * The sidebar link `url` belongs to, '' for none (the login page): the one on its path whose
 * query parameters `url` all carries, the most specific first (Racks over Device list).
 */
export function current(url: URL, groups: NavGroup[]): string {
	const path = pathOf(url);
	const hrefs = groups.flatMap((g) => g.items.map((i) => i.href));
	const score = (href: string) => {
		const h = new URL(href, url);
		if (h.pathname !== path) return -1;
		const params = [...h.searchParams];
		return params.every(([k, v]) => url.searchParams.get(k) === v) ? params.length : -1;
	};
	let best = '';
	for (const href of hrefs) if (score(href) > (best ? score(best) : -1)) best = href;
	const parent = parentOf(url);
	return best || (hrefs.find((h) => h === parent) ?? '');
}

/**
 * Where a page goes once its own object is deleted: the page it was opened from (`from`,
 * the first navigation into it), else its parent. A `from` on the same path is a step
 * within the page itself (a building's floor tabs), not where the user came from.
 */
export const returnTo = (from: URL | undefined, url: URL): string =>
	from && pathOf(from) !== pathOf(url) ? from.pathname + from.search : parentOf(url);
