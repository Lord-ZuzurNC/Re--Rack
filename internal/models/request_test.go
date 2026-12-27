package models

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
)

func day(d int) *time.Time {
	t := time.Date(2030, 1, d, 0, 0, 0, 0, time.UTC)
	return &t
}

// TestReservationRule is SPEC §9 on each of the five kinds that carry it.
func TestReservationRule(t *testing.T) {
	windows := []struct {
		name     string
		from, to *time.Time
		err      string // substring; "" for valid
	}{
		{"none", nil, nil, ""},
		{"from and to", day(1), day(5), ""},
		{"same day", day(3), day(3), ""},
		{"to alone", nil, day(5), ""},
		{"from without to", day(1), nil, "reservation_to is required once reservation_from is set"},
		{"to before from", day(5), day(4), "reservation_to must not precede reservation_from"},
		{"from in year 0", zoned(0, 0), day(5), "reservation dates must be in year 1 or later"},
		{"to alone in year 0", nil, zoned(0, 0), "reservation dates must be in year 1 or later"},
		{"to past +14:00", day(1), zoned(2030, 14*3600+60), "zone offset within ±14:00"},
		{"from past -14:00", zoned(2030, -14*3600-60), day(5), "zone offset within ±14:00"},
		{"to at +14:00", day(1), zoned(2030, 14*3600), ""},
		{"from at -14:00", zoned(2030, -14*3600), day(5), ""},
	}
	kinds := map[string]func(Reservation) Model{
		"rack": func(r Reservation) Model {
			return &Rack{Base: named("r"), Height: 42, Shape: "4-posts", Reservation: r}
		},
		"server": func(r Reservation) Model {
			return &Server{Base: named("s"), Parent: Parent{KindStockArea, 1}, Size: 1, Depth: "half", Reservation: r}
		},
		"equipment": func(r Reservation) Model {
			return &Equipment{Base: named("e"), Parent: Parent{KindStockArea, 1}, SizeU: 1, Depth: "half", Reservation: r}
		},
		"non-rack-equipment": func(r Reservation) Model { return &NonRackEquipment{Base: named("n"), Reservation: r} },
		"power-supply": func(r Reservation) Model {
			return &PowerSupply{Base: named("p"), OutletCount: 8, SocketType: SocketTypes[0], SizeU: 1, Reservation: r}
		},
	}
	for kind, mk := range kinds {
		for _, w := range windows {
			t.Run(kind+"/"+w.name, func(t *testing.T) {
				err := mk(Reservation{w.from, w.to}).Validate()
				if got := errString(err); w.err == "" && err != nil || !strings.Contains(got, w.err) {
					t.Fatalf("Validate() = %v, want %q", err, w.err)
				}
				if err != nil && !errors.Is(err, ErrInvalid) {
					t.Errorf("%v is not ErrInvalid", err)
				}
			})
		}
	}
	// The window does not hide the item's other errors.
	if err := (&NonRackEquipment{Reservation: Reservation{day(1), nil}}).Validate(); !strings.Contains(errString(err), "name is required") {
		t.Errorf("blank name not reported: %v", err)
	}
}

