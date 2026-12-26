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

// TestEngine is the SPEC §5 matrix: every global role crossed with every
// membership shape, checked on the member's project (A) and on another (B):
// filing, deciding a request filed by
// someone else or by the decider itself, overriding a system-engineer's or a
// project-manager's decision, and moving.
func TestEngine(t *testing.T) {
	type on struct{ approve, approveOwn, overrideSE, overridePM, move bool }
	type want struct {
		fileA, fileB bool
		a, b         on
	}
	var (
		none on
		se   = on{approve: true, move: true}
		pm   = on{approve: true, approveOwn: true, overrideSE: true, move: true}
	)
	memberships := []struct {
		name string
		ms   []models.ProjectMembership
		// what a tech or admin gets with these memberships
		want want
	}{
		{"no membership", nil, want{false, false, none, none}},
		{"engineer on A", []models.ProjectMembership{member(self, projectA, models.RoleEngineer)},
			want{true, false, none, none}},
		{"system-engineer on A", []models.ProjectMembership{member(self, projectA, models.RoleSystemEngineer)},
			want{true, false, se, none}},
		{"project-manager on A", []models.ProjectMembership{member(self, projectA, models.RoleProjectManager)},
			want{true, false, pm, none}},
		{"project-manager on A, engineer on B", []models.ProjectMembership{
			member(self, projectA, models.RoleProjectManager), member(self, projectB, models.RoleEngineer)},
			want{true, true, pm, none}},
		{"system-engineer on B only", []models.ProjectMembership{member(self, projectB, models.RoleSystemEngineer)},
			want{false, true, none, se}},
		{"another account is project-manager on A", []models.ProjectMembership{member(other, projectA, models.RoleProjectManager)},
			want{false, false, none, none}},
		{"unknown project role on A", []models.ProjectMembership{member(self, projectA, "owner")},
			want{false, false, none, none}},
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
					CanFile(a, m.ms, projectA), CanFile(a, m.ms, projectB),
					check(projectA), check(projectB),
				}
				if got != w {
					t.Errorf("got %+v, want %+v", got, w)
				}
			})
		}
	}
}

// TestCanMoveUnowned: an internal rack or server (project 0) is moved by whoever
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

// TestCanDeleteContainer: the six spatial containers take an admin; the rest,
// power-socket included, pass to the project rules.
func TestCanDeleteContainer(t *testing.T) {
	admin := models.Account{GlobalRole: models.RoleAdmin}
	tech := models.Account{GlobalRole: models.RoleTech}
	for _, k := range []models.Kind{models.KindBuilding, models.KindFloor, models.KindRoom, models.KindRackSpace, models.KindTable, models.KindStockArea} {
		if !CanDeleteContainer(admin, k) || CanDeleteContainer(tech, k) {
			t.Errorf("%s: admin %v, tech %v; want only the admin", k, CanDeleteContainer(admin, k), CanDeleteContainer(tech, k))
		}
	}
	for _, k := range []models.Kind{models.KindPowerSocket, models.KindRack, models.KindServer, models.KindPowerSupply} {
		if !CanDeleteContainer(tech, k) {
			t.Errorf("%s: tech refused, want it judged on its project instead", k)
		}
	}
}

