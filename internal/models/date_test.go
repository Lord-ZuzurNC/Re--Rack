package models

import (
	"encoding/json"
	"testing"
	"time"
)

// zoned is 3 January of year at offset seconds east of UTC.
func zoned(year, offset int) *time.Time {
	t := time.Date(year, 1, 3, 0, 0, 0, 0, time.FixedZone("", offset))
	return &t
}

func TestParseTime(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want bool
	}{
		{"0000-01-01T00:00:00Z", false},
		{"0000-12-31T23:59:59Z", false},
		{"2026-01-01T00:00:00+24:00", false},
		{"2026-01-01T00:00:00+14:60", false},
		{"2026-01-01T00:00:00+13:60", false}, // read by time.Parse as +14:00
		{"2026-01-01T00:00:00-13:60", false},
		{"2026-01-01T00:00:00+12:60", false},
		{"2026-01-01T00:00:00+14:01", false},
		{"2026-01-01T00:00:00-14:01", false},
		{"2026-01-01T00:00:00+23:59", false},
		{"2026-01-01T00:00:00", false},
		{"nope", false},
		{"", false},
		{"2026-01-01T00:00:00+14:00", true},
		{"2026-01-01T00:00:00-14:00", true},
		{"2026-01-01T00:00:00-12:00", true},
		{"2026-01-01T00:00:00+13:59", true},
		{"2026-01-01T00:00:00+05:45", true},
		{"2026-01-01T00:00:00Z", true},
		{"2026-01-01T00:00:59Z", true},
		{"0001-01-01T00:00:00Z", true},
		{"9999-12-31T23:59:59.999999999Z", true},
	} {
		got, ok := ParseTime(tc.in)
		if ok != tc.want {
			t.Errorf("ParseTime(%q) ok = %v, want %v", tc.in, ok, tc.want)
		}
		if ok {
			if want, _ := time.Parse(time.RFC3339, tc.in); !got.Equal(want) {
				t.Errorf("ParseTime(%q) = %v, want %v", tc.in, got, want)
			}
		}
	}
}

// TimeInRange checks what JSON decoding of a time.Time accepts.
func TestTimeInRange(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want bool
	}{
		{"0000-01-01T00:00:00Z", false},
		{"2026-01-01T00:00:00+24:00", false},
		{"2026-01-01T00:00:00+14:60", false},
		{"2026-01-01T00:00:00+14:01", false},
		{"2026-01-01T00:00:00-14:01", false},
		{"2026-01-01T00:00:00+14:00", true},
		{"2026-01-01T00:00:00-14:00", true},
		{"2026-01-01T00:00:00-12:00", true},
		{"2026-01-01T00:00:00Z", true},
		{"0001-01-01T00:00:00Z", true},
	} {
		var v time.Time
		if err := json.Unmarshal([]byte(`"`+tc.in+`"`), &v); err != nil {
			t.Fatalf("%s: JSON refused it itself (%v): the stdlib changed, revisit TimeInRange", tc.in, err)
		}
		if got := TimeInRange(v); got != tc.want {
			t.Errorf("TimeInRange(%s) = %v, want %v", tc.in, got, tc.want)
		}
	}
	if !TimeInRange(time.Time{}) {
		t.Error("the zero time is year 1: in range")
	}
}
