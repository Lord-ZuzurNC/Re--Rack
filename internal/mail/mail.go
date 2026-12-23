// Package mail delivers outgoing messages such as login links.
package mail

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log"
	"mime"
	"net"
	"net/mail"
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

// rootCAs verifies the relay certificate; nil means the system roots. Tests
// swap in their own CA.
var rootCAs *x509.CertPool

// errNoSTARTTLS refuses a cleartext session with a relay that is not on
// loopback, before any credentials or message content leave the process.
var errNoSTARTTLS = errors.New("SMTP relay does not offer STARTTLS; cleartext is only allowed on loopback")

// SMTP sends through a relay at Addr (host:port), authenticating with Auth when
// set. The session must upgrade to STARTTLS with a verified certificate,
// unless the connected peer is a loopback address.
//
// ponytail: no implicit-TLS (port 465) support, net/smtp only does STARTTLS;
// add a tls.Dial path if a relay offers 465 alone.
type SMTP struct {
	Addr, From string
	Auth       smtp.Auth
}

// errHeaderBreak refuses an address that would end its header line and start
// another (CR/LF header injection); the value itself is not echoed.
var errHeaderBreak = errors.New("mail address contains a line break")

// crlf turns CRLF, lone CR and lone LF into the CRLF SMTP requires.
var crlf = strings.NewReplacer("\r\n", "\r\n", "\r", "\r\n", "\n", "\r\n")

// errBadAddress refuses anything but one bare address (no display name,
// comment, group, list or quoting) that net/mail parses back to itself: the
// account email contract of models.Account.Validate. The value is not echoed.
var errBadAddress = errors.New("mail address is not a single bare address")

// bareAddress parses s as exactly one bare address.
func bareAddress(s string) (*mail.Address, error) {
	if strings.ContainsAny(s, "\r\n") {
		return nil, errHeaderBreak
	}
	addr, err := mail.ParseAddress(s)
	if err != nil || addr.Address != s {
		return nil, errBadAddress
	}
	return addr, nil
}

func (m SMTP) Send(ctx context.Context, to, subject, body string) error {
	from, err := bareAddress(m.From)
	if err != nil {
		return fmt.Errorf("SMTP_FROM: %w", err)
	}
	rcpt, err := bareAddress(to)
	if err != nil {
		return fmt.Errorf("mail recipient: %w", err)
	}
	// The recipient lives only in the SMTP envelope: the message carries a
	// static RFC 5322 empty group as To, so no account address reaches the
	// headers. From is the re-serialized parsed sender, never the raw string.
	// Q-encoding leaves plain ASCII as is and turns CR, LF and non-ASCII into
	// an RFC 2047 encoded word, so the subject stays on one header line.
	msg := fmt.Sprintf("From: %s\r\nTo: undisclosed-recipients:;\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n%s\r\n",
		from.String(), mime.QEncoding.Encode("utf-8", subject), crlf.Replace(body))
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	if err := sendMail(ctx, m.Addr, m.Auth, from.Address, []string{rcpt.Address}, []byte(msg)); err != nil {
		return fmt.Errorf("mail to %s: %w", rcpt.Address, err)
	}
	// The body (a login-link mail's token, an alert's detail) never appears
	// here, on purpose: a real mail was actually delivered, so unlike
	// LogMailer there's no need to keep the secret around for a developer to
	// read back, and no reason to let it sit in this process's own logs too.
	log.Printf("mail sent to=%s subject=%q", rcpt.Address, subject)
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
	return smtpExchange(ctx, conn, host, loopback(conn.RemoteAddr()), auth, from, to, msg)
}

// loopback reports whether the dialed peer, not the configured name, is a
// loopback IP, so a hostname resolving elsewhere never gets cleartext.
func loopback(addr net.Addr) bool {
	tcp, ok := addr.(*net.TCPAddr)
	return ok && tcp.IP.IsLoopback()
}

func smtpExchange(ctx context.Context, conn net.Conn, host string, cleartextOK bool, auth smtp.Auth, from string, to []string, msg []byte) error {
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
	// Greet first: Extension hides a failed EHLO (a timeout) as "not offered".
	if err := client.Hello("localhost"); err != nil {
		return err
	}
	if ok, _ := client.Extension("STARTTLS"); ok {
		if err := client.StartTLS(&tls.Config{ServerName: host, RootCAs: rootCAs}); err != nil {
			return err
		}
	} else if !cleartextOK {
		return errNoSTARTTLS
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
// set), else LogMailer. SMTP_FROM must be one bare address.
func FromEnv(getenv func(string) string) (Mailer, error) {
	host := getenv("SMTP_HOST")
	if host == "" {
		return LogMailer{}, nil
	}
	from := getenv("SMTP_FROM")
	if from == "" {
		return nil, fmt.Errorf("SMTP_FROM is required with SMTP_HOST")
	}
	if _, err := bareAddress(from); err != nil {
		return nil, fmt.Errorf("SMTP_FROM: %w", err)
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
