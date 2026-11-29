package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHealthz(t *testing.T) {
	tests := []struct {
		name     string
		pingErr  error
		wantCode int
		wantBody string
	}{
		{"db up", nil, http.StatusOK, `{"status":"ok","db":"ok"}` + "\n"},
		{"db down", errors.New("connection refused"), http.StatusServiceUnavailable, `{"status":"degraded","db":"error"}` + "\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var deadlineSet bool
			h := Healthz(func(ctx context.Context) error {
				dl, ok := ctx.Deadline()
				left := time.Until(dl)
				deadlineSet = ok && left > time.Second && left <= 2*time.Second
				return tt.pingErr
			})
			rec := httptest.NewRecorder()
			h(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))

			if rec.Code != tt.wantCode {
				t.Errorf("code = %d, want %d", rec.Code, tt.wantCode)
			}
			if got := rec.Body.String(); got != tt.wantBody {
				t.Errorf("body = %q, want %q", got, tt.wantBody)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", ct)
			}
			if !deadlineSet {
				t.Error("ping context deadline is not ~2s away")
			}
		})
	}
}
