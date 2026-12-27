package models

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"
)

// Reservation is the reservation window of SPEC §9, on rack, server,
// equipment, non-rack-equipment and power-supply. From (reservation date) is
// optional; To (release date) is required once From is set and cannot precede
// it. To alone is allowed: an item in place now, leaving at To.
type Reservation struct {
	ReservationFrom *time.Time `json:"reservation_from"`
	ReservationTo   *time.Time `gorm:"index:,where:reservation_to IS NOT NULL" json:"reservation_to"`
}

// Window is r itself: lets a caller holding any kind that embeds Reservation
// read its window.
func (r *Reservation) Window() *Reservation { return r }

// BlocksRenewal reports whether an existing window still holds the item.
func (r *Reservation) BlocksRenewal(now time.Time) bool {
	if r.ReservationTo == nil {
		return r.ReservationFrom != nil
	}
	return !r.ReservationTo.Before(now.UTC().Truncate(24 * time.Hour))
}

func (r *Reservation) validateReservation() error {
	for _, t := range []*time.Time{r.ReservationFrom, r.ReservationTo} {
		if t != nil && !TimeInRange(*t) {
			return invalid("reservation dates must be in year 1 or later, with a zone offset within ±14:00")
		}
	}
	if r.ReservationFrom == nil {
		return nil
	}
	if r.ReservationTo == nil {
		return invalid("reservation_to is required once reservation_from is set")
	}
	if r.ReservationTo.Before(*r.ReservationFrom) {
		return invalid("reservation_to must not precede reservation_from")
	}
	return nil
}

// KindRequest is the object kind of a vm request's reservation alerts
// (SPEC §9): it has a window but no item to carry it.
const KindRequest Kind = "request"

// Request types (SPEC §5) and statuses.
const (
	RequestRackPosition = "rack-position"
	RequestRackSpace    = "rack-space"
	RequestVM           = "vm"
	// RequestItemReservation puts a window on an existing item (ItemKind,
	// ItemID, both set at filing): approving it creates nothing.
	RequestItemReservation = "item-reservation"

	StatusPending  = "pending"
	StatusApproved = "approved"
	StatusRejected = "rejected"
)

// requestKinds lists the item kinds each request type may create: a rack in a
// rack-space, or a rack-mounted item at a position in an existing rack. A vm
// request creates none: its project's workload runs as VMs on an internal
// server, nothing physical is placed.
var requestKinds = map[string][]Kind{
	RequestRackSpace:    {KindRack},
	RequestRackPosition: {KindServer, KindEquipment, KindPowerSupply},
	RequestVM:           nil,
	// Not created: the existing item it reserves, any kind with a window.
	RequestItemReservation: {KindRack, KindServer, KindEquipment, KindNonRackEquipment, KindPowerSupply},
}

// requestTargets is the container kind each request type targets. An
// item-reservation request targets its item itself (ItemKind, ItemID).
var requestTargets = map[string]Kind{RequestRackSpace: KindRackSpace, RequestRackPosition: KindRack, RequestVM: KindServer}

// PreviousDecision is the system engineer's decision retained after an override.
type PreviousDecision struct {
	Status    string     `json:"status"`
	DecidedBy *uint      `json:"decided_by"`
	DecidedAt *time.Time `json:"decided_at"`
	Approver  string     `gorm:"-" json:"approver"`
}

