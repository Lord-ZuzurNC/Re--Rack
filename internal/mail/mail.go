// Package mail delivers outgoing messages such as login links.
package mail

import (
	"context"
	"crypto/tls"
	"fmt"
	"log"
	"net"
	"net/smtp"
	"strings"
	"time"
)

// Mailer sends one message.
type Mailer interface {
	Send(ctx context.Context, to, subject, body string) error
}

// LogMailer "sends" by writing the message to the log, without the recipient
// address: it is the mailer while SMTP_HOST is unset (local/dev use), and the
// body of a login-link mail holds a live, usable token — pairing it with the
// address it's for would turn an ordinary log line into a working credential.
type LogMailer struct{}

func (LogMailer) Send(_ context.Context, _, subject, body string) error {
	log.Printf("mail (no SMTP configured, not actually sent) subject=%q body=%q", subject, body)
	return nil
}

// On reports whether m really sends: false for the LogMailer of an app
// without SMTP_HOST.
func On(m Mailer) bool {
	_, off := m.(LogMailer)
	return !off
}

const sendTimeout = 30 * time.Second

// sendMail is replaced in tests that check message formatting.
var sendMail = sendSMTP

// SMTP sends through a relay at Addr (host:port), with STARTTLS when the relay
// offers it, authenticating with Auth when set.
//
// ponytail: no implicit-TLS (port 465) support, net/smtp only does STARTTLS;
// add a tls.Dial path if a relay offers 465 alone.
type SMTP struct {
	Addr, From string
	Auth       smtp.Auth
}

func (m SMTP) Send(ctx context.Context, to, subject, body string) error {
	msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n%s\r\n",
		m.From, to, subject, strings.ReplaceAll(body, "\n", "\r\n"))
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	if err := sendMail(ctx, m.Addr, m.Auth, m.From, []string{to}, []byte(msg)); err != nil {
		return fmt.Errorf("mail to %s: %w", to, err)
	}
	// The body (a login-link mail's token, an alert's detail) never appears
	// here, on purpose: a real mail was actually delivered, so unlike
	// LogMailer there's no need to keep the secret around for a developer to
	// read back, and no reason to let it sit in this process's own logs too.
	log.Printf("mail sent to=%s subject=%q", to, subject)
	return nil
}

// sendSMTP follows net/smtp's SendMail exchange on a connection with a
// deadline covering the greeting, STARTTLS, authentication and message.
func sendSMTP(ctx context.Context, addr string, auth smtp.Auth, from string, to []string, msg []byte) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	for _, address := range append([]string{from}, to...) {
		if strings.ContainsAny(address, "\r\n") {
			return fmt.Errorf("invalid SMTP envelope address")
		}
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	defer conn.Close()
	return smtpExchange(ctx, conn, host, auth, from, to, msg)
}

func smtpExchange(ctx context.Context, conn net.Conn, host string, auth smtp.Auth, from string, to []string, msg []byte) error {
	if deadline, ok := ctx.Deadline(); ok {
		if err := conn.SetDeadline(deadline); err != nil {
			return err
		}
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()

	client, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer client.Close()
	if ok, _ := client.Extension("STARTTLS"); ok {
		if err := client.StartTLS(&tls.Config{ServerName: host}); err != nil {
			return err
		}
	}
	if auth != nil {
		if ok, _ := client.Extension("AUTH"); !ok {
			return fmt.Errorf("SMTP server does not support AUTH")
		}
		if err := client.Auth(auth); err != nil {
			return err
		}
	}
	if err := client.Mail(from); err != nil {
		return err
	}
	for _, address := range to {
		if err := client.Rcpt(address); err != nil {
			return err
		}
	}
	data, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := data.Write(msg); err != nil {
		return err
	}
	if err := data.Close(); err != nil {
		return err
	}
	return client.Quit()
}

// FromEnv is SMTP when SMTP_HOST is set (SMTP_PORT, 587 by default; SMTP_FROM,
// required; SMTP_USERNAME and SMTP_PASSWORD, PLAIN auth when the username is
// set), else LogMailer.
func FromEnv(getenv func(string) string) (Mailer, error) {
	host := getenv("SMTP_HOST")
	if host == "" {
		return LogMailer{}, nil
	}
	from := getenv("SMTP_FROM")
	if from == "" {
		return nil, fmt.Errorf("SMTP_FROM is required with SMTP_HOST")
	}
	port := getenv("SMTP_PORT")
	if port == "" {
		port = "587"
	}
	m := SMTP{Addr: net.JoinHostPort(host, port), From: from}
	if user := getenv("SMTP_USERNAME"); user != "" {
		m.Auth = smtp.PlainAuth("", user, getenv("SMTP_PASSWORD"), host)
	}
	return m, nil
}
