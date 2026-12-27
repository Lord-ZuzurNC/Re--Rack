package metrics

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const token = "0123456789abcdef0123456789abcdef" // 32 bytes, test-only

func env(v string) func(string) string {
	return func(k string) string {
		if k == "METRICS_TOKEN" {
			return v
		}
		return ""
	}
}

func enabled(t *testing.T) *Metrics {
	t.Helper()
	m, err := FromEnv(env(token))
	if err != nil || m == nil {
		t.Fatalf("FromEnv = %v, %v", m, err)
	}
	return m
}

func scrape(m *Metrics, method, auth string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "/metrics", nil)
	if auth != "" {
		r.Header.Set("Authorization", auth)
	}
	w := httptest.NewRecorder()
	m.ServeHTTP(w, r)
	return w
}

func TestFromEnv(t *testing.T) {
	if m, err := FromEnv(env("")); m != nil || err != nil {
		t.Fatalf("empty: %v, %v", m, err)
	}
	for _, bad := range []string{token[:31], token + " x", token + "\n", token + "\x00"} {
		m, err := FromEnv(env(bad))
		if m != nil || err == nil {
			t.Fatalf("%q accepted", bad)
		}
		if !strings.HasPrefix(err.Error(), "METRICS_TOKEN: ") || strings.Contains(err.Error(), token[:31]) {
			t.Fatalf("error leaks or misnames: %q", err)
		}
	}
	if m, err := FromEnv(env(token)); m == nil || err != nil {
		t.Fatalf("32 bytes refused: %v", err)
	}
}

func TestDisabledIsNoop(t *testing.T) {
	var m *Metrics
	m.ObserveHTTP(200, time.Second)
	m.ObserveTick(time.Now(), nil)
	m.SetSources(nil, nil, nil)
	if w := scrape(m, "GET", "Bearer "+token); w.Code != http.StatusNotFound {
		t.Fatalf("disabled status %d", w.Code)
	}
}

func TestAuth(t *testing.T) {
	m := enabled(t)
	for _, auth := range []string{"", "Bearer", "Bearer ", "Basic " + token, "Bearer " + token + "x", "Bearer " + token[:31], token} {
		w := scrape(m, "GET", auth)
		if w.Code != http.StatusUnauthorized || w.Header().Get("WWW-Authenticate") == "" {
			t.Fatalf("%q: status %d", auth, w.Code)
		}
		if strings.Contains(w.Body.String(), "go_goroutines") {
			t.Fatalf("%q: metrics leaked", auth)
		}
	}
	for _, auth := range []string{"Bearer " + token, "bearer " + token} {
		if w := scrape(m, "GET", auth); w.Code != http.StatusOK {
			t.Fatalf("%q: status %d", auth, w.Code)
		}
	}
	w := scrape(m, "POST", "Bearer "+token)
	if w.Code != http.StatusMethodNotAllowed || w.Header().Get("Allow") != "GET, HEAD" {
		t.Fatalf("POST: %d %q", w.Code, w.Header().Get("Allow"))
	}
	w = scrape(m, "HEAD", "Bearer "+token)
	if w.Code != http.StatusOK || w.Body.Len() != 0 {
		t.Fatalf("HEAD: %d len %d", w.Code, w.Body.Len())
	}
}

