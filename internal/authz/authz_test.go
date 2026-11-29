package authz

import (
	"fmt"
	"testing"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

const (
	projectA uint = 1
	projectB uint = 2
	self     uint = 7
	other    uint = 8
)

func member(account, project uint, role string) models.ProjectMembership {
	return models.ProjectMembership{AccountID: account, ProjectID: project, Role: role}
}

// TestEngine is the DESIGN §5 matrix: every global role crossed with every
// membership shape, checked on the member's project (A) and on another (B).
func TestEngine(t *testing.T) {
	type want struct{ file, approveA, moveA, approveB, moveB bool }
	memberships := []struct {
		name string
		ms   []models.ProjectMembership
		// what a tech or admin gets with these memberships
		want want
	}{
		{"no membership", nil, want{true, false, false, false, false}},
		{"engineer on A", []models.ProjectMembership{member(self, projectA, models.RoleEngineer)},
			want{true, false, false, false, false}},
		{"system-engineer on A", []models.ProjectMembership{member(self, projectA, models.RoleSystemEngineer)},
			want{true, true, false, false, false}},
		{"project-manager on A", []models.ProjectMembership{member(self, projectA, models.RoleProjectManager)},
			want{true, true, true, false, false}},
		{"project-manager on A, engineer on B", []models.ProjectMembership{
			member(self, projectA, models.RoleProjectManager), member(self, projectB, models.RoleEngineer)},
			want{true, true, true, false, false}},
		{"system-engineer on B only", []models.ProjectMembership{member(self, projectB, models.RoleSystemEngineer)},
			want{true, false, false, true, false}},
		{"another account is project-manager on A", []models.ProjectMembership{member(other, projectA, models.RoleProjectManager)},
			want{true, false, false, false, false}},
		{"unknown project role on A", []models.ProjectMembership{member(self, projectA, "owner")},
			want{true, false, false, false, false}},
	}
	for _, role := range []string{models.RoleViewer, models.RoleTech, models.RoleAdmin, "", "root"} {
		for _, m := range memberships {
			t.Run(fmt.Sprintf("%q/%s", role, m.name), func(t *testing.T) {
				a := models.Account{ID: self, GlobalRole: role}
				w := m.want
				if role != models.RoleTech && role != models.RoleAdmin {
					w = want{} // a viewer (or a role the engine does not know) gets nothing
				}
				got := want{
					CanFile(a),
					CanApprove(a, m.ms, projectA), CanMove(a, m.ms, projectA),
					CanApprove(a, m.ms, projectB), CanMove(a, m.ms, projectB),
				}
				if got != w {
					t.Errorf("got %+v, want %+v", got, w)
				}
			})
		}
	}
}

func TestRouteAllowed(t *testing.T) {
	type want struct{ viewer, tech, admin bool }
	for _, tt := range []struct {
		method, path string
		want         want
	}{
		{"GET", "/api/v1/buildings", want{true, true, true}},
		{"HEAD", "/api/v1/buildings", want{true, true, true}},
		{"GET", "/api/v1/racks/3", want{true, true, true}},
		{"POST", "/api/v1/buildings", want{false, true, true}},
		{"PUT", "/api/v1/racks/3", want{false, true, true}},
		{"PATCH", "/api/v1/racks/3", want{false, true, true}},
		{"DELETE", "/api/v1/racks/3", want{false, true, true}},
		{"OPTIONS", "/api/v1/racks", want{false, true, true}},
		{"GET", "/api/v1/accounts", want{false, false, true}},
		{"GET", "/api/v1/accounts/1", want{false, false, true}},
		{"POST", "/api/v1/accounts", want{false, false, true}},
		{"PUT", "/api/v1/accounts/1", want{false, false, true}},
		{"DELETE", "/api/v1/accounts/1", want{false, false, true}},
		{"GET", "/api/v1/project-memberships", want{false, false, true}},
		{"POST", "/api/v1/project-memberships", want{false, false, true}},
		{"DELETE", "/api/v1/project-memberships/2", want{false, false, true}},
		// Only whole path segments are admin-only.
		{"GET", "/api/v1/accountsx", want{true, true, true}},
		{"POST", "/api/v1/accountsx", want{false, true, true}},
	} {
		got := want{
			RouteAllowed(models.RoleViewer, tt.method, tt.path),
			RouteAllowed(models.RoleTech, tt.method, tt.path),
			RouteAllowed(models.RoleAdmin, tt.method, tt.path),
		}
		if got != tt.want {
			t.Errorf("%s %s: got %+v, want %+v", tt.method, tt.path, got, tt.want)
		}
	}
	if RouteAllowed("root", "POST", "/api/v1/buildings") || RouteAllowed("", "DELETE", "/api/v1/racks/1") {
		t.Error("an unknown global role may mutate")
	}
}
