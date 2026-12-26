// Package notify sends outbound SNMPv3 Inform notifications (authPriv,
// SHA-256 + AES-128) for alert episodes. It is disabled unless configured.
//
// Stable OIDs, relative to SNMP_OID_PREFIX (an enterprise subtree under
// 1.3.6.1.4.1 assigned by the operator):
//
//	<prefix>.0.1  reRackAlert notification (snmpTrapOID.0 value)
//	<prefix>.1.1  eventID   Gauge32      alert episode identifier
//	<prefix>.1.2  trigger   OctetString  alert trigger code
//	<prefix>.1.3  kind      OctetString  object kind code
//	<prefix>.1.4  objectID  Gauge32      object identifier
//	<prefix>.1.5  state     Integer      1 = open, 2 = cleared
//
// Only identifiers and codes are sent, never names, emails or other personal data.
package notify

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"
)

const (
	StateOpen    = 1
	StateCleared = 2

	sysUpTime   = ".1.3.6.1.2.1.1.3.0"
	snmpTrapOID = ".1.3.6.1.6.3.1.1.4.1.0"
	timeout     = 2 * time.Second
	retries     = 1
)

var envNames = []string{"SNMP_ADDR", "SNMP_USERNAME", "SNMP_AUTH_PASSWORD", "SNMP_PRIV_PASSWORD", "SNMP_OID_PREFIX"}

// Sender delivers Informs to one receiver. A nil *Sender means disabled.
type Sender struct {
	host     string
	port     uint16
	user     string
	authPass string
	privPass string
	prefix   string // leading dot, no trailing dot
	start    time.Time
}

// uptime returns sysUpTime in hundredths of a second since the Sender was
// created, wrapping modulo 2^32 like a TimeTicks counter (RFC 2578 §7.1.8).
func (s *Sender) uptime() uint32 {
	return uint32(time.Since(s.start) / (10 * time.Millisecond) % (1 << 32)) //nolint:gosec
}

// FromEnv returns nil, nil when every SNMP_* variable is empty. When any is
// set, all are required and validated. Errors name variables, never values.
func FromEnv(getenv func(string) string) (*Sender, error) {
	vals := make(map[string]string, len(envNames))
	var missing []string
	for _, n := range envNames {
		v := getenv(n)
		if strings.TrimSpace(v) == "" {
			missing = append(missing, n)
		}
		// Passphrase spaces are significant: keep them byte for byte.
		if n != "SNMP_AUTH_PASSWORD" && n != "SNMP_PRIV_PASSWORD" {
			v = strings.TrimSpace(v)
		}
		vals[n] = v
	}
	if len(missing) == len(envNames) {
		return nil, nil
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("notify: SNMP enabled but missing %s", strings.Join(missing, ", "))
	}

	host, portStr, err := net.SplitHostPort(vals["SNMP_ADDR"])
	if err != nil || host == "" {
		return nil, errors.New("notify: SNMP_ADDR must be host:port")
	}
	port, err := strconv.ParseUint(portStr, 10, 16)
	if err != nil || port == 0 {
		return nil, errors.New("notify: SNMP_ADDR port must be 1-65535")
	}
	if len(vals["SNMP_USERNAME"]) > 32 {
		return nil, errors.New("notify: SNMP_USERNAME must be at most 32 bytes")
	}
	// RFC 3414 §11.2: passphrases shorter than 8 octets are rejected.
	for _, n := range []string{"SNMP_AUTH_PASSWORD", "SNMP_PRIV_PASSWORD"} {
		if len(vals[n]) < 8 {
			return nil, fmt.Errorf("notify: %s must be at least 8 bytes", n)
		}
	}
	prefix, err := enterprisePrefix(vals["SNMP_OID_PREFIX"])
	if err != nil {
		return nil, err
	}
	return &Sender{
		host:     host,
		port:     uint16(port),
		user:     vals["SNMP_USERNAME"],
		authPass: vals["SNMP_AUTH_PASSWORD"],
		privPass: vals["SNMP_PRIV_PASSWORD"],
		prefix:   prefix,
		start:    time.Now(),
	}, nil
}

func enterprisePrefix(s string) (string, error) {
	bad := errors.New("notify: SNMP_OID_PREFIX must be a numeric OID under 1.3.6.1.4.1.<enterprise>")
	s = strings.TrimPrefix(s, ".")
	arcs := strings.Split(s, ".")
	if len(arcs) < 7 || len(arcs) > 64 || !strings.HasPrefix(s, "1.3.6.1.4.1.") {
		return "", bad
	}
	for _, a := range arcs {
		if _, err := strconv.ParseUint(a, 10, 32); err != nil || (len(a) > 1 && a[0] == '0') {
			return "", bad
		}
	}
	return "." + s, nil
}

// Send delivers one Inform and returns nil only after the receiver
// acknowledged it with an error-free Response PDU.
func (s *Sender) Send(ctx context.Context, eventID uint, trigger, kind string, objectID uint, active bool) error {
	if s == nil {
		return nil
	}
	if eventID > 0xFFFFFFFF || objectID > 0xFFFFFFFF {
		return errors.New("notify: identifier exceeds 32 bits")
	}
	state := StateCleared
	if active {
		state = StateOpen
	}
	g := &gosnmp.GoSNMP{
		Context:       ctx,
		Target:        s.host,
		Port:          s.port,
		Transport:     "udp",
		Version:       gosnmp.Version3,
		Timeout:       timeout,
		Retries:       retries,
		MaxOids:       gosnmp.MaxOids,
		SecurityModel: gosnmp.UserSecurityModel,
		MsgFlags:      gosnmp.AuthPriv,
		SecurityParameters: &gosnmp.UsmSecurityParameters{
			UserName:                 s.user,
			AuthenticationProtocol:   gosnmp.SHA256,
			AuthenticationPassphrase: s.authPass,
			PrivacyProtocol:          gosnmp.AES,
			PrivacyPassphrase:        s.privPass,
		},
	}
	if err := g.Connect(); err != nil {
		return fmt.Errorf("notify: connect: %w", err)
	}
	defer g.Conn.Close()

	resp, err := g.SendTrap(gosnmp.SnmpTrap{
		IsInform: true,
		// RFC 3416 §4.2.6: sysUpTime.0 then snmpTrapOID.0. An explicit first
		// TimeTicks stops gosnmp prepending Unix seconds in its place.
		Variables: []gosnmp.SnmpPDU{
			{Name: sysUpTime, Type: gosnmp.TimeTicks, Value: s.uptime()},
			{Name: snmpTrapOID, Type: gosnmp.ObjectIdentifier, Value: s.prefix + ".0.1"},
			{Name: s.prefix + ".1.1", Type: gosnmp.Gauge32, Value: uint32(eventID)},
			{Name: s.prefix + ".1.2", Type: gosnmp.OctetString, Value: trigger},
			{Name: s.prefix + ".1.3", Type: gosnmp.OctetString, Value: kind},
			{Name: s.prefix + ".1.4", Type: gosnmp.Gauge32, Value: uint32(objectID)},
			{Name: s.prefix + ".1.5", Type: gosnmp.Integer, Value: state},
		},
	})
	if err != nil {
		return fmt.Errorf("notify: inform: %w", err)
	}
	if resp == nil || resp.PDUType != gosnmp.GetResponse || resp.Error != gosnmp.NoError {
		return errors.New("notify: inform not acknowledged")
	}
	return nil
}
