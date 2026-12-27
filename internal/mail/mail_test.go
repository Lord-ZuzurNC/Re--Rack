package mail

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http/httptest"
	"net/smtp"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/logging"
)

func TestLogMailerSend(t *testing.T) {
	var buf strings.Builder
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)

	if err := (LogMailer{}).Send(context.Background(), "a@example.com", "Hi", "token xyz"); err != nil {
		t.Fatal(err)
	}
	got := buf.String()
	if strings.Contains(got, "a@example.com") || strings.Contains(got, "token xyz") || !strings.Contains(got, "mail not sent") {
		t.Errorf("the normal log must say mail is off, without recipient or body: %q", got)
	}

	buf.Reset()
	var dev strings.Builder
	if err := (LogMailer{Dev: &dev}).Send(context.Background(), "a@example.com", "Hi", "token xyz"); err != nil {
		t.Fatal(err)
	}
	if buf.Len() != 0 {
		t.Errorf("dev mail reached the normal log: %q", buf.String())
	}
	if d := dev.String(); strings.Contains(d, "a@example.com") || !strings.Contains(d, "Subject: Hi") || !strings.Contains(d, "token xyz") {
		t.Errorf("dev output = %q, want subject and body, no recipient", d)
	}
}

func TestOn(t *testing.T) {
	if On(LogMailer{}) || On(LogMailer{Dev: io.Discard}) || !On(SMTP{}) {
		t.Error("only the LogMailer is off")
	}
	if DevLog(LogMailer{}) || !DevLog(LogMailer{Dev: io.Discard}) || DevLog(SMTP{}) {
		t.Error("only a LogMailer with Dev logs for developers")
	}
}

func TestStaticErrorsAreLoggable(t *testing.T) {
	if got := logging.ErrorKind(fmt.Errorf("mail: %w", errNoSTARTTLS)); got != errNoSTARTTLS.Error() {
		t.Errorf("ErrorKind = %q, want the static STARTTLS message", got)
	}
	if got := logging.ErrorKind(fmt.Errorf("mail recipient: %w", errBadAddress)); got != errBadAddress.Error() {
		t.Errorf("ErrorKind = %q", got)
	}
}

func TestIsStaticKind(t *testing.T) {
	for _, e := range []error{errNoSTARTTLS, errHeaderBreak, errBadAddress, errBadEnvelope, errNoAuth, errNoMail} {
		if !IsStaticKind(logging.ErrorKind(fmt.Errorf("mail: %w", e))) {
			t.Errorf("IsStaticKind(%q) = false", e)
		}
	}
	for _, s := range []string{"", "internal", "mail address is not a single bare address: ops", "private_token"} {
		if IsStaticKind(s) {
			t.Errorf("IsStaticKind(%q) = true", s)
		}
	}
}

func TestFromEnvDevLog(t *testing.T) {
	env := func(kv map[string]string) func(string) string { return func(k string) string { return kv[k] } }
	if m, err := FromEnv(env(map[string]string{"MAIL_DEV_LOG": "true"})); err != nil || m != (LogMailer{Dev: os.Stderr}) {
		t.Errorf("MAIL_DEV_LOG=true = %#v, %v, want stderr dev mailer", m, err)
	}
	if m, err := FromEnv(env(map[string]string{"MAIL_DEV_LOG": "false"})); m != nil || err != errNoMail {
		t.Errorf("MAIL_DEV_LOG=false without SMTP_HOST = %#v, %v, want errNoMail", m, err)
	}
	for name, kv := range map[string]map[string]string{
		"with SMTP_HOST": {"MAIL_DEV_LOG": "true", "SMTP_HOST": "relay", "SMTP_FROM": "f@example.com"},
		"TRUE":           {"MAIL_DEV_LOG": "TRUE"},
		"1":              {"MAIL_DEV_LOG": "1"},
	} {
		if m, err := FromEnv(env(kv)); m != nil || err == nil || !strings.HasPrefix(err.Error(), "MAIL_DEV_LOG") {
			t.Errorf("%s = %#v, %v, want a refusal", name, m, err)
		}
	}
	if _, err := FromEnv(env(map[string]string{"MAIL_DEV_LOG": "true", "SMTP_ALLOW_PLAINTEXT_LAN": "true"})); err == nil {
		t.Error("dev mode hid an invalid SMTP_ALLOW_PLAINTEXT_LAN")
	}
}

