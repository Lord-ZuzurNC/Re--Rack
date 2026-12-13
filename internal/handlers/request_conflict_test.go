package handlers

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

func TestRequestRejectionReason(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	filer := a.user("filer@example.com", models.RoleTech, map[uint]string{uint(s.projA): models.RoleEngineer})
	lead := a.user("lead@example.com", models.RoleTech, map[uint]string{uint(s.projA): models.RoleProjectManager})
	id := a.asUser(filer, 201, "POST", "/api/v1/requests", posReq(s.projA, s.four, srv5)).json["id"]
	path := fmt.Sprintf("/api/v1/requests/%v", id)
	const reason = "Delivery cancelled"
	rejected := a.asUser(lead, 200, "POST", path+"/reject", `{"reason":" Delivery cancelled "}`).json
	read := a.asUser(filer, 200, "GET", path, "").json
	var stored models.Request
	if err := a.gdb.First(&stored, uint(id.(float64))).Error; err != nil {
		t.Fatal(err)
	}
	if rejected["rejection_reason"] != reason || read["rejection_reason"] != reason || stored.RejectionReason != reason {
		t.Fatalf("rejection reason: response %v, detail %v, stored %q", rejected["rejection_reason"], read["rejection_reason"], stored.RejectionReason)
	}
	list := a.as(filer.token, "GET", "/api/v1/requests", "")
	if list.code != 200 || !strings.Contains(list.body, `"rejection_reason":"Delivery cancelled"`) {
		t.Fatalf("list = %d %s", list.code, list.body)
	}
}

func TestApproveWithRejections(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	filer := a.user("filer@example.com", models.RoleTech, map[uint]string{uint(s.projA): models.RoleEngineer})
	lead := a.user("lead@example.com", models.RoleTech, map[uint]string{uint(s.projA): models.RoleProjectManager})
	file := func(body string) any {
		return a.asUser(filer, 201, "POST", "/api/v1/requests", posReq(s.projA, s.four, body)).json["id"]
	}
	winner := file(srv5)
	loser := file(strings.Replace(srv5, `"u_position":5`, `"u_position":6`, 1))
	unrelated := file(strings.Replace(srv5, `"u_position":5`, `"u_position":15`, 1))
	path := func(id any) string { return fmt.Sprintf("/api/v1/requests/%v", id) }
	read := func(id any) map[string]any { return a.asUser(filer, 200, "GET", path(id), "").json }

	// The first requested rejection is written before the second fails.
	a.asUser(lead, 409, "POST", path(winner)+"/approve", fmt.Sprintf(`{"reject_ids":[%v,%v]}`, loser, unrelated))
	for _, id := range []any{winner, loser, unrelated} {
		if got := read(id); got["status"] != "pending" || got["rejection_reason"] != "" {
			t.Fatalf("after rollback #%v = %v", id, got)
		}
	}
	if n := a.count(&models.Server{}, "1 = 1"); n != 0 {
		t.Fatalf("after rollback %d servers", n)
	}

	a.asUser(lead, 200, "POST", path(winner)+"/approve", fmt.Sprintf(`{"reject_ids":[%v]}`, loser))
	if got := read(winner); got["status"] != "approved" || got["item_id"] == nil {
		t.Fatalf("winner = %v", got)
	}
	if got := read(loser); got["status"] != "rejected" || got["rejection_reason"] != fmt.Sprintf("Conflicts with approved #%v", winner) {
		t.Fatalf("loser = %v", got)
	}
	if got := read(unrelated); got["status"] != "pending" || got["blocked_by"] != nil {
		t.Fatalf("unrelated = %v", got)
	}
}
