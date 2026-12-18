// Package render is the server-side half of the views (SPEC §10, §14): the
// shared filter and its in-scope set, ported from frontend/src/lib/scope.ts so
// a report agrees with the live views on what is in scope, and the SVG
// drawings of a floor plan and a rack elevation. It reads plain values and
// touches no database. If SPEC §10's filter changes, change scope.ts and
// this file together.
package render

import (
	"fmt"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// Obj is one object (SPEC §3: rack, server, equipment, non-rack-equipment,
// power-supply) as the views see it.
type Obj struct {
	Kind       models.Kind
	ID         uint
	Name       string
	ParentType models.Kind
	ParentID   uint
	ProjectID  uint // 0: none (internal)
	Tags       []string
	// Rack only.
	Height int
	Shape  string
	// Mounted only: UPosition nil is 0U, or never placed. Rails are the rails
	// it takes (none off the U grid), SizeU its height in U.
	UPosition *float64
	SizeU     int
	Rails     []string
	// Watts is a power-supply's computed load, anyone else's declared
	// power_usage in W; nil when there is none or it is in V (WattsOf).
	Watts                          *float64
	ReservationFrom, ReservationTo *time.Time
}

// Key is the "<kind>:<id>" identity of o, ids repeating across kinds.
func (o Obj) Key() string { return fmt.Sprintf("%s:%d", o.Kind, o.ID) }

// RailsOf are the rails a mounted object takes: a full-depth one both, a
// U-mounted power-supply the rear one, else its own rail; none without a U
// position (scope.ts railsOf).
func RailsOf(k models.Kind, u *float64, depth string, rail *string) []string {
	switch {
	case u == nil:
		return nil
	case k == models.KindPowerSupply:
		return []string{"rear"}
	case depth == "full":
		return []string{"front", "rear"}
	}
	return []string{*rail}
}

// WattsOf is an object's power: a power-supply's load, anyone else's declared
// usage converted to W, nil without one or in V (scope.ts wattsOf).
func WattsOf(k models.Kind, load float64, usage *models.Power) *float64 {
	if k == models.KindPowerSupply {
		return &load
	}
	if usage == nil {
		return nil
	}
	if w, ok := usage.Watts(); ok {
		return &w
	}
	return nil
}

// Reservation statuses (SPEC §10).
const (
	ResNone     = "none"
	ResUpcoming = "upcoming"
	ResActive   = "active"
	ResExpired  = "expired"
)

func dayOf(t time.Time) string { return t.UTC().Format(time.DateOnly) }

// ReservationStatus is o's window against today (YYYY-MM-DD), both ends whole
// days.
func ReservationStatus(o Obj, today string) string {
	switch {
	case o.ReservationTo == nil:
		return ResNone
	case o.ReservationFrom != nil && dayOf(*o.ReservationFrom) > today:
		return ResUpcoming
	case dayOf(*o.ReservationTo) < today:
		return ResExpired
	}
	return ResActive
}

// RackOf is the rack o is about: itself, the one it is mounted in, else 0.
func RackOf(o Obj) uint {
	if o.Kind == models.KindRack {
		return o.ID
	}
	if o.ParentType == models.KindRack {
		return o.ParentID
	}
	return 0
}

// ContentsOf is what is mounted in rack id.
func ContentsOf(objs []Obj, id uint) []Obj {
	var out []Obj
	for _, o := range objs {
		if o.Kind != models.KindRack && o.ParentType == models.KindRack && o.ParentID == id {
			out = append(out, o)
		}
	}
	return out
}

// ContentsByRack indexes mounted objects in their original order.
func ContentsByRack(objs []Obj) map[uint][]Obj {
	out := map[uint][]Obj{}
	for _, o := range objs {
		if o.Kind != models.KindRack && o.ParentType == models.KindRack {
			out[o.ParentID] = append(out[o.ParentID], o)
		}
	}
	return out
}

// FreeU of a rack of height: its half-U slots no content covers on any rail,
// in U, counted in total.
func FreeU(height int, contents []Obj) float64 {
	return float64(height) - float64(len(occupiedHalfUs(contents)))/2
}

func occupiedHalfUs(contents []Obj) map[int]bool {
	taken := map[int]bool{}
	for _, c := range contents {
		if len(c.Rails) == 0 {
			continue
		}
		start := int(*c.UPosition * 2)
		for s := start; s < start+2*c.SizeU; s++ {
			taken[s] = true
		}
	}
	return taken
}

// LargestFreeRun is the largest interval open on both rails.
func LargestFreeRun(height int, contents []Obj) float64 {
	taken := occupiedHalfUs(contents)
	current, largest := 0, 0
	for half := 2; half < 2*(height+1); half++ {
		if taken[half] {
			current = 0
		} else {
			current++
			largest = max(largest, current)
		}
	}
	return float64(largest) / 2
}

func validMinimum(value *float64) bool {
	return value != nil && *value >= 0 && !math.IsInf(*value, 0)
}

// Filter is the shared filter; zero fields filter nothing, the rest combine
// with AND.
type Filter struct {
	Project     uint
	Tag         string
	Name        string
	FreeU       *float64
	Power       *float64
	Reservation string
}

// ReadFilter is the filter in the URL parameters q, named as the views write
// them (scope.ts readFilter): project, tag, name, free_u, power, reservation.
// Tag and name are trimmed. Unknown reservation states and invalid free-U
// thresholds are ignored, as are negative and nonfinite power thresholds.
// Invalid project IDs and nonnumeric power values produce an error.
func ReadFilter(q url.Values) (Filter, error) {
	f := Filter{Tag: strings.TrimSpace(q.Get("tag")), Name: strings.TrimSpace(q.Get("name"))}
	if v := q.Get("project"); v != "" {
		id, err := strconv.ParseUint(v, 10, 0)
		if err != nil {
			return f, fmt.Errorf("project %q is not a project id", v)
		}
		f.Project = uint(id)
	}
	if n, err := strconv.ParseFloat(strings.TrimSpace(q.Get("free_u")), 64); err == nil && validMinimum(&n) {
		f.FreeU = &n
	}
	if v := q.Get("power"); v != "" {
		n, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return f, fmt.Errorf("power %q is not a number", v)
		}
		if validMinimum(&n) {
			f.Power = &n
		}
	}
	if r := q.Get("reservation"); slices.Contains([]string{ResNone, ResUpcoming, ResActive, ResExpired}, r) {
		f.Reservation = r
	}
	return f, nil
}

