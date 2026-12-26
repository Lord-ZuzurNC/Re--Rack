package notify

import (
	"context"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/gosnmp/gosnmp"
)

const (
	testUser   = "rerack"
	testAuth   = "auth-pass-123"
	testPriv   = "priv-pass-456"
	testPrefix = "1.3.6.1.4.1.99999.7"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func fullEnv(addr string) map[string]string {
	return map[string]string{
		"SNMP_ADDR": addr, "SNMP_USERNAME": testUser, "SNMP_AUTH_PASSWORD": testAuth,
		"SNMP_PRIV_PASSWORD": testPriv, "SNMP_OID_PREFIX": testPrefix,
	}
}

func TestFromEnvDisabled(t *testing.T) {
	s, err := FromEnv(env(map[string]string{"SNMP_ADDR": "  "}))
	if s != nil || err != nil {
		t.Fatalf("want nil, nil; got %v, %v", s, err)
	}
	if err := s.Send(context.Background(), 1, "t", "k", 1, true); err != nil {
		t.Fatalf("nil sender Send: %v", err)
	}
}

func TestFromEnvValid(t *testing.T) {
	m := fullEnv("192.0.2.1:162")
	m["SNMP_OID_PREFIX"] = "." + testPrefix
	s, err := FromEnv(env(m))
	if err != nil {
		t.Fatal(err)
	}
	if s.host != "192.0.2.1" || s.port != 162 || s.prefix != "."+testPrefix || s.user != testUser {
		t.Fatalf("unexpected sender %+v", *s)
	}
}

func TestFromEnvErrors(t *testing.T) {
	cases := []struct {
		key, val, want string
	}{
		{"SNMP_USERNAME", "", "missing SNMP_USERNAME"},
		{"SNMP_ADDR", "127.0.0.1", "SNMP_ADDR must be host:port"},
		{"SNMP_ADDR", ":162", "SNMP_ADDR must be host:port"},
		{"SNMP_ADDR", "h:0", "port must be"},
		{"SNMP_ADDR", "h:65536", "port must be"},
		{"SNMP_ADDR", "h:abc", "port must be"},
		{"SNMP_USERNAME", strings.Repeat("u", 33), "SNMP_USERNAME must be"},
		{"SNMP_AUTH_PASSWORD", "short12", "SNMP_AUTH_PASSWORD must be"},
		{"SNMP_PRIV_PASSWORD", "short12", "SNMP_PRIV_PASSWORD must be"},
		{"SNMP_OID_PREFIX", "1.3.6.1.4.1", "SNMP_OID_PREFIX"},
		{"SNMP_OID_PREFIX", "1.3.6.1.2.1.1", "SNMP_OID_PREFIX"},
		{"SNMP_OID_PREFIX", "1.3.6.1.4.1.x", "SNMP_OID_PREFIX"},
		{"SNMP_OID_PREFIX", "1.3.6.1.4.1.01", "SNMP_OID_PREFIX"},
		{"SNMP_OID_PREFIX", "1.3.6.1.4.1.9.", "SNMP_OID_PREFIX"},
		{"SNMP_OID_PREFIX", "1.3.6.1.4.1.4294967296", "SNMP_OID_PREFIX"},
		{"SNMP_OID_PREFIX", "1.3.6.1.4.1" + strings.Repeat(".1", 59), "SNMP_OID_PREFIX"},
	}
	for _, c := range cases {
		m := fullEnv("192.0.2.1:162")
		m[c.key] = c.val
		s, err := FromEnv(env(m))
		if s != nil || err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s=%q: got %v, %v; want error containing %q", c.key, c.val, s, err, c.want)
			continue
		}
		for _, secret := range []string{testAuth, testPriv, testUser} {
			if strings.Contains(err.Error(), secret) {
				t.Errorf("%s: error leaks a value: %v", c.key, err)
			}
		}
	}
	// Longest accepted prefix: 64 arcs.
	m := fullEnv("192.0.2.1:162")
	m["SNMP_OID_PREFIX"] = "1.3.6.1.4.1" + strings.Repeat(".1", 58)
	if _, err := FromEnv(env(m)); err != nil {
		t.Fatalf("64-arc prefix rejected: %v", err)
	}
}

