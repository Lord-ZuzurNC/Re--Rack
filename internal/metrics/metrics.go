// Package metrics exposes operational counters in the Prometheus text format.
// It is disabled unless METRICS_TOKEN is set, and never prints secrets or
// error text: only numbers and fixed label values.
package metrics

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
)

// MinTokenBytes is the shortest accepted METRICS_TOKEN.
const MinTokenBytes = 32

// probeTimeout bounds the DB ping and queue count done per scrape.
const probeTimeout = 2 * time.Second

// classes are the bounded status labels of rerack_http_requests_total.
var classes = [...]string{"1xx", "2xx", "3xx", "4xx", "5xx", "other"}

// Metrics holds the counters. A nil *Metrics is valid and disabled: every
// method is a no-op and ServeHTTP answers 404.
type Metrics struct {
	tokenSum [sha256.Size]byte
	start    time.Time

	requests      [len(classes)]atomic.Uint64
	durationNanos atomic.Int64

	lastTick     atomic.Int64 // unix nanoseconds of the last successful tick, 0 if none
	tickFailures atomic.Uint64

	mu      sync.Mutex
	db      *sql.DB
	dropped func() uint64
	pending func(context.Context) (int64, int64, error)
	webhook func(context.Context) (int64, error)
}

// FromEnv reads METRICS_TOKEN. Empty means disabled (nil, nil). The error
// names the variable but never echoes its value.
func FromEnv(getenv func(string) string) (*Metrics, error) {
	v := getenv("METRICS_TOKEN")
	if v == "" {
		return nil, nil
	}
	if len(v) < MinTokenBytes {
		return nil, fmt.Errorf("METRICS_TOKEN: must be at least %d bytes", MinTokenBytes)
	}
	if strings.ContainsFunc(v, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return nil, errors.New("METRICS_TOKEN: must not contain whitespace or control characters")
	}
	return &Metrics{tokenSum: sha256.Sum256([]byte(v)), start: time.Now()}, nil
}

// SetSources wires the probes read at each scrape. Any of them may be nil.
func (m *Metrics) SetSources(db *sql.DB, dropped func() uint64, pending func(context.Context) (int64, int64, error)) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.db, m.dropped, m.pending = db, dropped, pending
	m.mu.Unlock()
}

// SetWebhookPending adds the webhook queue to the alert queue probe; left
// unset (webhook off) the gauge is not exported.
func (m *Metrics) SetWebhookPending(pending func(context.Context) (int64, error)) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.webhook = pending
	m.mu.Unlock()
}

// ObserveHTTP counts one served request by status class and adds its duration.
func (m *Metrics) ObserveHTTP(status int, elapsed time.Duration) {
	if m == nil {
		return
	}
	i := status/100 - 1
	if status < 100 || status > 599 {
		i = len(classes) - 1
	}
	m.requests[i].Add(1)
	if elapsed > 0 {
		m.durationNanos.Add(int64(elapsed))
	}
}

// ObserveTick records a scheduler tick: its time on success, a failure otherwise.
func (m *Metrics) ObserveTick(at time.Time, err error) {
	if m == nil {
		return
	}
	if err != nil {
		m.tickFailures.Add(1)
		return
	}
	n := at.UnixNano()
	for { // keep the latest success even if ticks report out of order
		old := m.lastTick.Load()
		if n <= old || m.lastTick.CompareAndSwap(old, n) {
			return
		}
	}
}

func (m *Metrics) authorized(r *http.Request) bool {
	scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" {
		return false
	}
	// Hashing first keeps the comparison constant-time regardless of length.
	sum := sha256.Sum256([]byte(token))
	return subtle.ConstantTimeCompare(sum[:], m.tokenSum[:]) == 1
}

// ServeHTTP writes the metrics to a client holding the bearer token.
func (m *Metrics) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if m == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if !m.authorized(r) {
		w.Header().Set("WWW-Authenticate", `Bearer realm="metrics"`)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var b bytes.Buffer
	m.write(r.Context(), &b, time.Now())
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	if r.Method == http.MethodGet {
		_, _ = w.Write(b.Bytes())
	}
}