func TestFromEnv(t *testing.T) {
	env := func(kv map[string]string) func(string) string { return func(k string) string { return kv[k] } }

	m, err := FromEnv(env(nil))
	if m != nil || err != errNoMail {
		t.Errorf("no SMTP_HOST = %#v, %v, want errNoMail", m, err)
	}
	// main logs config errors whole: the message must name the fix and stay data-free.
	for _, want := range []string{"SMTP_HOST and SMTP_FROM", "MAIL_DEV_LOG=true"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("errNoMail = %q, want it to name %s", err, want)
		}
	}
	if logging.ErrorKind(err) != err.Error() {
		t.Errorf("errNoMail is not a static error kind")
	}
	if _, err := FromEnv(env(map[string]string{"SMTP_HOST": "relay"})); err == nil {
		t.Error("SMTP_HOST without SMTP_FROM accepted")
	}
	m, err = FromEnv(env(map[string]string{"SMTP_HOST": "relay", "SMTP_FROM": "rack@example.com"}))
	if s, ok := m.(SMTP); err != nil || !ok || s.Addr != "relay:587" || s.From != "rack@example.com" || s.Auth != nil {
		t.Errorf("default port, no auth = %#v, %v", m, err)
	}
	for _, from := range []string{"Re::Rack <rack@example.com>", "<rack@example.com>", "rack@example.com, b@example.com", "rack@example.com\r\nBcc: evil@example.com"} {
		m, err := FromEnv(env(map[string]string{"SMTP_HOST": "relay", "SMTP_FROM": from}))
		if m != nil || err == nil || !strings.HasPrefix(err.Error(), "SMTP_FROM: ") || strings.Contains(err.Error(), "example.com") {
			t.Errorf("SMTP_FROM %q = %#v, %v, want a refusal not echoing it", from, m, err)
		}
	}
	m, _ = FromEnv(env(map[string]string{"SMTP_HOST": "relay", "SMTP_PORT": "25", "SMTP_FROM": "f@example.com", "SMTP_USERNAME": "u", "SMTP_PASSWORD": "p"}))
	if s := m.(SMTP); s.Addr != "relay:25" || s.Auth == nil {
		t.Errorf("port and auth = %#v", s)
	}
}

func TestSMTPSend(t *testing.T) {
	var gotAddr, gotFrom string
	var gotTo []string
	var gotMsg string
	var gotLAN bool
	sendMail = func(ctx context.Context, addr string, _ smtp.Auth, lan bool, from string, to []string, msg []byte) error {
		if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) <= 0 || time.Until(deadline) > sendTimeout {
			t.Errorf("send deadline = %v, present %v", deadline, ok)
		}
		gotAddr, gotLAN, gotFrom, gotTo, gotMsg = addr, lan, from, to, string(msg)
		return nil
	}
	defer func() { sendMail = sendSMTP }()

	log.SetOutput(io.Discard)
	for _, lan := range []bool{false, true} {
		if err := (SMTP{Addr: "relay:25", From: "rack@example.com", PlaintextLAN: lan}).Send(context.Background(), "a@example.com", "Hi", "x"); err != nil || gotLAN != lan {
			t.Errorf("PlaintextLAN %v reached the transport as %v, %v", lan, gotLAN, err)
		}
	}

	m := SMTP{Addr: "relay:587", From: "rack@example.com"}
	var buf strings.Builder
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)
	if err := m.Send(context.Background(), "a@example.com", "Hi", "line 1\nline 2"); err != nil {
		t.Fatal(err)
	}
	want := "From: <rack@example.com>\r\nTo: undisclosed-recipients:;\r\nSubject: Hi\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nline 1\r\nline 2\r\n"
	if gotAddr != "relay:587" || gotFrom != "rack@example.com" || gotMsg != want {
		t.Errorf("sent %q %q %q", gotAddr, gotFrom, gotMsg)
	}
	if len(gotTo) != 1 || gotTo[0] != "a@example.com" {
		t.Errorf("envelope recipients = %q, want exactly a@example.com", gotTo)
	}
	if strings.Contains(gotMsg, "a@example.com") {
		t.Errorf("raw message discloses the recipient: %q", gotMsg)
	}
	if logged := buf.String(); !strings.Contains(logged, "mail sent") || strings.Contains(logged, "a@example.com") || strings.Contains(logged, "line 1") {
		t.Errorf("a sent mail's log should name neither recipient nor body: %q", logged)
	}

	sendMail = func(context.Context, string, smtp.Auth, bool, string, []string, []byte) error {
		return errors.New("refused")
	}
	if err := m.Send(context.Background(), "a@example.com", "Hi", "x"); err == nil || err.Error() != "mail: refused" {
		t.Errorf("failure = %v, want no recipient address", err)
	}
}

