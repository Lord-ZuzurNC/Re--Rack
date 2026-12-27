// Package webhook sends optional outbound alert webhooks: one HTTPS POST of a
// versioned JSON document per alert episode transition, signed with
// HMAC-SHA256. It is disabled unless WEBHOOK_URL and WEBHOOK_SECRET are set.
//
// Body (version 1): version, event_id, episode_id, trigger, object_kind,
// object_id, state ("open" or "cleared"). Only identifiers and codes are sent,
// never names, emails or other personal data.
//
// Headers: Idempotency-Key (= event_id, identical on every retry of the same
// transition), X-ReRack-Timestamp (Unix seconds) and X-ReRack-Signature
// ("sha256=" + hex HMAC-SHA256(secret, timestamp + "." + body)).
package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	Version      = 1
	minSecretLen = 32
	timeout      = 10 * time.Second
	maxDrain     = 64 << 10
	maxCodeLen   = 64
)

// Sender delivers alert webhooks to one endpoint. A nil *Sender means disabled.
type Sender struct {
	url    string
	secret []byte
	client *http.Client
	now    func() time.Time
}

type payload struct {
	Version    int    `json:"version"`
	EventID    string `json:"event_id"`
	EpisodeID  uint   `json:"episode_id"`
	Trigger    string `json:"trigger"`
	ObjectKind string `json:"object_kind"`
	ObjectID   uint   `json:"object_id"`
	State      string `json:"state"`
}

// FromEnv returns nil, nil when WEBHOOK_URL and WEBHOOK_SECRET are both empty.
// When either is set, both are required and validated. Errors name variables,
// never values.
func FromEnv(getenv func(string) string) (*Sender, error) {
	raw := strings.TrimSpace(getenv("WEBHOOK_URL"))
	secret := getenv("WEBHOOK_SECRET") // byte for byte: spaces are significant
	hasSecret := strings.TrimSpace(secret) != ""
	switch {
	case raw == "" && !hasSecret:
		return nil, nil
	case raw == "":
		return nil, errors.New("webhook: WEBHOOK_SECRET set but WEBHOOK_URL missing")
	case !hasSecret:
		return nil, errors.New("webhook: WEBHOOK_URL set but WEBHOOK_SECRET missing")
	}
	if err := checkURL(raw); err != nil {
		return nil, err
	}
	if len(secret) < minSecretLen {
		return nil, fmt.Errorf("webhook: WEBHOOK_SECRET must be at least %d bytes", minSecretLen)
	}
	return &Sender{
		url:    raw,
		secret: []byte(secret),
		client: &http.Client{
			Timeout: timeout,
			Transport: &http.Transport{
				Proxy:               nil, // no implicit HTTPS_PROXY
				TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12},
				DialContext:         (&net.Dialer{Timeout: timeout}).DialContext,
				TLSHandshakeTimeout: timeout,
				ForceAttemptHTTP2:   true,
				MaxIdleConns:        2,
				IdleConnTimeout:     90 * time.Second,
			},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		now: time.Now,
	}, nil
}

func checkURL(raw string) error {
	bad := errors.New("webhook: WEBHOOK_URL must be an absolute https URL without credentials, query or fragment")
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Opaque != "" || u.Hostname() == "" ||
		u.User != nil || u.RawQuery != "" || u.ForceQuery || strings.Contains(raw, "#") {
		return bad
	}
	if p := u.Port(); p != "" {
		if n, err := strconv.ParseUint(p, 10, 16); err != nil || n == 0 {
			return bad
		}
	}
	return nil
}

// validCode accepts the short lowercase codes used for triggers and kinds, so
// free text (and with it personal data) cannot reach the receiver.
func validCode(s string) bool {
	if s == "" || len(s) > maxCodeLen {
		return false
	}
	for _, c := range s {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '_' && c != '-' && c != '.' {
			return false
		}
	}
	return true
}

// Sign returns the X-ReRack-Signature value for a timestamp and exact body.
func Sign(secret []byte, timestamp string, body []byte) string {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte(timestamp))
	m.Write([]byte("."))
	m.Write(body)
	return "sha256=" + hex.EncodeToString(m.Sum(nil))
}

// deliveryErr prints a fixed message, since a transport error can echo the
// endpoint, but unwraps to it so logging.ErrorKind still names its class.
type deliveryErr struct{ err error }

func (e deliveryErr) Error() string { return "webhook: delivery failed" }
func (e deliveryErr) Unwrap() error { return e.err }

// Send posts one transition and returns nil only on a 2xx response. Retrying
// the same transition reuses the same event_id and Idempotency-Key.
func (s *Sender) Send(ctx context.Context, episodeID uint, trigger, kind string, objectID uint, active bool) error {
	if s == nil {
		return nil
	}
	if episodeID == 0 || !validCode(trigger) || !validCode(kind) {
		return errors.New("webhook: invalid event")
	}
	state := "cleared"
	if active {
		state = "open"
	}
	p := payload{
		Version:    Version,
		EventID:    fmt.Sprintf("alert-%d-%s", episodeID, state),
		EpisodeID:  episodeID,
		Trigger:    trigger,
		ObjectKind: kind,
		ObjectID:   objectID,
		State:      state,
	}
	body, err := json.Marshal(p)
	if err != nil {
		return errors.New("webhook: encode failed")
	}
	ts := strconv.FormatInt(s.now().Unix(), 10)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.url, bytes.NewReader(body))
	if err != nil {
		return errors.New("webhook: request failed")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Re-Rack-Webhook/1")
	req.Header.Set("Idempotency-Key", p.EventID)
	req.Header.Set("X-ReRack-Timestamp", ts)
	req.Header.Set("X-ReRack-Signature", Sign(s.secret, ts, body))

	resp, err := s.client.Do(req)
	if err != nil {
		// Raw transport errors can echo the endpoint; report only the cause class.
		if ctxErr := ctx.Err(); ctxErr != nil {
			return fmt.Errorf("webhook: delivery failed: %w", ctxErr)
		}
		return deliveryErr{err}
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxDrain))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("webhook: receiver returned status %d", resp.StatusCode)
	}
	return nil
}
