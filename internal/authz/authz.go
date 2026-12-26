// Package authz holds the permission rules of SPEC §5 as pure functions.
package authz

import (
	"net/http"
	"slices"
	"strings"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// CanFile reports whether a may file a request against projectID: a holder of
// any project role on that very project, never a viewer (SPEC §5).
func CanFile(a models.Account, memberships []models.ProjectMembership, projectID uint) bool {
	return slices.Contains(models.ProjectRoles, ProjectRole(a, memberships, projectID))
}

// canWrite is true for the global roles that may change anything: every role
// but viewer, listed explicitly so an unknown role fails closed.
func canWrite(globalRole string) bool {
	return globalRole == models.RoleTech || globalRole == models.RoleAdmin
}

// CanApprove reports whether a may decide a pending request on projectID filed
// by requester: a project-manager of that very project, or one of its
// system-engineers unless a filed it. No global role, admin included,
// overrides this.
func CanApprove(a models.Account, memberships []models.ProjectMembership, projectID, requester uint) bool {
	switch ProjectRole(a, memberships, projectID) {
	case models.RoleProjectManager:
		return true
	case models.RoleSystemEngineer:
		return requester != a.ID
	}
	return false
}

// CanOverride reports whether a may redo a decision on projectID taken by an
// account acting as decidedByRole: only a project-manager of that project,
// over a system-engineer's decision. A project-manager's decision is final.
func CanOverride(a models.Account, memberships []models.ProjectMembership, projectID uint, decidedByRole string) bool {
	return decidedByRole == models.RoleSystemEngineer && ProjectRole(a, memberships, projectID) == models.RoleProjectManager
}

// CanDecide reports whether a may approve or reject req now: per CanApprove
// while it is pending, per CanOverride once decided.
func CanDecide(a models.Account, memberships []models.ProjectMembership, req *models.Request) bool {
	if req.Status == models.StatusPending {
		return CanApprove(a, memberships, req.ProjectID, req.AccountID)
	}
	return CanOverride(a, memberships, req.ProjectID, req.DecidedByRole)
}

// CanWithdraw reports whether a may delete req, whatever its status: the
// account that filed it, an admin, or a system-engineer or project-manager of
// its project. Deleting it undoes nothing: an approved request's item stays.
func CanWithdraw(a models.Account, memberships []models.ProjectMembership, req *models.Request) bool {
	return req.AccountID == a.ID && canWrite(a.GlobalRole) || CanPlan(a, memberships, req.ProjectID)
}

// CanMove reports whether a may move an item of project projectID (0: none,
// an internal object): an admin always; else a system-engineer or
// project-manager of that project, whoever moved it last; an item of no
// project, anyone who may write.
func CanMove(a models.Account, memberships []models.ProjectMembership, projectID uint) bool {
	if a.GlobalRole == models.RoleAdmin {
		return true
	}
	if projectID == 0 {
		return canWrite(a.GlobalRole)
	}
	return leads(a, memberships, projectID)
}

// CanPlan reports whether a may create, edit or delete a milestone-event of
// projectID (SPEC §11): as for any project-owned write, an admin, or a
// system-engineer or project-manager of that project.
func CanPlan(a models.Account, memberships []models.ProjectMembership, projectID uint) bool {
	return a.GlobalRole == models.RoleAdmin || leads(a, memberships, projectID)
}

// CanReport reports whether a may generate, and view, a report of projectID
// (SPEC §12; 0: the global scope): an admin always; else, on a project only,
// a holder of any role on it. A viewer holds none, so never.
func CanReport(a models.Account, memberships []models.ProjectMembership, projectID uint) bool {
	return a.GlobalRole == models.RoleAdmin || ProjectRole(a, memberships, projectID) != ""
}

// CanDeleteReport reports whether a may delete a report of projectID (0:
// global) created by createdBy (an email): its creator, an admin, or, on a
// project, a system-engineer or project-manager of it. Narrower than
// CanReport: viewing it is not enough.
func CanDeleteReport(a models.Account, memberships []models.ProjectMembership, createdBy string, projectID uint) bool {
	return createdBy == a.Email || CanPlan(a, memberships, projectID)
}

// CanSchedule reports whether a may schedule, or unschedule, a report of
// projectID (0: global): an admin any scope, a system-engineer or
// project-manager their own project only.
func CanSchedule(a models.Account, memberships []models.ProjectMembership, projectID uint) bool {
	return CanPlan(a, memberships, projectID)
}

// adminDeletes are the spatial containers only an admin deletes (SPEC §5).
var adminDeletes = []models.Kind{models.KindBuilding, models.KindFloor, models.KindRoom,
	models.KindRackSpace, models.KindTable, models.KindStockArea}

// CanDeleteContainer reports whether a may delete an entity of kind k as far
// as its kind goes: a building, floor, room, rack-space, table or stock-area
// takes an admin; any other kind passes here and is judged on its project.
func CanDeleteContainer(a models.Account, k models.Kind) bool {
	return a.GlobalRole == models.RoleAdmin || !slices.Contains(adminDeletes, k)
}

// CanCreate reports whether a may create an entity of kind k as far as its
// kind goes: a building takes an admin (SPEC §5); any other kind passes here
// and is judged on its project.
func CanCreate(a models.Account, k models.Kind) bool {
	return a.GlobalRole == models.RoleAdmin || k != models.KindBuilding
}

// CanWriteProject applies the read-only rule after the operation's role check.
func CanWriteProject(p models.Project) bool {
	return !p.Closed
}

// CreatorProjectRole gives techs management rights on projects they create.
func CreatorProjectRole(a models.Account) string {
	if a.GlobalRole == models.RoleTech {
		return models.RoleProjectManager
	}
	return ""
}

// CanManageProject reports whether a may rename, recolour or delete project
// projectID, or grant, change and remove roles on it: an admin, or that
// project's project-manager (SPEC §5).
func CanManageProject(a models.Account, memberships []models.ProjectMembership, projectID uint) bool {
	return a.GlobalRole == models.RoleAdmin || ProjectRole(a, memberships, projectID) == models.RoleProjectManager
}

// leads is true for a system-engineer or project-manager of projectID.
func leads(a models.Account, memberships []models.ProjectMembership, projectID uint) bool {
	r := ProjectRole(a, memberships, projectID)
	return r == models.RoleSystemEngineer || r == models.RoleProjectManager
}

// CanLand reports whether an item of project p may be moved into a container
// of kind k whose project is destProject (0: none), the container tagged
// destTags. A rack is the one container with a project: it takes p's own
// racks, else only an internal one carrying the relation "<p's tag>::srv"
// (SPEC §4-5). Any other container belongs to no one and takes anything.
func CanLand(p models.Project, k models.Kind, destProject uint, destTags []string) bool {
	return k != models.KindRack || destProject == p.ID ||
		slices.Contains(destTags, models.TagInternal) && slices.Contains(destTags, p.Tag+"::srv")
}

// CanTarget reports whether a request of project p may target a rack of
// project rackProject (0: none) tagged rackTags (SPEC §5-6): the project's
// own rack, or any internal one, which approving then marks "<p's tag>::srv".
// Wider than CanLand on purpose: the request is how the relation is gained.
func CanTarget(p models.Project, rackProject uint, rackTags []string) bool {
	return rackProject == p.ID || slices.Contains(rackTags, models.TagInternal)
}

// CanTag reports whether a may add or remove tag on an item by hand (SPEC
// §4): a relation tag, no one, approving a request writes it (SPEC §6);
// internal, an admin only; any other tag, anyone who may write.
func CanTag(a models.Account, tag string) bool {
	if _, ok := models.Relation(tag); ok {
		return false
	}
	if tag == models.TagInternal {
		return a.GlobalRole == models.RoleAdmin
	}
	return canWrite(a.GlobalRole)
}

// ProjectRole is a's role on projectID, or "" when it has none. A viewer has
// none whatever the memberships say.
func ProjectRole(a models.Account, memberships []models.ProjectMembership, projectID uint) string {
	if !canWrite(a.GlobalRole) {
		return ""
	}
	for _, m := range memberships {
		if m.AccountID == a.ID && m.ProjectID == projectID {
			return m.Role
		}
	}
	return ""
}

// adminOnly are the API paths only an admin may use, reading included. Roles
// on a project are judged per project instead (CanManageProject).
var adminOnly = []string{"/api/v1/accounts", "/api/v1/audit", "/api/v1/tags/rename", "/api/v1/tags/merge", "/api/v1/tags/remove"}

// RouteAllowed reports whether an account with globalRole may call method on
// the API path (already cleaned). Account management is admin-only; anything
// else is readable by every role and writable by tech and admin.
func RouteAllowed(globalRole, method, path string) bool {
	for _, p := range adminOnly {
		if path == p || strings.HasPrefix(path, p+"/") {
			return globalRole == models.RoleAdmin
		}
	}
	if method == http.MethodGet || method == http.MethodHead || (method == http.MethodPut && (path == "/api/v1/me" || path == "/api/v1/me/last-seen-version")) {
		return true
	}
	return canWrite(globalRole)
}
