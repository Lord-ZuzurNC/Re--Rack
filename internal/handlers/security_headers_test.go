package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSecurityHeaders(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	})
	mux.HandleFunc("GET /api/v1/example", func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "forbidden", http.StatusForbidden)
	})
	h := SecurityHeaders(mux)
	for _, tt := range []struct {
		path   string
		status int
	}{
		{"/", 202},
		{"/api/v1/example", 403},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", tt.path, nil))
		if rec.Code != tt.status {
			t.Fatalf("%s status = %d, want %d", tt.path, rec.Code, tt.status)
		}
		for key, want := range map[string]string{
			"X-Content-Type-Options":  "nosniff",
			"X-Frame-Options":         "DENY",
			"Content-Security-Policy": "frame-ancestors 'none'; object-src 'none'; base-uri 'none'",
			"Referrer-Policy":         "same-origin",
		} {
			if got := rec.Result().Header.Values(key); len(got) != 1 || got[0] != want {
				t.Errorf("%s %s = %q, want %q", tt.path, key, got, want)
			}
		}
	}
}
