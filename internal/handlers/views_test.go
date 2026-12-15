package handlers

import (
	"fmt"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// TestViewExport: every role, a viewer included, exports what it sees; the
// export follows the filter in the query; SVG for the two drawn views only.
func TestViewExport(t *testing.T) {
	a := newAPI(t)
	s := a.site()
	viewer := a.user("viewer@x.io", models.RoleViewer, nil)
	// Place the room and the racks' rack-spaces (3, 4) on the plan.
	a.must(200, "PUT", "/api/v1/rooms/1", `{"name":"r","floor_id":1,"corners":[{"x":0,"y":0},{"x":4000,"y":0},{"x":4000,"y":3000},{"x":0,"y":3000}]}`)
	for id, x := range map[int]int{3: 1000, 4: 2500} {
		a.must(200, "PUT", fmt.Sprintf("/api/v1/rack-spaces/%d", id), fmt.Sprintf(`{"name":"rs","room_id":1,"x":%d,"y":1000}`, x))
	}
	get := func(token, path string) *httptest.ResponseRecorder {
		t.Helper()
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", path, nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		a.h.ServeHTTP(rec, req)
		return rec
	}
	for _, tt := range []struct {
		path, kind  string
		has, hasNot []string
	}{
		{"rack-view/export?format=svg", "image/svg+xml", []string{">four: 42U", ">two: 12U"}, nil},
		{fmt.Sprintf("rack-view/export?format=svg&project=%d", s.projA), "image/svg+xml", []string{">four: 42U"}, []string{">two"}},
		{"rack-view/export?format=svg&name=two", "image/svg+xml", []string{">two: 12U"}, []string{">four"}},
		{"global-visual/export?format=svg&name=two", "image/svg+xml", []string{">two<", ">four<", `fill="#c4c9cf"`}, nil},
		{"global-visual/export?format=svg&name=zzz", "image/svg+xml", []string{">two<"}, []string{`fill="#c4c9cf"`}},
		{"global-visual/export?format=pdf&building=1&floor=1", "application/pdf", []string{"%PDF-"}, nil},
		{"rack-view/export?format=pdf", "application/pdf", []string{"%PDF-"}, nil},
		{"device-list/export?format=pdf&sort=kind&desc=1&project=1", "application/pdf", []string{"%PDF-"}, nil},
	} {
		for _, token := range []string{a.token, viewer.token} {
			rec := get(token, "/api/v1/views/"+tt.path)
			body := rec.Body.String()
			view, _, _ := strings.Cut(tt.path, "/")
			if view == "device-list" {
				view += "-" + time.Now().UTC().Format(time.DateOnly)
			}
			format := map[string]string{"image/svg+xml": "svg", "application/pdf": "pdf"}[tt.kind]
			if rec.Code != 200 || rec.Header().Get("Content-Type") != tt.kind ||
				rec.Header().Get("Content-Disposition") != fmt.Sprintf(`attachment; filename="rerack-%s.%s"`, view, format) {
				t.Errorf("%s: %d %v %.200s", tt.path, rec.Code, rec.Header(), body)
			}
			for _, h := range tt.has {
				if !strings.Contains(body, h) {
					t.Errorf("%s lacks %s", tt.path, h)
				}
			}
			for _, h := range tt.hasNot {
				if strings.Contains(body, h) {
					t.Errorf("%s has %s", tt.path, h)
				}
			}
		}
	}
	for _, tt := range []struct {
		path string
		code int
		err  string
	}{
		{"device-list/export?format=svg", 422, `format must be pdf, or svg for global-visual and rack-view, got "svg"`},
		{"rack-view/export", 422, `got ""`},
		{"rack-view/export?format=png", 422, `got "png"`},
		{"nowhere/export?format=pdf", 422, `no view "nowhere"`},
		{"nowhere/export?format=svg", 422, `no view "nowhere"`},
		{"device-list/export?format=pdf&sort=x", 422, `no column "x"`},
		{"rack-view/export?format=pdf&project=x", 400, `project "x" is not a project id`},
		{"global-visual/export?format=pdf&building=x", 400, `building "x" is not an id`},
		{"global-visual/export?format=pdf&floor=-1", 400, `floor "-1" is not an id`},
		{"global-visual/export?format=svg&project=x&floor=x", 400, `project "x"`},
	} {
		if r := a.as(viewer.token, "GET", "/api/v1/views/"+tt.path, ""); r.code != tt.code || !strings.Contains(fmt.Sprint(r.json["error"]), tt.err) {
			t.Errorf("%s: %d %s", tt.path, r.code, r.body)
		}
	}
	for kind, list := range map[string]string{
		"rack": "racks", "server,equipment,power-supply": "rackable", "non-rack-equipment": "not-rackable",
	} {
		rec := get(viewer.token, "/api/v1/views/device-list/export?format=pdf&kind="+kind)
		want := fmt.Sprintf(`attachment; filename="rerack-%s-%s.pdf"`, list, time.Now().UTC().Format(time.DateOnly))
		if got := rec.Header().Get("Content-Disposition"); rec.Code != 200 || got != want {
			t.Errorf("%s export: %d %q", kind, rec.Code, got)
		}
	}
	// The kind list and visible selection reach the PDF table.
	if _, err := exec.LookPath("pdftotext"); err == nil {
		for q, want := range map[string]string{"sort=kind&desc=1": "2 rows", "kind=rack,server": "2 rows",
			"kind=server,": "0 rows", "kind=server&selected=rack:1": "Name", "selected=server:99": "2 rows", "selected=rack:1": "1 of 2 rows selected"} {
			cmd := exec.Command("pdftotext", "-", "-")
			cmd.Stdin = get(viewer.token, "/api/v1/views/device-list/export?format=pdf&"+q).Body
			if out, err := cmd.Output(); err != nil || !strings.Contains(string(out), want) {
				t.Errorf("%s: %v %s", q, err, out)
			}
		}
	}
	if rec := get("", "/api/v1/views/rack-view/export?format=svg"); rec.Code != 401 {
		t.Errorf("no session: %d", rec.Code)
	}
}
