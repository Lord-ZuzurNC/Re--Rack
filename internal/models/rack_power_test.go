package models

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"
)

func TestRackPowerValidate(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name string
		edit func(*RackPower)
		want string // "" accepts; else part of the error
	}{
		{"valid", func(*RackPower) {}, ""},
		{"watts 0", func(p *RackPower) { p.Watts = 0 }, ""},
		{"watts max", func(p *RackPower) { p.Watts = 10_000_000 }, ""},
		{"watts -1", func(p *RackPower) { p.Watts = -1 }, "watts must be 0 to 10000000"},
		{"watts just below 0", func(p *RackPower) { p.Watts = -0.001 }, "watts"},
		{"watts max+1", func(p *RackPower) { p.Watts = 10_000_001 }, "watts"},
		{"watts just above max", func(p *RackPower) { p.Watts = 10_000_000.001 }, "watts"},
		{"watts NaN", func(p *RackPower) { p.Watts = math.NaN() }, "watts"},
		{"watts +Inf", func(p *RackPower) { p.Watts = math.Inf(1) }, "watts"},
		{"source 1", func(p *RackPower) { p.Source = "a" }, ""},
		{"source 64", func(p *RackPower) { p.Source = strings.Repeat("s", 64) }, ""},
		{"source every class", func(p *RackPower) { p.Source = "Az09._:-" }, ""},
		{"source empty", func(p *RackPower) { p.Source = "" }, "source must be 1 to 64"},
		{"source 65", func(p *RackPower) { p.Source = strings.Repeat("s", 65) }, "source"},
		{"source non-ASCII", func(p *RackPower) { p.Source = "pdü" }, "source"},
		{"source space", func(p *RackPower) { p.Source = "pdu 1" }, "source"},
		{"source slash", func(p *RackPower) { p.Source = "pdu/1" }, "source"},
		{"source trailing newline", func(p *RackPower) { p.Source = "pdu\n" }, "source"},
		{"past", func(p *RackPower) { p.MeasuredAt = now.Add(-24 * time.Hour) }, ""},
		{"future exactly 5 min", func(p *RackPower) { p.MeasuredAt = now.Add(5 * time.Minute) }, ""},
		{"future 5 min + sub-µs truncates", func(p *RackPower) { p.MeasuredAt = now.Add(5*time.Minute + 999) }, ""},
		{"future 5 min + 1µs", func(p *RackPower) { p.MeasuredAt = now.Add(5*time.Minute + time.Microsecond) }, "measured_at must not be more than 5 minutes in the future"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := RackPower{Watts: 1500, Source: "pdu-a", MeasuredAt: now}
			tc.edit(&p)
			err := p.Validate(now)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("Validate = %v, want nil", err)
				}
				return
			}
			if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Validate = %v, want invalid %q", err, tc.want)
			}
		})
	}
}

func TestRackPowerValidateNormalizes(t *testing.T) {
	noumea := time.FixedZone("UTC+11", 11*3600)
	p := RackPower{Watts: 1, Source: "pdu", MeasuredAt: time.Date(2026, 12, 27, 22, 30, 0, 123456789, noumea)}
	if err := p.Validate(time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 12, 27, 11, 30, 0, 123456000, time.UTC)
	if !p.MeasuredAt.Equal(want) || p.MeasuredAt.Location() != time.UTC || p.MeasuredAt.Nanosecond() != 123456000 {
		t.Errorf("MeasuredAt = %v, want %v in UTC", p.MeasuredAt, want)
	}
}
