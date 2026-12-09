package models

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/placement"
)

func s(v string) *string { return &v }

func inRack(id uint) Parent { return Parent{KindRack, id} }

func TestMountNormalize(t *testing.T) {
	srv := func(p Parent, depth string, m Mount) *Server {
		return &Server{Base: named("s"), Parent: p, Size: 1, Depth: depth, Mount: m, Powered: Powered{PowerSingle}}
	}
	eq := func(p Parent, depth string, m Mount) *Equipment {
		return &Equipment{Base: named("e"), Parent: p, SizeU: 1, Depth: depth, Mount: m, Powered: Powered{PowerSingle}}
	}
	psu := func(p Parent, mode *string, u *float64) *PowerSupply {
		return &PowerSupply{Base: named("p"), Parent: p, OutletCount: 8, SocketType: SocketTypes[0], SizeU: 1, MountMode: mode, UPosition: u, Powered: Powered{PowerSingle}}
	}
	stock := Parent{KindStockArea, 1}
	tests := []struct {
		name string
		m    Model
		err  string // substring; "" for valid
		want Model  // after Validate; nil to skip
	}{
		{"server front", srv(inRack(1), "half", Mount{f(12.5), s("front")}), "", srv(inRack(1), "half", Mount{f(12.5), s("front")})},
		{"server rear", srv(inRack(1), "half", Mount{f(1), s("rear")}), "", nil},
		{"server full drops rail", srv(inRack(1), "full", Mount{f(3), s("rear")}), "", srv(inRack(1), "full", Mount{f(3), nil})},
		{"server full needs no rail", srv(inRack(1), "full", Mount{f(3), nil}), "", nil},
		{"server front needs rail", srv(inRack(1), "half", Mount{f(3), nil}), "rail is required", nil},
		{"server bad rail", srv(inRack(1), "half", Mount{f(3), s("side")}), "rail must be one of", nil},
		{"server needs u_position", srv(inRack(1), "half", Mount{nil, s("front")}), "u_position is required", nil},
		{"server full needs u_position", srv(inRack(1), "full", Mount{}), "u_position is required", nil},
		{"server quarter U", srv(inRack(1), "half", Mount{f(1.25), s("front")}), "u_position: not a positive multiple", nil},
		{"server U0", srv(inRack(1), "half", Mount{f(0), s("front")}), "u_position", nil},
		{"server in stock is unmounted", srv(stock, "half", Mount{f(4), s("rear")}), "", srv(stock, "half", Mount{})},
		{"server in stock with bad mount", srv(stock, "half", Mount{f(0.3), s("side")}), "", srv(stock, "half", Mount{})},
		{"equipment rear", eq(inRack(2), "half", Mount{f(40), s("rear")}), "", nil},
		{"equipment needs rail", eq(inRack(2), "half", Mount{f(40), nil}), "rail is required", nil},
		{"equipment in stock is unmounted", eq(stock, "full", Mount{f(4), s("front")}), "", eq(stock, "full", Mount{})},

		{"psu rack-u", psu(inRack(1), s("rack-u"), f(2.5)), "", psu(inRack(1), s("rack-u"), f(2.5))},
		{"psu 0u drops u_position", psu(inRack(1), s("0u"), f(2)), "", psu(inRack(1), s("0u"), nil)},
		{"psu rack-u needs u_position", psu(inRack(1), s("rack-u"), nil), "u_position is required", nil},
		{"psu rack-u half-U only", psu(inRack(1), s("rack-u"), f(2.2)), "u_position", nil},
		{"psu needs mount_mode", psu(inRack(1), nil, f(2)), "mount_mode is required", nil},
		{"psu bad mount_mode", psu(inRack(1), s("side"), f(2)), "mount_mode must be one of", nil},
		{"psu on socket is unmounted", psu(Parent{KindPowerSocket, 1}, s("rack-u"), f(2)), "", psu(Parent{KindPowerSocket, 1}, nil, nil)},
		{"psu in stock is unmounted", psu(stock, s("bogus"), f(0)), "", psu(stock, nil, nil)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.m.Validate()
			if tt.err == "" && err != nil {
				t.Fatalf("Validate() = %v, want nil", err)
			}
			if tt.err != "" && (!errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), tt.err)) {
				t.Fatalf("Validate() = %v, want ErrInvalid containing %q", err, tt.err)
			}
			if tt.want != nil && !reflect.DeepEqual(tt.m, tt.want) {
				t.Errorf("after Validate = %+v, want %+v", tt.m, tt.want)
			}
		})
	}
}