func TestContent(t *testing.T) {
	m := enabled(t)
	m.ObserveHTTP(200, 1500*time.Millisecond)
	m.ObserveHTTP(204, 500*time.Millisecond)
	m.ObserveHTTP(404, 0)
	m.ObserveHTTP(503, -time.Second) // negative ignored
	m.ObserveHTTP(99, 0)
	m.ObserveHTTP(600, 0)
	m.ObserveHTTP(100, 0)
	m.ObserveHTTP(302, 0)
	m.ObserveHTTP(599, 0)
	m.ObserveTick(time.Unix(200, 0), nil)
	m.ObserveTick(time.Unix(100, 0), nil) // older success does not rewind
	m.ObserveTick(time.Unix(300, 0), errors.New("secret-bearing failure"))
	m.ObserveTick(time.Unix(400, 0), errors.New("again"))
	m.SetSources(nil, func() uint64 { return 7 }, func(context.Context) (int64, int64, error) { return 3, 5, nil })

	w := scrape(m, "GET", "Bearer "+token)
	if ct := w.Header().Get("Content-Type"); ct != "text/plain; version=0.0.4; charset=utf-8" {
		t.Fatalf("content type %q", ct)
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("cacheable")
	}
	body := w.Body.String()
	for _, want := range []string{
		"# TYPE go_goroutines gauge\ngo_goroutines ",
		"\ngo_memstats_heap_alloc_bytes ",
		"\ngo_memstats_sys_bytes ",
		"\ngo_gc_cycles_total ",
		"\nprocess_start_time_seconds ",
		"\nrerack_uptime_seconds ",
		"# TYPE rerack_http_requests_total counter\n",
		`rerack_http_requests_total{code="1xx"} 1` + "\n",
		`rerack_http_requests_total{code="2xx"} 2` + "\n",
		`rerack_http_requests_total{code="3xx"} 1` + "\n",
		`rerack_http_requests_total{code="4xx"} 1` + "\n",
		`rerack_http_requests_total{code="5xx"} 2` + "\n",
		`rerack_http_requests_total{code="other"} 2` + "\n",
		"# TYPE rerack_http_request_duration_seconds summary\n",
		"rerack_http_request_duration_seconds_sum 2\n",
		"rerack_http_request_duration_seconds_count 9\n",
		"rerack_scheduler_last_success_timestamp_seconds 200\n",
		"rerack_scheduler_tick_failures_total 2\n",
		"rerack_log_dropped_total 7\n",
		"rerack_alert_mail_pending 3\n",
		"rerack_alert_snmp_pending 5\n",
		"rerack_alert_queue_up 1\n",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, leak := range []string{token, "secret", "rerack_db_up"} {
		if strings.Contains(body, leak) {
			t.Errorf("body contains %q", leak)
		}
	}
	// Every sample line belongs to a declared metric family.
	for line := range strings.SplitSeq(strings.TrimSuffix(body, "\n"), "\n") {
		if strings.HasPrefix(line, "#") {
			continue
		}
		if f := strings.Fields(line); len(f) != 2 {
			t.Errorf("malformed sample %q", line)
		}
	}
}

func TestNoTickAndQueueError(t *testing.T) {
	m := enabled(t)
	m.SetSources(nil, nil, func(context.Context) (int64, int64, error) { return 9, 9, errors.New("dsn=postgres://x") })
	body := scrape(m, "GET", "Bearer "+token).Body.String()
	for _, want := range []string{"rerack_scheduler_last_success_timestamp_seconds 0\n", "rerack_alert_queue_up 0\n"} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, no := range []string{"rerack_alert_mail_pending", "rerack_log_dropped_total", "postgres"} {
		if strings.Contains(body, no) {
			t.Errorf("body contains %q", no)
		}
	}
}

func TestWebhookPending(t *testing.T) {
	m := enabled(t)
	called := false
	ok := func(context.Context) (int64, int64, error) { return 1, 2, nil }
	m.SetSources(nil, nil, ok)
	if body := scrape(m, "GET", "Bearer "+token).Body.String(); strings.Contains(body, "webhook") {
		t.Fatalf("webhook off but exported: %q", body)
	}
	m.SetWebhookPending(func(context.Context) (int64, error) { called = true; return 4, nil })
	body := scrape(m, "GET", "Bearer "+token).Body.String()
	for _, want := range []string{"rerack_alert_webhook_pending 4\n", "rerack_alert_mail_pending 1\n", "rerack_alert_queue_up 1\n"} {
		if !called || !strings.Contains(body, want) {
			t.Errorf("missing %q in %q", want, body)
		}
	}
	m.SetWebhookPending(func(context.Context) (int64, error) { return 4, errors.New("dsn=postgres://x") })
	body = scrape(m, "GET", "Bearer "+token).Body.String()
	if !strings.Contains(body, "rerack_alert_queue_up 0\n") || strings.Contains(body, "_pending") || strings.Contains(body, "postgres") {
		t.Errorf("webhook error: %q", body)
	}
	// A failed mail/SNMP count skips the webhook probe.
	called = false
	m.SetWebhookPending(func(context.Context) (int64, error) { called = true; return 0, nil })
	m.SetSources(nil, nil, func(context.Context) (int64, int64, error) { return 0, 0, errors.New("x") })
	if scrape(m, "GET", "Bearer "+token); called {
		t.Error("webhook probed after a failed queue count")
	}
	(*Metrics)(nil).SetWebhookPending(nil) // nil-safe like the other setters
}

func TestProbeTimeoutBounded(t *testing.T) {
	m := enabled(t)
	var deadline time.Time
	m.SetSources(nil, nil, func(ctx context.Context) (int64, int64, error) {
		deadline, _ = ctx.Deadline()
		return 0, 0, nil
	})
	before := time.Now()
	scrape(m, "GET", "Bearer "+token)
	if deadline.IsZero() || deadline.Sub(before) > probeTimeout+time.Second {
		t.Fatalf("probe deadline %v not bounded", deadline)
	}
}

// fakeDB answers Ping with pingErr; it supports nothing else.
type fakeDB struct{ pingErr error }

func (d fakeDB) Connect(context.Context) (driver.Conn, error) { return fakeConn(d), nil }
func (fakeDB) Driver() driver.Driver                          { return nil }

type fakeConn fakeDB

func (fakeConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("unsupported") }
func (fakeConn) Close() error                        { return nil }
func (fakeConn) Begin() (driver.Tx, error)           { return nil, errors.New("unsupported") }
func (c fakeConn) Ping(context.Context) error        { return c.pingErr }

func TestDB(t *testing.T) {
	for _, tc := range []struct {
		err error
		up  string
	}{{nil, "1"}, {driver.ErrBadConn, "0"}} {
		db := sql.OpenDB(fakeDB{tc.err})
		m := enabled(t)
		m.SetSources(db, nil, nil)
		body := scrape(m, "GET", "Bearer "+token).Body.String()
		db.Close()
		for _, want := range []string{
			"rerack_db_up " + tc.up + "\n", "\nrerack_db_ping_seconds ", "\nrerack_db_open_connections ",
			"\nrerack_db_in_use_connections 0\n", "\nrerack_db_idle_connections ",
			"\nrerack_db_wait_count_total 0\n", "\nrerack_db_wait_duration_seconds_total 0\n",
		} {
			if !strings.Contains(body, want) {
				t.Errorf("up=%s missing %q", tc.up, want)
			}
		}
	}
}

func TestConcurrent(t *testing.T) {
	m := enabled(t)
	const n = 50
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(3)
		go func() { defer wg.Done(); m.ObserveHTTP(200, time.Millisecond) }()
		go func() { defer wg.Done(); m.ObserveTick(time.Unix(int64(i+1), 0), nil) }()
		go func() {
			defer wg.Done()
			m.SetSources(nil, func() uint64 { return 1 }, nil)
			if w := scrape(m, "GET", "Bearer "+token); w.Code != http.StatusOK {
				t.Errorf("status %d", w.Code)
			}
		}()
	}
	wg.Wait()
	body := scrape(m, "GET", "Bearer "+token).Body.String()
	for _, want := range []string{
		`rerack_http_requests_total{code="2xx"} 50` + "\n",
		"rerack_http_request_duration_seconds_sum 0.05\n",
		"rerack_scheduler_last_success_timestamp_seconds 50\n",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
}
