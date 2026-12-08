// The server's permission rules (internal/authz, SPEC §5), mirrored only to hide or disable a
// control its reader could not use. The server still decides every write.

export interface Me {
	id: number;
	global_role: string;
}
export interface Membership {
	id: number;
	account_id: number;
	project_id: number;
	role: string;
}

/** A system engineer or project manager of `projectId`. */
const leads = (me: Me, ms: Membership[], projectId: number): boolean =>
	ms.some((m) => m.account_id === me.id && m.project_id === projectId && (m.role === 'system-engineer' || m.role === 'project-manager'));

/** Leads any project (system engineer or project manager): decides requests, so home shows "To approve". */
export const leadsAny = (me: Me, ms: Membership[]): boolean => ms.some((m) => leads(me, ms, m.project_id));

/** May create or delete a milestone of `projectId` (authz.CanPlan). */
export const canPlan = (me: Me, ms: Membership[], projectId: number): boolean => me.global_role === 'admin' || leads(me, ms, projectId);

/** May move or delete an item of `projectId`, null for none (authz.CanMove): a viewer never. */
export const canMove = (me: Me, ms: Membership[], projectId: number | null | undefined): boolean =>
	me.global_role === 'admin' || (me.global_role !== 'viewer' && (projectId == null || leads(me, ms, projectId)));

/** Template writes follow the generic write policy (authz.RouteAllowed). */
export const canWriteTemplates = (role: string): boolean => role === 'admin' || role === 'tech';
