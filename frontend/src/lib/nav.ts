// The sidebar (DESIGN §13): Views, Report, Settings, About, plus the pages they do not
// cover, so every page is reachable from it.
export interface NavGroup {
	title: string;
	items: { href: string; label: string }[];
}

export const NAV: NavGroup[] = [
	{ title: 'Inventory', items: [{ href: '/', label: 'Buildings, racks, projects' }] },
	{
		title: 'Views',
		items: [
			{ href: '/global-visual/', label: 'Global visual' },
			{ href: '/rack-view/', label: 'Rack view' },
			{ href: '/device-list/', label: 'Device list' }
		]
	},
	{
		title: 'Planning',
		items: [
			{ href: '/requests/', label: 'Reservation requests' },
			{ href: '/calendar/', label: 'Calendar' }
		]
	},
	{ title: 'Report', items: [{ href: '/reports/', label: 'Reports' }] },
	{ title: 'Settings', items: [{ href: '/settings/', label: 'Account and alerts' }] },
	{ title: 'About', items: [{ href: '/about/', label: 'About Re::Rack' }] }
];

// Pages reached from another one rather than from the sidebar: a building's plan and a
// rack's page open from the inventory.
const PARENT: Record<string, string> = { '/building/': '/', '/rack/': '/' };

/** The sidebar link `pathname` belongs to, '' for none (the login page). */
export const current = (pathname: string): string => {
	const path = pathname.endsWith('/') ? pathname : `${pathname}/`;
	const href = PARENT[path] ?? path;
	return NAV.some((g) => g.items.some((i) => i.href === href)) ? href : '';
};
