package logging

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// receiver is a local TLS listener whose certificate (127.0.0.1, ::1,
// example.com) is signed by the CA written to caFile.
func receiver(t *testing.T) (ln net.Listener, caFile string) {
	t.Helper()
	cfg, caFile := serverConfig(t)
	ln, err := tls.Listen("tcp", "127.0.0.1:0", cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	return ln, caFile
}

func serverConfig(t *testing.T) (*tls.Config, string) {
	t.Helper()
	srv := httptest.NewTLSServer(http.NotFoundHandler())
	cfg, ca := srv.TLS.Clone(), srv.Certificate()
	srv.Close()
	caFile := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(caFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ca.Raw}), 0o600); err != nil {
		t.Fatal(err)
	}
	return cfg, caFile
}

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func newSyslog(t *testing.T, addr, caFile string) *Syslog {
	t.Helper()
	s, err := SyslogFromEnv(env(map[string]string{"SYSLOG_ADDR": addr, "SYSLOG_CA_FILE": caFile}))
	if err != nil || s == nil {
		t.Fatalf("SyslogFromEnv = %v, %v", s, err)
	}
	s.backoff = 10 * time.Millisecond
	return s
}

// run starts s.Run and returns stop, which cancels it and fails the test if
// the worker has not returned within a bound, instead of hanging the suite.
func run(t *testing.T, s *Syslog) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	return func() {
		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("Run did not return after cancel")
		}
	}
}

func start(t *testing.T, addr, caFile string) *Syslog {
	t.Helper()
	s := newSyslog(t, addr, caFile)
	t.Cleanup(run(t, s))
	return s
}