// Project is what the filter needs of a project.
type Project struct {
	ID    uint
	Tag   string
	Tags  []string
	Color string
}

// Matches reports whether o passes f (scope.ts matches). free maps a rack id to
// its largest contiguous run of free U.
func Matches(o Obj, f Filter, projects []Project, free map[uint]float64, today string) bool {
	var own, wanted *Project
	for i, p := range projects {
		if p.ID == o.ProjectID {
			own = &projects[i]
		}
		if p.ID == f.Project {
			wanted = &projects[i]
		}
	}
	if f.Project != 0 && (wanted == nil || own != wanted && !hasPrefix(o.Tags, wanted.Tag+"::")) {
		return false
	}
	if f.Tag != "" && !has(o.Tags, f.Tag) && (own == nil || own.Tag != f.Tag && !has(own.Tags, f.Tag)) &&
		!matchesRelationTag(o, f.Tag, projects) {
		return false
	}
	if !strings.Contains(strings.ToLower(o.Name), strings.ToLower(f.Name)) {
		return false
	}
	if fu, ok := free[o.ID]; validMinimum(f.FreeU) && (o.Kind != models.KindRack || !ok || fu < *f.FreeU) {
		return false
	}
	if f.Power != nil && (o.Watts == nil || *o.Watts < *f.Power) {
		return false
	}
	return f.Reservation == "" || ReservationStatus(o, today) == f.Reservation
}

