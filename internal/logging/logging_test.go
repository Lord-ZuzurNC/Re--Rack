package logging

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"gorm.io/gorm"
)

// capture points slog and log at a buffer for the test.
func capture(t *testing.T) *bytes.Buffer {
	t.Helper()
	prev := slog.Default()
	var buf bytes.Buffer
	Setup(&buf)
	t.Cleanup(func() { slog.SetDefault(prev); log.SetOutput(os.Stderr) })
	return &buf
}

func lines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if l == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("not a JSON line: %q", l)
		}
		out = append(out, m)
	}
	return out
}

func TestSetupJSONUTC(t *testing.T) {
	buf := capture(t)
	slog.Info("hello", "n", 1)
	log.Printf("legacy %d", 2) // the log package goes through the same handler
	got := lines(t, buf)
	if len(got) != 2 || got[0]["msg"] != "hello" || got[0]["n"] != float64(1) || got[1]["msg"] != "legacy 2" {
		t.Fatalf("lines = %v", got)
	}
	ts, _ := got[0]["time"].(string)
	if at, err := time.Parse(time.RFC3339Nano, ts); err != nil || !strings.HasSuffix(ts, "Z") || time.Since(at) > time.Minute {
		t.Errorf("time %q is not current UTC", ts)
	}
}

type pgErr struct{}

func (pgErr) Error() string {
	return `ERROR: duplicate key "accounts_email_key" (SELECT * FROM accounts WHERE email='a@example.com')`
}
func (pgErr) SQLState() string { return "23505" }

type staticErr string

func (e staticErr) Error() string   { return string(e) }
func (e staticErr) LogKind() string { return "static label" }

type timeoutErr struct{}

func (timeoutErr) Error() string   { return "i/o timeout to a@example.com" }
func (timeoutErr) Timeout() bool   { return true }
func (timeoutErr) Temporary() bool { return true }

func TestErrorKind(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{nil, ""},
		{fmt.Errorf("wrap: %w", staticErr("x")), "static label"},
		{fmt.Errorf("mail to a@example.com: %w", context.DeadlineExceeded), "timeout"},
		{context.Canceled, "canceled"},
		{fmt.Errorf("q: %w", pgErr{}), "database_23505"},
		{gorm.ErrRecordNotFound, "not_found"},
		{gorm.ErrDuplicatedKey, "duplicate_key"},
		{gorm.ErrForeignKeyViolated, "foreign_key"},
		{&textproto.Error{Code: 550, Msg: "5.1.1 <a@example.com> unknown user"}, "smtp_550"},
		{&net.OpError{Op: "dial", Net: "tcp", Err: errors.New("refused")}, "network"},
		{timeoutErr{}, "timeout"},
		{errors.New("password=hunter2 a@example.com"), "internal"},
	} {
		got := ErrorKind(tc.err)
		if got != tc.want {
			t.Errorf("ErrorKind(%v) = %q, want %q", tc.err, got, tc.want)
		}
		if strings.Contains(got, "@") || strings.Contains(got, "SELECT") || strings.Contains(got, "hunter2") {
			t.Errorf("ErrorKind leaked %q", got)
		}
	}
}

func TestHTTPLogsRouteNotURL(t *testing.T) {
	buf := capture(t)
	mux := http.NewServeMux()
	var seen string
	mux.HandleFunc("GET /api/v1/racks/{id}", func(w http.ResponseWriter, r *http.Request) {
		seen = RequestID(r.Context())
		w.WriteHeader(http.StatusTeapot)
		w.WriteHeader(http.StatusOK) // only the first status counts
	})
	mux.HandleFunc("GET /plain", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	h := HTTP(mux, mux)

	req := httptest.NewRequest("GET", "/api/v1/racks/rackzzq?token=s3cret&email=a@example.com", nil)
	req.Header.Set("X-Request-ID", "forged")
	req.Header.Set("Cookie", "rerack_session=cookiesecret")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/plain", nil))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/nowhere/99", nil))

	raw := buf.String()
	for _, secret := range []string{"rackzzq", "s3cret", "a@example.com", "token", "forged", "cookiesecret"} {
		if strings.Contains(raw, secret) {
			t.Errorf("log leaks %q: %s", secret, raw)
		}
	}
	got := lines(t, buf)
	if len(got) != 3 {
		t.Fatalf("lines = %v", got)
	}
	first := got[0]
	id, _ := first["request_id"].(string)
	if first["msg"] != "http request" || first["method"] != "GET" || first["route"] != "GET /api/v1/racks/{id}" ||
		first["status"] != float64(http.StatusTeapot) || len(id) != 16 || id != seen || rec.Header().Get("X-Request-ID") != id {
		t.Errorf("first = %v, handler saw id %q, header %q", first, seen, rec.Header().Get("X-Request-ID"))
	}
	if _, ok := first["duration_ms"].(float64); !ok {
		t.Errorf("no duration: %v", first)
	}
	if got[1]["status"] != float64(200) || got[1]["route"] != "GET /plain" || got[1]["request_id"] == id {
		t.Errorf("implicit 200 / fresh id = %v", got[1])
	}
	if got[2]["route"] != "unmatched" || got[2]["status"] != float64(404) {
		t.Errorf("unmatched = %v", got[2])
	}
}

