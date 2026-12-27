package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/logging"
)

const testSecret = "0123456789abcdef0123456789abcdef" // exactly minSecretLen bytes

var fixedNow = time.Unix(1767225600, 0)

type captured struct {
	method, contentType, userAgent, key, ts, sig string
	body                                         []byte
}

type recorder struct {
	mu   sync.Mutex
	reqs []captured
}

func (r *recorder) add(req *http.Request) {
	b, _ := io.ReadAll(req.Body)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reqs = append(r.reqs, captured{
		method: req.Method, contentType: req.Header.Get("Content-Type"),
		userAgent: req.Header.Get("User-Agent"), key: req.Header.Get("Idempotency-Key"),
		ts: req.Header.Get("X-ReRack-Timestamp"), sig: req.Header.Get("X-ReRack-Signature"),
		body: b,
	})
}

func (r *recorder) all() []captured {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]captured(nil), r.reqs...)
}

// tlsServer starts a local HTTPS server and a Sender built by FromEnv that
// trusts only that server's certificate, keeping the production transport.
func tlsServer(t *testing.T, h http.HandlerFunc) (*httptest.Server, *Sender) {
	t.Helper()
	srv := httptest.NewTLSServer(h)
	t.Cleanup(srv.Close)
	env := map[string]string{"WEBHOOK_URL": srv.URL + "/hook", "WEBHOOK_SECRET": testSecret}
	s, err := FromEnv(func(k string) string { return env[k] })
	if err != nil || s == nil {
		t.Fatalf("FromEnv = %v, %v", s, err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	tr := s.client.Transport.(*http.Transport)
	if tr.TLSClientConfig.MinVersion != tls.VersionTLS12 || tr.Proxy != nil {
		t.Fatalf("transport hardening lost: min=%x proxy=%v", tr.TLSClientConfig.MinVersion, tr.Proxy != nil)
	}
	tr.TLSClientConfig.RootCAs = pool
	s.now = func() time.Time { return fixedNow }
	return srv, s
}

// verify recomputes the signature independently of Sign.
func verify(t *testing.T, c captured) {
	t.Helper()
	if !strings.HasPrefix(c.sig, "sha256=") {
		t.Fatalf("signature prefix: %q", c.sig)
	}
	got, err := hex.DecodeString(strings.TrimPrefix(c.sig, "sha256="))
	if err != nil {
		t.Fatalf("signature hex: %v", err)
	}
	m := hmac.New(sha256.New, []byte(testSecret))
	m.Write([]byte(c.ts + "." + string(c.body)))
	if !hmac.Equal(got, m.Sum(nil)) {
		t.Fatalf("signature mismatch for ts=%s body=%s", c.ts, c.body)
	}
	bad := hmac.New(sha256.New, []byte(testSecret))
	bad.Write(append([]byte(c.ts), c.body...)) // without the "." separator
	if hmac.Equal(got, bad.Sum(nil)) {
		t.Fatal("signature must cover the dot separator")
	}
}

func TestSendDeliversSignedVersionedBody(t *testing.T) {
	rec := &recorder{}
	_, s := tlsServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/hook" || r.TLS == nil {
			t.Errorf("path=%q tls=%v", r.URL.Path, r.TLS != nil)
		}
		rec.add(r)
		w.WriteHeader(http.StatusNoContent)
	})
	if err := s.Send(context.Background(), 42, "rack_power", "rack", 7, true); err != nil {
		t.Fatalf("Send: %v", err)
	}
	reqs := rec.all()
	if len(reqs) != 1 {
		t.Fatalf("requests = %d", len(reqs))
	}
	c := reqs[0]
	if c.method != http.MethodPost || c.contentType != "application/json" || c.userAgent != "Re-Rack-Webhook/1" {
		t.Fatalf("method=%q ct=%q ua=%q", c.method, c.contentType, c.userAgent)
	}
	if c.ts != "1767225600" {
		t.Fatalf("timestamp = %q", c.ts)
	}
	verify(t, c)

	var doc map[string]any
	dec := json.NewDecoder(bytes.NewReader(c.body))
	dec.UseNumber()
	if err := dec.Decode(&doc); err != nil {
		t.Fatalf("body: %v", err)
	}
	want := map[string]string{
		"version": "1", "event_id": "alert-42-open", "episode_id": "42", "trigger": "rack_power",
		"object_kind": "rack", "object_id": "7", "state": "open",
	}
	if len(doc) != len(want) {
		t.Fatalf("body keys = %v", doc)
	}
	for k, v := range want {
		if got := strings.Trim(jsonString(t, doc[k]), `"`); got != v {
			t.Errorf("%s = %s, want %s", k, got, v)
		}
	}
	if c.key != "alert-42-open" {
		t.Fatalf("Idempotency-Key = %q", c.key)
	}
	if bytes.Contains(c.body, []byte(testSecret)) {
		t.Fatal("body leaks secret")
	}
}

