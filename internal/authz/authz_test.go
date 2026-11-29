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
// membership shape, checked on the member's project (A) and on another (B):
// filing with B untagged and tagged internal, deciding a request filed by
// someone else or by the decider itself, overriding a system-engineer's or a
// project-manager's decision, and moving.
func TestEngine(t *testing.T) {
	type on struct{ approve, approveOwn, overrideSE, overridePM, move bool }
	type want struct {
		fileA, fileB, fileInternalB bool
		a, b                        on
	}
	var (
		none     on
		se       = on{approve: true, move: true}
		pm       = on{approve: true, approveOwn: true, overrideSE: true, move: true}
		internal = []string{"b", TagInternal}
	)
	memberships := []struct {
		name string
		ms   []models.ProjectMembership
		// what a tech or admin gets with these memberships
		want want
	}{
		{"no membership", nil, want{false, false, true, none, none}},
		{"engineer on A", []models.ProjectMembership{member(self, projectA, models.RoleEngineer)},
			want{true, false, true, none, none}},
		{"system-engineer on A", []models.ProjectMembership{member(self, projectA, models.RoleSystemEngineer)},
			want{true, false, true, se, none}},
		{"project-manager on A", []models.ProjectMembership{member(self, projectA, models.RoleProjectManager)},
			want{true, false, true, pm, none}},
		{"project-manager on A, engineer on B", []models.ProjectMembership{
			member(self, projectA, models.RoleProjectManager), member(self, projectB, models.RoleEngineer)},
			want{true, true, true, pm, none}},
		{"system-engineer on B only", []models.ProjectMembership{member(self, projectB, models.RoleSystemEngineer)},
			want{false, true, true, none, se}},
		{"another account is project-manager on A", []models.ProjectMembership{member(other, projectA, models.RoleProjectManager)},
			want{false, false, true, none, none}},
		{"unknown project role on A", []models.ProjectMembership{member(self, projectA, "owner")},
			want{false, false, true, none, none}},
	}
	for _, role := range []string{models.RoleViewer, models.RoleTech, models.RoleAdmin, "", "root"} {
		for _, m := range memberships {
			t.Run(fmt.Sprintf("%q/%s", role, m.name), func(t *testing.T) {
				a := models.Account{ID: self, GlobalRole: role}
				w := m.want
				if role != models.RoleTech && role != models.RoleAdmin {
					w = want{} // a viewer (or a role the engine does not know) gets nothing
				}
				if role == models.RoleAdmin {
					w.a.move, w.b.move = true, true // an admin moves anything, roles or not
				}
				check := func(p uint) on {
					return on{
						CanApprove(a, m.ms, p, other), CanApprove(a, m.ms, p, self),
						CanOverride(a, m.ms, p, models.RoleSystemEngineer), CanOverride(a, m.ms, p, models.RoleProjectManager),
						CanMove(a, m.ms, p),
					}
				}
				got := want{
					CanFile(a, m.ms, projectA, nil), CanFile(a, m.ms, projectB, nil), CanFile(a, m.ms, projectB, internal),
					check(projectA), check(projectB),
				}
				if got != w {
					t.Errorf("got %+v, want %+v", got, w)
				}
			})
		}
	}
}

// TestCanMoveUnowned: an item no project owns (project 0) is moved by whoever
// may write, project roles aside; never by a viewer or an unknown role.
func TestCanMoveUnowned(t *testing.T) {
	ms := []models.ProjectMembership{member(self, projectA, models.RoleSystemEngineer)}
	for role, want := range map[string]bool{models.RoleViewer: false, models.RoleTech: true, models.RoleAdmin: true, "": false, "root": false} {
		a := models.Account{ID: self, GlobalRole: role}
		if got := CanMove(a, nil, 0); got != want {
			t.Errorf("%q, no role: CanMove unowned = %v, want %v", role, got, want)
		}
		if got := CanMove(a, ms, 0); got != want {
			t.Errorf("%q, system-engineer elsewhere: CanMove unowned = %v, want %v", role, got, want)
		}
	}
}

