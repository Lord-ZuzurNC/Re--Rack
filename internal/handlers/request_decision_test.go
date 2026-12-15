package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

func TestDecisionDetails(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	project := uint(s.projA)
	se := a.user("first@example.com", models.RoleTech, map[uint]string{project: models.RoleSystemEngineer})
	pm := a.user("final@example.com", models.RoleTech, map[uint]string{project: models.RoleProjectManager})
	other := a.user("reader@example.com", models.RoleViewer, nil)
	a.asUser(se, 200, "PUT", "/api/v1/me", `{"display_name":"First Decider"}`)
	a.asUser(pm, 200, "PUT", "/api/v1/me", `{"display_name":"Final Decider"}`)
	accountPath := fmt.Sprintf("/api/v1/accounts/%d", se.acc.ID)
	if msg := fmt.Sprint(a.must(409, "DELETE", accountPath, "").json["error"]); !strings.Contains(msg, `First Decider holds a project role on "A". Remove their project roles`) {
		t.Errorf("account with a project role: %s", msg)
	}
	file := func(u user) response {
		return a.asUser(u, 201, "POST", "/api/v1/requests", spaceReq(s.projA, s.rs1))
	}
	pending := file(se).json
	path := fmt.Sprintf("/api/v1/requests/%v", pending["id"])
	if pending["previous_decision"] != nil || !strings.Contains(fmt.Sprint(pending["decision_reason"]), "another system engineer") {
		t.Errorf("filer's pending request = %v", pending)
	}
	if reason := a.asUser(other, 200, "GET", path, "").json["decision_reason"]; !strings.Contains(fmt.Sprint(reason), "Awaiting a system engineer or project manager") {
		t.Errorf("viewer reason = %v", reason)
	}

	// A system engineer decides a colleague's request. A manager can override it.
	target := file(pm).json
	path = fmt.Sprintf("/api/v1/requests/%v", target["id"])
	first := a.asUser(se, 200, "POST", path+"/reject", "").json
	if first["previous_decision"] != nil || first["approver"] != "First Decider" {
		t.Errorf("first decision = %v", first)
	}
	if reason := a.asUser(other, 200, "GET", path, "").json["decision_reason"]; !strings.Contains(fmt.Sprint(reason), "Only a project manager") {
		t.Errorf("override reason = %v", reason)
	}
	final := a.asUser(pm, 200, "POST", path+"/approve", "").json
	reloaded := a.asUser(other, 200, "GET", path, "").json
	for _, row := range []map[string]any{final, reloaded} {
		prior, ok := row["previous_decision"].(map[string]any)
		if !ok || prior["status"] != "rejected" || prior["decided_by"] != float64(se.acc.ID) ||
			prior["decided_at"] == nil || prior["decided_at"] != first["decided_at"] || prior["approver"] != "First Decider" {
			t.Errorf("prior decision = %v, first decision = %v", row["previous_decision"], first)
		}
		if row["approver"] != "Final Decider" || row["can_approve"] != false ||
			!strings.Contains(fmt.Sprint(row["decision_reason"]), "final") {
			t.Errorf("final decision = %v", row)
		}
	}
	// The prior decision alone is account history and must retain its author.
	path = fmt.Sprintf("/api/v1/requests/%v", pending["id"])
	a.asUser(se, 204, "DELETE", path, "")
	a.must(204, "DELETE", fmt.Sprintf("/api/v1/project-memberships/%d", se.ms[0].ID), "")
	deletion := a.must(409, "DELETE", accountPath, "")
	if !strings.Contains(deletion.body, "First Decider has history (1 decided request)") {
		t.Errorf("prior decider deletion = %s", deletion.body)
	}
}

func TestRequestFilingFieldRefusals(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	eng := a.user("eng@example.com", models.RoleTech, map[uint]string{uint(s.projA): models.RoleEngineer})
	for _, tc := range []struct {
		body string
		code int
		want string
	}{
		{spaceReq(0, s.rs1), 422, "Choose a project"},
		{spaceReq(s.projB, s.rs1), 403, `ask a project manager of project "B"`},
		{strings.Replace(spaceReq(s.projA, s.rs1), "2099-01-01", "2000-01-01", 1), 422, "Choose today or a later date"},
	} {
		r := a.asUser(eng, tc.code, "POST", "/api/v1/requests", tc.body)
		if msg := fmt.Sprint(r.json["error"]); !strings.Contains(msg, tc.want) {
			t.Errorf("filing refusal = %q, want %q", msg, tc.want)
		}
	}
}

