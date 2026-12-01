// The sidebar's icons (DESIGN §13), one inline SVG path each on a 24×24 grid, drawn as a
// 2px stroke in the text color: what a collapsed sidebar still shows of each link.
export const ICONS = {
	home: 'M3 11l9-8 9 8M5 9v12h14V9',
	building: 'M4 21V3h11v18M15 9h5v12M2 21h20M8 7h3M8 11h3M8 15h3',
	rack: 'M5 2h14v20H5zM8 6h8M8 10h8M8 14h8M8 18h8',
	server: 'M3 5h18v6H3zM3 13h18v6H3zM7 8h.01M7 16h.01',
	desktop: 'M3 4h18v12H3zM8 21h8M12 16v5',
	project: 'M3 6h7l2 2h9v12H3z',
	map: 'M9 4L3 6v14l6-2 6 2 6-2V4l-6 2-6-2zM9 4v14M15 6v14',
	columns: 'M4 3h6v18H4zM14 3h6v18h-6z',
	list: 'M8 6h13M8 12h13M8 18h13M3 6h.01M3 12h.01M3 18h.01',
	inbox: 'M3 13l3-8h12l3 8v6H3zM3 13h5l1 3h6l1-3h5',
	calendar: 'M3 5h18v16H3zM3 10h18M8 3v4M16 3v4',
	report: 'M6 2h9l5 5v15H6zM14 2v6h6M9 13h8M9 17h8',
	settings: 'M12 9a3 3 0 1 0 0 6 3 3 0 0 0 0-6zM12 2v3M12 19v3M2 12h3M19 12h3M4.9 4.9l2.1 2.1M17 17l2.1 2.1M4.9 19.1L7 17M17 7l2.1-2.1',
	info: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM12 11v6M12 7h.01',
	logout: 'M15 4h5v16h-5M10 8l-4 4 4 4M6 12h11'
};
export type IconName = keyof typeof ICONS;
