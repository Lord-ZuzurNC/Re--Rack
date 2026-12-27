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
		{"too many alerts", ScheduledReport{Cadence: "daily", LastAlerts: MaxLastAlerts + 1}, "choose at most 1000 alerts"},
		{"no window", ScheduledReport{Cadence: "daily"}, "a fixed range needs both dates"},
		{"from alone", ScheduledReport{Cadence: "daily", AlertsFrom: d(1)}, "a fixed range needs both dates"},
		{"to alone", ScheduledReport{Cadence: "daily", AlertsTo: d(1)}, "a fixed range needs both dates"},
		{"both", ScheduledReport{Cadence: "daily", LastAlerts: 1, AlertsTo: d(1)}, "choose one alert window"},
		{"since and last", ScheduledReport{Cadence: "daily", SincePrevious: true, LastAlerts: 1}, "choose one alert window"},
		{"since and range", ScheduledReport{Cadence: "daily", SincePrevious: true, AlertsFrom: d(1), AlertsTo: d(2)}, "choose one alert window"},
		{"negative", ScheduledReport{Cadence: "daily", LastAlerts: -1}, "the number of alerts cannot be negative"},
		{"to before from", ScheduledReport{Cadence: "daily", AlertsFrom: d(2), AlertsTo: d(1)}, "the end date must be on or after the start date"},
		{"from in year 0", ScheduledReport{Cadence: "daily", AlertsFrom: zoned(0, 0), AlertsTo: d(1)}, "alert dates must be in year 1 or later"},
		{"to past +14:00", ScheduledReport{Cadence: "daily", AlertsFrom: d(1), AlertsTo: zoned(2027, 14*3600+60)}, "zone offset within ±14:00"},
		{"to at +14:00", ScheduledReport{Cadence: "daily", AlertsFrom: d(1), AlertsTo: zoned(2027, 14*3600)}, ""},
		{"bad cadence", ScheduledReport{Cadence: "hourly", LastAlerts: 1}, "frequency must be one of"},
		{"no cadence", ScheduledReport{LastAlerts: 1}, "frequency must be one of"},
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
