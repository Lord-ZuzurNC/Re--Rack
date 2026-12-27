package models

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestMilestoneEventValidate(t *testing.T) {
	d := func(day int) time.Time { return time.Date(2026, 12, day, 0, 0, 0, 0, time.UTC) }
	ok := MilestoneEvent{ProjectID: 1, Name: "go-live", From: d(10), To: d(12), AdvanceDays: 3}
	for _, tt := range []struct {
		name string
		edit func(*MilestoneEvent)
		want string // "" valid
	}{
		{"valid", func(*MilestoneEvent) {}, ""},
		{"one-day window", func(e *MilestoneEvent) { e.To = e.From }, ""},
		{"advance 0", func(e *MilestoneEvent) { e.AdvanceDays = 0 }, ""},
		{"negative advance", func(e *MilestoneEvent) { e.AdvanceDays = -1 }, "advance_days must be at least 0"},
		{"no project", func(e *MilestoneEvent) { e.ProjectID = 0 }, "project_id is required"},
		{"blank name", func(e *MilestoneEvent) { e.Name = " " }, "name is required"},
		{"no from", func(e *MilestoneEvent) { e.From = time.Time{} }, "from and to are required"},
		{"no to", func(e *MilestoneEvent) { e.To = time.Time{} }, "from and to are required"},
		{"to before from", func(e *MilestoneEvent) { e.To = d(9) }, "to must not precede from"},
		{"from in year 0", func(e *MilestoneEvent) { e.From = *zoned(0, 0) }, "from and to must be in year 1 or later"},
		{"to past +14:00", func(e *MilestoneEvent) { e.To = *zoned(2027, 14*3600+60) }, "zone offset within ±14:00"},
		{"from past -14:00", func(e *MilestoneEvent) { e.From = *zoned(2026, -14*3600-60); e.To = *zoned(2027, 0) }, "zone offset within ±14:00"},
		{"to at +14:00", func(e *MilestoneEvent) { e.To = *zoned(2027, 14*3600) }, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			e := ok
			tt.edit(&e)
			err := e.Validate()
			if tt.want == "" && err != nil || tt.want != "" && (!errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), tt.want)) {
				t.Errorf("Validate = %v, want %q", err, tt.want)
			}
		})
	}
	if (&MilestoneEvent{}).Kind() != KindMilestoneEvent {
		t.Error("kind")
	}
	e := &MilestoneEvent{}
	if e.SetID(4); e.GetID() != 4 {
		t.Error("id")
	}
}

func TestMilestoneEventCheck(t *testing.T) {
	gdb := testDB(t)
	p := &Project{ProjectCode: "P", ProjectName: "P", Color: "red"}
	gdb.Create(p)
	if err := (&MilestoneEvent{ProjectID: p.ID}).Check(gdb); err != nil {
		t.Errorf("existing project: %v", err)
	}
	if err := (&MilestoneEvent{ProjectID: 99}).Check(gdb); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "project 99 does not exist") {
		t.Errorf("missing project: %v", err)
	}
	sqlDB, _ := gdb.DB()
	sqlDB.Close()
	if err := (&MilestoneEvent{ProjectID: p.ID}).Check(gdb); err == nil || errors.Is(err, ErrInvalid) {
		t.Errorf("closed db: %v, want the query error", err)
	}
}
