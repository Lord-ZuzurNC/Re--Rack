package logging

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const (
	syslogQueue   = 1024
	syslogTimeout = 10 * time.Second
	syslogBackoff = time.Second
	maxBackoff    = 30 * time.Second
)

// Syslog forwards each JSON log line written to it as an RFC 5424 message over
// verified TLS with octet counting (RFC 5425). Write never blocks: when the
// bounded queue is full the line is dropped and counted. It reports nothing
// itself, so a failing collector cannot feed log lines back into the queue.
type Syslog struct {
	addr    string
	tls     *tls.Config
	queue   chan []byte
	dropped atomic.Uint64
	host    string
	pid     string
	backoff time.Duration
}

// SyslogFromEnv reads SYSLOG_ADDR (host:port) and the optional SYSLOG_CA_FILE
// (PEM roots added to the system pool). It returns nil, nil when SYSLOG_ADDR is
// unset. Errors name the variable, never its value.
func SyslogFromEnv(getenv func(string) string) (*Syslog, error) {
	addr, caFile := getenv("SYSLOG_ADDR"), getenv("SYSLOG_CA_FILE")
	if addr == "" {
		if caFile != "" {
			return nil, errors.New("syslog: SYSLOG_CA_FILE is set without SYSLOG_ADDR")
		}
		return nil, nil
	}
	host, port, err := net.SplitHostPort(addr)
	n, perr := strconv.Atoi(port)
	// Atoi accepts "+6514", which net.Dial reads as a service name and never dials.
	if err != nil || host == "" || perr != nil || port[0] == '+' || n < 1 || n > 65535 {
		return nil, errors.New("syslog: SYSLOG_ADDR must be host:port")
	}
	roots, err := x509.SystemCertPool()
	if err != nil { // no system roots: trust only SYSLOG_CA_FILE
		roots = x509.NewCertPool()
	}
	if caFile != "" {
		pem, err := os.ReadFile(caFile)
		if err != nil {
			return nil, errors.New("syslog: SYSLOG_CA_FILE is unreadable")
		}
		if !roots.AppendCertsFromPEM(pem) {
			return nil, errors.New("syslog: SYSLOG_CA_FILE holds no PEM certificate")
		}
	}
	hostname, _ := os.Hostname()
	return &Syslog{
		addr:    addr,
		tls:     &tls.Config{RootCAs: roots, ServerName: host, MinVersion: tls.VersionTLS12},
		queue:   make(chan []byte, syslogQueue),
		host:    printable(hostname),
		pid:     strconv.Itoa(os.Getpid()),
		backoff: syslogBackoff,
	}, nil
}

// Write queues p as one message and always reports success, so io.MultiWriter
// keeps writing stdout whatever the collector does.
func (s *Syslog) Write(p []byte) (int, error) {
	select {
	case s.queue <- s.frame(time.Now(), p):
	default:
		s.dropped.Add(1)
	}
	return len(p), nil
}

// Dropped counts lines lost to a full queue.
func (s *Syslog) Dropped() uint64 { return s.dropped.Load() }

// Run sends queued messages until ctx ends, reconnecting with capped
// exponential backoff. A message that failed is resent on the next connection.
// Call it once.
func (s *Syslog) Run(ctx context.Context) {
	dialer := &tls.Dialer{NetDialer: &net.Dialer{Timeout: syslogTimeout}, Config: s.tls}
	var conn net.Conn
	defer func() {
		if conn != nil {
			conn.Close()
		}
	}()
	var msg []byte
	wait := s.backoff
	for {
		if msg == nil {
			select {
			case <-ctx.Done():
				return
			case msg = <-s.queue:
			}
		}
		var err error
		if conn == nil {
			conn, err = dialer.DialContext(ctx, "tcp", s.addr)
		}
		if err == nil {
			_ = conn.SetWriteDeadline(time.Now().Add(syslogTimeout))
			_, err = conn.Write(msg)
		}
		if err == nil {
			msg, wait = nil, s.backoff
			continue
		}
		if conn != nil {
			conn.Close()
			conn = nil
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = nextBackoff(wait)
	}
}

// nextBackoff doubles the reconnect delay up to maxBackoff.
func nextBackoff(wait time.Duration) time.Duration { return min(wait*2, maxBackoff) }

// frame builds "LEN <PRI>1 TIMESTAMP HOST re-rack PID - - JSON" with facility
// user and a severity taken from the slog level.
func (s *Syslog) frame(t time.Time, line []byte) []byte {
	line = bytes.TrimRight(line, "\n")
	var rec struct {
		Level string `json:"level"`
	}
	_ = json.Unmarshal(line, &rec)
	sev := 6
	switch {
	case strings.HasPrefix(rec.Level, "ERROR"):
		sev = 3
	case strings.HasPrefix(rec.Level, "WARN"):
		sev = 4
	case strings.HasPrefix(rec.Level, "DEBUG"):
		sev = 7
	}
	msg := fmt.Appendf(nil, "<%d>1 %s %s re-rack %s - - %s",
		8+sev, t.UTC().Format("2006-01-02T15:04:05.000000Z"), s.host, s.pid, line)
	return fmt.Appendf(nil, "%d %s", len(msg), msg)
}

// printable is h when it is a valid RFC 5424 HOSTNAME, else the nil value "-".
func printable(h string) string {
	if h == "" || len(h) > 255 {
		return "-"
	}
	for i := 0; i < len(h); i++ {
		if h[i] < 33 || h[i] > 126 {
			return "-"
		}
	}
	return h
}
