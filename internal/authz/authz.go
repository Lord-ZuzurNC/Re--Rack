// Package authz holds the permission rules of DESIGN §5 as pure functions.
package authz

import (
	"net/http"
	"strings"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// CanFile reports whether a may file a request. Any non-viewer may, against
// any project, member or not.
func CanFile(a models.Account) bool { return canWrite(a.GlobalRole) }

// canWrite is true for the global roles that may change anything: every role
// but viewer, listed explicitly so an unknown role fails closed.
func canWrite(globalRole string) bool {
	return globalRole == models.RoleTech || globalRole == models.RoleAdmin
}

// CanApprove reports whether a may approve a request on projectID: only a
// system-engineer or project-manager of that very project. No global role,
// admin included, overrides this.
func CanApprove(a models.Account, memberships []models.ProjectMembership, projectID uint) bool {
	r := projectRole(a, memberships, projectID)
	return r == models.RoleSystemEngineer || r == models.RoleProjectManager
}

// CanMove reports whether a may modify a request on projectID (move items):
// only a project-manager of that project.
func CanMove(a models.Account, memberships []models.ProjectMembership, projectID uint) bool {
	return projectRole(a, memberships, projectID) == models.RoleProjectManager
}

// projectRole is a's role on projectID, or "" when it has none. A viewer has
// none whatever the memberships say.
func projectRole(a models.Account, memberships []models.ProjectMembership, projectID uint) string {
	if !CanFile(a) {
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