// receiver starts a loopback authPriv SHA-256/AES Inform receiver.
func receiver(t *testing.T, auth string) (string, <-chan *gosnmp.SnmpPacket) {
	t.Helper()
	probe, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := probe.LocalAddr().String()
	probe.Close()

	got := make(chan *gosnmp.SnmpPacket, 4)
	tl := gosnmp.NewTrapListener()
	tl.OnNewTrap = func(p *gosnmp.SnmpPacket, _ *net.UDPAddr) {
		if p.PDUType == gosnmp.InformRequest {
			// The listener rewrites p into its response after this returns.
			cp := *p
			cp.Variables = append([]gosnmp.SnmpPDU(nil), p.Variables...)
			select {
			case got <- &cp:
			default: // never block the listener on an unread duplicate
			}
		}
	}
	tl.Params = &gosnmp.GoSNMP{
		Version: gosnmp.Version3, SecurityModel: gosnmp.UserSecurityModel,
		// Single-user mode: gosnmp's user table cannot answer engine discovery.
		SecurityParameters: &gosnmp.UsmSecurityParameters{
			AuthoritativeEngineID: "\x80\x00\x1f\x88\x80rerack-test",
			UserName:              testUser, AuthenticationProtocol: gosnmp.SHA256, AuthenticationPassphrase: auth,
			PrivacyProtocol: gosnmp.AES, PrivacyPassphrase: testPriv,
		},
	}
	errc := make(chan error, 1)
	go func() { errc <- tl.Listen(addr) }()
	select {
	case <-tl.Listening():
	case err := <-errc:
		t.Fatalf("listen: %v", err)
	case <-time.After(waitLimit):
		t.Fatal("listener did not start")
	}
	t.Cleanup(func() {
		tl.Close()
		select {
		case <-errc:
		case <-time.After(waitLimit):
			t.Error("listener did not stop")
		}
	})
	return addr, got
}

const waitLimit = 5 * time.Second

func recv(t *testing.T, got <-chan *gosnmp.SnmpPacket) *gosnmp.SnmpPacket {
	t.Helper()
	select {
	case p := <-got:
		return p
	case <-time.After(waitLimit):
		t.Fatal("no Inform received")
		return nil
	}
}

func TestSendInformAcknowledged(t *testing.T) {
	addr, got := receiver(t, testAuth)
	s, err := FromEnv(env(fullEnv(addr)))
	if err != nil {
		t.Fatal(err)
	}
	for _, active := range []bool{true, false} {
		if err := s.Send(context.Background(), 42, "power_overload", "rack", 7, active); err != nil {
			t.Fatalf("active=%v: %v", active, err)
		}
		p := recv(t, got)
		if p.MsgFlags&gosnmp.AuthPriv != gosnmp.AuthPriv {
			t.Fatalf("not authPriv: %v", p.MsgFlags)
		}
		want := map[string]any{
			snmpTrapOID:               ".1.3.6.1.4.1.99999.7.0.1",
			"." + testPrefix + ".1.1": uint(42),
			"." + testPrefix + ".1.2": "power_overload",
			"." + testPrefix + ".1.3": "rack",
			"." + testPrefix + ".1.4": uint(7),
			"." + testPrefix + ".1.5": map[bool]int{true: StateOpen, false: StateCleared}[active],
		}
		seen := 0
		for _, v := range p.Variables {
			w, ok := want[v.Name]
			if !ok {
				continue
			}
			seen++
			var val any = v.Value
			if b, ok := v.Value.([]byte); ok {
				val = string(b)
			}
			if fmt.Sprint(val) != fmt.Sprint(w) {
				t.Errorf("%s = %#v, want %#v", v.Name, val, w)
			}
		}
		if seen != len(want) {
			t.Fatalf("saw %d of %d varbinds: %+v", seen, len(want), p.Variables)
		}
	}
}