// Request asks for rack room on behalf of project ProjectID (SPEC §5). Once
// approved it creates a placeholder item for the hardware still to arrive:
// an ItemKind built from Item's own fields (name, size, depth, rail,
// u_position...), placed in the target (RackSpaceID for a rack-space request,
// RackID for a rack-position one), owned by ProjectID and carrying the
// request's reservation window. ItemID is that item once created. A vm
// request (ServerID) creates no item: approving it marks the internal server
// as hosting the project's VMs, "<project tag>::vm" (SPEC §6), as approving
// a rack-position request into an internal rack marks it "<project tag>::srv".
// Its window stays on the request: the time that hosting is meant for, alerted
// on as an item's reservation is (KindRequest) once approved. Its end removes
// nothing, as an item's does not. An item-reservation request names an
// existing item of its project (ItemKind, ItemID, set at filing, no Item and
// no other target): approving it sets the request's window on that item.
//
// AccountID (the requester), Status and the decision fields are set by the
// server, never by the client. DecidedBy approved or rejected it, per Status,
// acting as DecidedByRole (its project role then): a project-manager may redo
// a system-engineer's decision, never another project-manager's.
type Request struct {
	ID        uint   `gorm:"primaryKey" json:"id"`
	AccountID uint   `gorm:"not null;index" json:"account_id"`
	ProjectID uint   `gorm:"not null;index" json:"project_id"`
	Type      string `gorm:"not null" json:"type"`
	Status    string `gorm:"not null;index" json:"status"`
	Reservation
	RackSpaceID *uint           `gorm:"index" json:"rack_space_id"`
	RackID      *uint           `gorm:"index" json:"rack_id"`
	ServerID    *uint           `gorm:"index" json:"server_id"`
	ItemKind    Kind            `gorm:"not null;default:'';index:,composite:item,priority:1" json:"item_kind"`
	Item        json.RawMessage `gorm:"type:jsonb;serializer:json" json:"item"`
	ItemID      *uint           `gorm:"index:,composite:item,priority:2" json:"item_id"`
	DecidedBy   *uint           `json:"decided_by"`
	DecidedAt   *time.Time      `json:"decided_at"`
	// DecidedByRole is "" while pending.
	RejectionReason  string            `gorm:"not null;default:''" json:"rejection_reason"`
	BlockedBy        *uint             `gorm:"-" json:"blocked_by"`
	DecidedByRole    string            `gorm:"not null;default:''" json:"decided_by_role"`
	CreatedAt        time.Time         `json:"created_at"`
	PreviousDecision *PreviousDecision `gorm:"embedded;embeddedPrefix:previous_" json:"previous_decision"`
	// CanApprove is read-only: whether the account reading it may decide it now,
	// a decided request included when it may override that decision.
	CanApprove bool `gorm:"-" json:"can_approve"`
	// DecisionReason explains why the reader cannot decide this request.
	DecisionReason string `gorm:"-" json:"decision_reason"`
	// CanDelete is read-only: whether the account reading it may delete it.
	CanDelete bool `gorm:"-" json:"can_delete"`
	// Requester and Approver are read-only: the Account.Label of AccountID
	// and of DecidedBy (who approved or rejected it), "" while pending.
	Requester string `gorm:"-" json:"requester"`
	Approver  string `gorm:"-" json:"approver"`
	// TargetName is read-only: the name of what it targets (Target), "" once
	// that is gone.
	TargetName string `gorm:"-" json:"target_name"`
}

// Validate checks the request's own fields, as filed at now: a known type, an
// item kind that type may create, exactly the target that type needs, and a
// reservation window that does not start in the past (SPEC §9: "future").
// The placeholder itself is checked against the database by the caller.
func (r *Request) Validate(now time.Time) error {
	kinds, ok := requestKinds[r.Type]
	if !ok {
		return invalid("type must be %q, %q, %q or %q, got %q", RequestRackPosition, RequestRackSpace, RequestVM, RequestItemReservation, r.Type)
	}
	var errs []error
	switch {
	case r.Type == RequestItemReservation:
		if !slices.Contains(kinds, r.ItemKind) {
			errs = append(errs, invalid("an %s request reserves one of %q, got %q", r.Type, kinds, r.ItemKind))
		}
		if len(r.Item) > 0 && string(r.Item) != "null" {
			errs = append(errs, invalid("an %s request creates no item: leave item out", r.Type))
		}
		if r.ReservationTo == nil {
			errs = append(errs, invalid("an %s request needs reservation_to", r.Type))
		}
	case r.Type == RequestVM && (r.ItemKind != "" || !vmItem(r.Item)):
		errs = append(errs, invalid("a %s request creates no item: leave item_kind out, and item but for the VMs' name", r.Type))
	case r.Type != RequestVM && !slices.Contains(kinds, r.ItemKind):
		errs = append(errs, invalid("a %s request creates one of %q, got %q", r.Type, kinds, r.ItemKind))
	}
	set := 0
	for _, id := range []*uint{r.RackSpaceID, r.RackID, r.ServerID} {
		if id != nil {
			set++
		}
	}
	if r.Type == RequestItemReservation {
		if _, id := r.Target(); id == 0 || set != 0 {
			errs = append(errs, invalid("an %s request needs item_id and no other target", r.Type))
		}
	} else if _, id := r.Target(); id == 0 || set != 1 {
		want := strings.ReplaceAll(string(requestTargets[r.Type]), "-", "_") + "_id"
		errs = append(errs, invalid("a %s request needs %s and no other target", r.Type, want))
	}
	if from := r.ReservationFrom; from != nil && from.Before(now.UTC().Truncate(24*time.Hour)) {
		errs = append(errs, invalid("reservation_from must not be in the past. Choose today or a later date for Reserve from"))
	}
	return errors.Join(append(errs, r.validateReservation())...)
}