func jsonString(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestRetriesAndResolutionsAreIdempotent(t *testing.T) {
	rec := &recorder{}
	fail := true
	var mu sync.Mutex
	_, s := tlsServer(t, func(w http.ResponseWriter, r *http.Request) {
		rec.add(r)
		mu.Lock()
		defer mu.Unlock()
		if fail {
			fail = false
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	ctx := context.Background()
	if err := s.Send(ctx, 9, "snmp", "device", 3, true); err == nil {
		t.Fatal("first attempt should fail on 503")
	}
	s.now = func() time.Time { return fixedNow.Add(30 * time.Second) }
	if err := s.Send(ctx, 9, "snmp", "device", 3, true); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if err := s.Send(ctx, 9, "snmp", "device", 3, false); err != nil {
		t.Fatalf("resolution: %v", err)
	}
	if err := s.Send(ctx, 9, "snmp", "device", 3, false); err != nil {
		t.Fatalf("resolution retry: %v", err)
	}
	r := rec.all()
	if len(r) != 4 {
		t.Fatalf("requests = %d", len(r))
	}
	for _, c := range r {
		verify(t, c)
	}
	if r[0].key != "alert-9-open" || r[1].key != r[0].key {
		t.Fatalf("open keys = %q, %q", r[0].key, r[1].key)
	}
	if r[2].key != "alert-9-cleared" || r[3].key != r[2].key {
		t.Fatalf("cleared keys = %q, %q", r[2].key, r[3].key)
	}
	if r[0].ts == r[1].ts || r[0].sig == r[1].sig {
		t.Fatal("retry must carry a fresh timestamp and signature")
	}
	if !bytes.Equal(r[2].body, r[3].body) || !bytes.Contains(r[2].body, []byte(`"event_id":"alert-9-cleared"`)) ||
		!bytes.Contains(r[2].body, []byte(`"state":"cleared"`)) {
		t.Fatalf("cleared bodies = %s / %s", r[2].body, r[3].body)
	}
	if !bytes.Contains(r[1].body, []byte(`"event_id":"alert-9-open"`)) {
		t.Fatalf("open body = %s", r[1].body)
	}
}

func TestRedirectIsNotFollowed(t *testing.T) {
	var hits sync.Map
	var code atomic.Int64
	_, s := tlsServer(t, func(w http.ResponseWriter, r *http.Request) {
		hits.Store(r.URL.Path, true)
		if r.URL.Path == "/hook" {
			http.Redirect(w, r, "/elsewhere", int(code.Load()))
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	for _, c := range []int{http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		code.Store(int64(c))
		err := s.Send(context.Background(), 1, "t", "k", 1, true)
		if err == nil || err.Error() != "webhook: receiver returned status "+strconv.Itoa(c) {
			t.Fatalf("%d: err = %v", c, err)
		}
	}
	if _, ok := hits.Load("/elsewhere"); ok {
		t.Fatal("redirect target was requested")
	}
}

type statusRT int

func (c statusRT) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: int(c), Body: io.NopCloser(strings.NewReader("x"))}, nil
}

func TestStatusBoundaries(t *testing.T) {
	// net/http treats 1xx as informational on both ends, so 199 needs a stub transport.
	s, err := FromEnv(func(k string) string {
		return map[string]string{"WEBHOOK_URL": "https://hooks.example.test/x", "WEBHOOK_SECRET": testSecret}[k]
	})
	if err != nil {
		t.Fatal(err)
	}
	for code, ok := range map[int]bool{199: false, 200: true, 299: true, 300: false, 404: false, 500: false} {
		s.client.Transport = statusRT(code)
		err := s.Send(context.Background(), 1, "t", "k", 1, true)
		if ok != (err == nil) {
			t.Errorf("status %d: err = %v", code, err)
		}
		if !ok && (err == nil || err.Error() != "webhook: receiver returned status "+strconv.Itoa(code)) {
			t.Errorf("status %d: message = %v", code, err)
		}
	}
	// And through the real TLS stack for representable codes.
	for code, ok := range map[int]bool{200: true, 299: true, 300: false} {
		_, s := tlsServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(code)
			_, _ = w.Write(bytes.Repeat([]byte("z"), maxDrain+10))
		})
		if err := s.Send(context.Background(), 1, "t", "k", 1, true); ok != (err == nil) {
			t.Errorf("tls status %d: err = %v", code, err)
		}
	}
}

// blockUntil drains the body first: net/http only cancels r.Context() on
// client disconnect once the body is consumed.
func blockUntil(release <-chan struct{}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}
}

func TestClientTimeout(t *testing.T) {
	release := make(chan struct{})
	srv, s := tlsServer(t, blockUntil(release))
	defer close(release)
	if s.client.Timeout != 10*time.Second {
		t.Fatalf("default timeout = %v", s.client.Timeout)
	}
	if idle := s.client.Transport.(*http.Transport).IdleConnTimeout; idle != 90*time.Second {
		t.Fatalf("idle conn timeout = %v", idle)
	}
	s.client.Timeout = 100 * time.Millisecond
	start := time.Now()
	err := s.Send(context.Background(), 1, "t", "k", 1, true)
	if err == nil || err.Error() != "webhook: delivery failed" {
		t.Fatalf("err = %v", err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("timeout not enforced: %v", d)
	}
	if k := logging.ErrorKind(err); k != "timeout" {
		t.Fatalf("kind = %q", k)
	}
	assertNoLeak(t, err, srv.URL)
}

func TestContextCancellationIsWrapped(t *testing.T) {
	release := make(chan struct{})
	_, s := tlsServer(t, blockUntil(release))
	defer close(release)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	err := s.Send(ctx, 1, "t", "k", 1, true)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v", err)
	}
	ctx2, cancel2 := context.WithCancel(context.Background())
	cancel2()
	if err := s.Send(ctx2, 1, "t", "k", 1, true); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled err = %v", err)
	}
}

func assertNoLeak(t *testing.T, err error, rawURL string) {
	t.Helper()
	host := strings.TrimPrefix(rawURL, "https://")
	for _, s := range []string{host, "127.0.0.1", "/hook", testSecret} {
		if strings.Contains(err.Error(), s) {
			t.Fatalf("error leaks %q: %v", s, err)
		}
	}
}

func TestTransportErrorsDoNotLeak(t *testing.T) {
	srv, s := tlsServer(t, func(w http.ResponseWriter, r *http.Request) {})
	srv.Close()
	err := s.Send(context.Background(), 1, "t", "k", 1, true)
	if err == nil || err.Error() != "webhook: delivery failed" {
		t.Fatalf("err = %v", err)
	}
	if k := logging.ErrorKind(err); k != "network" {
		t.Fatalf("kind = %q", k)
	}
	assertNoLeak(t, err, srv.URL)

	// Self-signed certificate against system roots: delivery failure, no detail.
	srv2 := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("untrusted server reached handler")
	}))
	defer srv2.Close()
	sys, err := FromEnv(func(k string) string {
		return map[string]string{"WEBHOOK_URL": srv2.URL + "/hook", "WEBHOOK_SECRET": testSecret}[k]
	})
	if err != nil {
		t.Fatal(err)
	}
	err = sys.Send(context.Background(), 1, "t", "k", 1, true)
	if err == nil || err.Error() != "webhook: delivery failed" {
		t.Fatalf("untrusted cert err = %v", err)
	}
	if k := logging.ErrorKind(err); k != "tls_certificate" {
		t.Fatalf("untrusted cert kind = %q", k)
	}
	assertNoLeak(t, err, srv2.URL)
}

