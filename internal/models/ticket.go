package models

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// RequestTicket links a request to one ITSM ticket, set by an integration
// service account (Service, its configured name) at LinkedAt (UTC). One per
// request; it goes with its request (ON DELETE CASCADE).
type RequestTicket struct {
	ID        uint      `gorm:"primaryKey" json:"-"`
	RequestID uint      `gorm:"not null;uniqueIndex" json:"request_id"`
	Request   *Request  `gorm:"constraint:OnDelete:CASCADE" json:"-"`
	Reference string    `gorm:"not null" json:"reference"`
	URL       string    `gorm:"not null" json:"url"`
	Service   string    `gorm:"not null" json:"service"`
	LinkedAt  time.Time `gorm:"not null" json:"linked_at"`
}

var ticketReference = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:#/-]{0,63}$`)

// Validate checks the reference (1..64 safe characters) and that URL is an
// absolute https URL with a host, no credentials, query nor fragment.
func (t *RequestTicket) Validate() error {
	if !ticketReference.MatchString(t.Reference) {
		return invalid("reference must be 1 to 64 letters, digits or . _ : # / -, starting with a letter or digit")
	}
	u, err := url.Parse(t.URL)
	// "#" and "?" are rejected raw: a bare trailing "#" leaves no Fragment.
	if err != nil || len(t.URL) > 2048 || strings.ContainsFunc(t.URL, func(r rune) bool { return r <= ' ' || r == 0x7f || r == '#' || r == '?' }) ||
		u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Opaque != "" || !canonicalPort(u) {
		return invalid("url must be an https URL of at most 2048 characters, without credentials, query or fragment")
	}
	return nil
}

// canonicalPort refuses an empty port ("host:/"), 0, above 65535 or with a
// leading zero, which clients may read differently.
func canonicalPort(u *url.URL) bool {
	p := u.Port()
	if p == "" {
		return !strings.HasSuffix(u.Host, ":")
	}
	n, err := strconv.Atoi(p)
	return err == nil && p[0] != '0' && n <= 65535
}