func TestSMTPSendNeutralizesHeaderInjection(t *testing.T) {
	var gotMsg string
	sent := 0
	sendMail = func(_ context.Context, _ string, _ smtp.Auth, _ bool, _ string, _ []string, msg []byte) error {
		sent++
		gotMsg = string(msg)
		return nil
	}
	defer func() { sendMail = sendSMTP }()
	log.SetOutput(io.Discard)
	defer log.SetOutput(os.Stderr)

	m := SMTP{Addr: "relay:587", From: "rack@example.com"}
	if err := m.Send(context.Background(), "a@example.com", "Hi\r\nBcc: evil@example.com", "a\r\nb\rc\nd"); err != nil {
		t.Fatal(err)
	}
	head, body, _ := strings.Cut(gotMsg, "\r\n\r\n")
	want := "From: <rack@example.com>\r\nTo: undisclosed-recipients:;\r\nSubject: =?utf-8?q?Hi=0D=0ABcc:_evil@example.com?=\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8"
	if head != want {
		t.Errorf("headers = %q, want %q", head, want)
	}
	if body != "a\r\nb\r\nc\r\nd\r\n" {
		t.Errorf("body line endings = %q, want CRLF only, lines kept", body)
	}

	if err := m.Send(context.Background(), "a@example.com", "Été", "x"); err != nil || !strings.Contains(gotMsg, "\r\nSubject: =?utf-8?q?=C3=89t=C3=A9?=\r\n") {
		t.Errorf("non-ASCII subject = %v, %q", err, gotMsg)
	}

	sent = 0
	for _, tc := range []struct{ from, to string }{
		{"rack@example.com", "a@example.com\r\nBcc: evil@example.com"},
		{"rack@example.com", "a@example.com\nBcc: evil@example.com"},
		{"rack@example.com\rX: y", "a@example.com"},
	} {
		err := SMTP{Addr: "relay:587", From: tc.from}.Send(context.Background(), tc.to, "Hi", "x")
		if !errors.Is(err, errHeaderBreak) {
			t.Errorf("from %q to %q = %v, want errHeaderBreak", tc.from, tc.to, err)
		}
	}
	if sent != 0 {
		t.Errorf("%d injected messages reached the relay", sent)
	}
}

func TestSMTPSendAcceptsBareAddresses(t *testing.T) {
	var gotFrom string
	var gotTo []string
	var gotMsg string
	sendMail = func(_ context.Context, _ string, _ smtp.Auth, _ bool, from string, to []string, msg []byte) error {
		gotFrom, gotTo, gotMsg = from, to, string(msg)
		return nil
	}
	defer func() { sendMail = sendSMTP }()
	log.SetOutput(io.Discard)
	defer log.SetOutput(os.Stderr)

	err := SMTP{Addr: "relay:587", From: "no-reply+rack@mail.example.com"}.Send(context.Background(), "first.last+tag@sub.example.org", "Hi", "x")
	head, _, _ := strings.Cut(gotMsg, "\r\nSubject:")
	if err != nil || gotFrom != "no-reply+rack@mail.example.com" || len(gotTo) != 1 || gotTo[0] != "first.last+tag@sub.example.org" ||
		head != "From: <no-reply+rack@mail.example.com>\r\nTo: undisclosed-recipients:;" || strings.Contains(gotMsg, "first.last") {
		t.Errorf("sent %v from %q to %q, headers %q", err, gotFrom, gotTo, head)
	}
}

