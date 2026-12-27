// Package integration serves the session-less API for ITSM and monitoring
// service accounts under /integrations/v1/. Accounts come from the
// SERVICE_ACCOUNTS environment variable, read once at start: rotating a token
// means changing it and restarting.
package integration

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"slices"
	"strings"
)

// Scopes a service account may hold.
const (
	ScopeRequestsRead = "requests:read"
	ScopeTicketsWrite = "tickets:write"
	ScopeAlertsRead   = "alerts:read"
	ScopePowerWrite   = "power:write"
)

var (
	knownScopes = []string{ScopeRequestsRead, ScopeTicketsWrite, ScopeAlertsRead, ScopePowerWrite}
	namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)
	// 43 base64url characters carry 256 bits; 64 hex digits match too.
	tokenPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43,512}$`)
)

// account is one service account. Only the token's digest is kept.
type account struct {
	name      string
	digest    [sha256.Size]byte
	projectID uint
	scopes    []string
}

// Services are the configured service accounts.
type Services struct {
	accounts []account
}

// FromEnv reads SERVICE_ACCOUNTS, a JSON list of
// {"name","token","project_id","scopes"}. Unset or blank: nil, nil (off).
// Errors never quote a token.
func FromEnv(getenv func(string) string) (*Services, error) {
	raw := strings.TrimSpace(getenv("SERVICE_ACCOUNTS"))
	if raw == "" {
		return nil, nil
	}
	var in []struct {
		Name      string   `json:"name"`
		Token     string   `json:"token"`
		ProjectID uint     `json:"project_id"`
		Scopes    []string `json:"scopes"`
	}
	dec := json.NewDecoder(bytes.NewReader([]byte(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return nil, errors.New("SERVICE_ACCOUNTS: not a JSON list of {name, token, project_id, scopes}")
	}
	if dec.Decode(&struct{}{}) != io.EOF {
		return nil, errors.New("SERVICE_ACCOUNTS: trailing data after the JSON list")
	}
	if len(in) == 0 {
		return nil, errors.New("SERVICE_ACCOUNTS: empty list; unset it to turn integrations off")
	}
	s := &Services{}
	for i, a := range in {
		if !namePattern.MatchString(a.Name) {
			return nil, fmt.Errorf("SERVICE_ACCOUNTS[%d]: name must be 1 to 63 of a-z 0-9 _ -", i)
		}
		if !tokenPattern.MatchString(a.Token) {
			return nil, fmt.Errorf("SERVICE_ACCOUNTS %q: token must be at least 32 random bytes, base64url or hex encoded", a.Name)
		}
		// JSON decoding into uint already refuses ids past 32 bits on 386; PostgreSQL bigint caps the rest.
		if a.ProjectID == 0 || uint64(a.ProjectID) > math.MaxInt64 {
			return nil, fmt.Errorf("SERVICE_ACCOUNTS %q: project_id must be 1 to %d", a.Name, int64(math.MaxInt64))
		}
		if len(a.Scopes) == 0 {
			return nil, fmt.Errorf("SERVICE_ACCOUNTS %q: scopes must not be empty", a.Name)
		}
		for j, sc := range a.Scopes {
			// The scope is untrusted text: name its position, never its value.
			if !slices.Contains(knownScopes, sc) || slices.Contains(a.Scopes[:j], sc) {
				return nil, fmt.Errorf("SERVICE_ACCOUNTS %q: scopes[%d] is unknown or repeated, use %s", a.Name, j, strings.Join(knownScopes, ", "))
			}
		}
		acc := account{name: a.Name, digest: sha256.Sum256([]byte(a.Token)), projectID: a.ProjectID, scopes: a.Scopes}
		for _, o := range s.accounts {
			if o.name == acc.name {
				return nil, fmt.Errorf("SERVICE_ACCOUNTS %q: name is repeated", a.Name)
			}
			if o.digest == acc.digest {
				return nil, fmt.Errorf("SERVICE_ACCOUNTS %q: token is shared with %q", a.Name, o.name)
			}
		}
		s.accounts = append(s.accounts, acc)
	}
	return s, nil
}

// lookup finds the account holding token, comparing digests in constant time
// over every account so timing reveals neither the match nor its position.
func (s *Services) lookup(token string) *account {
	d := sha256.Sum256([]byte(token))
	var found *account
	for i := range s.accounts {
		if subtle.ConstantTimeCompare(d[:], s.accounts[i].digest[:]) == 1 {
			found = &s.accounts[i]
		}
	}
	return found
}
