package integration

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gorm.io/gorm"
)

const (
	putPath = "/integrations/v1/requests/2/ticket"
	putBody = `{"reference":"INC-0042","url":"https://itsm.example/browse/INC-0042"}`
)

var entries = []struct{ method, path, body string }{
	{"GET", "/integrations/v1/requests", ""},
	{"GET", "/integrations/v1/alerts", ""},
	{"PUT", putPath, putBody},
}

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}

func TestInternalErrorLeaksNothing(t *testing.T) {
	f := newFixture(t)
	secret := `SELECT * FROM "requests" WHERE token = '` + tokA + `' AND owner = 'jane.doe@example.com'`
	if err := f.db.Callback().Query().Before("gorm:query").Register("test:fail", func(tx *gorm.DB) {
		_ = tx.AddError(errors.New(secret))
	}); err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		logs := captureLogs(t)
		code, _, raw := f.do(e.method, e.path, tokA, e.body)
		if code != http.StatusInternalServerError || !strings.Contains(raw, `"internal error"`) {
			t.Errorf("%s %s: %d %s", e.method, e.path, code, raw)
		}
		got := logs.String()
		if !strings.Contains(got, `"msg":"integration request failed"`) || !strings.Contains(got, `"error_kind":"internal"`) {
			t.Errorf("%s %s: log %q lacks message or kind", e.method, e.path, got)
		}
		for _, leak := range []string{"SELECT", "FROM", tokA[:20], "jane.doe"} {
			if strings.Contains(raw, leak) || strings.Contains(got, leak) {
				t.Errorf("%s %s leaks %q: body %q log %q", e.method, e.path, leak, raw, got)
			}
		}
	}
}

func TestRequestContextReachesDatabase(t *testing.T) {
	f := newFixture(t)
	for _, e := range entries {
		logs := captureLogs(t)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		req := httptest.NewRequestWithContext(ctx, e.method, e.path, strings.NewReader(e.body))
		req.Header.Set("Authorization", "Bearer "+tokA)
		rec := httptest.NewRecorder()
		f.h.ServeHTTP(rec, req)
		if rec.Code != http.StatusInternalServerError || !strings.Contains(logs.String(), `"error_kind":"canceled"`) {
			t.Errorf("%s %s with a canceled request: %d %s, log %q", e.method, e.path, rec.Code, rec.Body, logs)
		}
	}
	// the canceled PUT wrote nothing
	if code, _, raw := f.do("PUT", putPath, tokA, putBody); code != http.StatusCreated {
		t.Errorf("PUT after canceled attempt: %d %s", code, raw)
	}
}
