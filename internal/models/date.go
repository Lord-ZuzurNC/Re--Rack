package models

import (
	"strings"
	"time"
)

// maxZoneOffset is the widest real zone offset (UTC+14, Line Islands), in seconds.
const maxZoneOffset = 14 * 60 * 60

// TimeInRange refuses what Go's RFC 3339 parsers (time.Parse and JSON alike)
// let through: a year before 1 and a zone offset beyond ±14:00.
func TimeInRange(t time.Time) bool {
	_, off := t.Zone()
	return t.Year() >= 1 && off >= -maxZoneOffset && off <= maxZoneOffset
}

// ParseTime parses an RFC 3339 input time, refusing also a zone minute over
// 59 (time.Parse reads "+13:60" as +14:00) and what TimeInRange refuses.
func ParseTime(s string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339, s)
	return t, err == nil && (strings.HasSuffix(s, "Z") || s[len(s)-2:] <= "59") && TimeInRange(t)
}