func TestRequestValidate(t *testing.T) {
	now := time.Date(2030, 1, 10, 15, 0, 0, 0, time.UTC)
	pos := func(mut func(*Request)) *Request {
		r := &Request{Type: RequestRackPosition, RackID: id(1), ItemKind: KindServer}
		if mut != nil {
			mut(r)
		}
		return r
	}
	space := func(mut func(*Request)) *Request {
		r := &Request{Type: RequestRackSpace, RackSpaceID: id(1), ItemKind: KindRack}
		if mut != nil {
			mut(r)
		}
		return r
	}
	vm := func(mut func(*Request)) *Request {
		r := &Request{Type: RequestVM, ServerID: id(1)}
		if mut != nil {
			mut(r)
		}
		return r
	}
	res := func(mut func(*Request)) *Request {
		r := &Request{Type: RequestItemReservation, ItemKind: KindServer, ItemID: id(1), Reservation: Reservation{nil, day(20)}}
		if mut != nil {
			mut(r)
		}
		return r
	}
	tests := []struct {
		name string
		r    *Request
		err  string
	}{
		{"item-reservation server", res(nil), ""},
		{"item-reservation rack", res(func(r *Request) { r.ItemKind = KindRack }), ""},
		{"item-reservation non-rack-equipment", res(func(r *Request) { r.ItemKind = KindNonRackEquipment }), ""},
		{"item-reservation rack-space", res(func(r *Request) { r.ItemKind = KindRackSpace }), `an item-reservation request reserves one of ["rack" "server" "equipment" "non-rack-equipment" "power-supply"], got "rack-space"`},
		{"item-reservation needs item_id", res(func(r *Request) { r.ItemID = nil }), "an item-reservation request needs item_id and no other target"},
		{"item-reservation with a rack", res(func(r *Request) { r.RackID = id(2) }), "needs item_id and no other target"},
		{"item-reservation with an item", res(func(r *Request) { r.Item = json.RawMessage(`{"name":"x"}`) }), "creates no item"},
		{"item-reservation item null", res(func(r *Request) { r.Item = json.RawMessage("null") }), ""},
		{"item-reservation needs to", res(func(r *Request) { r.ReservationTo = nil }), "an item-reservation request needs reservation_to"},
		{"item-reservation from yesterday", res(func(r *Request) { r.ReservationFrom = day(9) }), "must not be in the past"},
		{"rack-position server", pos(nil), ""},
		{"rack-position equipment", pos(func(r *Request) { r.ItemKind = KindEquipment }), ""},
		{"rack-position power-supply", pos(func(r *Request) { r.ItemKind = KindPowerSupply }), ""},
		{"rack-position rack", pos(func(r *Request) { r.ItemKind = KindRack }), `a rack-position request creates one of ["server" "equipment" "power-supply"], got "rack"`},
		{"rack-position non-rack-equipment", pos(func(r *Request) { r.ItemKind = KindNonRackEquipment }), "creates one of"},
		{"rack-position needs rack_id", pos(func(r *Request) { r.RackID = nil }), "a rack-position request needs rack_id and no other target"},
		{"rack-position rack_id 0", pos(func(r *Request) { r.RackID = id(0) }), "needs rack_id"},
		{"rack-position with a rack-space", pos(func(r *Request) { r.RackSpaceID = id(2) }), "needs rack_id and no other target"},
		{"rack-space rack", space(nil), ""},
		{"rack-space server", space(func(r *Request) { r.ItemKind = KindServer }), `a rack-space request creates one of ["rack"], got "server"`},
		{"rack-space needs rack_space_id", space(func(r *Request) { r.RackSpaceID = nil }), "a rack-space request needs rack_space_id and no other target"},
		{"rack-space with a rack", space(func(r *Request) { r.RackID = id(2) }), "needs rack_space_id and no other target"},
		{"unknown type", &Request{Type: "rack", RackID: id(1), ItemKind: KindServer}, `type must be "rack-position", "rack-space", "vm" or "item-reservation", got "rack"`},
		{"vm", vm(nil), ""},
		{"vm item null", vm(func(r *Request) { r.Item = json.RawMessage("null") }), ""},
		{"vm needs server_id", vm(func(r *Request) { r.ServerID = nil }), "a vm request needs server_id and no other target"},
		{"vm with a rack", vm(func(r *Request) { r.RackID = id(2) }), "needs server_id and no other target"},
		{"vm with an item kind", vm(func(r *Request) { r.ItemKind = KindServer }), "a vm request creates no item"},
		{"vm named", vm(func(r *Request) { r.Item = json.RawMessage(`{"name":"x"}`) }), ""},
		{"vm item null", vm(func(r *Request) { r.Item = json.RawMessage("null") }), ""},
		{"vm with an item", vm(func(r *Request) { r.Item = json.RawMessage(`{"name":"x","size":1}`) }), "creates no item"},
		{"vm with a non-object item", vm(func(r *Request) { r.Item = json.RawMessage(`"x"`) }), "creates no item"},
		{"vm with a window", vm(func(r *Request) { r.Reservation = Reservation{day(10), day(20)} }), ""},
		{"vm window from yesterday", vm(func(r *Request) { r.Reservation = Reservation{day(9), day(20)} }), "reservation_from must not be in the past"},
		{"vm window without to", vm(func(r *Request) { r.ReservationFrom = day(11) }), "reservation_to is required"},
		{"rack-position with a server", pos(func(r *Request) { r.ServerID = id(2) }), "needs rack_id and no other target"},
		{"window", pos(func(r *Request) { r.Reservation = Reservation{day(10), day(20)} }), ""},
		{"window from today", pos(func(r *Request) { r.Reservation = Reservation{day(10), day(10)} }), ""},
		{"window from yesterday", pos(func(r *Request) { r.Reservation = Reservation{day(9), day(20)} }), "reservation_from must not be in the past"},
		{"window without to", pos(func(r *Request) { r.ReservationFrom = day(11) }), "reservation_to is required"},
		{"release only", pos(func(r *Request) { r.ReservationTo = day(1) }), ""},
		{"errors joined", pos(func(r *Request) { r.ItemKind, r.RackID = KindRack, nil }), "creates one of"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.r.Validate(now)
			if got := errString(err); tt.err == "" && err != nil || !strings.Contains(got, tt.err) {
				t.Fatalf("Validate() = %v, want %q", err, tt.err)
			}
			if err != nil && !errors.Is(err, ErrInvalid) {
				t.Errorf("%v is not ErrInvalid", err)
			}
		})
	}
	if err := pos(func(r *Request) { r.ItemKind, r.RackID = KindRack, nil }).Validate(now); !strings.Contains(errString(err), "needs rack_id") {
		t.Errorf("second error dropped: %v", err)
	}
}