func TestSendRejectsInvalidEvents(t *testing.T) {
	_, s := tlsServer(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("invalid event reached the receiver")
	})
	long64 := strings.Repeat("a", maxCodeLen)
	long65 := long64 + "a"
	cases := []struct {
		ep            uint
		trigger, kind string
	}{
		{0, "t", "k"}, {1, "", "k"}, {1, "t", ""}, {1, long65, "k"}, {1, "t", long65},
		{1, "Rack", "k"}, {1, "t", "a b"}, {1, "t", "é"}, {1, "jane@example.com", "k"}, {1, "t", "a/b"},
	}
	for _, c := range cases {
		if err := s.Send(context.Background(), c.ep, c.trigger, c.kind, 1, true); err == nil || err.Error() != "webhook: invalid event" {
			t.Errorf("Send(%d,%q,%q) = %v", c.ep, c.trigger, c.kind, err)
		}
	}
	for _, code := range []string{long64, "a", "z9", "rack_power", "a-b", "a.b", "0"} {
		if !validCode(code) {
			t.Errorf("validCode(%q) = false", code)
		}
	}
	if validCode(long65) {
		t.Error("validCode accepted 65 bytes")
	}
	for _, c := range []string{"`", "{", "/", ":", "@", "[", "A", "Z"} { // neighbours of accepted ranges
		if validCode(c) {
			t.Errorf("validCode(%q) = true", c)
		}
	}
}

