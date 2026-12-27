// Append new releases to the TOP of this array when tagging — see docs/SPEC.md
// One entry per git tag, newest first: the tag without its "v", its date, a one-sentence
// summary, and (from 0.9.0b) what changed for users in plain words, by kind. The
// developer detail is in the GitHub release of each tag, linked from About.
export type Changes = { new?: string[]; changed?: string[]; fixed?: string[]; removed?: string[] };
export type Release = { version: string; date: string; summary: string; changes?: Changes };

export const CHANGELOG: Release[] = [
	{
		version: '0.10.0',
		date: '2026-12-27',
		summary: 'Enterprise Integration: an audit trail, supervision, scoped integrations, capacity planning, field checks and rack power readings. Supervision and integrations stay off until configured.',
		changes: {
			new: [
				'Admins can read an audit trail of changes to inventory, projects, milestones, accounts, roles and request decisions.',
				'Alert mails wait in a queue and are retried when the mail server is down, instead of being lost.',
				'Servers can be watched with Prometheus metrics, send their logs to syslog over TLS and announce alerts as SNMPv3 Informs.',
				'Each project can give its ITSM or monitoring tools their own access to read its requests and alerts, link a request to a ticket and push rack power readings.',
				'Alerts can be sent to one signed HTTPS webhook.',
				'The views can search for racks with enough free U over a period and enough power headroom.',
				'A pending request shows what a 7-day delay would break and where else it would fit.',
				'A rack page prints a QR label, compares the asset IDs you read on site with its tagged items and saves a text report for support.',
				'A rack page shows the latest measured power next to the planned load, and says when it is stale.'
			],
			changed: [
				'A failed report run says only what kind of error it was, never mail server or database messages. Older failure messages are replaced when the server starts.',
				'The server refuses to start on an invalid port, a public address holding a password or a wrong report schedule, before touching the database.'
			],
			fixed: [
				'An invitation whose account could not be created or mailed stays as it was instead of being lost.',
				'Dates before year 1 or with an impossible time zone are refused.',
				'A rack shows only power readings pushed by its current project.'
			]
		}
	},
	{
		version: '0.9.28b',
		date: '2026-12-18',
		summary: 'Edits from an old tab no longer undo newer changes, expired reservations can be renewed, and large sites load and report much faster.',
		changes: {
			changed: [
				'Rack and item pages load only what they show, and the power socket list loads when you open it.',
				'Reports, exports and lists stay fast on sites with tens of thousands of items.',
				'The notification bell shows your 200 most recent notifications.'
			],
			fixed: [
				'Saving from a tab left open no longer undoes a move or a reservation made elsewhere in the meantime.',
				'An item whose reservation has ended can be reserved again.',
				'A project no longer stays linked to a rack after its last item leaves it.',
				'Stopped VM hosting no longer raises alerts or shows on the calendar.',
				'Changing one notification setting no longer unmutes the other.'
			]
		}
	},
	{
		version: '0.9.27b',
		date: '2026-12-16',
		summary: 'Safer logins, reports that no longer repeat or lose alerts, stricter checks on racks, tags and closed projects, and a design pass on every flavour.',
		changes: {
			new: [
				'Opening a login link while signed in as someone else asks whether to switch accounts, and lets you stay signed in.',
				'Re::Rack describes itself to AI tools at /llms.txt.'
			],
			changed: [
				'Your two most recent login links both work; links are limited per address and per network.',
				'A project cannot use the tag internal, and admin tag changes that would touch a closed project are refused.',
				'An account with history keeps its email address.',
				'A power cable cannot be edited: unplug it and plug in a new one.'
			],
			fixed: [
				'Deactivated accounts no longer receive report or alert mails.',
				'Reports since the previous one no longer repeat alerts, and a failed run no longer drops them.',
				'Two people saving at the same moment can no longer place two racks in one space or overlap U.',
				'Dates near midnight show the same day everywhere.',
				'Rack, calendar, login and settings layouts fixed in all four flavours, with better contrast in Frappé.'
			]
		}
	},
	{
		version: '0.9.26b',
		date: '2026-12-15',
		summary: 'Focus returns to Edit after editing an item, and logging out always says so.',
		changes: {
			fixed: [
				'On an item page, Cancel or Save on Details or Power puts focus back on its Edit button.',
				'After you open your login link in another tab, logging out of the first tab shows the email step and says you are logged out, instead of asking for a token again.'
			]
		}
	},
	{
		version: '0.9.25b',
		date: '2026-12-15',
		summary: 'Every screen reworked after the third critique: safer moves and deletes with Undo, rack faces and plans that show claims clearly, conflicting requests decided as one choice, and phones handled throughout.',
		changes: {
			new: [
				'Before moving or deleting a rack or an object, one block lists what it touches: reservations, requests, milestones and power. Deleting something others depend on asks you to confirm you checked with them first.',
				'If those checks could not load, the warning says so and offers Retry.',
				'The device list can tag or reserve several selected items at once, and shows which ones it will skip and why.',
				'Rack view and the rack page share one key with paper samples for claims, reservations and milestones.',
				'Phones get stacked device-list rows, a face switch on racks and a sticky action bar.',
				'Phones get compact rack rows that open the same sheet as a tap on the plan.',
				'Rack-spaces show their rack name or Free, with the full name on hover.',
				'Undo and redo say what they undid, and How to lists the keyboard shortcuts.',
				'Two requests for the same space show as one card: approving one rejects the other in the same step.',
				'Phones get a calendar agenda of the days with events, and any day can start a milestone.',
				'Deleting a notification, plugging or unplugging a cable and closing a project can be undone.',
				'Projects keep their search, sort and Show closed in the address, and sort by upcoming milestones.',
				'Tags: Remove from N items drops a free tag everywhere after a preview; renames check names as you type.',
				'Templates: Save from a building, per-floor previews, and Undo after Delete.'
			],
			changed: [
				'The sidebar lists your first five buildings, then All buildings…; Settings, About and Log out stay visible at the bottom.',
				'Each part of a page loads on its own: a failure shows under its heading with Retry, and the rest of the page still works.',
				'Undo stays on screen for 15 seconds and waits while you point at it or focus it.',
				'Rack faces use 11px names with the full name on hover or focus, and an item list for crowded racks.',
				'Free space now separates physically free U, U asked for by pending requests and the largest unclaimed run.',
				'Exports keep the Name column and headers even when empty, and sort blanks last.',
				'The floor plan opens on rooms and racks instead of distant walls, and zoom keeps the selected rack in view.',
				'Rack labels stay readable at any zoom, and the selected rack has a clear dashed outline.',
				'Rack previews open at the highest used U or the largest free run.',
				'Floors with nothing drawn say so, and notes read Rack-space 3, 2 reservations, largest 12U.',
				'Deleting a rack-space that holds a rack points to the rack instead of asking first.',
				'Refused values stay in the field with the reason beside it, and Saved appears after a change.',
				'Menus close on Escape or a press outside; Undo, Redo and Fit stay pinned on phones; landscape phones get a side sheet.',
				'Cancelling a confirmation stops a batch decision and keeps the undecided ticks.',
				'Approve selected is disabled when two ticked requests conflict; Reject selected stays available.',
				'Milestones keep one lane per week, before pending requests, with counted overflow.',
				'Only a project in a milestone window today is highlighted; Today keeps its own mark.',
				'Home Today shows what not to move and when freezes start and end.',
				'The object page groups Move targets by building and room, and shows sockets from the same room first.',
				'A placed item can change depth in place when the space allows it.',
				'On phones, Home lists buildings as compact cards with a sort menu.',
				'Settings: a global role applies as soon as it is picked, with Undo; giving or taking admin asks first. Invitations come first and people sort naturally.',
				'Reports remember your scope, name each schedule distinctly, and since-previous runs keep their exact window.',
				'Leaving a form with changes asks Discard or Keep editing.',
				'Login names the page you will return to, says whether the token comes by mail or in the server log, and accepts the whole link pasted as a token.',
				'A failed or used link offers a new one in one click when your email is known.',
				'About lists one fold per release, with New to you and Running marks, a Since filter and a link to each release.'
			],
			fixed: [
				'Missing spaces between words and counts on several pages.',
				'Active tabs and toggles look active; plain status lines no longer look like warnings.',
				'Hidden ticked rows no longer change what an export contains without saying so.',
				'A negative or invalid power filter is ignored instead of hiding everything.',
				'Labels stay readable over shapes and the origin label no longer covers dimensions.',
				'Single-day windows show one date, and empty projects no longer appear as frozen.',
				'A broken object link says what is wrong instead of an empty page.',
				'Tag actions no longer hide behind a sideways scroll, and empty-table messages line up on phones.',
				'Opening About on an older build no longer lowers what you have seen.'
			]
		}
	},
	{
		version: '0.9.24b',
		date: '2026-12-15',
		summary: 'Four serious bugs fixed: template walls, report schedules, phone taps on a rack and the Floors menu on phones.',
		changes: {
			fixed: [
				'Saving, duplicating or importing a building template no longer shifts its walls away from its rooms. Templates already damaged this way are repaired when the server starts; buildings are never changed, and any whose rooms fall outside their walls is named in the server log.',
				'Scheduling a report with a wrong field now points at that field and says what is wrong, instead of doing nothing.',
				'On a phone, tapping a free U on a rack picks that U and no longer opens a link that scrolls under your finger.',
				'On a phone, the building editor\'s Floors menu opens fully on screen, upright or sideways.'
			]
		}
	},
	{
		version: '0.9.23b',
		date: '2026-12-13',
		summary: 'Login says how your token will arrive, and About shows what changed since your last visit.',
		changes: {
			new: [
				'When the server has no mail configured, the login page says so before you ask: "Get a login token", with the token in the server log.',
				'A dot on the sidebar\'s About link tells you Re::Rack was updated since your last visit; About marks the releases that are new to you.',
				'About names this instance\'s admins to contact, and labels GitHub as the public place for bugs in Re::Rack itself.',
				'Each release has Copy link and Release notes actions; a link to a release opens it and highlights it.'
			],
			changed: [
				'On a first visit, the theme follows your system: Latte when it is light, Macchiato otherwise. Your own choice still wins.',
				'The changelog is folded by minor version, the running one open; history before 0.9.0b is one link to GitHub.',
				'After signing in, you return to the page you were sent from, even from another tab, for 15 minutes.',
				'Log out asks before ending your session.'
			],
			fixed: [
				'Copy link buttons on About are finger-sized on touch screens.'
			]
		}
	},
	{
		version: '0.9.22b',
		date: '2026-12-13',
		summary: 'Settings, tags, templates and reports: one People list, safer renames, plan cards and schedules that read as sentences.',
		changes: {
			new: [
				'Settings has one People tab: each account with its global role and project roles, filtered by name or project.',
				'Invitations waiting for their code are listed with their expiry; you can enter the code or cancel the invite.',
				'Tags have two row actions: Rename (to a new name) and Merge into… (an existing tag, listing the items it changes).',
				'Building templates show as plan cards with every floor, rack details, Use, and icon actions.',
				'Report schedules read as sentences ("Every Sunday · Orion · alerts since last run"), with a failure line above them when a run failed.'
			],
			changed: [
				'A global role change is drafted, then applied with Apply; a change to or from admin asks first and names the person.',
				'Viewers can change their own display name.',
				'Tags: VM hosts and shared racks share one "Via relation" column; empty counts show a dash.',
				'Template names are trimmed and limited to 80 characters.',
				'Reports and tags remember their filters in the address.'
			],
			fixed: [
				'An error message that starts with an email address keeps its case.'
			]
		}
	},
	{
		version: '0.9.21b',
		date: '2026-12-13',
		summary: 'An object says what holds it, projects lead with their milestones, and Home says what to do today.',
		changes: {
			new: [
				'Under an object\'s name, a strip lists what holds it: reservation, pending request, project milestone, VM hosting, each with dates and a link.',
				'Projects can be closed and reopened; a closed project is read-only and hidden behind "Show closed".',
				'Each project card leads with its milestone ("Frozen: … until …" or "Next: … in n days"), lists its milestones and links to Add milestone.',
				'Moving an object shows the destination rack with its free space to click.',
				'Home has a Today strip: one tile per thing to do, milestone freezes in their project colour; nothing-to-do counts share one quiet line.'
			],
			changed: [
				'Each card on an object has its own Edit button; power is edited in the Power card.',
				'Deleting an object or a project opens a confirmation with Cancel focused; a blocked project delete lists what is in the way, as links.',
				'Changing an object\'s project during a reservation or a freeze says what is at stake and asks you to tick that you checked.',
				'A role change on a project is applied with Save, and can be undone.',
				'A technician who creates a project becomes its project manager.',
				'The sidebar\'s first entry is now Home.'
			],
			fixed: [
				'Project cards no longer show a coloured blocker panel.',
				'The reservation footprint on a project says until when.'
			]
		}
	},
	{
		version: '0.9.20b',
		date: '2026-12-13',
		summary: 'Deciding a request settles its conflicts in one step, and the calendar shows every freeze.',
		changes: {
			new: [
				'Rejecting a request asks first, says it is final, and takes an optional reason shown on the request.',
				'Approving a request that clashes with others names them and can reject them in the same step; a request left in the way says "Blocked by approved #n" and cannot be approved.',
				'"Show rack" on a rack-position request shows the rack with the asked slot and the other pending requests on it.',
				'"Frozen now / soon" also lists projects in a milestone window, with their item count, linked to the device list.',
				'Several requests can be approved or rejected together from one page.'
			],
			changed: [
				'Pending requests on the calendar are grouped by window and rack ("12 pending · Rack 3").',
				'Reservations on the calendar are outlined in their project colour and show their start and end dates.',
				'Clicking a day opens its detail; on a phone, events open the same detail.',
				'The request filters, scope and page are kept in the address.',
				'Delete and Withdraw say what they remove.'
			],
			fixed: [
				'A milestone bar keeps one height from its first day to its last.',
				'The decision line on a request wraps instead of being cut off.'
			]
		}
	},
	{
		version: '0.9.19b',
		date: '2026-12-13',
		summary: 'The building editor draws to the millimetre from a real origin, and undoes anything done on the page.',
		changes: {
			new: [
				'The first wall corner is the origin (0, 0), marked on the plan; "Set origin at this corner" moves it, and existing buildings were moved so their first corner is (0, 0) without anything changing place.',
				'Every wall shows its length, and each side\'s length can be typed in the wall details.',
				'Undo and Redo cover everything done on the page, adding and deleting included ("Undo: add Table 3").',
				'Wall corners can be dragged; Ctrl or Alt with an arrow moves by 1 m.',
				'Socket lines show where each socket will go before they are added; socket type can be changed.',
				'Floors have a menu with Rename and Delete.'
			],
			changed: [
				'On a phone, the editor has one row of tool icons, Undo always in reach, and the details open as a panel at the bottom with the plan kept in view.',
				'"Unsaved" shows in every tool while walls are not saved, and leaving the page asks first.',
				'A shape about to overlap another is outlined while you move it, naming what it overlaps.',
				'Corners are named by position ("Upper left · Corner 1"), and new names take the next free number in the building.',
				'After adding a floor the editor moves on to Add room and says so; an empty floor says how to start.',
				'Building and floor actions are grouped, with Delete last; confirmations say what deleting removes.',
				'The help is a short list behind "How to", with touch gestures on touch screens.'
			],
			fixed: [
				'An angled wall can no longer cut through a room and still save.',
				'Disabled tools look disabled and say why.',
				'Wall lengths and labels stay readable and are no longer cut off at the edge of the plan.'
			]
		}
	},
	{
		version: '0.9.18b',
		date: '2026-12-12',
		summary: 'The floor plan shows where there is room, and acts on a rack from where you see it.',
		changes: {
			new: [
				'On the floor plan, clicking a rack opens its faces with Open rack, Reserve and Close; on an empty rack-space, Request a rack here.',
				'Floor tabs show the racks, free U and empty rack-spaces of each floor.',
				'Empty rack-spaces are drawn and labelled "Free".',
				'Zoom buttons and Fit on the plan; the plan opens fitted to the floor.'
			],
			changed: [
				'On a phone, the rack preview opens as a panel at the bottom, with the rack still visible above it.',
				'One rack table, with a Scope column and an "Only in scope" switch; the second list keeps tables, stock areas and other objects.',
				'Hovering a rack shows its preview without covering the floor tabs or filters.',
				'The plan names racks first, and a rack in a milestone says "Milestone".'
			],
			fixed: [
				'Racks outside the filter are hatched and still readable in every theme.',
				'The free U on a rack is no longer cut off.'
			]
		}
	},
	{
		version: '0.9.17b',
		date: '2026-12-12',
		summary: 'Plan from the rack faces: see what is free and asked for, and reserve a slot in one click.',
		changes: {
			new: [
				'In Rack view, clicking a free U opens a reservation request for that slot, if you can file one.',
				'Rack view draws pending requests on the faces.',
				'Rack captions show the free U and the largest free block with its position.',
				'On a phone, Rack view shows one face at a time, with a Front/Rear switch.',
				'On a rack, Mount here creates the item on the rack page and stays there.'
			],
			changed: [
				'On a rack, the position picker lists free blocks ("U15–U29 · 15U") and marks U asked for by a pending request.',
				'Device list: CSV and PDF sit together, follow your selection and use the same columns; the CSV always gives room and building.',
				'Device list: rows you ticked and then filtered away stay ticked, and the bar tells you how many.',
				'Device list: on All, a name search finds only items with that name, not their rack.',
				'A reserved item is marked on the rack face, not only by colour.'
			],
			fixed: [
				'A 1U item keeps its full name when it is highlighted.',
				'A pending request no longer hides the item mounted under it.',
				'An overloaded rack is shown as overloaded, not just in bold.'
			]
		}
	},
	{
		version: '0.9.16b',
		date: '2026-12-12',
		summary: 'Readable in every theme, usable by finger, and a page no longer goes blank when one part fails to load.',
		changes: {
			changed: [
				'If one part of a page fails to load, the rest still shows, with a Retry button for that part.',
				'On a phone, tables show each row as a short list of labelled values instead of scrolling sideways.',
				'Buttons, tabs and links are easier to tap on a touch screen.',
				'The Free U filter finds racks with that many free U in one block, and shows only racks.',
				'Report dates use the date picker, like the rest of the app.',
				'A confirmation is red only when it deletes or cannot be undone.',
				'Closing a form with unsaved changes asks first.'
			],
			fixed: [
				'Muted text, badges and links are readable in Frappé and Latte.',
				'After a delete or an action, the keyboard focus stays on the page instead of jumping to the top.',
				'Table headers and small labels are no smaller than 11px.',
				'U ranges name the last U the item covers ("U5–U6" for a 2U item).',
				'Controls you cannot use are no longer shown.'
			]
		}
	},
	{
		version: '0.9.15b',
		date: '2026-12-11',
		summary: 'Easier on a phone and from the keyboard, and quicker to load.',
		changes: {
			new: [
				'In the building editor, a corner can be moved, added or removed by typing its coordinates.',
				'On a rack, a free U can be picked from the keyboard (rail, then U), then mounted or reserved.'
			],
			changed: [
				'On a phone, the menu works like a dialog: it takes the focus, the page behind waits, and Escape closes it.',
				'Tooltips stay open while you point at them and close with Escape.',
				'Pages load faster: the floor plan drawing loads only when there is a plan to show.',
				'Reservation chips and milestone badges have a full outline.'
			],
			fixed: [
				'Home and Reports no longer scroll sideways on a phone.',
				'An interrupted drag or pinch on the floor plan no longer gets stuck.',
				'Small labels and badges are no smaller than 11px, except inside 1U rows.'
			]
		}
	},
	{
		version: '0.9.14b',
		date: '2026-12-11',
		summary: 'Small fixes: racks line up, links stay readable, the calendar fits a phone.',
		changes: {
			changed: [
				'A shape just added in the building editor is selected, ready to edit.'
			],
			fixed: [
				'In Rack view, a rack with a milestone no longer sits lower than its neighbours.',
				'Links on a hovered row of the device list stay readable in every theme.',
				'On a phone, the calendar\'s "+n" for extra milestones fits its day.'
			]
		}
	},
	{
		version: '0.9.13b',
		date: '2026-12-10',
		summary: 'Reports and notifications that say what they hold; projects and templates that are easier to manage.',
		changes: {
			new: [
				'Report history shows each PDF\'s size, the alerts it covers and who made it, and filters by type.',
				'Downloaded PDFs are named after their scope and date.',
				'PDF floor plans have a legend.',
				'The notification bell is on every page, with an unread count and a link to what each alert is about.',
				'A role can be given to several people at once on a project\'s team.',
				'Templates can be renamed and duplicated.'
			],
			changed: [
				'Reports have one main action, and say when a PDF is being made and when it is ready.',
				'Report and schedule errors say what to fix; fixed date ranges are typed as DD/MM/YYYY.',
				'PDFs and pages say "Server", "Power supply" and "Internal" instead of codes.',
				'A project\'s colour, tags and name are edited together and applied on Save.',
				'Colours are named, with the projects already using them.',
				'A blank rack prefix when applying a template uses the building\'s name.'
			],
			fixed: [
				'A template file that cannot be read says so in plain words, and a name clash proposes a free name.'
			]
		}
	},
	{
		version: '0.9.12b',
		date: '2026-12-10',
		summary: 'A building editor you can undo and drive from the keyboard; clearer settings, login and About.',
		changes: {
			new: [
				'The building editor has Undo and Redo (Ctrl+Z, Ctrl+Shift+Z) for moves, reshapes and renames.',
				'Every shape can be drawn from the keyboard: pick a tool by its letter, move with the arrows, press Enter at each corner.',
				'The editor shows a shape\'s size while you draw or drag it, and Fit shows the whole floor.',
				'Rack-spaces have a rotation handle.',
				'Settings explains what each role can do and lists your own project roles.',
				'The login page can send a new link or token without leaving it, and says how long to wait.',
				'About marks the release you are running and what is new since your last visit.'
			],
			changed: [
				'A building with walls and a floor opens ready to move and reshape.',
				'When something blocks a move, the editor outlines it and says what it is.',
				'The editor\'s details sit beside the plan, headed by the shape\'s name.',
				'Settings tabs read "Your account", "Accounts" and "Project roles", and saving says what was saved.',
				'About is a short sheet: version, build date, source, licence and credits; older releases are folded.'
			],
			fixed: [
				'Leaving Settings with unsaved changes asks first.',
				'A login field that is wrong says so, and the message clears as you type.'
			]
		}
	},
	{
		version: '0.9.11b',
		date: '2026-12-09',
		summary: 'Device lists you can export, rack and object pages that say each thing once.',
		changes: {
			new: [
				'The device list exports to CSV, all rows or the ones you tick.',
				'The device list keeps its sort in the address, so a reload or a shared link keeps it.',
				'An object page has Copy name and links to the previous and next object.',
				'A power supply lists what it feeds.',
				'The rack page links to Rack view and to the rack-space on its building plan.',
				'Deleting an object lists what goes with it, its cables, reservation or hosted VMs, and asks you to confirm.'
			],
			changed: [
				'The home page is "Buildings", a plain sortable list with a proper empty state.',
				'The sidebar has four groups: Spaces, Objects, Views and Planning, with your account at the foot.',
				'Kinds read as words ("Power supply") and items without a project say "Internal".',
				'Every edit on the object page opens the same small form, with Save and Cancel.',
				'The power picker groups supplies: in this rack, elsewhere, or not in a rack.',
				'A full-depth item is listed once, under Front, with a note under Rear.',
				'Names are no longer repeated after their kind ("Rack 1", not "Rack Rack 1").'
			],
			fixed: [
				'The Move form opens in view with its first field focused.',
				'Escape closes the power picker.',
				'A row click on the device list no longer opens the object by surprise; the name link does.'
			]
		}
	},
	{
		version: '0.9.10b',
		date: '2026-12-09',
		summary: 'Views, racks and the calendar that read at a glance and work from the keyboard.',
		changes: {
			new: [
				'Filters on the views apply as you type, and Back undoes them.',
				'Rack view groups racks by building and room, with Go to rack.',
				'The floor plan can show free U, power or reservations on each rack.',
				'The calendar has a legend, Today, a month picker and a project filter.',
				'Milestones can be edited.',
				'The calendar works from the keyboard: arrows move between days, Enter opens a day, Escape closes it.'
			],
			changed: [
				'"Global visual" is now "Floor plan".',
				'Filters sit on one row, with what is active shown as removable chips.',
				'The Racks, Rackable and Not-Rackable lists are titled as such, and their count matches the rows shown.',
				'Rack faces are wider; long names wrap, and nothing in a rack is smaller than 10px.',
				'Items without a U (0U) sit on their own strip, and what is out of scope is hatched instead of faded.',
				'Building and floor tabs say how many racks they hold.',
				'A milestone that spans several days keeps one row through the week.',
				'Older milestones fold under "Past".',
				'Each milestone says whether it is past, under way or soon.',
				'A first tap on a rack previews it; a second opens it.'
			],
			fixed: [
				'Links on a row whose milestone is today stay readable while it glows.',
				'Screen readers hear each rack item\'s U, rails and rack, and each rack item only once.',
				'Picking a tab in Settings, the building editor or the floor plan no longer loses your place on the page.',
				'The floor contents table shows project names again.',
				'A mistyped month in the calendar address opens the current month.'
			]
		}
	},
	{
		version: '0.9.9b',
		date: '2026-12-09',
		summary: 'Requests, reports, tags and floor plans you can work through.',
		changes: {
			new: [
				'Requests are one queue with To decide, Mine and All, filters by status and project, and sorting.',
				'After an override, a request still shows the first decision, who made it and when.',
				'Scheduled reports show when they last ran, whether it worked, and when they run next, in UTC.',
				'A scheduled report can be edited, paused, resumed or run now, instead of deleted and made again.',
				'A schedule can bundle the alerts since its previous run.',
				'The Tags page links each tag to the devices that carry it, with search and sorting.',
				'Tag fields suggest existing tags and warn when you type a near copy ("NOC" next to "noc").',
				'Admins can rename or merge a tag after a preview of what changes.',
				'Floor plans work from the keyboard: arrows pan, + and − zoom, 0 resets.',
				'The global view lists each room\'s rack-spaces with their free U, and shows any of them on the plan.'
			],
			changed: [
				'Request types, statuses and roles read as words.',
				'Every shape in the building editor, tables and stock areas included, opens one details panel and is outlined when picked.',
				'Plan labels stay readable when their shape is dimmed.'
			],
			fixed: [
				'A building or project that cannot be deleted now names what is still in it.',
				'Moving an item names what is in the way and offers the nearest U that fits.',
				'Walls that would leave a room outside them are refused, naming the room.',
				'Warning text in the Latte theme is easier to read.'
			]
		}
	},
	{
		version: '0.9.8b',
		date: '2026-12-09',
		summary: 'Safer sign-in, and moves that show where things land.',
		changes: {
			new: [
				'Moving an item from a rack\'s page shows the destination rack\'s faces; click a free U to pick it. The same rack is now a destination too.',
				'Exported building templates say which Re::Rack version made them and when.'
			],
			changed: [
				'You stay signed in through a secure cookie the page itself cannot read. Everyone signs in once more after this update.',
				'After signing in you land on the page you were trying to open.',
				'Mount here and Reserve this slot keep the face you clicked, front or rear.',
				'Editing an object no longer changes its position or rail; Move does that, and says what it affects.',
				'Reserve on an object\'s page offers only the projects and targets you can file for.',
				'About shows nothing until you are signed in.'
			],
			fixed: [
				'Two buildings can no longer share a name; existing duplicates got " (2)", " (3)" added.',
				'A template file is checked fully before it is imported, not after.',
				'Two admins removed at the same moment can no longer leave no admin at all.',
				'Without a mail server, the login page now names the log line that really holds the token.'
			]
		}
	},
	{
		version: '0.9.7b',
		date: '2026-12-08',
		summary: 'Reports, templates and About say more before you act.',
		changes: {
			new: [
				'A report\'s first page sums up its racks\' free U and its reservations, then lists what starts or ends in the next 14 days, the reservations under way or ahead, and each rack\'s free capacity.',
				'Templates show a small plan of each one and what it creates ("2 floors, 1 room, 4 rack-spaces (4 racks)…").',
				'New building from a template previews it and takes a rack name prefix ("PAR-" makes "PAR-Rack 1").',
				'After a building is created from a template, its editor says what was made, until you dismiss it.',
				'About offers Copy version and Report a problem (the version filled in), and links the commit and each release\'s notes.'
			],
			changed: ['The changelog lists each release\'s changes under New, Changed and Fixed, in plain words.'],
			fixed: ['Opened from a login link, the login page no longer reads "If  has an account"; it says it is logging in with your link.']
		}
	},
	{
		version: '0.9.6b',
		date: '2026-12-08',
		summary: 'Each page now answers its first question.',
		changes: {
			new: [
				'Home opens on a Today strip: requests waiting for you, what is reserved now, what is released within 7 days and power alerts, each a link to the list behind it.',
				'The building editor\'s details panel has a Select list reaching every room, table, stock area, rack-space and socket of the floor.',
				'In the editor, rename the selected shape and place it by typing its X and Y in millimetres, a rack-space\'s angle, and a rectangle\'s width and depth.',
				'A rack\'s page draws its front and rear, with the free U, today\'s milestone and pending requests dashed.',
				'Click an empty U on a rack\'s page and choose Mount here to open the new-object form on that U.',
				'An object\'s page says under its title until when it is reserved, by which request, filed and approved by whom, with links to the calendar and rack view.',
				'An object\'s page shows its rack with only itself lit.'
			],
			changed: [
				'Buildings on Home show their free U.',
				'Each project card counts the racks its items sit in, its items and those reserved today, each a link, and shows its team; managing the team folds under it.'
			]
		}
	},
	{
		version: '0.9.5b',
		date: '2026-12-08',
		summary: 'The views and planning pages now show what you need to decide.',
		changes: {
			new: [
				'Rack view numbers the U positions between the front and rear, and shows the free side of a half-depth item as a dashed outline.',
				'A milestone under way is named under its rack ("Milestone: Orion go-live · until 11 Dec 2026").',
				'Global visual shows each rack\'s free U and has a legend; a click opens a rack or requests an empty space.',
				'Device list gains Size, Position, Free U, Reservation and Power columns.',
				'Requests name their rack, server or object and say where an item goes ("U30, 2U, front rail").',
				'Overlapping requests are flagged "Conflicts with #n", and you are asked before filing one.',
				'The server-position form draws the rack with your slot; a click on a free U picks it.',
				'The calendar lists what is frozen now or in the next 7 days, and can show pending requests.'
			],
			changed: [
				'Only a rack\'s frame glows during a milestone; its items get a still ring.',
				'Global visual draws empty rack-spaces dashed and never fades them, uses grey for what is in scope (yellow stays the power cables), and pans and zooms like the editor.',
				'Device list says the room and building once when every row shares them.',
				'The calendar lists reservations first, never folds them away, and links each to its object with its rack and U.',
				'Exports match the screens.'
			]
		}
	},
	{
		version: '0.9.4b',
		date: '2026-12-08',
		summary: 'Clearer feedback everywhere.',
		changes: {
			new: [
				'Each save, move or delete is confirmed by a short message at the bottom of the screen.',
				'Deleting, unplugging, stopping a scheduled report or overriding a decision first asks in one dialog that names the item and says what follows.',
				'A "Skip to content" link for keyboard users.'
			],
			changed: [
				'An error reads as a plain sentence and stays until you dismiss it.',
				'Lists say "Loading…" until their data arrives.',
				'Move, Delete and New milestone are hidden from people whose role can\'t use them.',
				'Dates read "6 Dec 2026", and counts say "1 day" or "3 days".',
				'The Move, Delete and tag panels take the focus, close with Escape and hand the focus back.'
			],
			fixed: [
				'In the Latte theme, table headings, tabs, badges and field borders are easier to read.'
			]
		}
	},
	{
		version: '0.9.3b',
		date: '2026-12-08',
		summary: 'The building editor works by touch.',
		changes: {
			new: [
				'Drag a finger on empty plan to move around, pinch with two fingers to zoom, tap a rack-space or socket to select it.',
				'Draw rooms, tables, stock areas and socket lines by pressing, dragging and releasing.',
				'On Global visual, a tap on a rack-space shows the rack preview a mouse shows on hover.'
			],
			changed: [
				'On a phone the plan gets most of the screen: the instructions fold behind "How to", and the floors and zoom sit in one row.',
				'Global visual fits a phone.'
			],
			fixed: [
				'A pinch never moves a shape by accident.',
				'A tooltip near the right edge of the screen moves to the left instead of being cut off.'
			]
		}
	},
	{
		version: '0.9.2b',
		date: '2026-12-08',
		summary: 'More of Re::Rack fits a phone.',
		changes: {
			changed: [
				'The calendar shows each day\'s events by project code (OR, VE…) in their colours instead of names cut to one letter.',
				'A phone on its side gets the slide-in menu too, so pages keep the whole width.',
				'In the building editor on a phone, the drawing tools come first, in one row you scroll sideways.'
			]
		}
	},
	{
		version: '0.9.1b',
		date: '2026-12-08',
		summary: 'Re::Rack now works on a phone.',
		changes: {
			new: [
				'Below 720px wide the sidebar becomes a menu that slides in from a slim top bar; a link, a tap beside it or Escape closes it.'
			],
			changed: [
				'Pages take the full width in one column; tables scroll sideways instead of breaking every word.',
				'Dialogs fill the screen, the view filters sit two per row, and the notification bell fits.',
				'On touch screens every button, field and menu link is at least 44px tall.'
			]
		}
	},
	{
		version: '0.9.0b',
		date: '2026-12-08',
		summary: 'Safer everyday changes.',
		changes: {
			new: [
				'Move first lists the reservation, request and milestones it would disturb and asks you to confirm.',
				'The login mail carries a link that logs you in directly, with the token as a fallback.',
				'An expired session says so and brings you back where you were.',
				'The Tags page lists every tag on every kind of item, links to them, and lets an admin rename or merge a tag after a preview.'
			],
			changed: [
				'Edit no longer moves an item.',
				'Only an admin creates a building, from a template (preselected from Templates\' Use) or an empty plan.',
				'A project\'s manager renames, recolours and deletes it and manages its team on its card; Settings sums up everyone\'s roles.',
				'Accounts with history are deactivated instead of deleted, and there is always one active admin.',
				'Sessions last 7 days from last use; every page, About included, needs a login.'
			],
			fixed: [
				'A double click no longer creates twin rack-spaces.',
				'Two buildings can no longer share a name.',
				'Database errors read as plain sentences.'
			]
		}
	},
	{ version: '0.8.2b', date: '2026-12-06', summary: 'Error/status callouts move to the top centre of the content pane and clear themselves after 5s; a stock-area picks room or floor automatically from where you start drawing; the building ribbon shows big icons over labels; switching buildings now actually refreshes the plan; rack and object pages get Move/Delete top-right plus a real reservation button for internal racks/servers; Settings gets a New-user modal with a mailed 6-digit confirmation code and the Permissions form moved above its table; the sidebar\'s labels now slide behind their icons on collapse/expand. Webhook alerts removed entirely (added complexity and an SSRF surface for little use).' },
	{ version: '0.8.1b', date: '2026-12-06', summary: 'Rack glow on canvas views (a real blurred halo, not a blinking outline), object page decluttered (no kind prefix, Kind row instead of Color, project/tags on separate lines), VM hosting as its own card with per-project removal, Settings as four tabs (You/Accounts/Permissions/Webhook), a reservation shortcut from an internal rack or server\'s own page, default-template badge moved to Created By.' },
	{ version: '0.8.0b', date: '2026-12-06', summary: 'Drag-draw rooms/tables/stock-areas, creation consolidated into Objects only (+ rack creation), visible power-cable line + plug-icon picker, calendar overhaul (reservations, overflow, milestone table, month header), unified breathing-pulse highlight, templates import/export icons, dense project-role chips. Hotfixed same day: every building page 500\'d on a dropped power-cables fetch.' },
	{ version: '0.7.1b', date: '2026-12-06', summary: 'Sidebar slide + notifications UX, modal/above-list sweep, project swatches + EU dates + trimmed columns, modern building ribbon, VM-hosting visibility, cascading project edit, Requests page overhaul (naming, exact field layout, date guard, new VM icon).' },
	{ version: '0.7.0b', date: '2026-12-06', summary: 'Reservations as a modal wizard (3-way type picker, item-reservation on existing objects), rack Contents redesign, buildings creation modal, About centered + changelog, report display names, non-rackable Location column.' },
	{ version: '0.6.1b', date: '2026-12-05', summary: 'Zoom, tags fix, rack-view scroll, login transition, prettier reports, equipment edit + back, quick fixes.' },
	{ version: '0.6.0b', date: '2026-12-05', summary: 'Re::Rack visual identity: symbol, wordmark, typography (Inter/JetBrains Mono), favicon, login branding.' },
	{ version: '0.5.0b', date: '2026-12-05', summary: 'Sidebar polish (menus, theme, account), power-socket overhaul, templates table, buildings/projects/tags pages, concave-overlap fix.' },
	{ version: '0.4.6b', date: '2026-12-05', summary: 'Sidebar bottom block (Report, Settings, theme, About, Account) flush with no gap.' },
	{ version: '0.4.5b', date: '2026-12-05', summary: "Theme picker in the sidebar; About's dev-build suffix de-emphasized." },
	{ version: '0.4.4b', date: '2026-12-04', summary: 'Room/table/stock-area polygons beyond 4 corners (drag a mid-side handle).' },
	{ version: '0.4.3b', date: '2026-12-04', summary: 'Collision margin between rack-space/socket/table, dotted grid, canvas follows the active theme.' },
	{ version: '0.4.2b', date: '2026-12-03', summary: 'Movable power-sockets, stock-areas can leave their room, building template export/import (.rrtmp), free canvas panning.' },
	{ version: '0.4.1b', date: '2026-12-03', summary: 'Project color swatch in device-list, Projects shown as cards.' },
	{ version: '0.4.0b', date: '2026-12-02', summary: 'Building editor as a full-viewport canvas, floating ribbon/hints/details panel.' },
	{ version: '0.3.0b', date: '2026-12-02', summary: 'Building editor drawing UX (wall preview + closing loop, room targeting, overlap checks) + frontend mutation testing in CI.' },
	{ version: '0.2.3b', date: '2026-12-01', summary: 'Catppuccin themes (Latte, Frappé, Macchiato, Mocha), Macchiato default.' },
	{ version: '0.2.2b', date: '2026-12-01', summary: 'Shared visual design system across every page (cards, tables, badges, tabs, app.css tokens).' },
	{ version: '0.2.1b', date: '2026-12-01', summary: 'Tagging corrections (internal on any kind, stock-area on a floor, auto relation tags, template protection, global-visual color fix) + nav/tag UX (sidebar tree, chip tag input, color picker, versioned About).' },
	{ version: '0.1.1b', date: '2026-12-01', summary: 'Editor hardening (grid snap, face-drag, admin delete, clamp, templates).' },
	{ version: '0.1.0b', date: '2026-12-01', summary: 'First beta: entity model, auth/permissions, spatial canvas, rack placement, projects/tags, reservations, power model + alerts, views/filtering, milestones/notifications, PDF reports, navigation & hardening.' }
];
