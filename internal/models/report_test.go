package models

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestScheduledReportValidate(t *testing.T) {
	d := func(day int) *time.Time { v := time.Date(2026, 12, day, 0, 0, 0, 0, time.UTC); return &v }
	for _, tt := range []struct {
		name string
		s    ScheduledReport
		want string // "" valid
	}{
		{"last n", ScheduledReport{Cadence: "daily", LastAlerts: 5}, ""},
		{"last 1", ScheduledReport{Cadence: "weekly", LastAlerts: 1}, ""},
		{"range", ScheduledReport{Cadence: "monthly", AlertsFrom: d(1), AlertsTo: d(9)}, ""},
		{"one-day range", ScheduledReport{Cadence: "daily", AlertsFrom: d(1), AlertsTo: d(1)}, ""},
		{"since the previous run", ScheduledReport{Cadence: "daily", SincePrevious: true}, ""},
		{"the most alerts", ScheduledReport{Cadence: "daily", LastAlerts: MaxLastAlerts}, ""},
		{"too many alerts", ScheduledReport{Cadence: "daily", LastAlerts: MaxLastAlerts + 1}, "last_alerts must be at most 1000, got 1001"},
		{"no window", ScheduledReport{Cadence: "daily"}, "give since_previous, last_alerts, or both alerts_from and alerts_to"},
		{"from alone", ScheduledReport{Cadence: "daily", AlertsFrom: d(1)}, "or both alerts_from and alerts_to"},
		{"to alone", ScheduledReport{Cadence: "daily", AlertsTo: d(1)}, "or both alerts_from and alerts_to"},
		{"both", ScheduledReport{Cadence: "daily", LastAlerts: 1, AlertsTo: d(1)}, "not several"},
		{"since and last", ScheduledReport{Cadence: "daily", SincePrevious: true, LastAlerts: 1}, "not several"},
		{"since and range", ScheduledReport{Cadence: "daily", SincePrevious: true, AlertsFrom: d(1), AlertsTo: d(2)}, "not several"},
		{"negative", ScheduledReport{Cadence: "daily", LastAlerts: -1}, "last_alerts must not be negative"},
		{"to before from", ScheduledReport{Cadence: "daily", AlertsFrom: d(2), AlertsTo: d(1)}, "alerts_to must not precede alerts_from"},
		{"bad cadence", ScheduledReport{Cadence: "hourly", LastAlerts: 1}, "cadence must be one of"},
		{"no cadence", ScheduledReport{LastAlerts: 1}, "cadence must be one of"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.s.Validate()
			if tt.want == "" && err != nil || tt.want != "" && (!errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), tt.want)) {
				t.Errorf("Validate = %v, want %q", err, tt.want)
			}
		})
	}
	s := &ScheduledReport{}
	s.SetID(4)
	if s.Kind() != KindScheduledReport || s.GetID() != 4 {
		t.Error("kind, id")
	}
}

func TestScheduledReportCheck(t *testing.T) {
	db := testDB(t)
	p := Project{ProjectCode: "P", ProjectName: "P", Color: "red"}
	if err := db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	missing := uint(99)
	for _, tt := range []struct {
		project *uint
		ok      bool
	}{{nil, true}, {&p.ID, true}, {&missing, false}} {
		err := (&ScheduledReport{ProjectID: tt.project}).Check(db)
		if (err == nil) != tt.ok || !tt.ok && !errors.Is(err, ErrInvalid) {
			t.Errorf("project %v: %v", tt.project, err)
		}
	}
}

func TestPowerWatts(t *testing.T) {
	for _, tt := range []struct {
		p  Power
		w  float64
		ok bool
	}{{Power{2, "A"}, 460, true}, {Power{1.5, "kW"}, 1500, true}, {Power{0.0011, "W"}, 0.001, true}, {Power{230, "V"}, 0, false}} {
		if w, ok := tt.p.Watts(); w != tt.w || ok != tt.ok {
			t.Errorf("%v: %v %v", tt.p, w, ok)
		}
	}
}