func TestSMTPSendRefusesAmbiguousAddresses(t *testing.T) {
	sent := 0
	sendMail = func(context.Context, string, smtp.Auth, bool, string, []string, []byte) error {
		sent++
		return nil
	}
	defer func() { sendMail = sendSMTP }()

	for _, bad := range []string{
		"",
		"not-an-address",
		"Bob <a@example.com>",
		"<a@example.com>",
		" a@example.com",
		"a@example.com ",
		"a@example.com (comment)",
		"a@example.com, evil@example.com",
		"a@example.com,evil@example.com",
		"group: a@example.com;",
		`"a b"@example.com`,
		`"evil@example.com" <a@example.com>`,
		"=?utf-8?q?evil?= <a@example.com>",
	} {
		err := SMTP{Addr: "relay:587", From: "rack@example.com"}.Send(context.Background(), bad, "Hi", "x")
		if !errors.Is(err, errBadAddress) || !strings.HasPrefix(err.Error(), "mail recipient: ") || bad != "" && strings.Contains(err.Error(), bad) {
			t.Errorf("recipient %q = %v, want errBadAddress, value not echoed", bad, err)
		}
		err = SMTP{Addr: "relay:587", From: bad}.Send(context.Background(), "a@example.com", "Hi", "x")
		if !errors.Is(err, errBadAddress) || !strings.HasPrefix(err.Error(), "SMTP_FROM: ") {
			t.Errorf("from %q = %v, want errBadAddress", bad, err)
		}
	}
	if sent != 0 {
		t.Errorf("%d messages with an ambiguous address reached the relay", sent)
	}
}

func TestSMTPExchangeTimesOutOnStalledRelay(t *testing.T) {
	conn, relay := net.Pipe()
	defer conn.Close()
	defer relay.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	stalled := make(chan error, 1)
	go func() {
		if _, err := fmt.Fprint(relay, "220 test relay\r\n"); err != nil {
			stalled <- err
			return
		}
		line, err := bufio.NewReader(relay).ReadString('\n')
		if err == nil && !strings.HasPrefix(line, "EHLO ") {
			err = fmt.Errorf("expected EHLO, got %q", line)
		}
		stalled <- err
		// Hold the connection open without answering the greeting.
	}()
	err := smtpExchange(ctx, conn, "localhost", false, nil, "sender@example.com", []string{"to@example.com"}, []byte("body"))
	_ = conn.Close() // Unblocks a relay still writing or reading if the exchange returned early.
	if e := <-stalled; e != nil {
		t.Fatal(e)
	}
	if err == nil || errors.Is(err, errNoSTARTTLS) || ctx.Err() == nil && !strings.Contains(err.Error(), "timeout") {
		t.Fatalf("stalled SMTP exchange returned %v", err)
	}
}

func TestSMTPExchangeDeliversMessage(t *testing.T) {
	conn, relay := net.Pipe()
	defer conn.Close()
	defer relay.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- func() error {
			if _, err := fmt.Fprint(relay, "220 test relay\r\n"); err != nil {
				return err
			}
			read := bufio.NewReader(relay)
			for _, step := range []struct{ want, answer string }{
				{"EHLO localhost", "250 hello\r\n"},
				{"MAIL FROM:<sender@example.com>", "250 OK\r\n"},
				{"RCPT TO:<to@example.com>", "250 OK\r\n"},
				{"DATA", "354 ready\r\n"},
				{"..body", ""}, // SMTP dot-stuffs the leading dot.
				{".", "250 queued\r\n"},
				{"QUIT", "221 bye\r\n"},
			} {
				line, err := read.ReadString('\n')
				if err != nil {
					return err
				}
				if line != step.want+"\r\n" {
					return fmt.Errorf("relay read %q, want %q", line, step.want)
				}
				if step.answer != "" {
					if _, err := fmt.Fprint(relay, step.answer); err != nil {
						return err
					}
				}
			}
			return nil
		}()
	}()
	err := smtpExchange(ctx, conn, "localhost", true, nil, "sender@example.com", []string{"to@example.com"}, []byte(".body"))
	_ = conn.Close() // Unblocks a relay still writing or reading if the exchange returned early.
	if err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// relay greets, then reads one line per step and answers it; after the
