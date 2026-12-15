// The app's icons (SPEC §13), one inline SVG path each on a 24×24 grid, drawn as a 2px
// stroke in the text color (Icon.svelte): what a collapsed sidebar still shows of each
// link, the whole face of a one-word action button (Delete, Remove, Save, Add), and the
// building ribbon's tools and zoom, beside their names.
export const ICONS = {
	home: 'M3 11l9-8 9 8M5 9v12h14V9',
	building: 'M4 21V3h11v18M15 9h5v12M2 21h20M8 7h3M8 11h3M8 15h3',
	rack: 'M5 2h14v20H5zM8 6h8M8 10h8M8 14h8M8 18h8',
	server: 'M3 5h18v6H3zM3 13h18v6H3zM7 8h.01M7 16h.01',
	desktop: 'M3 4h18v12H3zM8 21h8M12 16v5',
	vm: 'M2 3h20v13H2zM6 7h12v5H6zM10 16v4M14 16v4M6 20h12', // a virtual machine: a monitor framing a machine within, on a boxed neck and a base
	project: 'M3 6h7l2 2h9v12H3z',
	map: 'M9 4L3 6v14l6-2 6 2 6-2V4l-6 2-6-2zM9 4v14M15 6v14',
	columns: 'M4 3h6v18H4zM14 3h6v18h-6z',
	list: 'M8 6h13M8 12h13M8 18h13M3 6h.01M3 12h.01M3 18h.01',
	inbox: 'M3 13l3-8h12l3 8v6H3zM3 13h5l1 3h6l1-3h5',
	calendar: 'M3 5h18v16H3zM3 10h18M8 3v4M16 3v4',
	report: 'M6 2h9l5 5v15H6zM14 2v6h6M9 13h8M9 17h8',
	settings: 'M12 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6zM12 2v3M12 19v3M2 12h3M19 12h3M4.9 4.9l2.1 2.1M17 17l2.1 2.1M4.9 19.1L7 17M17 7l2.1-2.1',
	info: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM12 11v6M12 7h.01',
	logout: 'M15 4h5v16h-5M10 8l-4 4 4 4M6 12h11',
	trash: 'M4 7h16M9 7V4h6v3M6 7l1 14h10l1-14M10 11v6M14 11v6',
	save: 'M5 3h11l4 4v14H5zM8 3v6h7V3M8 21v-7h8v7',
	plus: 'M12 5v14M5 12h14',
	template: 'M8 8h12v12H8zM16 8V4H4v12h4',
	hand: 'M18 11V6a2 2 0 0 0-4 0M14 10V4a2 2 0 0 0-4 0v2M10 10.5V6a2 2 0 0 0-4 0v8M18 8a2 2 0 1 1 4 0v6a8 8 0 0 1-8 8h-2l-6-2.34l-3.6-3.6a2 2 0 0 1 2.83-2.82L7 15',
	tag: 'M3 3h8l10 10-8 8L3 11zM7 7h.01',
	back: 'M19 12H5M12 19l-7-7 7-7',
	minus: 'M5 12h14',
	chevron: 'M15 5l-7 7 7 7',
	close: 'M6 6l12 12M18 6L6 18',
	walls: 'M3 20V8l8-5 10 6v11', // an open run of walls
	move: 'M12 2v20M2 12h20M9 5l3-3 3 3M9 19l3 3 3-3M5 9l-3 3 3 3M19 9l3 3-3 3',
	room: 'M3 3h18v18H3zM3 12h6M15 12h6', // a room with a doorway
	table: 'M3 9h18v3H3zM5 12v8M19 12v8',
	box: 'M3 7l9-4 9 4v10l-9 4-9-4zM3 7l9 4 9-4M12 11v10', // a stock-area
	plug: 'M9 2v6M15 2v6M6 8h12v4a6 6 0 0 1-12 0zM12 18v4',
	upload: 'M12 15V3M7 8l5-5 5 5M3 15v6h18v-6', // an arrow out of a tray (Lucide's shape, square-cornered)
	download: 'M12 3v12M7 10l5 5 5-5M3 15v6h18v-6', // an arrow into a tray
	cord: 'M14 2v4M18 2v4M12 6h8v3a4 4 0 0 1-8 0zM16 13v1a4 4 0 0 1-4 4H7a3 3 0 0 0-3 3v1', // a plug on its cord: plug this item into something
	relocate: 'M14 5l-2-2m0 0l-2 2m2-2v18m0 0l2-2m-2 2l-2-2m9-5l2-2m0 0l-2-2m2 2H3m0 0l2 2m-2-2l2-2', // iconamoon's move: a rack's or object's own Move (the ribbon's edit tool keeps `move`)
	menu: 'M4 6h16M4 12h16M4 18h16', // three bars: the phone's top bar opens the sidebar drawer
	link: 'M10 14a4 4 0 0 0 6 0l3-3a4 4 0 0 0-6-6l-1 1M14 10a4 4 0 0 0-6 0l-3 3a4 4 0 0 0 6 6l1-1' // two chain links: copy a permalink
};
export type IconName = keyof typeof ICONS;
