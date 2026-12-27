package authz

import (
	"net/http"
	"testing"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// A viewer may PUT only its own profile and last-seen version; any other
// method on those paths falls back to the write rule.
func TestRouteAllowedViewerSelfPutOnly(t *testing.T) {
	for _, c := range []struct {
		method, path string
		want         bool
	}{
		{http.MethodPut, "/api/v1/me", true},
		{http.MethodPut, "/api/v1/me/last-seen-version", true},
		{http.MethodPost, "/api/v1/me", false},
		{http.MethodDelete, "/api/v1/me/last-seen-version", false},
		{http.MethodPut, "/api/v1/buildings", false},
	} {
		if got := RouteAllowed(models.RoleViewer, c.method, c.path); got != c.want {
			t.Errorf("RouteAllowed(viewer, %s, %s) = %v, want %v", c.method, c.path, got, c.want)
		}
	}
}