func TestProjectRoleRefusals(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	viewer := a.user("viewer@example.com", models.RoleViewer, nil)
	for _, tc := range []struct {
		account, project uint
		want             string
	}{
		{0, uint(s.projA), "Choose an active account"},
		{viewer.acc.ID, uint(s.projA), "viewer@example.com is a viewer. Choose a tech or admin account"},
		{a.user("tech@example.com", models.RoleTech, nil).acc.ID, 999, "Choose an existing project"},
	} {
		body := fmt.Sprintf(`{"account_id":%d,"project_id":%d,"role":"engineer"}`, tc.account, tc.project)
		r := a.must(422, "POST", "/api/v1/project-memberships", body)
		if msg := fmt.Sprint(r.json["error"]); !strings.Contains(msg, tc.want) {
			t.Errorf("project role refusal = %q, want %q", msg, tc.want)
		}
	}
}

func TestChooseConflictingRequest(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	filer := a.user("filer@example.com", models.RoleTech, map[uint]string{uint(s.projA): models.RoleEngineer})
	lead := a.user("lead@example.com", models.RoleTech, map[uint]string{uint(s.projA): models.RoleProjectManager})
	file := func() string {
		return fmt.Sprint(a.asUser(filer, 201, "POST", "/api/v1/requests", posReq(s.projA, s.four, srv5)).json["id"])
	}
	const base = "/api/v1/requests/"
	read := func(id string) map[string]any { return a.asUser(filer, 200, "GET", base+id, "").json }
	first, second, extra := file(), file(), file()
	path := base + second + "/approve"
	body := `{"reject_ids":[` + first + `]}`
	unchanged := func() {
		t.Helper()
		for _, id := range []string{first, second, extra} {
			if row := read(id); row["status"] != "pending" || row["decided_at"] != nil || row["rejection_reason"] != "" {
				t.Fatalf("unexpected decision on #%s: %v", id, row)
			}
		}
		if n := a.count(&models.Server{}, "1 = 1"); n != 0 {
			t.Fatalf("found %d unexpected placeholders", n)
		}
	}

	// A cancellation reaching the handler before the decision must leave both sides intact.
	r := httptest.NewRequest("POST", path, strings.NewReader(body))
	r.SetPathValue("id", second)
	ctx, cancel := context.WithCancel(context.WithValue(r.Context(), accountKey{}, lead.acc))
	cancel()
	if _, _, err := (requests{a.gdb, time.Now}).decide(models.StatusApproved)(r.WithContext(ctx)); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled choice returned %v", err)
	}
	unchanged()

	stale := file()
	a.asUser(filer, 204, "DELETE", base+stale, "")
	a.asUser(lead, 409, "POST", path, `{"reject_ids":[`+stale+`]}`)
	unchanged()

	// A peer decided elsewhere invalidates the whole choice, including the first rejection.
	stale = file()
	a.asUser(lead, 200, "POST", base+stale+"/reject", `{"reason":"Withdrawn by team"}`)
	a.asUser(lead, 409, "POST", path, `{"reject_ids":[`+first+","+stale+`]}`)
	unchanged()
	if row := read(stale); row["rejection_reason"] != "Withdrawn by team" {
		t.Fatalf("overwrote prior rejection: %v", row)
	}

	// Choose the later request. Only the named peer is rejected.
	a.asUser(lead, 200, "POST", path, body)
	winner, loser, pending := read(second), read(first), read(extra)
	if winner["status"] != "approved" || winner["item_id"] == nil ||
		loser["status"] != "rejected" || loser["rejection_reason"] != "Conflicts with approved #"+second ||
		loser["decided_at"] != winner["decided_at"] || pending["status"] != "pending" || fmt.Sprint(pending["blocked_by"]) != second {
		t.Fatalf("choice: winner %v, loser %v, extra %v", winner, loser, pending)
	}
}
