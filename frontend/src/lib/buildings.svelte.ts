// The buildings the sidebar links to (DESIGN §13), shared so a page that adds or removes
// one can refresh it; the layout also reloads it on every navigation.
import { api } from './api';

export const sidebar = $state({ buildings: [] as { id: number; name: string }[] });

export async function loadBuildings() {
	sidebar.buildings = await api('GET', 'buildings');
}