// STARTTLS step it continues over TLS with cfg.
func relay(conn net.Conn, cfg *tls.Config, steps [][2]string) error {
	if _, err := fmt.Fprint(conn, "220 test relay\r\n"); err != nil {
		return err
	}
	rw := conn
	read := bufio.NewReader(rw)
	for _, step := range steps {
		line, err := read.ReadString('\n')
		if err != nil {
			return err
		}
		if line != step[0]+"\r\n" {
			return fmt.Errorf("relay read %q, want %q", line, step[0])
		}
		if _, err := fmt.Fprint(rw, step[1]); err != nil {
			return err
		}
		if step[0] == "STARTTLS" {
			upgraded := tls.Server(conn, cfg)
			if err := upgraded.Handshake(); err != nil {
				return err
			}
			rw, read = upgraded, bufio.NewReader(upgraded)
		}
	}
	return nil
}

// relayTLS returns a server certificate for example.com and a pool trusting it.
func relayTLS(t *testing.T) (*tls.Config, *x509.CertPool) {
	srv := httptest.NewTLSServer(nil)
	t.Cleanup(srv.Close)
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	return &tls.Config{Certificates: srv.TLS.Certificates}, pool
}

func exchange(cleartextOK bool, auth smtp.Auth, cfg *tls.Config, steps [][2]string) (client, server error) {
	conn, peer := net.Pipe()
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		err := relay(peer, cfg, steps)
		_, _ = io.Copy(io.Discard, peer) // Drain the client's TLS close alert on the synchronous pipe.
		done <- err
	}()
	client = smtpExchange(ctx, conn, "example.com", cleartextOK, auth, "sender@example.com", []string{"to@example.com"}, []byte("secret body"))
	_ = conn.Close()
	return client, <-done
}

func TestSMTPExchangeRefusesCleartextToRemoteRelay(t *testing.T) {
	client, server := exchange(false, smtp.PlainAuth("", "u", "p", "example.com"), nil, [][2]string{
		{"EHLO localhost", "250-hello\r\n250 AUTH PLAIN\r\n"},
		{"nothing more: no AUTH, MAIL or DATA", ""},
	})
	if !errors.Is(client, errNoSTARTTLS) {
		t.Errorf("client error = %v, want errNoSTARTTLS", client)
	}
	if !errors.Is(server, io.EOF) {
		t.Errorf("relay saw %v after the refusal, want the connection closed", server)
	}
}

func TestSMTPExchangeSendsOverVerifiedSTARTTLS(t *testing.T) {
	cfg, pool := relayTLS(t)
	rootCAs = pool
	defer func() { rootCAs = nil }()
	client, server := exchange(false, smtp.PlainAuth("", "u", "p", "example.com"), cfg, [][2]string{
		{"EHLO localhost", "250-hello\r\n250 STARTTLS\r\n"},
		{"STARTTLS", "220 go ahead\r\n"},
		{"EHLO localhost", "250-hello\r\n250 AUTH PLAIN\r\n"},
		{"AUTH PLAIN AHUAcA==", "235 ok\r\n"},
		{"MAIL FROM:<sender@example.com>", "250 OK\r\n"},
		{"RCPT TO:<to@example.com>", "250 OK\r\n"},
		{"DATA", "354 ready\r\n"},
		{"secret body", ""},
		{".", "250 queued\r\n"},
		{"QUIT", "221 bye\r\n"},
	})
	if client != nil || server != nil {
		t.Fatalf("client %v, relay %v", client, server)
	}
}

func TestSMTPExchangeRejectsUnverifiedCertificate(t *testing.T) {
	cfg, _ := relayTLS(t) // rootCAs stays nil: the system roots don't trust this CA.
	client, server := exchange(false, smtp.PlainAuth("", "u", "p", "example.com"), cfg, [][2]string{
		{"EHLO localhost", "250-hello\r\n250 STARTTLS\r\n"},
		{"STARTTLS", "220 go ahead\r\n"},
	})
	var unknown x509.UnknownAuthorityError
	if !errors.As(client, &unknown) {
		t.Errorf("client error = %v, want an unknown authority", client)
	}
	if server == nil {
		t.Error("relay completed a handshake the client should have aborted")
	}
}

