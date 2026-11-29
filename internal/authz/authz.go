// Package authz holds the permission rules of DESIGN §5 as pure functions.
package authz

import (
	"net/http"
	"slices"
	"strings"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// TagInternal is the shared tag of internally-owned projects (DESIGN §4).
const TagInternal = "internal"

// CanFile reports whether a may file a request against projectID, whose tags
// are projectTags: never a viewer; else a holder of any project role on it, or
// anyone when that project is tagged internal.
func CanFile(a models.Account, memberships []models.ProjectMembership, projectID uint, projectTags []string) bool {
	return slices.Contains(models.ProjectRoles, ProjectRole(a, memberships, projectID)) ||
		canWrite(a.GlobalRole) && slices.Contains(projectTags, TagInternal)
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

// CanMove reports whether a may move an item whose effective project is
// projectID (0: none): an admin always; else a system-engineer or
// project-manager of that project, whoever moved it last; an item no project
// owns, anyone who may write.
func CanMove(a models.Account, memberships []models.ProjectMembership, projectID uint) bool {
	if a.GlobalRole == models.RoleAdmin {
		return true
	}
	if projectID == 0 {
		return canWrite(a.GlobalRole)
	}
	r := ProjectRole(a, memberships, projectID)
	return r == models.RoleSystemEngineer || r == models.RoleProjectManager
}

// CanLand reports whether an item of project p may be moved into a container
// of kind k whose effective project is destProject (0: none), tagged
// destProjectTags, the container itself tagged destTags: a container of p
// itself; else only a rack of a project tagged internal carrying the relation
// tag "<p's tag>::srv" (DESIGN §4). No other container kind has a landing
// relation.
func CanLand(p models.Project, k models.Kind, destProject uint, destProjectTags, destTags []string) bool {
	return destProject == p.ID || k == models.KindRack &&
		slices.Contains(destProjectTags, TagInternal) && slices.Contains(destTags, p.Tag+"::srv")
}

// CanTag reports whether a may add tag to an item of kind k: anyone who may
// write, except that only an admin tags a rack internal (DESIGN §4).
func CanTag(a models.Account, k models.Kind, tag string) bool {
	if k == models.KindRack && tag == TagInternal {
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

// adminOnly are the API paths only an admin may use, reading included.
var adminOnly = []string{"/api/v1/accounts", "/api/v1/project-memberships"}

// RouteAllowed reports whether an account with globalRole may call method on
// the API path (already cleaned). Account management is admin-only; anything
// else is readable by every role and writable by tech and admin.
func RouteAllowed(globalRole, method, path string) bool {
	for _, p := range adminOnly {
		if path == p || strings.HasPrefix(path, p+"/") {
			return globalRole == models.RoleAdmin
		}
	}
	if method == http.MethodGet || method == http.MethodHead {
		return true
	}
	return canWrite(globalRole)
}