func metric(b *bytes.Buffer, name, kind, help string, value any) {
	fmt.Fprintf(b, "# HELP %s %s\n# TYPE %s %s\n%s %v\n", name, help, name, kind, name, value)
}

func (m *Metrics) write(ctx context.Context, b *bytes.Buffer, now time.Time) {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	metric(b, "go_goroutines", "gauge", "Number of goroutines.", runtime.NumGoroutine())
	metric(b, "go_memstats_heap_alloc_bytes", "gauge", "Heap bytes allocated and in use.", ms.HeapAlloc)
	metric(b, "go_memstats_sys_bytes", "gauge", "Bytes obtained from the OS.", ms.Sys)
	metric(b, "go_gc_cycles_total", "counter", "Completed GC cycles.", ms.NumGC)
	metric(b, "process_start_time_seconds", "gauge", "Start time since the Unix epoch.", m.start.Unix())
	metric(b, "rerack_uptime_seconds", "gauge", "Seconds since start.", now.Sub(m.start).Seconds())

	b.WriteString("# HELP rerack_http_requests_total HTTP requests by status class.\n# TYPE rerack_http_requests_total counter\n")
	var count uint64
	for i, c := range classes {
		n := m.requests[i].Load()
		count += n
		fmt.Fprintf(b, "rerack_http_requests_total{code=%q} %d\n", c, n)
	}
	b.WriteString("# HELP rerack_http_request_duration_seconds Time spent serving HTTP requests.\n# TYPE rerack_http_request_duration_seconds summary\n")
	fmt.Fprintf(b, "rerack_http_request_duration_seconds_sum %v\nrerack_http_request_duration_seconds_count %d\n",
		time.Duration(m.durationNanos.Load()).Seconds(), count)

	last := m.lastTick.Load()
	lastSec := 0.0
	if last != 0 {
		lastSec = float64(last) / 1e9
	}
	metric(b, "rerack_scheduler_last_success_timestamp_seconds", "gauge", "Unix time of the last successful alert tick, 0 if none.", lastSec)
	metric(b, "rerack_scheduler_tick_failures_total", "counter", "Failed alert ticks.", m.tickFailures.Load())

	m.mu.Lock()
	db, dropped, pending, webhook := m.db, m.dropped, m.pending, m.webhook
	m.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	if db != nil {
		start := time.Now()
		up := 0
		if db.PingContext(ctx) == nil {
			up = 1
		}
		metric(b, "rerack_db_up", "gauge", "1 if the database answered a ping.", up)
		metric(b, "rerack_db_ping_seconds", "gauge", "Duration of the last ping.", time.Since(start).Seconds())
		s := db.Stats()
		metric(b, "rerack_db_open_connections", "gauge", "Open database connections.", s.OpenConnections)
		metric(b, "rerack_db_in_use_connections", "gauge", "Connections in use.", s.InUse)
		metric(b, "rerack_db_idle_connections", "gauge", "Idle connections.", s.Idle)
		metric(b, "rerack_db_wait_count_total", "counter", "Waits for a connection.", s.WaitCount)
		metric(b, "rerack_db_wait_duration_seconds_total", "counter", "Time spent waiting for a connection.", s.WaitDuration.Seconds())
	}
	if dropped != nil {
		metric(b, "rerack_log_dropped_total", "counter", "Log records dropped by the syslog sink.", dropped())
	}
	if pending != nil {
		mail, snmp, err := pending(ctx)
		var hook int64
		if err == nil && webhook != nil {
			hook, err = webhook(ctx)
		}
		up := 0
		if err == nil {
			up = 1
			metric(b, "rerack_alert_mail_pending", "gauge", "Alert mails waiting to be sent.", mail)
			metric(b, "rerack_alert_snmp_pending", "gauge", "SNMP alerts waiting to be sent.", snmp)
			if webhook != nil {
				metric(b, "rerack_alert_webhook_pending", "gauge", "Webhook alerts waiting to be sent.", hook)
			}
		}
		metric(b, "rerack_alert_queue_up", "gauge", "1 if the alert queues could be counted.", up)
	}
}