func TestNilSenderIsDisabled(t *testing.T) {
	var s *Sender
	if err := s.Send(context.Background(), 0, "", "", 0, true); err != nil {
		t.Fatalf("nil Send = %v", err)
	}
}

func TestFromEnv(t *testing.T) {
	env := func(u, sec string) func(string) string {
		return func(k string) string {
			switch k {
			case "WEBHOOK_URL":
				return u
			case "WEBHOOK_SECRET":
				return sec
			}
			return ""
		}
	}
	if s, err := FromEnv(env("", "")); s != nil || err != nil {
		t.Fatalf("disabled = %v, %v", s, err)
	}
	if s, err := FromEnv(env("  ", " \t")); s != nil || err != nil {
		t.Fatalf("blank = %v, %v", s, err)
	}
	ok, err := FromEnv(env("  https://hooks.example.test:8443/a/b  ", testSecret))
	if err != nil || ok == nil || ok.url != "https://hooks.example.test:8443/a/b" || string(ok.secret) != testSecret {
		t.Fatalf("valid = %+v, %v", ok, err)
	}
	if ok.client.CheckRedirect == nil || ok.client.CheckRedirect(nil, nil) != http.ErrUseLastResponse {
		t.Fatal("redirects must not be followed")
	}
	spaced := " " + testSecret + " "
	if s, err := FromEnv(env("https://h.test/", spaced)); err != nil || string(s.secret) != spaced {
		t.Fatalf("secret must be byte for byte: %v", err)
	}

	bad := []struct{ url, secret, want string }{
		{"", testSecret, "WEBHOOK_URL missing"},
		{"https://h.test/", "", "WEBHOOK_SECRET missing"},
		{"https://h.test/", "   ", "WEBHOOK_SECRET missing"},
		{"https://h.test/", testSecret[:minSecretLen-1], "at least 32 bytes"},
		{"http://h.test/", testSecret, "absolute https URL"},
		{"HTTPS://h.test/", testSecret, ""}, // url.Parse lowercases the scheme: accepted
		{"https:h.test", testSecret, "absolute https URL"},
		{"https:///p", testSecret, "absolute https URL"},
		{"https://u:p@h.test/", testSecret, "absolute https URL"},
		{"https://u@h.test/", testSecret, "absolute https URL"},
		{"https://h.test/?a=1", testSecret, "absolute https URL"},
		{"https://h.test/?", testSecret, "absolute https URL"},
		{"https://h.test/#f", testSecret, "absolute https URL"},
		{"https://h.test/#", testSecret, "absolute https URL"},
		{"https://h.test:0/", testSecret, "absolute https URL"},
		{"https://h.test:65536/", testSecret, "absolute https URL"},
		{"https://h.test:abc/", testSecret, "absolute https URL"},
		{"https://h.test:65535/", testSecret, ""},
		{"https://h.test:1/", testSecret, ""},
		{"://bad", testSecret, "absolute https URL"},
		{"ftp://h.test/", testSecret, "absolute https URL"},
	}
	for _, c := range bad {
		s, err := FromEnv(env(c.url, c.secret))
		if c.want == "" {
			if err != nil || s == nil {
				t.Errorf("%q: unexpected %v", c.url, err)
			}
			continue
		}
		if s != nil || err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("FromEnv(%q, len %d) = %v, want %q", c.url, len(c.secret), err, c.want)
			continue
		}
		for _, leak := range []string{"h.test", "u:p", testSecret[:8]} {
			if strings.Contains(err.Error(), leak) {
				t.Errorf("error leaks %q: %v", leak, err)
			}
		}
	}
}

func TestSignMatchesIndependentHMAC(t *testing.T) {
	secret := []byte("k")
	body := []byte(`{"a":1}`)
	m := hmac.New(sha256.New, secret)
	m.Write([]byte("123." + string(body)))
	want := "sha256=" + hex.EncodeToString(m.Sum(nil))
	if got := Sign(secret, "123", body); got != want {
		t.Fatalf("Sign = %s, want %s", got, want)
	}
	if Sign(secret, "124", body) == want || Sign([]byte("j"), "123", body) == want {
		t.Fatal("signature must depend on timestamp and secret")
	}
}