// TestCanLand: into a rack, an item lands only in its own project's, else in
// one tagged internal carrying exactly "<its tag>::srv"; any other container
// belongs to no project and takes it.
func TestCanLand(t *testing.T) {
	p := models.Project{ID: projectA, Tag: "a"}
	in := models.TagInternal
	for _, tt := range []struct {
		name string
		k    models.Kind
		dest uint
		tags []string
		want bool
	}{
		{"own rack", models.KindRack, projectA, nil, true},
		{"other rack", models.KindRack, 9, nil, false},
		{"internal rack with a::srv", models.KindRack, 0, []string{"x", in, "a::srv"}, true},
		{"internal rack, other relations", models.KindRack, 0, []string{in, "b::srv", "a::vm", "a"}, false},
		{"a::srv, rack not internal", models.KindRack, 9, []string{"a::srv"}, false},
		{"internal only", models.KindRack, 0, []string{in}, false},
		{"a::srv only", models.KindRack, 0, []string{"a::srv"}, false},
		{"stock-area", models.KindStockArea, 0, nil, true},
		{"rack-space", models.KindRackSpace, 0, []string{"b::srv"}, true},
		{"table", models.KindTable, 0, nil, true},
		{"power-socket", models.KindPowerSocket, 0, nil, true},
	} {
		if got := CanLand(p, tt.k, tt.dest, tt.tags); got != tt.want {
			t.Errorf("%s: CanLand = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestCanFileOwnOnly: no project but the filer's own, whatever role they hold
// elsewhere; a membership row for another account counts for nothing.
func TestCanFileOwnOnly(t *testing.T) {
	ms := []models.ProjectMembership{member(self, projectA, models.RoleProjectManager), member(other, projectB, models.RoleEngineer)}
	for _, role := range []string{models.RoleTech, models.RoleAdmin} {
		a := models.Account{ID: self, GlobalRole: role}
		if !CanFile(a, ms, projectA) || CanFile(a, ms, projectB) || CanFile(a, ms, 0) {
			t.Errorf("%s: CanFile own/other/none = %v %v %v, want true false false", role, CanFile(a, ms, projectA), CanFile(a, ms, projectB), CanFile(a, ms, 0))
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

// TestCanTarget: a request targets its project's own rack, or any internal
// one, relation or not; never another project's.
func TestCanTarget(t *testing.T) {
	p := models.Project{ID: projectA, Tag: "a"}
	in := models.TagInternal
	for _, tt := range []struct {
		name string
		dest uint
		tags []string
		want bool
	}{
		{"own rack", projectA, nil, true},
		{"other rack", 9, nil, false},
		{"other rack, a::srv", 9, []string{"a::srv"}, false},
		{"internal rack", 0, []string{in}, true},
		{"internal rack with a::srv", 0, []string{in, "a::srv"}, true},
		{"internal rack, other relations", 0, []string{in, "b::srv"}, true},
		{"no project, not internal", 0, []string{"a::srv"}, false},
	} {
		if got := CanTarget(p, tt.dest, tt.tags); got != tt.want {
			t.Errorf("%s: CanTarget = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestCanTag (SPEC §4): internal is admin-only; a relation tag, no one by
// hand (approval writes it, SPEC §6); any other tag, whoever may write.
func TestCanTag(t *testing.T) {
	type want struct{ viewer, tech, admin, unknown bool }
	accs := []models.Account{{GlobalRole: models.RoleViewer}, {GlobalRole: models.RoleTech}, {GlobalRole: models.RoleAdmin}, {GlobalRole: "root"}}
	for _, tt := range []struct {
		tag  string
		want want
	}{
		{models.TagInternal, want{admin: true}},
		{"noc", want{tech: true, admin: true}},
		{"Internal", want{tech: true, admin: true}},
		{"a::srv", want{}},
		{"a::vm", want{}},
		{"::vm", want{}},
	} {
		var got want
		for i, p := range []*bool{&got.viewer, &got.tech, &got.admin, &got.unknown} {
			*p = CanTag(accs[i], tt.tag)
		}
		if got != tt.want {
			t.Errorf("%q: got %+v, want %+v", tt.tag, got, tt.want)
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
		{"GET", "/api/v1/audit", want{false, false, true}},
		// Roles on a project: judged per project (CanManageProject), routed as any write.
		{"GET", "/api/v1/project-memberships", want{true, true, true}},
		{"POST", "/api/v1/project-memberships", want{false, true, true}},
		{"DELETE", "/api/v1/project-memberships/2", want{false, true, true}},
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

// TestCanPlan: a milestone-event of A is written by an admin (no role needed),
// or by a system-engineer or project-manager of A: never an engineer, a lead
// of B, or a viewer whatever its memberships say.
func TestCanPlan(t *testing.T) {
	for _, tt := range []struct {
		name string
		role string
		ms   []models.ProjectMembership
		want bool
	}{
		{"admin, no role", models.RoleAdmin, nil, true},
		{"tech, no role", models.RoleTech, nil, false},
		{"engineer of A", models.RoleTech, []models.ProjectMembership{member(self, projectA, models.RoleEngineer)}, false},
		{"system-engineer of A", models.RoleTech, []models.ProjectMembership{member(self, projectA, models.RoleSystemEngineer)}, true},
		{"project-manager of A", models.RoleTech, []models.ProjectMembership{member(self, projectA, models.RoleProjectManager)}, true},
		{"project-manager of B", models.RoleTech, []models.ProjectMembership{member(self, projectB, models.RoleProjectManager)}, false},
		{"viewer listed as project-manager of A", models.RoleViewer, []models.ProjectMembership{member(self, projectA, models.RoleProjectManager)}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := CanPlan(models.Account{ID: self, GlobalRole: tt.role}, tt.ms, projectA); got != tt.want {
				t.Errorf("CanPlan = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestReports is SPEC §12's matrix: a global report is the admins' alone; a
// project-report anyone's with a role on that project, plus the admins; a
// viewer none; scheduling takes a system-engineer or project-manager of the
// project, or an admin, who alone schedules the global scope.
func TestReports(t *testing.T) {
	const global = 0
	for _, tt := range []struct {
		name                         string
		role                         string
		ms                           []models.ProjectMembership
		globalOK, projectOK, otherOK bool // CanReport on global, projectA, projectB
		scheduleGlobal, scheduleA    bool
	}{
		{"admin, no role", models.RoleAdmin, nil, true, true, true, true, true},
		{"tech, no role", models.RoleTech, nil, false, false, false, false, false},
		{"engineer of A", models.RoleTech, []models.ProjectMembership{member(self, projectA, models.RoleEngineer)}, false, true, false, false, false},
		{"system-engineer of A", models.RoleTech, []models.ProjectMembership{member(self, projectA, models.RoleSystemEngineer)}, false, true, false, false, true},
		{"project-manager of A", models.RoleTech, []models.ProjectMembership{member(self, projectA, models.RoleProjectManager)}, false, true, false, false, true},
		{"project-manager of B", models.RoleTech, []models.ProjectMembership{member(self, projectB, models.RoleProjectManager)}, false, false, true, false, false},
		{"someone else's role on A", models.RoleTech, []models.ProjectMembership{member(other, projectA, models.RoleProjectManager)}, false, false, false, false, false},
		{"viewer listed as project-manager of A", models.RoleViewer, []models.ProjectMembership{member(self, projectA, models.RoleProjectManager)}, false, false, false, false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a := models.Account{ID: self, GlobalRole: tt.role}
			if got := [3]bool{CanReport(a, tt.ms, global), CanReport(a, tt.ms, projectA), CanReport(a, tt.ms, projectB)}; got != [3]bool{tt.globalOK, tt.projectOK, tt.otherOK} {
				t.Errorf("CanReport global/A/B = %v", got)
			}
			if got := [2]bool{CanSchedule(a, tt.ms, global), CanSchedule(a, tt.ms, projectA)}; got != [2]bool{tt.scheduleGlobal, tt.scheduleA} {
				t.Errorf("CanSchedule global/A = %v", got)
			}
		})
	}
}

// TestCanWithdraw: a request is deleted by its filer, an admin, or a
// system-engineer or project-manager of its project; no one else, and never
// a viewer, even one that filed it before being demoted.
func TestCanWithdraw(t *testing.T) {
	req := &models.Request{ProjectID: projectA, AccountID: self}
	for _, tt := range []struct {
		name   string
		id     uint
		global string
		role   string // on projectA
		want   bool
	}{
		{"filer, tech", self, models.RoleTech, models.RoleEngineer, true},
		{"filer, no role left", self, models.RoleTech, "", true},
		{"filer, now a viewer", self, models.RoleViewer, "", false},
		{"other engineer", other, models.RoleTech, models.RoleEngineer, false},
		{"other system-engineer", other, models.RoleTech, models.RoleSystemEngineer, true},
		{"other project-manager", other, models.RoleTech, models.RoleProjectManager, true},
		{"other tech, no role", other, models.RoleTech, "", false},
		{"admin, no role", other, models.RoleAdmin, "", true},
		{"viewer", other, models.RoleViewer, "", false},
	} {
		var ms []models.ProjectMembership
		if tt.role != "" {
			ms = append(ms, member(tt.id, projectA, tt.role))
		}
		ms = append(ms, member(tt.id, projectB, models.RoleProjectManager)) // another project's role counts for nothing
		if got := CanWithdraw(models.Account{ID: tt.id, GlobalRole: tt.global}, ms, req); got != tt.want {
			t.Errorf("%s: CanWithdraw = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestCanDeleteReport: a report's creator, an admin, or a system-engineer or
// project-manager of its project deletes it; an engineer who may view it does
// not, and a global one (project 0) has no project to lead.
func TestCanDeleteReport(t *testing.T) {
	const mine, theirs = "me@x.io", "pm@x.io"
	for _, tt := range []struct {
		name    string
		role    string
		ms      []models.ProjectMembership
		by      string
		project uint
		want    bool
	}{
		{"engineer, a PM's report", models.RoleTech, []models.ProjectMembership{member(self, projectA, models.RoleEngineer)}, theirs, projectA, false},
		{"engineer, own report", models.RoleTech, []models.ProjectMembership{member(self, projectA, models.RoleEngineer)}, mine, projectA, true},
		{"engineer, own report, role since lost", models.RoleTech, nil, mine, projectA, true},
		{"system-engineer of A", models.RoleTech, []models.ProjectMembership{member(self, projectA, models.RoleSystemEngineer)}, theirs, projectA, true},
		{"project-manager of A", models.RoleTech, []models.ProjectMembership{member(self, projectA, models.RoleProjectManager)}, theirs, projectA, true},
		{"project-manager of B", models.RoleTech, []models.ProjectMembership{member(self, projectB, models.RoleProjectManager)}, theirs, projectA, false},
		{"another account's project-manager row", models.RoleTech, []models.ProjectMembership{member(other, projectA, models.RoleProjectManager)}, theirs, projectA, false},
		{"system-engineer, a global report", models.RoleTech, []models.ProjectMembership{member(self, projectA, models.RoleSystemEngineer)}, theirs, 0, false},
		{"admin, no role", models.RoleAdmin, nil, theirs, projectA, true},
		{"admin, a global report", models.RoleAdmin, nil, theirs, 0, true},
		{"viewer as system-engineer", models.RoleViewer, []models.ProjectMembership{member(self, projectA, models.RoleSystemEngineer)}, theirs, projectA, false},
	} {
		a := models.Account{ID: self, Email: mine, GlobalRole: tt.role}
		if got := CanDeleteReport(a, tt.ms, tt.by, tt.project); got != tt.want {
			t.Errorf("%s: CanDeleteReport = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestCanCreate(t *testing.T) {
	admin, tech := models.Account{GlobalRole: models.RoleAdmin}, models.Account{GlobalRole: models.RoleTech}
	if !CanCreate(admin, models.KindBuilding) || CanCreate(tech, models.KindBuilding) {
		t.Error("a building takes an admin")
	}
	if !CanCreate(tech, models.KindFloor) || !CanCreate(tech, models.KindRack) {
		t.Error("anything else passes on its kind")
	}
}

func TestCanManageProject(t *testing.T) {
	a := func(id uint, role string) models.Account { return models.Account{ID: id, GlobalRole: role} }
	ms := []models.ProjectMembership{
		{AccountID: 2, ProjectID: 7, Role: models.RoleProjectManager},
		{AccountID: 3, ProjectID: 7, Role: models.RoleSystemEngineer},
		{AccountID: 4, ProjectID: 7, Role: models.RoleProjectManager},
	}
	for _, tt := range []struct {
		who     models.Account
		project uint
		want    bool
	}{
		{a(1, models.RoleAdmin), 7, true},
		{a(1, models.RoleAdmin), 9, true},
		{a(2, models.RoleTech), 7, true},    // its project-manager
		{a(2, models.RoleTech), 9, false},   // another project
		{a(3, models.RoleTech), 7, false},   // a system-engineer
		{a(4, models.RoleViewer), 7, false}, // a viewer holds no role
	} {
		if got := CanManageProject(tt.who, ms, tt.project); got != tt.want {
			t.Errorf("account %d (%s) on project %d = %v, want %v", tt.who.ID, tt.who.GlobalRole, tt.project, got, tt.want)
		}
	}
}

func TestCreatorProjectRole(t *testing.T) {
	for _, global := range models.GlobalRoles {
		t.Run(global, func(t *testing.T) {
			a := models.Account{ID: self, GlobalRole: global}
			role := CreatorProjectRole(a)
			if global == models.RoleTech {
				memberships := []models.ProjectMembership{member(self, projectA, role)}
				if !CanManageProject(a, memberships, projectA) || CanManageProject(a, memberships, projectB) {
					t.Fatalf("creator role %q did not grant management of the new project only", role)
				}
			} else if role != "" {
				t.Fatalf("unexpected creator membership %q", role)
			}
		})
	}
}
