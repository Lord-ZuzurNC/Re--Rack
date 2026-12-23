// The sidebar (SPEC §13), four groups: Spaces (the buildings that exist and their templates),
// Objects (by kind, and their tags), Views, Planning (projects, requests, calendar, reports),
// then, pinned to its foot, Account: Settings, the theme picker, About and who is signed in
// with Log out, so every page is reachable from it. Buildings are data, so the
// groups are built from the list the layout loads.
import type { ReadonlyURL } from '$app/state';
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
			{ href: `/device-list/?kind=${OBJECT_KINDS.notRackable}`, label: 'Not-Rackable', icon: 'desktop' },
			{ href: '/tags/', label: 'Tags', icon: 'tag' }
		]
	},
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
			{ href: '/projects/', label: 'Projects', icon: 'project' },
			{ href: '/requests/', label: 'Requests', icon: 'inbox' },
			{ href: '/calendar/', label: 'Calendar', icon: 'calendar' },
			{ href: '/reports/', label: 'Reports', icon: 'report' }
		]
	}
];

/** The sidebar's word for device-list's URL `kind` (Racks, Rackable, Not-Rackable), '' for any other: that list's title. */
export const kindTitle = (kind: string): string => STATIC[0].items.find((i) => i.href.endsWith(`?kind=${kind}`))?.label ?? '';

/** The group at the sidebar's foot: its link, above the theme picker, About and who is signed in. */
export const BOTTOM: NavGroup[] = [{ title: 'Account', items: [{ href: '/settings/', label: 'Settings', icon: 'settings' }] }];

/** The sidebar: up to five building links into its editor, the home page (where one is added) first, their templates last. */
export const navGroups = (buildings: { id: number; name: string }[]): NavGroup[] => [
	{
		title: 'Spaces',
		items: [
			{ href: '/', label: 'Home', icon: 'home' },
			...buildings.slice(0, 5).map((b): NavItem => ({ href: `/building/?id=${b.id}`, label: b.name, icon: 'building' })),
			...(buildings.length > 5 ? [{ href: '/#buildings', label: 'All buildings…', icon: 'list' as const }] : []),
			{ href: '/templates/', label: 'Building templates', icon: 'template' }
		]
	},
	...STATIC
];

// Pages reached from another one rather than from the sidebar: a building with no link of
// its own (not loaded yet) belongs to the home page, a rack's page to the Racks list, any
// other object's page to the list of its kind (Rackable or Not-Rackable).
const list = (kinds: string) => `/device-list/?kind=${kinds}`;
const PARENT: Record<string, (url: ReadonlyURL) => string> = {
	'/building/': () => '/',
	'/rack/': () => list(OBJECT_KINDS.rack),
	'/object/': (url) => list(url.searchParams.get('kind') === OBJECT_KINDS.notRackable ? OBJECT_KINDS.notRackable : OBJECT_KINDS.rackable)
};

const pathOf = (url: ReadonlyURL) => (url.pathname.endsWith('/') ? url.pathname : `${url.pathname}/`);

/** The page `url` was drilled into from (its Back link, Back.svelte), '' for a page with none. */
export const parentOf = (url: ReadonlyURL): string => PARENT[pathOf(url)]?.(url) ?? '';

/**
 * The sidebar link `url` belongs to, '' for none (the login page): the one on its path whose
 * query parameters `url` all carries, the most specific first (Racks over Device list).
 */
export function current(url: ReadonlyURL, groups: NavGroup[]): string {
	const path = pathOf(url);
	const hrefs = groups.flatMap((g) => g.items.map((i) => i.href));
	const score = (href: string) => {
		const h = new URL(href, url.href);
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
export const returnTo = (from: ReadonlyURL | undefined, url: ReadonlyURL): string =>
	from && pathOf(from) !== pathOf(url) ? from.pathname + from.search : parentOf(url);
