// Package mail delivers outgoing messages such as login links.
package mail

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"strings"
	"time"
)

// Mailer sends one message.
type Mailer interface {
	Send(ctx context.Context, to, subject, body string) error
}

// LogMailer sends nothing; FromEnv only returns it with Dev. A login
// mail body holds a live token, so it never reaches the JSON log. Only with
// Dev set (MAIL_DEV_LOG=true, local development) is the subject and body
// written there, in plain text, still without the recipient address.
type LogMailer struct{ Dev io.Writer }

func (m LogMailer) Send(ctx context.Context, _, subject, body string) error {
	if m.Dev == nil {
		slog.WarnContext(ctx, "mail not sent: no SMTP relay configured")
		return nil
	}
	_, err := fmt.Fprintf(m.Dev, "--- DEV MAIL (not sent) ---\nSubject: %s\n\n%s\n---\n", subject, body)
	return err
}

// DevLog reports whether m writes mail to the developer output.
func DevLog(m Mailer) bool {
	l, ok := m.(LogMailer)
	return ok && l.Dev != nil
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

// errNoSTARTTLS refuses a cleartext session with a relay that cleartextPeer
// does not allow, before any credentials or message content leave the process.
var errNoSTARTTLS error = staticErr("SMTP relay does not offer STARTTLS; cleartext is only allowed on loopback, or with SMTP_ALLOW_PLAINTEXT_LAN on a private relay at port 25 without auth")

// staticErr is a constant, data-free message that logs may print whole.
type staticErr string

func (e staticErr) Error() string   { return string(e) }
func (e staticErr) LogKind() string { return string(e) }

var (
	errBadEnvelope error = staticErr("invalid SMTP envelope address")
	errNoAuth      error = staticErr("SMTP server does not support AUTH")
)

// IsStaticKind reports whether kind is the exact message of one of this
// package's staticErr values, the only free text ErrorKind takes from mail.
func IsStaticKind(kind string) bool {
	for _, e := range []error{errNoSTARTTLS, errHeaderBreak, errBadAddress, errBadEnvelope, errNoAuth, errNoMail} {
		if e.Error() == kind {
			return true
		}
	}
	return false
}

// SMTP sends through a relay at Addr (host:port), authenticating with Auth when
// set. The session must upgrade to STARTTLS with a verified certificate,
// unless the connected peer is a loopback address, or PlaintextLAN is set and
// the peer is a private IP on port 25 with no Auth.
//
// ponytail: no implicit-TLS (port 465) support, net/smtp only does STARTTLS;
// add a tls.Dial path if a relay offers 465 alone.
type SMTP struct {
	Addr, From   string
	Auth         smtp.Auth
	PlaintextLAN bool
}

// errHeaderBreak refuses an address that would end its header line and start
// another (CR/LF header injection); the value itself is not echoed.
var errHeaderBreak error = staticErr("mail address contains a line break")

// crlf turns CRLF, lone CR and lone LF into the CRLF SMTP requires.
var crlf = strings.NewReplacer("\r\n", "\r\n", "\r", "\r\n", "\n", "\r\n")

// errBadAddress refuses anything but one bare address (no display name,
// comment, group, list or quoting) that net/mail parses back to itself: the
// account email contract of models.Account.Validate. The value is not echoed.
var errBadAddress error = staticErr("mail address is not a single bare address")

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
	if err := sendMail(ctx, m.Addr, m.Auth, m.PlaintextLAN, from.Address, []string{rcpt.Address}, []byte(msg)); err != nil {
		// No address in the error: callers log it, and logs exclude addresses.
		return fmt.Errorf("mail: %w", err)
	}
	// Neither the recipient nor the body (a login token, an alert's detail).
	slog.InfoContext(ctx, "mail sent")
	return nil
}

// sendSMTP follows net/smtp's SendMail exchange on a connection with a
// deadline covering the greeting, STARTTLS, authentication and message.
func sendSMTP(ctx context.Context, addr string, auth smtp.Auth, lan bool, from string, to []string, msg []byte) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	for _, address := range append([]string{from}, to...) {
		if strings.ContainsAny(address, "\r\n") {
			return errBadEnvelope
		}
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return err
	}
	defer conn.Close()
	return smtpExchange(ctx, conn, host, cleartextPeer(conn.RemoteAddr(), lan, auth), auth, from, to, msg)
}

// cleartextPeer reports whether the dialed peer, not the configured name, may
// skip STARTTLS: a loopback IP, or with lan a private IP (RFC 1918, ULA) on
// port 25 with no credentials. A hostname resolving elsewhere never gets it.
func cleartextPeer(addr net.Addr, lan bool, auth smtp.Auth) bool {
	tcp, ok := addr.(*net.TCPAddr)
	return ok && (tcp.IP.IsLoopback() || lan && auth == nil && tcp.Port == 25 && tcp.IP.IsPrivate())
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
			return errNoAuth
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

// errNoMail refuses to start with neither a relay nor the developer mailer.
var errNoMail error = staticErr("SMTP_HOST is unset: set SMTP_HOST and SMTP_FROM to send login links, or MAIL_DEV_LOG=true on an isolated test stack only")

// FromEnv is SMTP when SMTP_HOST is set (SMTP_PORT, 587 by default; SMTP_FROM,
// required; SMTP_USERNAME and SMTP_PASSWORD, PLAIN auth when the username is
// set), else the MAIL_DEV_LOG LogMailer, else errNoMail. SMTP_FROM must be one
// bare address.
// SMTP_ALLOW_PLAINTEXT_LAN=true (default false) lets a private relay skip
// STARTTLS; it needs SMTP_HOST, SMTP_PORT=25 and no SMTP_USERNAME/PASSWORD.
// MAIL_DEV_LOG=true (default false), only without SMTP_HOST, writes mail to
// stderr in plain text, outside the JSON log on stdout: local login without a
// relay, for development only.
func FromEnv(getenv func(string) string) (Mailer, error) {
	host := getenv("SMTP_HOST")
	var dev io.Writer
	switch getenv("MAIL_DEV_LOG") {
	case "", "false":
	case "true":
		if host != "" {
			return nil, fmt.Errorf("MAIL_DEV_LOG=true needs SMTP_HOST unset")
		}
		dev = os.Stderr
	default:
		return nil, fmt.Errorf("MAIL_DEV_LOG must be true or false")
	}
	lan := false
	switch getenv("SMTP_ALLOW_PLAINTEXT_LAN") {
	case "", "false":
	case "true":
		if host == "" || getenv("SMTP_PORT") != "25" || getenv("SMTP_USERNAME") != "" || getenv("SMTP_PASSWORD") != "" {
			return nil, fmt.Errorf("SMTP_ALLOW_PLAINTEXT_LAN=true needs SMTP_HOST, SMTP_PORT=25 and no SMTP_USERNAME or SMTP_PASSWORD")
		}
		lan = true
	default:
		return nil, fmt.Errorf("SMTP_ALLOW_PLAINTEXT_LAN must be true or false")
	}
	if host == "" {
		if dev == nil {
			// Without a relay the login form would promise tokens nobody receives.
			return nil, errNoMail
		}
		return LogMailer{Dev: dev}, nil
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
	m := SMTP{Addr: net.JoinHostPort(host, port), From: from, PlaintextLAN: lan}
	if user := getenv("SMTP_USERNAME"); user != "" {
		m.Auth = smtp.PlainAuth("", user, getenv("SMTP_PASSWORD"), host)
	}
	return m, nil
}
