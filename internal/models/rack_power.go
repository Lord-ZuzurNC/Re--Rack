package models

import (
	"regexp"
	"time"
)

// RackPower is the latest measured draw of a rack, pushed by a monitoring
// service account of ProjectID: one row per rack, going with it (ON DELETE
// CASCADE). A row whose ProjectID is no longer the rack's is stale: it reads
// as no measurement and the next write replaces it.
type RackPower struct {
	RackID     uint      `gorm:"primaryKey;autoIncrement:false" json:"-"`
	Rack       *Rack     `gorm:"constraint:OnDelete:CASCADE" json:"-"`
	ProjectID  uint      `gorm:"not null" json:"-"`
	Watts      float64   `gorm:"not null" json:"watts"`
	Source     string    `gorm:"not null" json:"source"`
	MeasuredAt time.Time `gorm:"not null" json:"measured_at"`
}

const (
	// MaxRackWatts bounds a measured rack draw (10 MW).
	MaxRackWatts = 10_000_000
	// MeasurementSkew is how far past now a measured_at may lie (clock drift).
	MeasurementSkew = 5 * time.Minute
)

var powerSource = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,64}$`)

// Validate checks Watts (0..MaxRackWatts), Source (1..64 of A-Z a-z 0-9 . _ : -)
// and that MeasuredAt is at most MeasurementSkew after now, first normalizing
// MeasuredAt to UTC at microsecond precision (what PostgreSQL keeps).
func (p *RackPower) Validate(now time.Time) error {
	p.MeasuredAt = p.MeasuredAt.UTC().Truncate(time.Microsecond)
	// Written so NaN fails too.
	if !(p.Watts >= 0 && p.Watts <= MaxRackWatts) {
		return invalid("watts must be 0 to %d", MaxRackWatts)
	}
	if !powerSource.MatchString(p.Source) {
		return invalid("source must be 1 to 64 letters, digits or . _ : -")
	}
	if p.MeasuredAt.After(now.Add(MeasurementSkew)) {
		return invalid("measured_at must not be more than 5 minutes in the future")
	}
	return nil
}