func TestOccupant(t *testing.T) {
	occ := func(start, span placement.HalfU, d placement.Depth, r placement.Rail) *placement.Occupant {
		return &placement.Occupant{Start: start, Span: span, Depth: d, Rail: r}
	}
	tests := []struct {
		name string
		m    mounted
		want *placement.Occupant
	}{
		{"server front", &Server{Size: 2, Depth: "half", Mount: Mount{f(12.5), s("front")}}, occ(25, 4, placement.DepthHalf, placement.RailFront)},
		{"server rear", &Server{Size: 1, Depth: "half", Mount: Mount{f(1), s("rear")}}, occ(2, 2, placement.DepthHalf, placement.RailRear)},
		{"server full", &Server{Size: 5, Depth: "full", Mount: Mount{f(3), nil}}, occ(6, 10, placement.DepthFull, placement.RailFront)},
		{"equipment size_u", &Equipment{SizeU: 3, Depth: "half", Mount: Mount{f(10), s("rear")}}, occ(20, 6, placement.DepthHalf, placement.RailRear)},
		{"equipment legacy, rail unset", &Equipment{SizeU: 1, Depth: "half", Mount: Mount{f(10), nil}}, occ(20, 2, placement.DepthHalf, placement.RailFront)},
		{"psu rack-u is rear", &PowerSupply{SizeU: 2, MountMode: s("rack-u"), UPosition: f(7.5)}, occ(15, 4, placement.DepthHalf, placement.RailRear)},
		{"psu 0u takes no U", &PowerSupply{SizeU: 2, MountMode: s("0u")}, nil},
		{"server never placed", &Server{Size: 1, Depth: "half"}, nil},
		{"equipment never placed", &Equipment{SizeU: 1, Depth: "half"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.m.occupant(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("occupant() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestCheckMount(t *testing.T) {
	gdb := testDB(t)
	two := &Rack{Base: named("two"), Height: 10, Shape: "2-posts"}
	four := &Rack{Base: named("four"), Height: 10, Shape: "4-posts"}
	other := &Rack{Base: named("other"), Height: 10, Shape: "4-posts"}
	gdb.Create(two)
	gdb.Create(four)
	gdb.Create(other)

	// Stored contents of four: a 2U front server at U1, a rear 1U PDU at U5,
	// a 0U PDU, a never-placed legacy server, and a full-depth switch at U8.
	web := &Server{Base: named("web"), Parent: inRack(four.ID), Size: 2, Depth: "half", Mount: Mount{f(1), s("front")}}
	gdb.Create(web)
	gdb.Create(&PowerSupply{Base: named("pdu"), Parent: inRack(four.ID), SizeU: 1, OutletCount: 8, SocketType: SocketTypes[0], MountMode: s("rack-u"), UPosition: f(5)})
	gdb.Create(&PowerSupply{Base: named("strip"), Parent: inRack(four.ID), SizeU: 1, OutletCount: 8, SocketType: SocketTypes[0], MountMode: s("0u")})
	gdb.Create(&Server{Base: named("legacy"), Parent: inRack(four.ID), Size: 5, Depth: "half"})
	gdb.Create(&Equipment{Base: named("sw"), Parent: inRack(four.ID), SizeU: 1, Depth: "full", Mount: Mount{f(8), nil}})
	gdb.Create(&Server{Base: named("elsewhere"), Parent: inRack(other.ID), Size: 5, Depth: "full", Mount: Mount{f(1), nil}})

	srv := func(rack *Rack, size int, depth string, u float64, rail *string) *Server {
		return &Server{Base: named("new"), Parent: inRack(rack.ID), Size: size, Depth: depth, Mount: Mount{f(u), rail}}
	}
	psu := func(rack *Rack, mode string, u *float64) *PowerSupply {
		return &PowerSupply{Base: named("new"), Parent: inRack(rack.ID), SizeU: 1, MountMode: s(mode), UPosition: u}
	}
	moved := *web
	moved.UPosition = f(1.5)
	tests := []struct {
		name string
		m    mounted
		want error
		msg  string
	}{
		{"full on 2-posts", srv(two, 1, "full", 1, nil), ErrInvalid, "needs a 4-posts rack"},
		{"rear rail on 2-posts", srv(two, 1, "half", 1, s("rear")), ErrInvalid, "no rear rail"},
		{"front on 2-posts", srv(two, 1, "half", 1, s("front")), nil, ""},
		{"top unit", srv(two, 1, "half", 10, s("front")), nil, ""},
		{"above the top", srv(two, 2, "front", 9.5, s("front")), ErrInvalid, "Try U9 on the front rail"},
		{"too tall", srv(two, 11, "half", 1, s("front")), ErrInvalid, "Choose another rack"},
		{"rack-u psu on 2-posts", psu(two, "rack-u", f(1)), ErrInvalid, "no rear rail"},
		{"0u psu on 2-posts", psu(two, "0u", nil), nil, ""},
		{"rear under the front server", srv(four, 2, "half", 1, s("rear")), nil, ""},
		{"front over the front server", srv(four, 1, "half", 2.5, s("front")), ErrConflict, `U2.5-U3.5 overlaps server "web" in rack "four". Try U3 on the front rail`},
		{"front just above the server", srv(four, 1, "half", 3, s("front")), nil, ""},
		{"full depth over the server", srv(four, 1, "full", 2, nil), ErrConflict, "Try U3 on both rails"},
		{"front beside the rear pdu", srv(four, 1, "half", 5, s("front")), nil, ""},
		{"rear over the rear pdu", srv(four, 1, "half", 5.5, s("rear")), ErrConflict, `overlaps power-supply "pdu" in rack "four". Try U6 on the rear rail`},
		{"rack-u psu over the pdu", psu(four, "rack-u", f(4.5)), ErrConflict, "overlaps power-supply"},
		{"rack-u psu below the pdu", psu(four, "rack-u", f(4)), nil, ""},
		{"rear under the switch", srv(four, 1, "half", 8, s("rear")), ErrConflict, `overlaps equipment "sw"`},
		{"another 0u psu", psu(four, "0u", nil), nil, ""},
		{"equipment over the switch", &Equipment{Parent: inRack(four.ID), SizeU: 2, Depth: "half", Mount: Mount{f(7), s("front")}}, ErrConflict, `U7-U9 overlaps equipment "sw"`},
		{"web moving onto itself", &moved, nil, ""},
		{"other rack's contents do not count", srv(four, 1, "half", 3, s("rear")), nil, ""},
		{"not in a rack", &Server{Base: named("x"), Parent: Parent{KindStockArea, 1}}, nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.m.(Checker).Check(gdb)
			if !errors.Is(err, tt.want) || (tt.want == nil) != (err == nil) || !strings.Contains(errString(err), tt.msg) {
				t.Errorf("Check() = %v, want %v containing %q", err, tt.want, tt.msg)
			}
		})
	}

	// A rack change is held to what it already holds.
	for _, tt := range []struct {
		name string
		r    Rack
		msg  string
	}{
		{"same rack", *four, ""},
		{"taller", Rack{Base: four.Base, Height: 48, Shape: "4-posts"}, ""},
		{"too short for the switch", Rack{Base: four.Base, Height: 7, Shape: "4-posts"}, `rack "four" still holds equipment "sw": placement is outside the rack`},
		{"2-posts under a full-depth switch", Rack{Base: four.Base, Height: 10, Shape: "2-posts"}, `still holds equipment "sw": a full-depth item needs a 4-posts rack`},
		{"new rack", Rack{Height: 6, Shape: "2-posts"}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.r.Check(gdb)
			if (tt.msg == "") != (err == nil) || (err != nil && (!errors.Is(err, ErrConflict) || !strings.Contains(err.Error(), tt.msg))) {
				t.Errorf("Rack.Check() = %v, want ErrConflict containing %q", err, tt.msg)
			}
		})
	}

	sqlDB, _ := gdb.DB()
	sqlDB.Close()
	for _, c := range []Checker{srv(four, 1, "half", 3, s("front")), psu(four, "0u", nil), four} {
		if err := c.Check(gdb); err == nil || errors.Is(err, ErrInvalid) || errors.Is(err, ErrConflict) {
			t.Errorf("closed db: %T Check = %v, want a db error", c, err)
		}
	}
}

func TestRackContentsQueryError(t *testing.T) {
	gdb := testDB(t)
	r := &Rack{Base: named("r"), Height: 10, Shape: "4-posts"}
	gdb.Create(r)
	gdb.Migrator().DropTable(&PowerSupply{})
	err := (&Server{Parent: inRack(r.ID), Size: 1, Depth: "half", Mount: Mount{f(1), s("front")}}).Check(gdb)
	if err == nil || errors.Is(err, ErrInvalid) || errors.Is(err, ErrConflict) {
		t.Errorf("missing power_supplies table = %v, want a db error", err)
	}
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func TestEmptyRack(t *testing.T) {
	id := func(v uint) *uint { return &v }
	type row struct {
		kind       Kind
		parentType Kind
		parentID   uint
		mounted    bool
	}
	for _, tt := range []struct {
		name  string
		stock *uint
		err   error
		want  []row // contents of rack 1 afterwards, wherever they are
	}{
		{"to stock-area", id(1), nil, []row{
			{KindServer, KindStockArea, 1, false}, {KindServer, KindRack, 2, true},
			{KindEquipment, KindStockArea, 1, false}, {KindPowerSupply, KindStockArea, 1, false}, {KindPowerSupply, KindStockArea, 1, false},
		}},
		{"cascade", nil, nil, []row{{KindServer, KindRack, 2, true}}},
		{"missing stock-area", id(9), ErrInvalid, []row{
			{KindServer, KindRack, 1, true}, {KindServer, KindRack, 2, true},
			{KindEquipment, KindRack, 1, true}, {KindPowerSupply, KindRack, 1, true}, {KindPowerSupply, KindRack, 1, true},
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			gdb := testDB(t)
			gdb.Create(&StockArea{Base: named("dock")})
			gdb.Create(&Rack{Base: named("r1"), Height: 10, Shape: "4-posts"})
			gdb.Create(&Rack{Base: named("r2"), Height: 10, Shape: "4-posts"})
			gdb.Create(&Server{Base: named("a"), Parent: inRack(1), Size: 1, Depth: "half", Mount: Mount{f(1), s("rear")}})
			gdb.Create(&Server{Base: named("b"), Parent: inRack(2), Size: 1, Depth: "half", Mount: Mount{f(1), s("front")}})
			gdb.Create(&Equipment{Base: named("c"), Parent: inRack(1), SizeU: 1, Depth: "full", Mount: Mount{f(3), nil}})
			gdb.Create(&PowerSupply{Base: named("d"), Parent: inRack(1), SizeU: 1, MountMode: s("rack-u"), UPosition: f(5)})
			gdb.Create(&PowerSupply{Base: named("e"), Parent: inRack(1), SizeU: 1, MountMode: s("0u")})

			if err := EmptyRack(gdb, 1, tt.stock); !errors.Is(err, tt.err) || (tt.err == nil) != (err == nil) {
				t.Fatalf("EmptyRack = %v, want %v", err, tt.err)
			}
			var got []row
			var srvs []Server
			var eqs []Equipment
			var psus []PowerSupply
			gdb.Order("id").Find(&srvs)
			gdb.Order("id").Find(&eqs)
			gdb.Order("id").Find(&psus)
			for _, x := range srvs {
				got = append(got, row{KindServer, x.ParentType, x.ParentID, x.UPosition != nil || x.Rail != nil})
			}
			for _, x := range eqs {
				got = append(got, row{KindEquipment, x.ParentType, x.ParentID, x.UPosition != nil})
			}
			for _, x := range psus {
				got = append(got, row{KindPowerSupply, x.ParentType, x.ParentID, x.MountMode != nil})
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("after EmptyRack:\n got %v\nwant %v", got, tt.want)
			}
		})
	}

	gdb := testDB(t)
	sqlDB, _ := gdb.DB()
	sqlDB.Close()
	for _, to := range []*uint{id(1), nil} {
		if err := EmptyRack(gdb, 1, to); err == nil || errors.Is(err, ErrInvalid) {
			t.Errorf("closed db: EmptyRack(%v) = %v, want a db error", to, err)
		}
	}
}

// TestMoved: a new container, a new mount or a new explicit project is a move;
// any other field change, or re-parenting a non-item, is not.
func TestMoved(t *testing.T) {
	srv := func(p Parent, m Mount) *Server {
		return &Server{Base: named("s"), Parent: p, Size: 1, Depth: "half", Mount: m}
	}
	psu := func(p Parent, mode *string, u *float64) *PowerSupply {
		return &PowerSupply{Base: named("p"), Parent: p, SizeU: 1, MountMode: mode, UPosition: u, Powered: Powered{PowerSingle}}
	}
	at := Mount{f(3), s("front")}
	renamed := srv(inRack(1), at)
	renamed.Name, renamed.Size, renamed.Depth = "other", 2, "full"
	pid := uint(4)
	owned := srv(inRack(1), at)
	owned.ProjectID = &pid
	pid2, pid4 := uint(5), uint(4) // other pointers: the value is compared
	otherOwner, sameOwner := srv(inRack(1), at), srv(inRack(1), at)
	otherOwner.ProjectID, sameOwner.ProjectID = &pid2, &pid4
	eq := &Equipment{Base: named("e"), Parent: inRack(1), SizeU: 1, Mount: at}
	eqMoved := *eq
	eqMoved.Rail = s("rear")
	for _, tt := range []struct {
		name string
		a, b Model
		want bool
	}{
		{"same", srv(inRack(1), at), srv(inRack(1), Mount{f(3), s("front")}), false},
		{"renamed, resized, owned", srv(inRack(1), at), renamed, false},
		{"project set", srv(inRack(1), at), owned, true},
		{"project cleared", owned, srv(inRack(1), at), true},
		{"project changed", owned, otherOwner, true},
		{"same project", owned, sameOwner, false},
		{"other rack", srv(inRack(1), at), srv(inRack(2), at), true},
		{"to stock", srv(inRack(1), at), srv(Parent{KindStockArea, 1}, Mount{}), true},
		{"same id, other kind", srv(Parent{KindStockArea, 1}, Mount{}), srv(inRack(1), Mount{}), true},
		{"other U", srv(inRack(1), at), srv(inRack(1), Mount{f(4), s("front")}), true},
		{"other rail", srv(inRack(1), at), srv(inRack(1), Mount{f(3), s("rear")}), true},
		{"rail cleared", srv(inRack(1), at), srv(inRack(1), Mount{f(3), nil}), true},
		{"equipment, same", eq, &Equipment{Base: named("x"), Parent: inRack(1), SizeU: 3, Mount: at}, false},
		{"equipment, other rail", eq, &eqMoved, true},
		{"psu, same", psu(inRack(1), s(MountRackU), f(2)), psu(inRack(1), s(MountRackU), f(2)), false},
		{"psu, to 0U", psu(inRack(1), s(MountRackU), f(2)), psu(inRack(1), s(Mount0U), nil), true},
		{"psu, other U", psu(inRack(1), s(MountRackU), f(2)), psu(inRack(1), s(MountRackU), f(3)), true},
		{"psu, to a socket", psu(inRack(1), s(Mount0U), nil), psu(Parent{KindPowerSocket, 1}, nil, nil), true},
		{"rack, other rack-space", &Rack{Parent: Parent{KindRackSpace, 1}}, &Rack{Parent: Parent{KindRackSpace, 2}}, true},
		{"rack, resized", &Rack{Parent: Parent{KindRackSpace, 1}, Height: 12}, &Rack{Parent: Parent{KindRackSpace, 1}, Height: 42}, false},
		{"non-rack-equipment, other table", &NonRackEquipment{Parent: Parent{KindTable, 1}}, &NonRackEquipment{Parent: Parent{KindTable, 2}}, true},
		{"room, other floor: not an item", &Room{FloorID: 1}, &Room{FloorID: 2}, false},
	} {
		if got := Moved(tt.a, tt.b); got != tt.want {
			t.Errorf("%s: Moved = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// TestMigrateDepths: rows and request items stored under the old depth names
// read half / full after one run, every request of them, not just the first;
// a second run changes nothing. A request it cannot rewrite fails the whole
// run, rows included.
func TestMigrateDepths(t *testing.T) {
	gdb := testDB(t)
	stock := Parent{KindStockArea, 1}
	gdb.Create(&Server{Base: named("a"), Parent: stock, Size: 1, Depth: "front"})
	gdb.Create(&Equipment{Base: named("b"), Parent: stock, SizeU: 1, Depth: "front-to-rear"})
	gdb.Create(&Server{Base: named("c"), Parent: stock, Size: 1, Depth: "full"})
	gdb.Create(&Request{Type: RequestRackPosition, Status: StatusPending, ItemKind: KindServer, Item: json.RawMessage(`{"name":"s","depth":"front-to-rear","u_position":2.5}`)})
	gdb.Create(&Request{Type: RequestRackSpace, Status: StatusPending, ItemKind: KindRack, Item: json.RawMessage(`{"name":"r","height":42}`)})
	gdb.Create(&Request{Type: RequestRackPosition, Status: StatusPending, ItemKind: KindEquipment, Item: json.RawMessage(`{"name":"e","depth":"front"}`)})
	gdb.Create(&Request{Type: RequestRackPosition, Status: StatusPending, ItemKind: KindServer, Item: json.RawMessage(`{"name":"t","depth":"front"}`)})
	for run := range 2 {
		if err := MigrateDepths(gdb); err != nil {
			t.Fatal(err)
		}
		var srvs []Server
		var eq Equipment
		var reqs []Request
		gdb.Order("id").Find(&srvs)
		gdb.First(&eq)
		gdb.Order("id").Find(&reqs)
		if srvs[0].Depth != "half" || srvs[1].Depth != "full" || eq.Depth != "full" {
			t.Errorf("run %d: depths = %q %q %q", run, srvs[0].Depth, srvs[1].Depth, eq.Depth)
		}
		var item map[string]any
		if err := json.Unmarshal(reqs[0].Item, &item); err != nil || item["depth"] != "full" || item["u_position"] != 2.5 || item["name"] != "s" {
			t.Errorf("run %d: request item = %s, %v", run, reqs[0].Item, err)
		}
		if string(reqs[1].Item) != `{"name":"r","height":42}` {
			t.Errorf("run %d: rack request item = %s", run, reqs[1].Item)
		}
		if string(reqs[2].Item) != `{"depth":"half","name":"e"}` || string(reqs[3].Item) != `{"depth":"half","name":"t"}` {
			t.Errorf("run %d: later request items = %s, %s", run, reqs[2].Item, reqs[3].Item)
		}
	}

	gdb.Create(&Server{Base: named("d"), Parent: stock, Size: 1, Depth: "front"})
	gdb.Create(&Request{Type: RequestRackPosition, Status: StatusPending, ItemKind: KindServer, Item: json.RawMessage(`{"name":"u","depth":"front"}`)})
	gdb.Exec(`CREATE TRIGGER refuse BEFORE UPDATE OF item ON requests BEGIN SELECT RAISE(ABORT, 'refused'); END`)
	if err := MigrateDepths(gdb); err == nil {
		t.Error("a request item that could not be rewritten went unreported")
	}
	var d Server
	if gdb.Where("name = ?", "d").First(&d); d.Depth != "front" {
		t.Errorf("failed run left server d at %q, want it rolled back to front", d.Depth)
	}
}
