// Package mail delivers outgoing messages such as login links.
package mail

import (
	"context"
	"log"
)

// Mailer sends one message. An SMTP implementation can replace LogMailer
// without touching callers.
type Mailer interface {
	Send(ctx context.Context, to, subject, body string) error
}

// LogMailer "sends" by writing the whole message to the log. It is the only
// mailer until SMTP is configured; the log then holds live login tokens.
type LogMailer struct{}

func (LogMailer) Send(_ context.Context, to, subject, body string) error {
	log.Printf("mail to=%s subject=%q body=%q", to, subject, body)
	return nil
}
