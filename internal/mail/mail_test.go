package mail

import (
	"context"
	"errors"
	"log"
	"net/smtp"
	"os"
	"strings"
	"testing"
)

func TestLogMailerSend(t *testing.T) {
	var buf strings.Builder
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)

	if err := (LogMailer{}).Send(context.Background(), "a@example.com", "Hi", "token xyz"); err != nil {
		t.Fatal(err)
	}
	got := buf.String()
	if strings.Contains(got, "a@example.com") {
		t.Errorf("log names the recipient, a secret body shouldn't be paired with who it's for: %q", got)
	}
	if !strings.Contains(got, "Hi") || !strings.Contains(got, "token xyz") {
		t.Errorf("log drops the subject or body, not just the recipient: %q", got)
	}
}

func TestOn(t *testing.T) {
	if On(LogMailer{}) || !On(SMTP{}) {
		t.Error("only the LogMailer is off")
	}
}

func TestFromEnv(t *testing.T) {
	env := func(kv map[string]string) func(string) string { return func(k string) string { return kv[k] } }

	if m, err := FromEnv(env(nil)); err != nil || m != (LogMailer{}) {
		t.Errorf("no SMTP_HOST = %#v, %v, want LogMailer", m, err)
	}
	if _, err := FromEnv(env(map[string]string{"SMTP_HOST": "relay"})); err == nil {
		t.Error("SMTP_HOST without SMTP_FROM accepted")
	}
	m, err := FromEnv(env(map[string]string{"SMTP_HOST": "relay", "SMTP_FROM": "rack@example.com"}))
	if s, ok := m.(SMTP); err != nil || !ok || s.Addr != "relay:587" || s.From != "rack@example.com" || s.Auth != nil {
		t.Errorf("default port, no auth = %#v, %v", m, err)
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
	sendMail = func(addr string, _ smtp.Auth, from string, to []string, msg []byte) error {
		gotAddr, gotFrom, gotTo, gotMsg = addr, from, to, string(msg)
		return nil
	}
	defer func() { sendMail = smtp.SendMail }()

	m := SMTP{Addr: "relay:587", From: "rack@example.com"}
	var buf strings.Builder
	log.SetOutput(&buf)
	defer log.SetOutput(os.Stderr)
	if err := m.Send(context.Background(), "a@example.com", "Hi", "line 1\nline 2"); err != nil {
		t.Fatal(err)
	}
	want := "From: rack@example.com\r\nTo: a@example.com\r\nSubject: Hi\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nline 1\r\nline 2\r\n"
	if gotAddr != "relay:587" || gotFrom != "rack@example.com" || len(gotTo) != 1 || gotTo[0] != "a@example.com" || gotMsg != want {
		t.Errorf("sent %q %q %q %q", gotAddr, gotFrom, gotTo, gotMsg)
	}
	if logged := buf.String(); !strings.Contains(logged, "a@example.com") || !strings.Contains(logged, "Hi") || strings.Contains(logged, "line 1") {
		t.Errorf("a sent mail's own log should name who and the subject, never the body: %q", logged)
	}

	sendMail = func(string, smtp.Auth, string, []string, []byte) error { return errors.New("refused") }
	if err := m.Send(context.Background(), "a@example.com", "Hi", "x"); err == nil || !strings.Contains(err.Error(), "mail to a@example.com: refused") {
		t.Errorf("failure = %v", err)
	}
}