func TestRequestTarget(t *testing.T) {
	for _, tt := range []struct {
		r    Request
		kind Kind
		id   uint
	}{
		{Request{Type: RequestRackPosition, RackID: id(3), RackSpaceID: id(4)}, KindRack, 3},
		{Request{Type: RequestRackSpace, RackID: id(3), RackSpaceID: id(4)}, KindRackSpace, 4},
		{Request{Type: RequestRackPosition}, KindRack, 0},
		{Request{Type: RequestRackSpace}, KindRackSpace, 0},
	} {
		if k, i := tt.r.Target(); k != tt.kind || i != tt.id {
			t.Errorf("%+v: Target() = %s %d, want %s %d", tt.r, k, i, tt.kind, tt.id)
		}
	}
}

func TestPlaceholder(t *testing.T) {
	win := Reservation{day(2), day(9)}
	req := func(typ string, kind Kind, item string) *Request {
		r := &Request{Type: typ, ProjectID: 7, ItemKind: kind, Item: json.RawMessage(item), Reservation: win}
		if typ == RequestRackPosition {
			r.RackID = id(3)
		} else {
			r.RackSpaceID = id(4)
		}
		return r
	}
	owned := Owned{ProjectID: id(7)}
	tests := []struct {
		name string
		r    *Request
		want Model
		err  string
	}{
		{"rack", req(RequestRackSpace, KindRack, `{"name":"r1","height":42,"shape":"4-posts"}`),
			&Rack{Base: named("r1"), Owned: owned, Parent: Parent{KindRackSpace, 4}, Height: 42, Shape: "4-posts", Reservation: win}, ""},
		{"server", req(RequestRackPosition, KindServer, `{"name":"s1","size":2,"depth":"half","u_position":5,"rail":"rear"}`),
			&Server{Base: named("s1"), Owned: owned, Parent: Parent{KindRack, 3}, Size: 2, Depth: "half", Mount: Mount{f(5), s("rear")}, Reservation: win}, ""},
		{"equipment", req(RequestRackPosition, KindEquipment, `{"name":"e1","size_u":1,"depth":"full","u_position":1.5}`),
			&Equipment{Base: named("e1"), Owned: owned, Parent: Parent{KindRack, 3}, SizeU: 1, Depth: "full", Mount: Mount{UPosition: f(1.5)}, Reservation: win}, ""},
		{"power-supply", req(RequestRackPosition, KindPowerSupply, `{"name":"p1","outlet_count":8,"socket_type":"IEC 60320 C13","size_u":1,"mount_mode":"0u"}`),
			&PowerSupply{Base: named("p1"), Owned: owned, Parent: Parent{KindRack, 3}, OutletCount: 8, SocketType: "IEC 60320 C13", SizeU: 1, MountMode: s("0u"), Reservation: win}, ""},
		{"no window", &Request{Type: RequestRackSpace, RackSpaceID: id(4), ProjectID: 7, ItemKind: KindRack, Item: json.RawMessage(`{"name":"r"}`)},
			&Rack{Base: named("r"), Owned: owned, Parent: Parent{KindRackSpace, 4}}, ""},
		{"unknown field", req(RequestRackSpace, KindRack, `{"name":"r","colour":"red"}`), nil, `item: json: unknown field "colour"`},
		{"wrong type", req(RequestRackSpace, KindRack, `{"height":"tall"}`), nil, "item: json: cannot unmarshal"},
		{"not an object", req(RequestRackSpace, KindRack, `[1]`), nil, "item must be a JSON object"},
		{"null", req(RequestRackSpace, KindRack, `null`), nil, "item must be a JSON object"},
		{"missing", req(RequestRackSpace, KindRack, ``), nil, "item must be a JSON object"},
		{"unknown kind", req(RequestRackSpace, KindTable, `{}`), nil, `no item kind "table"`},
	}
	for _, k := range []string{"id", "tags", "parent_type", "parent_id", "project_id", "reservation_from", "reservation_to"} {
		tests = append(tests, struct {
			name string
			r    *Request
			want Model
			err  string
		}{"sets " + k, req(RequestRackSpace, KindRack, `{"`+k+`":null}`), nil, "item cannot set " + k + ", the request does"})
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.r.Placeholder()
			if tt.err != "" {
				if !strings.Contains(errString(err), tt.err) || !errors.Is(err, ErrInvalid) || got != nil {
					t.Fatalf("Placeholder() = %v, %v; want nil, %q", got, err, tt.err)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Placeholder() = %#v, %v\nwant %#v", got, err, tt.want)
			}
		})
	}
}

func TestLock(t *testing.T) {
	gdb := testDB(t)
	r := &Rack{Base: named("r"), Height: 6, Shape: "4-posts"}
	gdb.Create(r)
	for _, tt := range []struct {
		k  Kind
		id uint
	}{{KindRack, r.ID}, {KindRack, 99}, {KindRackSpace, 1}} {
		if err := gdb.Transaction(func(tx *gorm.DB) error { return Lock(tx, tt.k, tt.id) }); err != nil {
			t.Errorf("Lock(%s %d) = %v", tt.k, tt.id, err)
		}
	}
	gdb.Migrator().DropTable(&RackSpace{})
	if err := Lock(gdb, KindRackSpace, 1); err == nil {
		t.Error("Lock on a missing table = nil, want a db error")
	}
}