func matchesRelationTag(o Obj, tag string, projects []Project) bool {
	if o.Kind != models.KindRack && o.Kind != models.KindServer {
		return false
	}
	return has(o.Tags, models.RelationTag(o.Kind, tag)) &&
		slices.ContainsFunc(projects, func(p Project) bool { return p.Tag == tag })
}

func has(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func hasPrefix(list []string, p string) bool {
	for _, x := range list {
		if strings.HasPrefix(x, p) {
			return true
		}
	}
	return false
}

// Scope is the in-scope set every view shows.
type Scope struct {
	Items map[string]bool // Key of every object passing the filter
	Racks map[uint]bool   // racks passing it, or holding an object that does
	Free  map[uint]float64
}

// ScopeOf is the one in-scope set of objs under f (scope.ts scope).
func ScopeOf(objs []Obj, projects []Project, f Filter, today string) Scope {
	return ScopeWithContents(objs, ContentsByRack(objs), projects, f, today)
}

// ScopeWithContents reuses the inventory's rack index across report scopes.
func ScopeWithContents(objs []Obj, byRack map[uint][]Obj, projects []Project, f Filter, today string) Scope {
	s := Scope{Items: map[string]bool{}, Racks: map[uint]bool{}, Free: map[uint]float64{}}
	largest := map[uint]float64{}
	for _, o := range objs {
		if o.Kind == models.KindRack {
			contents := byRack[o.ID]
			s.Free[o.ID] = FreeU(o.Height, contents)
			if validMinimum(f.FreeU) {
				largest[o.ID] = LargestFreeRun(o.Height, contents)
			}
		}
	}
	for _, o := range objs {
		if Matches(o, f, projects, largest, today) {
			s.Items[o.Key()] = true
			if r := RackOf(o); r != 0 {
				s.Racks[r] = true
			}
		}
	}
	return s
}

// In reports whether o is in scope: a passing object, or a rack holding one.
func (s Scope) In(o Obj) bool {
	if o.Kind == models.KindRack {
		return s.Racks[o.ID]
	}
	return s.Items[o.Key()]
}

// Lit is "<parent_type>:<parent_id>" of everything in scope: the places a plan
// lights.
func (s Scope) Lit(objs []Obj) map[string]bool {
	lit := map[string]bool{}
	for _, o := range objs {
		if s.In(o) {
			lit[fmt.Sprintf("%s:%d", o.ParentType, o.ParentID)] = true
		}
	}
	return lit
}

// Colors are the hex of each project color name (SPEC §10).
var Colors = map[string]string{
	"red": "#e53935", "yellow": "#fbc02d", "orange": "#fb8c00", "light-blue": "#29b6f6", "dark-blue": "#1565c0",
	"light-green": "#7cb342", "dark-green": "#2e7d32", "purple": "#8e24aa", "pink": "#ec407a", "brown": "#8d5524",
}

// NoProject is the grey of an object with no project.
const NoProject = "#9e9e9e"

// Ink is the text color on each project color's fill, and on NoProject's
// (SPEC §10). It duplicates the frontend's INK_ON (frontend/src/lib/scope.ts),
// literally rather than by luminance; TestInkMatchesFrontend keeps the two equal.
var Ink = map[string]string{
	"red": "#000", "yellow": "#000", "orange": "#000", "light-blue": "#000", "dark-blue": "#fff",
	"light-green": "#000", "dark-green": "#fff", "purple": "#fff", "pink": "#000", "brown": "#fff",
	NoProject: "#000",
}

// FillOf is a rack-mounted object's fill and text color: its project's, NoProject with none.
func FillOf(id uint, projects []Project) (fill, ink string) {
	for _, p := range projects {
		if c, ok := Colors[p.Color]; ok && p.ID == id {
			return c, Ink[p.Color]
		}
	}
	return NoProject, Ink[NoProject]
}

// ColorOf is the display color of project id: its color, grey for none.
func ColorOf(id uint, projects []Project) string {
	for _, p := range projects {
		if p.ID == id {
			if c, ok := Colors[p.Color]; ok {
				return c
			}
		}
	}
	return NoProject
}