func TestCleartextPeer(t *testing.T) {
	pipe, other := net.Pipe()
	defer pipe.Close()
	defer other.Close()
	auth := smtp.PlainAuth("", "u", "p", "relay")
	tcp := func(ip string, port int) net.Addr { return &net.TCPAddr{IP: net.ParseIP(ip), Port: port} }
	for _, tc := range []struct {
		addr net.Addr
		lan  bool
		auth smtp.Auth
		want bool
	}{
		{tcp("127.0.0.1", 587), false, auth, true}, // loopback unchanged, any port, auth allowed
		{tcp("::1", 25), false, nil, true},
		{tcp("10.0.0.1", 25), false, nil, false}, // option absent
		{tcp("10.0.0.1", 25), true, nil, true},
		{tcp("172.16.0.5", 25), true, nil, true},
		{tcp("192.168.1.1", 25), true, nil, true},
		{tcp("fd00::25", 25), true, nil, true},
		{tcp("::ffff:10.0.0.1", 25), true, nil, true},
		{tcp("10.0.0.1", 25), true, auth, false}, // credentials never cross cleartext
		{tcp("10.0.0.1", 587), true, nil, false},
		{tcp("10.0.0.1", 24), true, nil, false},
		{tcp("10.0.0.1", 26), true, nil, false},
		{tcp("8.8.8.8", 25), true, nil, false}, // public
		{tcp("2001:db8::1", 25), true, nil, false},
		{tcp("100.64.0.1", 25), true, nil, false}, // CGNAT is not RFC 1918
		{tcp("169.254.1.1", 25), true, nil, false},
		{pipe.RemoteAddr(), true, nil, false},
	} {
		if got := cleartextPeer(tc.addr, tc.lan, tc.auth); got != tc.want {
			t.Errorf("cleartextPeer(%v, lan %v, auth %v) = %v, want %v", tc.addr, tc.lan, tc.auth != nil, got, tc.want)
		}
	}
}

func TestFromEnvPlaintextLAN(t *testing.T) {
	env := func(kv map[string]string) func(string) string { return func(k string) string { return kv[k] } }
	base := func(extra ...string) map[string]string {
		kv := map[string]string{"SMTP_HOST": "relay", "SMTP_PORT": "25", "SMTP_FROM": "f@example.com"}
		for i := 0; i < len(extra); i += 2 {
			kv[extra[i]] = extra[i+1]
		}
		return kv
	}
	for _, v := range []string{"", "false"} {
		m, err := FromEnv(env(base("SMTP_ALLOW_PLAINTEXT_LAN", v)))
		if s, ok := m.(SMTP); err != nil || !ok || s.PlaintextLAN {
			t.Errorf("SMTP_ALLOW_PLAINTEXT_LAN=%q = %#v, %v, want off", v, m, err)
		}
	}
	m, err := FromEnv(env(base("SMTP_ALLOW_PLAINTEXT_LAN", "true")))
	if s, ok := m.(SMTP); err != nil || !ok || !s.PlaintextLAN || s.Addr != "relay:25" || s.Auth != nil {
		t.Errorf("valid LAN relay = %#v, %v", m, err)
	}
	for name, kv := range map[string]map[string]string{
		"TRUE":             base("SMTP_ALLOW_PLAINTEXT_LAN", "TRUE"),
		"1":                base("SMTP_ALLOW_PLAINTEXT_LAN", "1"),
		"yes":              base("SMTP_ALLOW_PLAINTEXT_LAN", "yes"),
		"invalid, no host": {"SMTP_ALLOW_PLAINTEXT_LAN": "on"},
		"no host":          {"SMTP_ALLOW_PLAINTEXT_LAN": "true"},
		"default port":     base("SMTP_ALLOW_PLAINTEXT_LAN", "true", "SMTP_PORT", ""),
		"port 587":         base("SMTP_ALLOW_PLAINTEXT_LAN", "true", "SMTP_PORT", "587"),
		"username":         base("SMTP_ALLOW_PLAINTEXT_LAN", "true", "SMTP_USERNAME", "u"),
		"password":         base("SMTP_ALLOW_PLAINTEXT_LAN", "true", "SMTP_PASSWORD", "p"),
	} {
		if m, err := FromEnv(env(kv)); m != nil || err == nil || !strings.HasPrefix(err.Error(), "SMTP_ALLOW_PLAINTEXT_LAN") {
			t.Errorf("%s = %#v, %v, want a refusal", name, m, err)
		}
	}
}

