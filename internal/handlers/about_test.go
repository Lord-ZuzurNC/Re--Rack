package handlers

import (
	"net/http"
	"testing"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/db"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/mail"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

func TestPublicMailMode(t *testing.T) {
	a := newAPI(t)
	const path = "/api/v1/auth/mail-mode"
	if r := a.as("", "GET", path, ""); r.code != 200 || r.body != "{\"mail\":true}\n" {
		t.Fatalf("mail on: %d %s", r.code, r.body)
	}
	mux := http.NewServeMux()
	API(mux, a.gdb, mail.LogMailer{})
	a.h = RequireSession(a.gdb, mux)
	if r := a.as("", "GET", path, ""); r.code != 200 || r.body != "{\"mail\":false}\n" {
		t.Fatalf("mail off: %d %s", r.code, r.body)
	}
}

func TestLastSeenVersionUpgradeAndAccountScope(t *testing.T) {
	a := newAPI(t)
	viewer := a.session("viewer@example.com", models.RoleViewer)
	if err := a.gdb.Exec("ALTER TABLE accounts DROP COLUMN last_seen_version").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(a.gdb, &models.Account{}); err != nil {
		t.Fatal(err)
	}
	const me = "/api/v1/me"
	const seen = me + "/last-seen-version"
	const version = `{"version":"0.9.22b"}`
	if r := a.as(viewer, "GET", me, ""); r.code != 200 || r.json["last_seen_version"] != "" {
		t.Fatalf("migrated default: %d %s", r.code, r.body)
	}
	if r := a.as("", "PUT", seen, version); r.code != 401 {
		t.Fatalf("unauthenticated update: %d %s", r.code, r.body)
	}
	if r := a.as(viewer, "PUT", seen, `{"version":"invalid"}`); r.code != 400 {
		t.Fatalf("invalid version: %d %s", r.code, r.body)
	}
	if r := a.as(viewer, "PUT", seen, version); r.code != 204 {
		t.Fatalf("update: %d %s", r.code, r.body)
	}
	if r := a.as(viewer, "GET", me, ""); r.code != 200 || r.json["last_seen_version"] != "0.9.22b" {
		t.Fatalf("updated account: %d %s", r.code, r.body)
	}
	if r := a.do("GET", me, ""); r.code != 200 || r.json["last_seen_version"] != "" {
		t.Fatalf("other account: %d %s", r.code, r.body)
	}
}

func TestSupportAdminAccess(t *testing.T) {
	a := newAPI(t)
	const path = "/api/v1/support/admins"
	if r := a.as("", "GET", path, ""); r.code != 401 {
		t.Fatalf("anonymous access: %d %s", r.code, r.body)
	}
	a.session("retired@example.com", models.RoleAdmin)
	if err := a.gdb.Model(&models.Account{}).Where("email = ?", "retired@example.com").Update("deactivated", true).Error; err != nil {
		t.Fatal(err)
	}
	if err := a.gdb.Model(&models.Account{}).Where("email = ?", "admin@example.com").Update("display_name", "Instance Admin").Error; err != nil {
		t.Fatal(err)
	}
	for _, role := range models.GlobalRoles {
		token := a.token
		if role != models.RoleAdmin {
			token = a.session(role+"@example.com", role)
		}
		if r := a.as(token, "GET", path, ""); r.code != 200 || r.body != "[{\"display_name\":\"Instance Admin\",\"email\":\"admin@example.com\"}]\n" {
			t.Errorf("%s access: %d %s", role, r.code, r.body)
		}
	}
}