// vmItem reports whether item fits a vm request, which creates nothing: none,
// or only {"name"}, what its filer calls the VMs, kept on the request.
func vmItem(item json.RawMessage) bool {
	if len(item) == 0 || string(item) == "null" {
		return true
	}
	var v struct {
		Name string `json:"name"`
	}
	d := json.NewDecoder(bytes.NewReader(item))
	d.DisallowUnknownFields()
	return d.Decode(&v) == nil
}

// Target is what r targets: the rack its item goes into for a rack-position
// request, the server for a vm one, the item itself for an item-reservation
// one, else the rack-space. The id is 0 while unset.
func (r *Request) Target() (Kind, uint) {
	k, id := KindRackSpace, r.RackSpaceID
	switch r.Type {
	case RequestItemReservation:
		k, id = r.ItemKind, r.ItemID
	case RequestRackPosition:
		k, id = KindRack, r.RackID
	case RequestVM:
		k, id = KindServer, r.ServerID
	}
	if id == nil {
		return k, 0
	}
	return k, *id
}

// Placeholder builds the item r creates once approved, not yet stored nor
// checked against the database. The request decides where the item sits, who
// owns it and its window: Item may not set those, nor an id or tags.
func (r *Request) Placeholder() (Model, error) {
	var fields map[string]any
	if err := json.Unmarshal(r.Item, &fields); err != nil || fields == nil {
		return nil, invalid("item must be a JSON object")
	}
	for _, k := range []string{"id", "tags", "parent_type", "parent_id", "project_id", "reservation_from", "reservation_to"} {
		if _, ok := fields[k]; ok {
			return nil, invalid("item cannot set %s, the request does", k)
		}
	}
	fields["parent_type"], fields["parent_id"] = r.Target()
	fields["project_id"] = r.ProjectID
	fields["reservation_from"], fields["reservation_to"] = r.ReservationFrom, r.ReservationTo
	body, err := json.Marshal(fields)
	if err != nil {
		return nil, err
	}
	m, ok := newItem[r.ItemKind]
	if !ok {
		return nil, invalid("no item kind %q", r.ItemKind)
	}
	item := m()
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(item); err != nil {
		return nil, invalid("item: %v", err)
	}
	return item, nil
}

var newItem = map[Kind]func() Model{
	KindRack:        func() Model { return &Rack{} },
	KindServer:      func() Model { return &Server{} },
	KindEquipment:   func() Model { return &Equipment{} },
	KindPowerSupply: func() Model { return &PowerSupply{} },
}

// AfterDelete drops the reservation alerts of a deleted vm request.
func (r *Request) AfterDelete(tx *gorm.DB) error {
	if r.ID == 0 { // a bulk delete: forget handles it
		return nil
	}
	return ForgetAlerts(tx, KindRequest, r.ID)
}

// VMHostingTag matches the hosting relation of the outer query's VM request.
func VMHostingTag(tx *gorm.DB) *gorm.DB {
	return tx.Session(&gorm.Session{NewDB: true}).Model(&Tag{}).Select("1").
		Joins("JOIN projects ON projects.id = requests.project_id").
		Where("tags.kind = ? AND tags.item_id = requests.server_id AND tags.tag = projects.tag || ?", KindServer, "::vm")
}