// cleartextDelivery is a relay without STARTTLS taking one message.
var cleartextDelivery = [][2]string{
	{"EHLO localhost", "250 hello\r\n"},
	{"MAIL FROM:<sender@example.com>", "250 OK\r\n"},
	{"RCPT TO:<to@example.com>", "250 OK\r\n"},
	{"DATA", "354 ready\r\n"},
	{"secret body", ""},
	{".", "250 queued\r\n"},
	{"QUIT", "221 bye\r\n"},
}

func TestSMTPExchangePlaintextLANRelay(t *testing.T) {
	private := &net.TCPAddr{IP: net.ParseIP("10.1.2.3"), Port: 25}
	if client, server := exchange(cleartextPeer(private, true, nil), nil, nil, cleartextDelivery); client != nil || server != nil {
		t.Errorf("private LAN relay: client %v, relay %v", client, server)
	}
	public := &net.TCPAddr{IP: net.ParseIP("203.0.113.7"), Port: 25}
	client, server := exchange(cleartextPeer(public, true, nil), nil, nil, [][2]string{
		{"EHLO localhost", "250 hello\r\n"},
		{"nothing more: no MAIL or DATA", ""},
	})
	if !errors.Is(client, errNoSTARTTLS) || !errors.Is(server, io.EOF) {
		t.Errorf("public relay: client %v, relay %v, want errNoSTARTTLS before MAIL", client, server)
	}
}

func TestSMTPExchangePlaintextLANStillUsesSTARTTLS(t *testing.T) {
	cfg, pool := relayTLS(t)
	client, server := exchange(true, nil, cfg, [][2]string{
		{"EHLO localhost", "250-hello\r\n250 STARTTLS\r\n"},
		{"STARTTLS", "220 go ahead\r\n"},
	})
	var unknown x509.UnknownAuthorityError
	if !errors.As(client, &unknown) || server == nil {
		t.Errorf("unverified STARTTLS on a LAN relay: client %v, relay %v, want refusal without cleartext fallback", client, server)
	}

	rootCAs = pool
	defer func() { rootCAs = nil }()
	client, server = exchange(true, nil, cfg, [][2]string{
		{"EHLO localhost", "250-hello\r\n250 STARTTLS\r\n"},
		{"STARTTLS", "220 go ahead\r\n"},
		{"EHLO localhost", "250 hello\r\n"},
		{"MAIL FROM:<sender@example.com>", "250 OK\r\n"},
		{"RCPT TO:<to@example.com>", "250 OK\r\n"},
		{"DATA", "354 ready\r\n"},
		{"secret body", ""},
		{".", "250 queued\r\n"},
		{"QUIT", "221 bye\r\n"},
	})
	if client != nil || server != nil {
		t.Errorf("verified STARTTLS on a LAN relay: client %v, relay %v", client, server)
	}
}

func TestSendSMTPAllowsCleartextOnLoopback(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	accepted := make(chan net.Conn, 1)
	done := make(chan error, 1)
	go func() {
		conn, err := ln.Accept()
		accepted <- conn // nil when Accept failed
		if err != nil {
			done <- err
			return
		}
		defer conn.Close()
		done <- relay(conn, nil, [][2]string{
			{"EHLO localhost", "250 hello\r\n"},
			{"MAIL FROM:<sender@example.com>", "250 OK\r\n"},
			{"RCPT TO:<to@example.com>", "250 OK\r\n"},
			{"DATA", "354 ready\r\n"},
			{"body", ""},
			{".", "250 queued\r\n"},
			{"QUIT", "221 bye\r\n"},
		})
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err = sendSMTP(ctx, ln.Addr().String(), nil, false, "sender@example.com", []string{"to@example.com"}, []byte("body"))
	_ = ln.Close() // Ends Accept if sendSMTP never dialed.
	if conn := <-accepted; conn != nil {
		// The relay has nothing left to read once the client is done: a relay
		// still waiting for a client that returned early fails now.
		_ = conn.SetDeadline(time.Now())
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("relay: %v", err)
	}
}
