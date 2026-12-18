package mail

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/smtp"
	"os"
	"strings"
	"testing"
	"time"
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
	sendMail = func(ctx context.Context, addr string, _ smtp.Auth, from string, to []string, msg []byte) error {
		if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) <= 0 || time.Until(deadline) > sendTimeout {
			t.Errorf("send deadline = %v, present %v", deadline, ok)
		}
		gotAddr, gotFrom, gotTo, gotMsg = addr, from, to, string(msg)
		return nil
	}
	defer func() { sendMail = sendSMTP }()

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

	sendMail = func(context.Context, string, smtp.Auth, string, []string, []byte) error { return errors.New("refused") }
	if err := m.Send(context.Background(), "a@example.com", "Hi", "x"); err == nil || !strings.Contains(err.Error(), "mail to a@example.com: refused") {
		t.Errorf("failure = %v", err)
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
	err := smtpExchange(ctx, conn, "localhost", nil, "sender@example.com", []string{"to@example.com"}, []byte("body"))
	if e := <-stalled; e != nil {
		t.Fatal(e)
	}
	if err == nil || ctx.Err() == nil && !strings.Contains(err.Error(), "timeout") {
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
	err := smtpExchange(ctx, conn, "localhost", nil, "sender@example.com", []string{"to@example.com"}, []byte(".body"))
	if err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
