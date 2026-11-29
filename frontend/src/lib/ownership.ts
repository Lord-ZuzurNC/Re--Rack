// Ownership and tags as the API returns them on every item (DESIGN §3-4): the one owning
// project, explicit or inherited, kept apart from the shared and relation tags.

/** `effective_project` of an item, null when nothing up its chain is owned. */
export interface Owner {
	project_id: number;
	inherited: boolean;
	from_kind: string;
	from_id: number;
}

export interface Project {
	id: number;
	project_name: string;
	tag: string;
}

/** The fields every ownable item carries. */
export interface Owned {
	id: number;
	project_id: number | null;
	effective_project: Owner | null;
	tags: string[];
}

/** One line for an item's owner: who, and whether set here or inherited from where. */
export function ownerLabel(owner: Owner | null, projects: Project[]): string {
	if (!owner) return 'unowned';
	const p = projects.find((p) => p.id === owner.project_id);
	const who = p ? `${p.project_name} (${p.tag})` : `project ${owner.project_id}`;
	return owner.inherited ? `${who}, inherited from ${owner.from_kind} ${owner.from_id}` : `${who}, set here`;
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
