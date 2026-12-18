package handlers

import (
	"encoding/json"
	"testing"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

func TestNotificationsListLatest200(t *testing.T) {
	a := newAPI(t)
	a.session("someone@example.com", models.RoleViewer)
	rows := make([]models.Notification, 207)
	for i := range rows {
		rows[i] = models.Notification{AccountID: 1, Trigger: "power-alert", ObjectKind: models.KindPowerSupply, ObjectID: 1}
		if i >= 205 {
			rows[i].AccountID = 2
		}
	}
	if err := a.gdb.Create(&rows).Error; err != nil {
		t.Fatal(err)
	}

	r := a.must(200, "GET", "/api/v1/notifications", "")
	var got []models.Notification
	if err := json.Unmarshal([]byte(r.body), &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 200 {
		t.Fatalf("got %d notifications, want 200", len(got))
	}
	for i, n := range got {
		if n.ID != rows[204-i].ID || n.AccountID != 1 {
			t.Fatalf("notification %d = %+v, want own ID %d", i, n, rows[204-i].ID)
		}
	}
	a.must(204, "POST", "/api/v1/notifications/read", "")
	if got := a.count(&models.Notification{}, "account_id = ? AND read", 1); got != 205 {
		t.Fatalf("mark all read affected %d rows, want 205", got)
	}
}
