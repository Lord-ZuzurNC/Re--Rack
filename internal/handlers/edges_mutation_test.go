package handlers

import (
	"context"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// A trailing 9 is a digit: 1.0.9 is newer than 1.0.8.
func TestNewerVersionTrailingNine(t *testing.T) {
	if !newerVersion("1.0.9", "1.0.8") || !newerVersion("1.0.9b", "1.0.8b") || newerVersion("1.0.8", "1.0.9") {
		t.Fatal("a trailing 9 must compare as the digit 9")
	}
}

// The version length limit is 64 characters inclusive.
func TestLastSeenVersionLengthLimit(t *testing.T) {
	a := newAPI(t)
	const path = "/api/v1/me/last-seen-version"
	at64 := "1.2.3" + strings.Repeat("b", 59)
	a.must(400, "PUT", path, `{"version":"`+at64+`b"}`)
	a.must(204, "PUT", path, `{"version":"`+at64+`"}`)
	if r := a.must(200, "GET", "/api/v1/me", ""); r.json["last_seen_version"] != at64 {
		t.Fatalf("64-char version not stored: %s", r.body)
	}
}

type subjectMailer struct{ subjects []string }

func (m *subjectMailer) Send(_ context.Context, _, subject, _ string) error {
	m.subjects = append(m.subjects, subject)
	return nil
}

// The login mail says "link" only when PublicURL makes one.
func TestSendLinkSubject(t *testing.T) {
	a := newAPI(t)
	var acc models.Account
	if err := a.gdb.First(&acc).Error; err != nil {
		t.Fatal(err)
	}
	m := &subjectMailer{}
	t.Cleanup(func() { PublicURL = "" })
	for _, u := range []string{"", "https://rerack.example"} {
		PublicURL = u
		if err := sendLink(context.Background(), a.gdb, m, &acc); err != nil {
			t.Fatal(err)
		}
	}
	if len(m.subjects) != 2 || m.subjects[0] != "Your Re::Rack login token" || m.subjects[1] != "Your Re::Rack login link" {
		t.Fatalf("subjects = %q", m.subjects)
	}
}

// An Origin header carrying a path is not an origin, even on the right host.
func TestSameOriginRejectsOriginWithPath(t *testing.T) {
	for _, c := range []struct {
		origin string
		want   bool
	}{
		{"http://example.com", true},
		{"http://example.com/x", false},
		{"http://example.com?", false},
		{"http://example.com?a=1", false},
		{"http://example.com#", false},
	} {
		r := httptest.NewRequest("POST", "http://example.com/api/v1/buildings", nil)
		r.Header.Set("Origin", c.origin)
		if got := sameOrigin(r); got != c.want {
			t.Errorf("sameOrigin(Origin %q) = %v, want %v", c.origin, got, c.want)
		}
	}
}

// The origin shift subtracts both axes: from (3000,3000) to (1000,500) moves
// every point by (-2000,-2500).
func TestSetBuildingOriginBothAxes(t *testing.T) {
	a := newAPI(t)
	const walls = `[{"x":0,"y":0},{"x":3000,"y":0},{"x":3000,"y":3000},{"x":0,"y":3000},{"x":0,"y":0}]`
	b := a.create("buildings", `{"name":"HQ","walls":`+walls+`}`)
	f := a.create("floors", fmt.Sprintf(`{"name":"Floor","building_id":%d}`, b))
	a.create("rooms", fmt.Sprintf(`{"name":"Room","floor_id":%d,"corners":[{"x":100,"y":200},{"x":1000,"y":200},{"x":1000,"y":1000},{"x":100,"y":1000}]}`, f))
	res := a.must(200, "POST", fmt.Sprintf("/api/v1/buildings/%d/origin", b),
		`{"walls":`+walls+`,"from":{"x":3000,"y":3000},"to":{"x":1000,"y":500}}`)
	if !strings.Contains(res.body, `"x":-1900,"y":-2300`) {
		t.Fatalf("room not shifted by (-2000,-2500): %s", res.body)
	}
}

// A milestone notification alone still gets its calendar link.
func TestNotificationMilestoneURLAlone(t *testing.T) {
	a := newAPI(t)
	p := &models.Project{ProjectCode: "P1", ProjectName: "Alpha"}
	if err := a.gdb.Create(p).Error; err != nil {
		t.Fatal(err)
	}
	from := time.Date(2027, 3, 10, 9, 0, 0, 0, time.UTC)
	ev := &models.MilestoneEvent{ProjectID: p.ID, Name: "Go-live", From: from, To: from.Add(time.Hour)}
	if err := a.gdb.Create(ev).Error; err != nil {
		t.Fatal(err)
	}
	n := &models.Notification{AccountID: 1, Trigger: "milestone", ObjectKind: models.KindMilestoneEvent, ObjectID: ev.ID}
	if err := a.gdb.Create(n).Error; err != nil {
		t.Fatal(err)
	}
	r := a.must(200, "GET", "/api/v1/notifications", "")
	want := fmt.Sprintf(`"milestone_url":"/calendar/?month=2027-03`+"\\u0026"+`project=%d"`, p.ID)
	if !strings.Contains(r.body, want) {
		t.Fatalf("want %s in %s", want, r.body)
	}
}
