package notify

import (
	"strings"
	"testing"
)

func TestFromEnvKeepsPassphraseSpaces(t *testing.T) {
	m := fullEnv(" 192.0.2.1:162 ")
	m["SNMP_AUTH_PASSWORD"] = " auth pw "
	m["SNMP_PRIV_PASSWORD"] = "priv pw\t"
	s, err := FromEnv(env(m))
	if err != nil {
		t.Fatal(err)
	}
	if s.authPass != " auth pw " || s.privPass != "priv pw\t" {
		t.Fatal("passphrases were not preserved byte for byte")
	}
	if s.host != "192.0.2.1" {
		t.Fatalf("SNMP_ADDR not trimmed: %q", s.host)
	}
}

func TestFromEnvPassphraseBytes(t *testing.T) {
	for _, n := range []string{"SNMP_AUTH_PASSWORD", "SNMP_PRIV_PASSWORD"} {
		m := fullEnv("192.0.2.1:162")
		m[n] = "12345678" // exactly 8 bytes
		if _, err := FromEnv(env(m)); err != nil {
			t.Fatalf("%s of 8 bytes rejected: %v", n, err)
		}
		m[n] = " 123456 " // 8 bytes only with its spaces
		if s, err := FromEnv(env(m)); err != nil || (n == "SNMP_AUTH_PASSWORD" && s.authPass != " 123456 ") {
			t.Fatalf("%s with significant spaces: %v", n, err)
		}
		m[n] = " 12345 " // 7 bytes
		_, err := FromEnv(env(m))
		if err == nil || err.Error() != "notify: "+n+" must be at least 8 bytes" {
			t.Fatalf("%s of 7 bytes: %v", n, err)
		}
		m[n] = "        " // spaces only
		_, err = FromEnv(env(m))
		if err == nil || err.Error() != "notify: SNMP enabled but missing "+n {
			t.Fatalf("%s spaces only: %v", n, err)
		}
	}
}

func TestFromEnvLimits(t *testing.T) {
	m := fullEnv("192.0.2.1:65535")
	m["SNMP_USERNAME"] = strings.Repeat("u", 32)
	s, err := FromEnv(env(m))
	if err != nil {
		t.Fatal(err)
	}
	if s.port != 65535 || len(s.user) != 32 {
		t.Fatalf("got port %d, user length %d", s.port, len(s.user))
	}
	m["SNMP_USERNAME"] = strings.Repeat("é", 17) // 17 characters, 34 bytes
	_, err = FromEnv(env(m))
	if err == nil || err.Error() != "notify: SNMP_USERNAME must be at most 32 bytes" {
		t.Fatalf("34-byte username: %v", err)
	}
}
