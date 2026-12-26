package handlers

import (
	"errors"
	"fmt"
	"testing"

	"gorm.io/gorm"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// failAudit makes every audit write matching match fail, leaving other writes alone.
func (a *api) failAudit(match func(*models.AuditEvent) bool) {
	a.t.Helper()
	if err := a.gdb.Callback().Create().Before("gorm:create").Register("fail-audit-"+a.t.Name(), func(d *gorm.DB) {
		if e, ok := d.Statement.Dest.(*models.AuditEvent); ok && match(e) {
			d.AddError(errors.New("audit store down"))
		}
	}); err != nil {
		a.t.Fatal(err)
	}
}

// The creator's automatic role is audited in the same transaction: if that
// audit fails, neither the project, the role nor the project's audit remain.
func TestAuditFailureRollsBackCreatorRole(t *testing.T) {
	a := newAPI(t)
	tech := a.user("creator@example.com", models.RoleTech, nil)
	events := a.events()
	a.failAudit(func(e *models.AuditEvent) bool { return e.TargetKind == models.KindProjectMembership })
	if r := a.as(tech.token, "POST", "/api/v1/projects", `{"project_code":"A","project_name":"Delivery","color":"red"}`); r.code != 500 {
		t.Fatalf("create with role audit down = %d %s", r.code, r.body)
	}
	if n := a.count(&models.Project{}, "1 = 1"); n != 0 {
		t.Errorf("project committed without its role audit: %d", n)
	}
	if n := a.count(&models.ProjectMembership{}, "1 = 1"); n != 0 {
		t.Errorf("creator role committed without its audit: %d", n)
	}
	if a.events() != events {
		t.Error("the project's audit event outlived the rollback")
	}
}

// Closing a project fails as a whole when its audit cannot be written.
func TestAuditFailureRollsBackProjectClose(t *testing.T) {
	a := newAPI(t)
	id := a.create("projects", `{"project_code":"A","project_name":"Delivery","color":"red"}`)
	a.failAudit(func(e *models.AuditEvent) bool {
		return e.Action == "update" && e.TargetKind == models.KindProject && e.TargetID == uint(id)
	})
	if r := a.do("PATCH", fmt.Sprintf("/api/v1/projects/%d/closed", id), `{"closed":true}`); r.code != 500 {
		t.Fatalf("close with audit down = %d %s", r.code, r.body)
	}
	var p models.Project
	if err := a.gdb.First(&p, id).Error; err != nil || p.Closed {
		t.Errorf("close committed without its audit: closed=%v err=%v", p.Closed, err)
	}
}