func TestSendVarbindOrderAndUptime(t *testing.T) {
	addr, got := receiver(t, testAuth)
	s, err := FromEnv(env(fullEnv(addr)))
	if err != nil {
		t.Fatal(err)
	}
	if d := time.Since(s.start); d < 0 || d > time.Second {
		t.Fatalf("start not set at construction: %v ago", d)
	}
	s.start = s.start.Add(-90 * time.Second) // well away from both 0 and Unix seconds
	before := time.Since(s.start)
	if err := s.Send(context.Background(), 1, "t", "k", 1, true); err != nil {
		t.Fatal(err)
	}
	after := time.Since(s.start)
	p := recv(t, got)
	if len(p.Variables) != 7 {
		t.Fatalf("want 7 varbinds, got %d: %+v", len(p.Variables), p.Variables)
	}
	up, trap := p.Variables[0], p.Variables[1]
	if up.Name != sysUpTime || up.Type != gosnmp.TimeTicks {
		t.Fatalf("varbind 0 = %s %v, want sysUpTime.0 TimeTicks", up.Name, up.Type)
	}
	ticks, ok := up.Value.(uint32)
	if !ok {
		t.Fatalf("sysUpTime value %T, want uint32", up.Value)
	}
	lo, hi := uint32(before/(10*time.Millisecond)), uint32(after/(10*time.Millisecond))
	if ticks < lo || ticks > hi {
		t.Fatalf("sysUpTime = %d, want hundredths in [%d, %d]", ticks, lo, hi)
	}
	if trap.Name != snmpTrapOID || trap.Type != gosnmp.ObjectIdentifier || trap.Value != "."+testPrefix+".0.1" {
		t.Fatalf("varbind 1 = %s %v %v, want snmpTrapOID.0 OID", trap.Name, trap.Type, trap.Value)
	}
	for _, v := range p.Variables[2:] {
		if v.Name == sysUpTime || v.Type == gosnmp.TimeTicks {
			t.Fatalf("extra uptime varbind: %+v", v)
		}
	}
}

func TestUptimeWraps(t *testing.T) {
	s := &Sender{start: time.Now().Add(-(1<<32 + 500) * 10 * time.Millisecond)}
	if u := s.uptime(); u < 500 || u > 700 {
		t.Fatalf("uptime after 2^32 ticks = %d, want wrapped near 500", u)
	}
}

func TestSendFailsWithoutValidAcknowledgement(t *testing.T) {
	// A receiver keyed with another auth password answers with a digest we must reject.
	wrongKey, _ := receiver(t, "other-auth-pass")
	// Nothing listens on a freshly closed loopback port: the Inform times out.
	probe, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	silent := probe.LocalAddr().String()
	probe.Close()

	for name, addr := range map[string]string{"wrong key": wrongKey, "no receiver": silent} {
		s, err := FromEnv(env(fullEnv(addr)))
		if err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		err = s.Send(context.Background(), 1, "expired", "reservation", 2, true)
		if err == nil {
			t.Fatalf("%s: want error", name)
		}
		t.Logf("%s: %v", name, err)
		if d := time.Since(start); d > 3*timeout {
			t.Errorf("%s: took %v, want short timeout", name, d)
		}
		for _, secret := range []string{testAuth, testPriv} {
			if strings.Contains(err.Error(), secret) {
				t.Fatalf("%s: error leaks a password: %v", name, err)
			}
		}
	}
}

func TestSendHonoursContext(t *testing.T) {
	s, err := FromEnv(env(fullEnv("127.0.0.1:9")))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := s.Send(ctx, 1, "t", "k", 1, true); err == nil {
		t.Fatal("want error on cancelled context")
	}
}

func TestSendRejectsWideIDs(t *testing.T) {
	s := &Sender{}
	if err := s.Send(context.Background(), 1<<32, "t", "k", 1, true); err == nil {
		t.Fatal("want error for eventID > 32 bits")
	}
	if err := s.Send(context.Background(), 1, "t", "k", 1<<32, true); err == nil {
		t.Fatal("want error for objectID > 32 bits")
	}
}

func TestFromEnvOIDPrefixBounds(t *testing.T) {
	// Shortest accepted prefix (7 arcs) and single-digit zero arcs.
	for _, p := range []string{"1.3.6.1.4.1.9", "1.3.6.1.4.1.9.0", "1.3.6.1.4.1.0"} {
		m := fullEnv("192.0.2.1:162")
		m["SNMP_OID_PREFIX"] = p
		s, err := FromEnv(env(m))
		if err != nil || s.prefix != "."+p {
			t.Errorf("%s: got %v, %v", p, s, err)
		}
	}
}

func TestSendMaxUint32IDs(t *testing.T) {
	addr, got := receiver(t, testAuth)
	s, err := FromEnv(env(fullEnv(addr)))
	if err != nil {
		t.Fatal(err)
	}
	const max = 0xFFFFFFFF
	if err := s.Send(context.Background(), max, "t", "k", max, true); err != nil {
		t.Fatalf("max uint32 IDs rejected: %v", err)
	}
	p := recv(t, got)
	want := map[string]bool{"." + testPrefix + ".1.1": true, "." + testPrefix + ".1.4": true}
	for _, v := range p.Variables {
		if want[v.Name] {
			if fmt.Sprint(v.Value) != "4294967295" {
				t.Errorf("%s = %v, want 4294967295", v.Name, v.Value)
			}
			delete(want, v.Name)
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing varbinds %v", want)
	}
}