// TestCanLand: an item lands in its own project's containers; elsewhere only
// in an internal project's rack carrying exactly "<its tag>::srv".
func TestCanLand(t *testing.T) {
	p := models.Project{ID: projectA, Tag: "a"}
	in := []string{"b", TagInternal}
	for _, tt := range []struct {
		name        string
		k           models.Kind
		dest        uint
		pTags, tags []string
		want        bool
	}{
		{"own rack", models.KindRack, projectA, nil, nil, true},
		{"own stock-area", models.KindStockArea, projectA, nil, nil, true},
		{"other rack", models.KindRack, 9, nil, nil, false},
		{"unowned rack", models.KindRack, 0, nil, nil, false},
		{"internal rack with a::srv", models.KindRack, 9, in, []string{"x", "a::srv"}, true},
		{"internal rack, other relation", models.KindRack, 9, in, []string{"b::srv", "a::vm", "a"}, false},
		{"a::srv, project not internal", models.KindRack, 9, []string{"b"}, []string{"a::srv"}, false},
		{"a::srv, only the rack internal", models.KindRack, 9, nil, []string{TagInternal, "a::srv"}, false},
		{"internal stock-area with a::srv", models.KindStockArea, 9, in, []string{"a::srv"}, false},
		{"internal rack-space with a::srv", models.KindRackSpace, 9, in, []string{"a::srv"}, false},
	} {
		if got := CanLand(p, tt.k, tt.dest, tt.pTags, tt.tags); got != tt.want {
			t.Errorf("%s: CanLand = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestCanFileTags: only the exact tag internal opens a project to non-members.
func TestCanFileTags(t *testing.T) {
	a := models.Account{ID: self, GlobalRole: models.RoleTech}
	for _, tags := range [][]string{nil, {}, {"Internal"}, {"internal::vm"}, {" internal"}, {"it", "noc"}} {
		if CanFile(a, nil, projectA, tags) {
			t.Errorf("tags %q let a non-member file", tags)
		}
	}
}

// TestCanOverrideRoles: only a system-engineer's decision can be redone; one
// recorded with no or another role cannot.
func TestCanOverrideRoles(t *testing.T) {
	a := models.Account{ID: self, GlobalRole: models.RoleTech}
	ms := []models.ProjectMembership{member(self, projectA, models.RoleProjectManager)}
	for _, by := range []string{"", models.RoleEngineer, models.RoleProjectManager, "owner"} {
		if CanOverride(a, ms, projectA, by) {
			t.Errorf("a project-manager may override a decision by %q", by)
		}
	}
}

// TestCanDecide: CanApprove for a pending request, CanOverride once decided.
func TestCanDecide(t *testing.T) {
	ms := []models.ProjectMembership{member(self, projectA, models.RoleSystemEngineer), member(other, projectA, models.RoleProjectManager)}
	seAcc := models.Account{ID: self, GlobalRole: models.RoleTech}
	pmAcc := models.Account{ID: other, GlobalRole: models.RoleTech}
	req := func(status string, requester uint, by string) *models.Request {
		return &models.Request{ProjectID: projectA, AccountID: requester, Status: status, DecidedByRole: by}
	}
	for _, tt := range []struct {
		name   string
		req    *models.Request
		se, pm bool
	}{
		{"pending, filed by a third", req(models.StatusPending, 9, ""), true, true},
		{"pending, filed by the system-engineer", req(models.StatusPending, self, ""), false, true},
		{"pending, filed by the project-manager", req(models.StatusPending, other, ""), true, true},
		{"approved by a system-engineer", req(models.StatusApproved, 9, models.RoleSystemEngineer), false, true},
		{"rejected by a system-engineer", req(models.StatusRejected, 9, models.RoleSystemEngineer), false, true},
		{"approved by a project-manager", req(models.StatusApproved, 9, models.RoleProjectManager), false, false},
		{"rejected by a project-manager", req(models.StatusRejected, 9, models.RoleProjectManager), false, false},
		{"pending on another project", &models.Request{ProjectID: projectB, AccountID: 9, Status: models.StatusPending}, false, false},
	} {
		if se, pm := CanDecide(seAcc, ms, tt.req), CanDecide(pmAcc, ms, tt.req); se != tt.se || pm != tt.pm {
			t.Errorf("%s: system-engineer %v, project-manager %v, want %v, %v", tt.name, se, pm, tt.se, tt.pm)
		}
	}
}

// TestCanTag: internal on a rack is admin-only; every other (kind, tag) is
// open to whoever may write.
func TestCanTag(t *testing.T) {
	type want struct{ viewer, tech, admin, unknown bool }
	open := want{false, true, true, false}
	for _, tt := range []struct {
		kind models.Kind
		tag  string
		want want
	}{
		{models.KindRack, TagInternal, want{false, false, true, false}},
		{models.KindRack, "noc", open},
		{models.KindRack, "acme::srv", open},
		{models.KindProject, TagInternal, open},
		{models.KindServer, TagInternal, open},
		{models.KindRackSpace, TagInternal, open},
		{models.KindRoom, TagInternal, open},
	} {
		acc := func(role string) models.Account { return models.Account{ID: self, GlobalRole: role} }
		got := want{
			CanTag(acc(models.RoleViewer), tt.kind, tt.tag), CanTag(acc(models.RoleTech), tt.kind, tt.tag),
			CanTag(acc(models.RoleAdmin), tt.kind, tt.tag), CanTag(acc("root"), tt.kind, tt.tag),
		}
		if got != tt.want {
			t.Errorf("%s %q: got %+v, want %+v", tt.kind, tt.tag, got, tt.want)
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
