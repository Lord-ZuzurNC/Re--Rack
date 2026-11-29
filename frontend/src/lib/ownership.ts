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

/** One line for an object's project; none only for an internal rack or server. */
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

/** Tags typed as one comma-separated field. */
export const parseTags = (input: string): string[] =>
	input
		.split(',')
		.map((t) => t.trim())
		.filter((t) => t !== '');

/**
 * Why an account of `globalRole` may not save `tags` and own project `projectId` on an
 * item of API resource `path` that carried `had`, '' when it may. Mirrors what the server
 * can tell from these alone (DESIGN §3-4): `internal` only on a rack or server, added or
 * removed by an admin only, and on an object exactly one of a project or `internal` (the
 * latter on a rack or server only). Relation tags need the reader's project roles: the
 * server judges those.
 */
export function tagRefusal(path: string, globalRole: string, had: string[], tags: string[], projectId: number | null): string {
	const internal = tags.includes('internal');
	const mayBeInternal = path === 'racks' || path === 'servers';
	if (internal !== had.includes('internal') && globalRole !== 'admin') return 'Only an admin may add or remove internal.';
	if (internal && !mayBeInternal) return 'Only a rack or a server may be tagged internal.';
	if (internal && projectId !== null) return 'An internal item belongs to no project: pick none, or drop internal.';
	if (internal || projectId !== null || !ownsProject(path)) return '';
	return mayBeInternal ? 'Pick a project, or tag it internal.' : 'Pick a project.';
}