func accept(t *testing.T, ln net.Listener) net.Conn {
	t.Helper()
	c, err := acceptWithin(ln, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	return c
}

func acceptWithin(ln net.Listener, d time.Duration) (net.Conn, error) {
	type res struct {
		c   net.Conn
		err error
	}
	ch := make(chan res, 1)
	go func() { c, err := ln.Accept(); ch <- res{c, err} }()
	select {
	case r := <-ch:
		return r.c, r.err
	case <-time.After(d):
		ln.Close()
		return nil, io.ErrNoProgress
	}
}

// readFrame reads one octet-counted message.
func readFrame(r *bufio.Reader) (string, error) {
	n, err := r.ReadString(' ')
	if err != nil {
		return "", err
	}
	size, err := strconv.Atoi(strings.TrimSuffix(n, " "))
	if err != nil {
		return "", err
	}
	b := make([]byte, size)
	_, err = io.ReadFull(r, b)
	return string(b), err
}

func TestSyslogFromEnv(t *testing.T) {
	dir := t.TempDir()
	badPEM := filepath.Join(dir, "secret-bad.pem")
	if err := os.WriteFile(badPEM, []byte("secret-not-pem"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, ca := receiver(t)
	if s, err := SyslogFromEnv(env(nil)); s != nil || err != nil {
		t.Fatalf("unset = %v, %v; want disabled", s, err)
	}
	for _, tc := range []struct{ name, addr, ca, want string }{
		{"ca without addr", "", ca, "SYSLOG_CA_FILE is set without SYSLOG_ADDR"},
		{"no port", "secret-host", "", "SYSLOG_ADDR must be host:port"},
		{"no host", ":6514", "", "SYSLOG_ADDR must be host:port"},
		{"port zero", "secret-host:0", "", "SYSLOG_ADDR must be host:port"},
		{"port name", "secret-host:syslog", "", "SYSLOG_ADDR must be host:port"},
		{"port too big", "secret-host:65536", "", "SYSLOG_ADDR must be host:port"},
		{"signed port", "secret-host:+6514", "", "SYSLOG_ADDR must be host:port"},
		{"missing ca", "h:6514", filepath.Join(dir, "secret-missing.pem"), "SYSLOG_CA_FILE is unreadable"},
		{"bad ca", "h:6514", badPEM, "SYSLOG_CA_FILE holds no PEM certificate"},
	} {
		s, err := SyslogFromEnv(env(map[string]string{"SYSLOG_ADDR": tc.addr, "SYSLOG_CA_FILE": tc.ca}))
		if s != nil || err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: %v, %v; want %q without the value", tc.name, s, err, tc.want)
		}
	}
	for _, addr := range []string{"h:1", "h:65535", "[::1]:6514"} {
		s, err := SyslogFromEnv(env(map[string]string{"SYSLOG_ADDR": addr, "SYSLOG_CA_FILE": ca}))
		if err != nil || s == nil || s.addr != addr || s.tls.MinVersion != tls.VersionTLS12 || s.backoff != syslogBackoff || cap(s.queue) != syslogQueue {
			t.Errorf("%s: %+v, %v", addr, s, err)
		}
	}
	s, _ := SyslogFromEnv(env(map[string]string{"SYSLOG_ADDR": "[::1]:6514"}))
	if s.tls.ServerName != "::1" || s.pid != strconv.Itoa(os.Getpid()) {
		t.Errorf("tls/pid = %+v %q", s.tls, s.pid)
	}
}

// TestSyslogRoots checks the trust store: the system roots, plus the
// SYSLOG_CA_FILE certificate when set.
func TestSyslogRoots(t *testing.T) {
	sys, err := x509.SystemCertPool()
	if err != nil || sys.Equal(x509.NewCertPool()) {
		t.Skipf("no system roots to compare against (err=%v)", err)
	}
	_, caFile := receiver(t)
	pemBytes, err := os.ReadFile(caFile)
	if err != nil {
		t.Fatal(err)
	}
	withCA, _ := x509.SystemCertPool()
	if !withCA.AppendCertsFromPEM(pemBytes) {
		t.Fatal("test CA not appended")
	}
	for _, tc := range []struct {
		ca   string
		want *x509.CertPool
	}{{"", sys}, {caFile, withCA}} {
		s, err := SyslogFromEnv(env(map[string]string{"SYSLOG_ADDR": "h:6514", "SYSLOG_CA_FILE": tc.ca}))
		if err != nil || !s.tls.RootCAs.Equal(tc.want) {
			t.Errorf("ca %q: roots differ from expected pool (err=%v)", tc.ca, err)
		}
	}
}

func TestNextBackoff(t *testing.T) {
	want := []time.Duration{2, 4, 8, 16, 30, 30}
	wait := syslogBackoff
	for i, w := range want {
		if wait = nextBackoff(wait); wait != w*time.Second {
			t.Fatalf("step %d = %v, want %v", i+1, wait, w*time.Second)
		}
	}
	if got := nextBackoff(maxBackoff + time.Second); got != maxBackoff {
		t.Fatalf("above cap = %v, want %v", got, maxBackoff)
	}
}

// TestSyslogRunStopsWhenConnected cancels a worker that holds an open
// connection and has no message left; it must return within run's bound.
func TestSyslogRunStopsWhenConnected(t *testing.T) {
	ln, ca := receiver(t)
	s := newSyslog(t, ln.Addr().String(), ca)
	s.Write([]byte(`{"msg":"m"}`))
	stop := run(t, s)
	if err := accept(t, ln).(*tls.Conn).Handshake(); err != nil {
		t.Fatal(err)
	}
	stop()
}

func TestSyslogFrame(t *testing.T) {
	s := &Syslog{host: "rack-1", pid: "42"}
	at := time.Date(2026, 12, 26, 10, 4, 5, 123456789, time.FixedZone("x", 3600))
	for _, tc := range []struct {
		line string
		pri  int
	}{
		{`{"level":"ERROR","msg":"a"}` + "\n", 11},
		{`{"level":"ERROR+2"}`, 11},
		{`{"level":"WARN"}`, 12},
		{`{"level":"INFO"}`, 14},
		{`{"level":"DEBUG"}`, 15},
		{`not json`, 14},
	} {
		got := string(s.frame(at, []byte(tc.line)))
		msg := "<" + strconv.Itoa(tc.pri) + ">1 2026-12-26T09:04:05.123456Z rack-1 re-rack 42 - - " + strings.TrimSuffix(tc.line, "\n")
		if want := strconv.Itoa(len(msg)) + " " + msg; got != want {
			t.Errorf("frame(%q) = %q, want %q", tc.line, got, want)
		}
	}
}

func TestPrintable(t *testing.T) {
	long := strings.Repeat("a", 255)
	for in, want := range map[string]string{
		"rack-1": "rack-1", "": "-", long: long, long + "a": "-",
		"a b": "-", "a\x7f": "-", "!~": "!~", "é": "-",
	} {
		if got := printable(in); got != want {
			t.Errorf("printable(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSyslogDelivers(t *testing.T) {
	ln, ca := receiver(t)
	s := start(t, ln.Addr().String(), ca)
	line := `{"time":"x","level":"ERROR","msg":"boom"}` + "\n"
	if n, err := s.Write([]byte(line)); n != len(line) || err != nil {
		t.Fatalf("Write = %d, %v", n, err)
	}
	got, err := readFrame(bufio.NewReader(accept(t, ln)))
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`^<11>1 \d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{6}Z \S+ re-rack \d+ - - \{"time":"x","level":"ERROR","msg":"boom"\}$`)
	if !re.MatchString(got) {
		t.Fatalf("frame = %q", got)
	}
}

func TestSyslogVerifiesCertificate(t *testing.T) {
	for _, name := range []string{"unknown authority", "wrong host"} {
		ln, ca := receiver(t)
		addr := ln.Addr().String()
		if name == "unknown authority" {
			ca = ""
		} else {
			addr = "localhost:" + strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
		}
		s := start(t, addr, ca)
		s.Write([]byte(`{"msg":"secret"}`))
		c := accept(t, ln)
		if err := c.(*tls.Conn).Handshake(); err == nil {
			t.Errorf("%s: handshake succeeded", name)
		}
		if b, _ := io.ReadAll(c); len(b) != 0 {
			t.Errorf("%s: received %q", name, b)
		}
	}
}

func TestSyslogReconnectsAfterClose(t *testing.T) {
	ln, ca := receiver(t)
	s := start(t, ln.Addr().String(), ca)
	s.Write([]byte(`{"msg":"first"}`))
	c := accept(t, ln)
	if got, err := readFrame(bufio.NewReader(c)); err != nil || !strings.HasSuffix(got, `{"msg":"first"}`) {
		t.Fatalf("first = %q, %v", got, err)
	}
	c.Close()
	stop := make(chan struct{})
	defer close(stop)
	go func() { // the first write after a peer close may still succeed and be lost
		for {
			select {
			case <-stop:
				return
			case <-time.After(10 * time.Millisecond):
				s.Write([]byte(`{"msg":"again"}`))
			}
		}
	}()
	if got, err := readFrame(bufio.NewReader(accept(t, ln))); err != nil || !strings.HasSuffix(got, `{"msg":"again"}`) {
		t.Fatalf("after reconnect = %q, %v", got, err)
	}
}

func TestSyslogRetriesDialAndKeepsMessage(t *testing.T) {
	cfg, ca := serverConfig(t)
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := probe.Addr().String()
	probe.Close()
	s := start(t, addr, ca)
	s.Write([]byte(`{"msg":"kept"}`))
	time.Sleep(50 * time.Millisecond) // several refused dials
	raw, err := net.Listen("tcp", addr)
	if err != nil {
		t.Skipf("port not reusable: %v", err)
	}
	ln := tls.NewListener(raw, cfg)
	defer ln.Close()
	if got, err := readFrame(bufio.NewReader(accept(t, ln))); err != nil || !strings.HasSuffix(got, `{"msg":"kept"}`) {
		t.Fatalf("after outage = %q, %v", got, err)
	}
}

func TestSyslogQueueFullDrops(t *testing.T) {
	s, err := SyslogFromEnv(env(map[string]string{"SYSLOG_ADDR": "127.0.0.1:1"}))
	if err != nil {
		t.Fatal(err)
	}
	for range syslogQueue + 3 {
		if n, err := s.Write([]byte("x")); n != 1 || err != nil {
			t.Fatalf("Write = %d, %v", n, err)
		}
	}
	if s.Dropped() != 3 || len(s.queue) != syslogQueue {
		t.Fatalf("Dropped = %d, queued %d", s.Dropped(), len(s.queue))
	}
}

func TestSyslogConcurrentWrites(t *testing.T) {
	ln, ca := receiver(t)
	s := start(t, ln.Addr().String(), ca)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 50 {
				s.Write([]byte(`{"msg":"m"}` + "\n"))
			}
		})
	}
	wg.Wait()
	r := bufio.NewReader(accept(t, ln))
	for i := range 400 {
		if got, err := readFrame(r); err != nil || !strings.HasSuffix(got, `{"msg":"m"}`) {
			t.Fatalf("frame %d = %q, %v", i, got, err)
		}
	}
	if s.Dropped() != 0 {
		t.Fatalf("Dropped = %d", s.Dropped())
	}
}