// The bubble's fake clock makes the handler take exactly 1500µs.
func TestHTTPDurationMilliseconds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		buf := capture(t)
		slow := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { time.Sleep(1500 * time.Microsecond) })
		HTTP(http.NewServeMux(), slow).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
		if got := lines(t, buf); len(got) != 1 || got[0]["duration_ms"] != 1.5 {
			t.Errorf("duration_ms = %v", got)
		}
	})
}

// observe sees the status the handler wrote and the same duration as the log.
func TestHTTPObservedStatusAndElapsed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		buf := capture(t)
		var status int
		var elapsed time.Duration
		h := HTTPObserved(http.NewServeMux(), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			time.Sleep(2 * time.Millisecond)
			w.WriteHeader(http.StatusTeapot)
		}), func(s int, d time.Duration) { status, elapsed = s, d })
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
		if status != http.StatusTeapot || elapsed != 2*time.Millisecond {
			t.Errorf("observed %d %v", status, elapsed)
		}
		if got := lines(t, buf); len(got) != 1 || got[0]["status"] != float64(http.StatusTeapot) || got[0]["duration_ms"] != 2.0 {
			t.Errorf("log = %v", got)
		}
	})
}

func TestHTTPRedirectAndMethodBounded(t *testing.T) {
	buf := capture(t)
	mux := http.NewServeMux()
	mux.HandleFunc("/tree-s3cret/", func(http.ResponseWriter, *http.Request) {})
	mux.HandleFunc("/", func(http.ResponseWriter, *http.Request) {})
	h := HTTP(mux, mux)
	for _, r := range []struct{ method, target string }{
		{"CONNECT", "/tree-s3cret"},    // mux returns the raw redirect path as pattern
		{"GET", "/a//b-pathsecret"},    // cleaned-path redirect
		{"PROPFIND-XSECRET", "/plain"}, // arbitrary method token
		{"DELETE", "/tree-s3cret/x"},   // known method passes through
	} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(r.method, r.target, nil))
	}
	raw := buf.String()
	for _, secret := range []string{"pathsecret", "XSECRET", "/tree-s3cret\""} {
		if strings.Contains(raw, secret) {
			t.Errorf("log leaks %q: %s", secret, raw)
		}
	}
	got := lines(t, buf)
	if len(got) != 4 || got[0]["route"] != "redirect" || got[0]["method"] != "CONNECT" ||
		got[1]["route"] != "redirect" || got[2]["method"] != "other" || got[2]["route"] != "/" ||
		got[3]["method"] != "DELETE" || got[3]["route"] != "/tree-s3cret/" {
		t.Errorf("lines = %v", got)
	}
}

func TestServerErrorLogFixedKind(t *testing.T) {
	buf := capture(t)
	l := ServerErrorLog()
	l.Printf("http: panic serving 203.0.113.9:4242: secret-panic-value\ngoroutine 1")
	l.Printf("http: TLS handshake error from 203.0.113.9:4242: EOF")
	l.Printf("http: Accept error: accept tcp: too many files; retrying in 5ms")
	l.Printf("http: superfluous response.WriteHeader call from 203.0.113.9")
	raw := buf.String()
	for _, secret := range []string{"203.0.113.9", "secret-panic-value", "goroutine", "superfluous"} {
		if strings.Contains(raw, secret) {
			t.Errorf("log leaks %q: %s", secret, raw)
		}
	}
	got := lines(t, buf)
	want := []string{"panic", "tls_handshake", "accept", "other"}
	if len(got) != len(want) {
		t.Fatalf("lines = %v", got)
	}
	for i, k := range want {
		if got[i]["msg"] != "http server error" || got[i]["kind"] != k || got[i]["level"] != "ERROR" {
			t.Errorf("line %d = %v, want kind %q", i, got[i], k)
		}
	}
}

func TestRecorderUnwrap(t *testing.T) {
	inner := httptest.NewRecorder()
	if (&recorder{ResponseWriter: inner}).Unwrap() != inner {
		t.Error("Unwrap does not expose the inner writer")
	}
	if RequestID(context.Background()) != "" {
		t.Error("request id outside HTTP")
	}
}
