import { api } from './api';

// Ownership and tags as the API returns them (DESIGN §3-4): an object's one project, kept
// apart from the shared and relation tags. Only an object has a project; a container
// only has tags.

/** The colors a project picks from, as the server names them (DESIGN §10). */
export const PROJECT_COLORS = ['red', 'yellow', 'orange', 'light-blue', 'dark-blue', 'light-green', 'dark-green', 'purple', 'pink', 'brown'] as const;
export type ProjectColor = (typeof PROJECT_COLORS)[number];

export interface Project {
	id: number;
	project_name: string;
	tag: string;
	color: ProjectColor;
	tags?: string[];
}

/** The fields every taggable entity carries; `project_id` only on an object. */
export interface Owned {
	id: number;
	project_id?: number | null;
	tags: string[];
}

/** The API resources of the five object kinds, the only ones with a project. */
export const OBJECT_PATHS = ['racks', 'servers', 'equipment', 'non-rack-equipment', 'power-supplies'];

/** Whether the entities of API resource `path` have a project. */
export const ownsProject = (path: string): boolean => OBJECT_PATHS.includes(path);

/** One line for an object's project; none only for an internal one. */
export function ownerLabel(projectId: number | null, projects: Project[]): string {
	if (projectId === null) return 'none (internal)';
	const p = projects.find((p) => p.id === projectId);
	return p ? `${p.project_name} (${p.tag})` : `project ${projectId}`;
}

/**
 * The ownership fields of a new object from a form's choice: '' leaves the project out
 * (a rack-mounted item then gets its rack's), 'internal' tags it internal with no
 * project, anything else is a project id.
 */
export function ownerFields(choice: string): { project_id?: number; tags?: string[] } {
	if (choice === '') return {};
	return choice === 'internal' ? { tags: ['internal'] } : { project_id: Number(choice) };
}

/** Tags split into shared ones and non-owning relations (`<project>::vm`/`::srv`). */
export function splitTags(tags: string[]): { shared: string[]; relations: string[] } {
	return { shared: tags.filter((t) => !t.includes('::')), relations: tags.filter((t) => t.includes('::')) };
}

/** The projects a server hosts VMs for (DESIGN §4): those whose `<tag>::vm` is among `tags`, in `projects`' order. */
export const vmHosts = (tags: string[], projects: Project[]): Project[] => projects.filter((p) => tags.includes(`${p.tag}::vm`));

/**
 * Stops `server` hosting `project`'s VMs: a PUT of it as it is, minus that one `<tag>::vm`
 * (DESIGN §4, the one relation tag dropped by hand, by that project's leads or an admin).
 */
export const dropVmHost = (server: Owned, project: Project): Promise<unknown> =>
	api('PUT', `servers/${server.id}`, { ...server, tags: server.tags.filter((t) => t !== `${project.tag}::vm`) });

/** One line of the Tags page: a tag word, how many servers carry `<word>::vm`, racks `<word>::srv`. */
export interface TagRow {
	word: string;
	vm: number;
	srv: number;
	project?: Project;
}

/**
 * Every project's own tag, even unused, and every tag word on `servers` and `racks`, by
 * word: a relation counts where its kind lives (`::vm` on a server, `::srv` on a rack,
 * DESIGN §4), a plain tag only lists the word. `project` is the one whose own tag is the
 * word, none for a plain tag like `noc`.
 */
export function tagRows(servers: { tags: string[] }[], racks: { tags: string[] }[], projects: Project[]): TagRow[] {
	const rows = new Map<string, TagRow>();
	const row = (word: string): TagRow => {
		if (!rows.has(word)) rows.set(word, { word, vm: 0, srv: 0, project: projects.find((p) => p.tag === word) });
		return rows.get(word)!;
	};
	const count = (items: { tags: string[] }[], kind: 'vm' | 'srv') => {
		for (const { tags } of items) {
			const { shared, relations } = splitTags(tags);
			shared.forEach(row);
			for (const r of relations) {
				const [word, rel] = r.split('::');
				const x = row(word);
				if (rel === kind) x[kind]++;
			}
		}
	};
	projects.forEach((p) => row(p.tag));
	count(servers, 'vm');
	count(racks, 'srv');
	return [...rows.values()].sort((a, b) => a.word.localeCompare(b.word));
}

/**
 * A tag field's text cut into whole tags and the word still being typed (`rest`): a space
 * (or a comma) ends a tag, never sits inside one (DESIGN §4).
 */
export function takeTags(input: string): { tags: string[]; rest: string } {
	const parts = input.split(/[\s,]/);
	const rest = parts.pop()!; // split always yields at least one part
	return { tags: parts.filter((t) => t !== ''), rest };
}

/** A project tag from a name (DESIGN §2), as the server derives it: lowercase, each whitespace → `_`. */
export const tagOf = (name: string): string => name.trim().toLowerCase().replace(/\s/g, '_');

/** The color a new project starts on: the first no project has yet, else the first. */
export const freeColor = (projects: { color: string }[]): ProjectColor =>
	PROJECT_COLORS.find((c) => !projects.some((p) => p.color === c)) ?? PROJECT_COLORS[0];

/**
 * Why an account of `globalRole` may not save `tags` and own project `projectId` on an
 * item of API resource `path` that carried `had`, '' when it may. Mirrors what the server
 * can tell from these alone (DESIGN §3-4): `internal` only on an object, added or
 * removed by an admin only, and on an object exactly one of a project or `internal`.
 * Relation tags (`<project>::srv`/`::vm`) are written by approving a request, never by
 * hand: adding or removing one is refused to everyone.
 */
export function tagRefusal(path: string, globalRole: string, had: string[], tags: string[], projectId: number | null): string {
	const relations = (list: string[]) => [...new Set(splitTags(list).relations)].sort().join();
	if (relations(tags) !== relations(had)) return 'Relation tags (…::srv, …::vm) are written by approving a request, not by hand.';
	const internal = tags.includes('internal');
	if (internal !== had.includes('internal') && globalRole !== 'admin') return 'Only an admin may add or remove internal.';
	if (internal && !ownsProject(path)) return 'Only an object (rack, server, equipment, non-rack-equipment, power-supply) may be tagged internal.';
	if (internal && projectId !== null) return 'An internal item belongs to no project: pick none, or drop internal.';
	if (internal || projectId !== null || !ownsProject(path)) return '';
	return 'Pick a project, or tag it internal.';
}
