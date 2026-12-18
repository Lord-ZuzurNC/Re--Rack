package models

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"gorm.io/gorm"
)

func pw(v float64, unit string) *Power { return &Power{v, unit} }

func TestPowerCableValidate(t *testing.T) {
	tests := []struct {
		consumer, provider Kind
		err                string // substring; "" for valid
	}{
		{KindServer, KindPowerSupply, ""},
		{KindEquipment, KindPowerSupply, ""},
		{KindNonRackEquipment, KindPowerSupply, ""},
		{KindServer, KindPowerSocket, ""},
		{KindEquipment, KindPowerSocket, ""},
		{KindNonRackEquipment, KindPowerSocket, ""},
		{KindPowerSupply, KindPowerSocket, ""},
		{KindPowerSupply, KindPowerSupply, `a power-supply draws from ["power-socket"], not "power-supply"`},
		{KindServer, KindServer, `a server draws from ["power-supply" "power-socket"], not "server"`},
		{KindNonRackEquipment, KindTable, `a non-rack-equipment draws from ["power-supply" "power-socket"], not "table"`},
		{KindPowerSocket, KindPowerSupply, `consumer_kind must be one of ["server" "equipment" "non-rack-equipment" "power-supply"], got "power-socket"`},
		{KindRack, KindPowerSocket, "consumer_kind must be one of"},
		{"", "", "consumer_kind must be one of"},
	}
	for _, tt := range tests {
		t.Run(string(tt.consumer)+"->"+string(tt.provider), func(t *testing.T) {
			err := (&PowerCable{ConsumerKind: tt.consumer, ProviderKind: tt.provider}).Validate()
			if tt.err == "" && err != nil {
				t.Fatalf("Validate() = %v, want nil", err)
			}
			if tt.err != "" && (!errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), tt.err)) {
				t.Fatalf("Validate() = %v, want ErrInvalid containing %q", err, tt.err)
			}
		})
	}
}

func TestPowerFieldsValidate(t *testing.T) {
	srv := func(mode string, u *Power) *Server {
		return &Server{Base: named("s"), Parent: Parent{KindStockArea, 1}, Size: 1, Depth: "half", Powered: Powered{mode}, PowerUsage: u}
	}
	eq := func(mode string, u *Power) *Equipment {
		return &Equipment{Base: named("e"), Parent: Parent{KindStockArea, 1}, SizeU: 1, Depth: "half", Powered: Powered{mode}, PowerUsage: u}
	}
	nre := func(mode string, u *Power) *NonRackEquipment {
		return &NonRackEquipment{Base: named("n"), Parent: Parent{KindTable, 1}, Powered: Powered{mode}, PowerUsage: u}
	}
	psu := func(mode string, max *Power) *PowerSupply {
		return &PowerSupply{Base: named("p"), Parent: Parent{KindStockArea, 1}, OutletCount: 8, SocketType: SocketTypes[0], SizeU: 1, Powered: Powered{mode}, MaximumDraw: max}
	}
	tests := []struct {
		name string
		m    interface {
			Model
			powered() *Powered
		}
		err  string
		mode string // after Validate
	}{
		{"server default single", srv("", nil), "", PowerSingle},
		{"server redundant", srv(PowerRedundant, pw(400, "W")), "", PowerRedundant},
		{"server bad mode", srv("dual", nil), `power_mode must be one of ["single" "redundant"], got "dual"`, "dual"},
		{"server usage in each unit", srv(PowerSingle, pw(0.001, "V")), "", PowerSingle},
		{"server usage zero", srv(PowerSingle, pw(0, "W")), "power_usage.value must be positive, got 0", PowerSingle},
		{"server usage negative", srv(PowerSingle, pw(-1, "W")), "power_usage.value must be positive", PowerSingle},
		{"server usage bad unit", srv(PowerSingle, pw(1, "mW")), `power_usage.unit must be one of ["W" "kW" "VA" "kVA" "A" "V"], got "mW"`, PowerSingle},
		{"equipment default single", eq("", pw(2, "A")), "", PowerSingle},
		{"equipment bad mode", eq("both", nil), "power_mode must be one of", "both"},
		{"equipment usage bad unit", eq("", pw(1, "w")), "power_usage.unit", PowerSingle},
		{"non-rack-equipment default single", nre("", pw(60, "W")), "", PowerSingle},
		{"non-rack-equipment redundant", nre(PowerRedundant, nil), "", PowerRedundant},
		{"non-rack-equipment bad mode", nre("dual", nil), "power_mode must be one of", "dual"},
		{"non-rack-equipment usage zero", nre("", pw(0, "W")), "power_usage.value must be positive, got 0", PowerSingle},
		{"non-rack-equipment usage bad unit", nre("", pw(1, "mA")), "power_usage.unit", PowerSingle},
		{"psu default single", psu("", pw(1, "kVA")), "", PowerSingle},
		{"psu redundant", psu(PowerRedundant, nil), "", PowerRedundant},
		{"psu bad mode", psu("x", nil), "power_mode must be one of", "x"},
		{"psu max zero", psu("", pw(0, "kW")), "maximum_draw.value must be positive", PowerSingle},
		{"psu max bad unit", psu("", pw(3, "")), "maximum_draw.unit", PowerSingle},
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
			if got := tt.m.powered().PowerMode; got != tt.mode {
				t.Errorf("power_mode = %q, want %q", got, tt.mode)
			}
		})
	}
	for _, u := range PowerUnits {
		if err := srv("", pw(1, u)).Validate(); err != nil {
			t.Errorf("unit %s: %v", u, err)
		}
	}
}

func TestMaxCables(t *testing.T) {
	for mode, want := range map[string]int{PowerSingle: 1, PowerRedundant: 2, "": 1} {
		if got := (&Powered{mode}).maxCables(); got != want {
			t.Errorf("maxCables(%q) = %d, want %d", mode, got, want)
		}
	}
}

func TestLoad(t *testing.T) {
	c := func(id uint, u *Power) Consumer { return Consumer{Ref{KindServer, id, "s"}, u} }
	ref := func(id uint) Ref { return Ref{KindServer, id, "s"} }
	tests := []struct {
		name  string
		max   *Power
		loads []Consumer
		want  PowerLoad
	}{
		{"nothing cabled, no maximum", nil, nil, PowerLoad{LoadUncomputed: NoMaximumDraw, IncomparableLoads: []Ref{}}},
		{"no maximum still sums", nil, []Consumer{c(1, pw(400, "W"))},
			PowerLoad{LoadWatts: 400, LoadUncomputed: NoMaximumDraw, IncomparableLoads: []Ref{}}},
		{"400 W + 700 W over 1000 W", pw(1000, "W"), []Consumer{c(1, pw(400, "W")), c(2, pw(700, "W"))},
			PowerLoad{PowerAlert: true, LoadWatts: 1100, MaximumWatts: f(1000), IncomparableLoads: []Ref{}}},
		{"exactly at the maximum: no alert", pw(1, "kW"), []Consumer{c(1, pw(400, "W")), c(2, pw(0.6, "kW"))},
			PowerLoad{LoadWatts: 1000, MaximumWatts: f(1000), IncomparableLoads: []Ref{}}},
		{"one milliwatt over", pw(1, "kW"), []Consumer{c(1, pw(1000.001, "W"))},
			PowerLoad{PowerAlert: true, LoadWatts: 1000.001, MaximumWatts: f(1000), IncomparableLoads: []Ref{}}},
		{"W, kW, VA, kVA summed", pw(2.5, "kVA"), []Consumer{c(1, pw(100, "W")), c(2, pw(0.2, "kW")), c(3, pw(300, "VA")), c(4, pw(1.5, "kVA"))},
			PowerLoad{LoadWatts: 2100, MaximumWatts: f(2500), IncomparableLoads: []Ref{}}},
		{"A at 230 V", pw(1000, "W"), []Consumer{c(1, pw(2, "A")), c(2, pw(500, "W"))},
			PowerLoad{LoadWatts: 960, MaximumWatts: f(1000), IncomparableLoads: []Ref{}}},
		{"A pushes it over", pw(1000, "W"), []Consumer{c(1, pw(2, "A")), c(2, pw(541, "W"))},
			PowerLoad{PowerAlert: true, LoadWatts: 1001, MaximumWatts: f(1000), IncomparableLoads: []Ref{}}},
		{"maximum in A", pw(10, "A"), []Consumer{c(1, pw(2300, "W"))},
			PowerLoad{LoadWatts: 2300, MaximumWatts: f(2300), IncomparableLoads: []Ref{}}},
		{"V usage left out and listed", pw(1000, "W"), []Consumer{c(1, pw(230, "V")), c(2, pw(900, "W"))},
			PowerLoad{LoadWatts: 900, MaximumWatts: f(1000), IncomparableLoads: []Ref{ref(1)}}},
		{"V usage would not push it over", pw(100, "W"), []Consumer{c(1, pw(5000, "V"))},
			PowerLoad{MaximumWatts: f(100), IncomparableLoads: []Ref{ref(1)}}},
		{"missing usage contributes nothing", pw(500, "W"), []Consumer{c(1, nil), c(2, pw(500, "W")), c(3, nil)},
			PowerLoad{LoadWatts: 500, MaximumWatts: f(500), IncomparableLoads: []Ref{}}},
		{"maximum in V: no alert at all", pw(230, "V"), []Consumer{c(1, pw(9, "kW")), c(2, pw(1, "V"))},
			PowerLoad{LoadWatts: 9000, LoadUncomputed: MaximumDrawV, IncomparableLoads: []Ref{ref(2)}}},
		{"decimals compare exactly", pw(0.3, "W"), []Consumer{c(1, pw(0.1, "W")), c(2, pw(0.2, "W"))},
			PowerLoad{LoadWatts: 0.3, MaximumWatts: f(0.3), IncomparableLoads: []Ref{}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Load(tt.max, tt.loads); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Load() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// powerDB holds a stock-area, two power-sockets, three power-supplies and a
// server, an equipment and a power-supply in each power_mode, ids in that
// order per kind; then a table, pdu4 with outlet_count 2, two more servers
// ("direct", "spare"), a second equipment and a non-rack-equipment in each
// power_mode.
func powerDB(t *testing.T) *gorm.DB {
	t.Helper()
	tx := testDB(t)
	stock := Parent{KindStockArea, 1}
	for _, m := range []any{
		&Building{Base: named("b")}, &Floor{Base: named("f"), BuildingID: 1}, &Room{Base: named("r"), FloorID: 1},
		&StockArea{Base: named("sa"), Parent: Parent{KindRoom, 1}},
		&PowerSocket{Base: named("ws1"), InRoom: InRoom{1}, Type: SocketTypes[0]},
		&PowerSocket{Base: named("ws2"), InRoom: InRoom{1}, Type: SocketTypes[0]},
		&PowerSupply{Base: named("pdu1"), Parent: stock, OutletCount: 8, SocketType: SocketTypes[0], SizeU: 1, Powered: Powered{PowerSingle}, MaximumDraw: pw(1000, "W")},
		&PowerSupply{Base: named("pdu2"), Parent: stock, OutletCount: 8, SocketType: SocketTypes[0], SizeU: 1, Powered: Powered{PowerRedundant}},
		&PowerSupply{Base: named("pdu3"), Parent: stock, OutletCount: 8, SocketType: SocketTypes[0], SizeU: 1, Powered: Powered{PowerSingle}},
		&Server{Base: named("single"), Parent: stock, Size: 1, Depth: "half", Powered: Powered{PowerSingle}, PowerUsage: pw(400, "W")},
		&Server{Base: named("redundant"), Parent: stock, Size: 1, Depth: "half", Powered: Powered{PowerRedundant}, PowerUsage: pw(3, "A")},
		&Equipment{Base: named("eq"), Parent: stock, SizeU: 1, Depth: "half", Powered: Powered{PowerSingle}, PowerUsage: pw(12, "V")},
		&Table{Base: named("desk"), InRoom: InRoom{1}},
		&PowerSupply{Base: named("pdu4"), Parent: stock, OutletCount: 2, SocketType: SocketTypes[0], SizeU: 1, Powered: Powered{PowerSingle}},
		&Server{Base: named("direct"), Parent: stock, Size: 1, Depth: "half", Powered: Powered{PowerSingle}, PowerUsage: pw(5000, "W")},
		&Server{Base: named("spare"), Parent: stock, Size: 1, Depth: "half", Powered: Powered{PowerSingle}},
		&Equipment{Base: named("eq2"), Parent: stock, SizeU: 1, Depth: "half", Powered: Powered{PowerSingle}},
		&NonRackEquipment{Base: named("workstation"), Parent: Parent{KindTable, 1}, Powered: Powered{PowerSingle}, PowerUsage: pw(60, "W")},
		&NonRackEquipment{Base: named("nas"), Parent: Parent{KindTable, 1}, Powered: Powered{PowerRedundant}, PowerUsage: pw(0.5, "A")},
	} {
		if err := tx.Create(m).Error; err != nil {
			t.Fatal(err)
		}
	}
	return tx
}

func cable(ck Kind, cid uint, pk Kind, pid uint) *PowerCable {
	return &PowerCable{ConsumerKind: ck, ConsumerID: cid, ProviderKind: pk, ProviderID: pid}
}

// plug checks and stores c the way the API does, returning Check's error.
func plug(tx *gorm.DB, c *PowerCable) error {
	if err := c.Check(tx); err != nil {
		return err
	}
	return tx.Create(c).Error
}

func TestPowerCableCheck(t *testing.T) {
	tx := powerDB(t)
	tests := []struct {
		name string
		c    *PowerCable
		err  error  // nil for stored
		msg  string // substring
	}{
		{"single server, 1st cable", cable(KindServer, 1, KindPowerSupply, 1), nil, ""},
		{"single server, 2nd cable", cable(KindServer, 1, KindPowerSupply, 2), ErrConflict, "server 1 is single: it takes at most 1 power cable and already has 1"},
		{"redundant server, 1st cable", cable(KindServer, 2, KindPowerSupply, 1), nil, ""},
		{"redundant server, same power-supply again", cable(KindServer, 2, KindPowerSupply, 1), ErrConflict, "server 2 is already cabled to power-supply 1 (cable 2)"},
		{"redundant server, 2nd cable", cable(KindServer, 2, KindPowerSupply, 2), nil, ""},
		{"redundant server, 3rd cable", cable(KindServer, 2, KindPowerSupply, 3), ErrConflict, "server 2 is redundant: it takes at most 2 power cables and already has 2"},
		{"equipment", cable(KindEquipment, 1, KindPowerSupply, 3), nil, ""},
		{"power-supply to a socket", cable(KindPowerSupply, 1, KindPowerSocket, 1), nil, ""},
		{"second power-supply on that socket", cable(KindPowerSupply, 3, KindPowerSocket, 1), nil, ""},
		{"redundant power-supply on 2 sockets", cable(KindPowerSupply, 2, KindPowerSocket, 1), nil, ""},
		{"... and its second", cable(KindPowerSupply, 2, KindPowerSocket, 2), nil, ""},
		{"no such consumer", cable(KindServer, 99, KindPowerSupply, 1), ErrInvalid, "server 99 does not exist"},
		{"no such provider", cable(KindServer, 1, KindPowerSupply, 99), ErrInvalid, "power-supply 99 does not exist"},
		{"no such socket", cable(KindServer, 3, KindPowerSocket, 99), ErrInvalid, "power-socket 99 does not exist"},
		{"server straight into a socket", cable(KindServer, 3, KindPowerSocket, 2), nil, ""},
		{"single non-rack-equipment into a power-supply", cable(KindNonRackEquipment, 1, KindPowerSupply, 1), nil, ""},
		{"... then into a socket: single counts both kinds", cable(KindNonRackEquipment, 1, KindPowerSocket, 2), ErrConflict, "non-rack-equipment 1 is single: it takes at most 1 power cable and already has 1"},
		{"redundant non-rack-equipment straight into a socket", cable(KindNonRackEquipment, 2, KindPowerSocket, 2), nil, ""},
		{"... and into pdu4", cable(KindNonRackEquipment, 2, KindPowerSupply, 4), nil, ""},
		{"... a 3rd, on another power-supply", cable(KindNonRackEquipment, 2, KindPowerSupply, 3), ErrConflict, "non-rack-equipment 2 is redundant: it takes at most 2 power cables and already has 2"},
		{"pdu4, 2nd of 2 outlets", cable(KindServer, 4, KindPowerSupply, 4), nil, ""},
		{"pdu4, 3rd object cable", cable(KindEquipment, 2, KindPowerSupply, 4), ErrConflict, "power-supply 4 has 2 outlets, all taken"},
		{"pdu4's own upstream cable, outlets full", cable(KindPowerSupply, 4, KindPowerSocket, 1), nil, ""},
		{"a full power-supply's socket is no outlet", cable(KindEquipment, 2, KindPowerSocket, 1), nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := plug(tx, tt.c)
			if !errors.Is(err, tt.err) || tt.err == nil && err != nil || err != nil && !strings.Contains(err.Error(), tt.msg) {
				t.Fatalf("Check() = %v, want %v containing %q", err, tt.err, tt.msg)
			}
		})
	}
	// A stored cable re-checked as itself counts neither as a duplicate nor
	// towards its consumer's cap.
	var c PowerCable
	tx.First(&c, 1)
	if err := c.Check(tx); err != nil {
		t.Errorf("re-check of cable 1 = %v, want nil", err)
	}
	// Nor towards a full power-supply's outlets.
	tx.Where("consumer_kind = ? AND consumer_id = 4", KindServer).First(&c)
	if err := c.Check(tx); err != nil {
		t.Errorf("re-check of a cable into full pdu4 = %v, want nil", err)
	}
	broken := cable(KindServer, 1, KindPowerSupply, 1)
	if err := tx.Callback().Query().Before("gorm:query").Register("fail", func(db *gorm.DB) { db.AddError(errors.New("boom")) }); err != nil {
		t.Fatal(err)
	}
	if err := broken.Check(tx); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("Check() on a failing database = %v, want boom", err)
	}
}

func TestCheckCablesMode(t *testing.T) {
	tx := powerDB(t)
	for _, c := range []*PowerCable{cable(KindServer, 2, KindPowerSupply, 1), cable(KindServer, 2, KindPowerSupply, 2), cable(KindServer, 1, KindPowerSupply, 1)} {
		if err := plug(tx, c); err != nil {
			t.Fatal(err)
		}
	}
	var srv Server
	tx.First(&srv, 2)
	if err := srv.Check(tx); err != nil {
		t.Fatalf("redundant with 2 cables: %v", err)
	}
	srv.PowerMode = PowerSingle
	if err := srv.Check(tx); !errors.Is(err, ErrConflict) || !strings.Contains(err.Error(), `server 2 has 2 power cables, more than power_mode "single" allows`) {
		t.Errorf("turning single with 2 cables: %v, want conflict", err)
	}
	var one Server
	tx.First(&one, 1) // single with exactly 1 cable
	if err := one.Check(tx); err != nil {
		t.Errorf("single with 1 cable: %v", err)
	}
	var e Equipment
	tx.First(&e, 1)
	var p PowerSupply
	tx.First(&p, 1)
	if err := errors.Join(e.Check(tx), p.Check(tx)); err != nil {
		t.Errorf("uncabled equipment, power-supply: %v", err)
	}

	// A non-rack-equipment the same way.
	for _, c := range []*PowerCable{cable(KindNonRackEquipment, 2, KindPowerSupply, 4), cable(KindNonRackEquipment, 2, KindPowerSocket, 1)} {
		if err := plug(tx, c); err != nil {
			t.Fatal(err)
		}
	}
	var n NonRackEquipment
	tx.First(&n, 2)
	if err := n.Check(tx); err != nil {
		t.Fatalf("redundant non-rack-equipment with 2 cables: %v", err)
	}
	n.PowerMode = PowerSingle
	if err := n.Check(tx); !errors.Is(err, ErrConflict) || !strings.Contains(err.Error(), `non-rack-equipment 2 has 2 power cables, more than power_mode "single" allows`) {
		t.Errorf("turning single with 2 cables: %v, want conflict", err)
	}

	// pdu4 with 2 object cables and its own upstream one: outlet_count 2 holds
	// (the upstream cable is no outlet), 1 is refused.
	for _, c := range []*PowerCable{cable(KindServer, 4, KindPowerSupply, 4), cable(KindPowerSupply, 4, KindPowerSocket, 2)} {
		if err := plug(tx, c); err != nil {
			t.Fatal(err)
		}
	}
	var p4 PowerSupply
	tx.First(&p4, 4)
	if err := p4.Check(tx); err != nil {
		t.Fatalf("pdu4 at 2/2 outlets: %v", err)
	}
	p4.OutletCount = 1
	if err := p4.Check(tx); !errors.Is(err, ErrConflict) || !strings.Contains(err.Error(), "power-supply 4 has 2 object cables, more than outlet_count 1 allows: unplug one first") {
		t.Errorf("outlet_count below its cables: %v, want conflict", err)
	}
}

// TestSharedSocketAnyCable: every cable on a socket counts towards shared,
// from an object or a power-supply (SPEC §8).
func TestSharedSocketAnyCable(t *testing.T) {
	tx := powerDB(t)
	shared := func() (s [2]bool) {
		var l []PowerSocket
		tx.Order("id").Find(&l)
		if err := Annotate(tx, &l[0], &l[1]); err != nil {
			t.Fatal(err)
		}
		return [2]bool{l[0].SharedSocket, l[1].SharedSocket}
	}
	for _, step := range []struct {
		name string
		c    *PowerCable
		want [2]bool
	}{
		{"1 object cable on ws1", cable(KindServer, 3, KindPowerSocket, 1), [2]bool{false, false}},
		{"+ a power-supply on ws1", cable(KindPowerSupply, 1, KindPowerSocket, 1), [2]bool{true, false}},
		{"1 object cable on ws2", cable(KindNonRackEquipment, 1, KindPowerSocket, 2), [2]bool{true, false}},
		{"2 object cables on ws2, no power-supply", cable(KindNonRackEquipment, 2, KindPowerSocket, 2), [2]bool{true, true}},
	} {
		if err := plug(tx, step.c); err != nil {
			t.Fatal(err)
		}
		if got := shared(); got != step.want {
			t.Errorf("%s: shared = %v, want %v", step.name, got, step.want)
		}
	}
}

func TestAnnotatePower(t *testing.T) {
	tx := powerDB(t)
	sockets := func() []PowerSocket {
		var l []PowerSocket
		tx.Order("id").Find(&l)
		if err := Annotate(tx, &l[0], &l[1]); err != nil {
			t.Fatal(err)
		}
		return l
	}
	if s := sockets(); s[0].SharedSocket || s[1].SharedSocket {
		t.Errorf("no cables: shared = %v %v", s[0].SharedSocket, s[1].SharedSocket)
	}
	for _, c := range []*PowerCable{cable(KindPowerSupply, 1, KindPowerSocket, 1), cable(KindPowerSupply, 2, KindPowerSocket, 2)} {
		if err := plug(tx, c); err != nil {
			t.Fatal(err)
		}
	}
	if s := sockets(); s[0].SharedSocket || s[1].SharedSocket {
		t.Errorf("1 cable each: shared = %v %v", s[0].SharedSocket, s[1].SharedSocket)
	}
	if err := plug(tx, cable(KindPowerSupply, 3, KindPowerSocket, 1)); err != nil {
		t.Fatal(err)
	}
	if s := sockets(); !s[0].SharedSocket || s[1].SharedSocket {
		t.Errorf("2 cables on ws1: shared = %v %v, want true false", s[0].SharedSocket, s[1].SharedSocket)
	}

	// The non-rack-equipment counts in pdu3's load; server "direct", 5000 W
	// straight into ws1, in none.
	for _, c := range []*PowerCable{cable(KindServer, 1, KindPowerSupply, 1), cable(KindServer, 2, KindPowerSupply, 1), cable(KindEquipment, 1, KindPowerSupply, 1), cable(KindServer, 2, KindPowerSupply, 2),
		cable(KindNonRackEquipment, 1, KindPowerSupply, 3), cable(KindNonRackEquipment, 2, KindPowerSupply, 3), cable(KindServer, 3, KindPowerSocket, 1)} {
		if err := plug(tx, c); err != nil {
			t.Fatal(err)
		}
	}
	var psus []PowerSupply
	tx.Order("id").Find(&psus)
	psus = psus[:3]
	ms := []Model{&psus[0], &psus[1], &psus[2]}
	if err := Annotate(tx, ms...); err != nil {
		t.Fatal(err)
	}
	want := []PowerLoad{
		// 400 W + 3 A x 230 V = 1090 W > 1000 W; the 12 V equipment is left out.
		{PowerAlert: true, LoadWatts: 1090, MaximumWatts: f(1000), IncomparableLoads: []Ref{{KindEquipment, 1, "eq"}}},
		// The redundant server counts in full here too.
		{LoadWatts: 690, LoadUncomputed: NoMaximumDraw, IncomparableLoads: []Ref{}},
		// 60 W + 0.5 A x 230 V.
		{LoadWatts: 175, LoadUncomputed: NoMaximumDraw, IncomparableLoads: []Ref{}},
	}
	for i := range psus {
		if !reflect.DeepEqual(psus[i].PowerLoad, want[i]) {
			t.Errorf("pdu%d load = %+v, want %+v", i+1, psus[i].PowerLoad, want[i])
		}
	}
	if !reflect.DeepEqual(psus[1].Tags, []string{}) {
		t.Errorf("tags still loaded: %v", psus[1].Tags)
	}

	// A server is annotated with tags only; a cable dangling to a missing load
	// is an error, not a silent zero.
	var srv Server
	tx.First(&srv, 1)
	if err := Annotate(tx, &srv); err != nil {
		t.Fatal(err)
	}
	tx.Create(cable(KindServer, 99, KindPowerSupply, 3))
	if err := Annotate(tx, &psus[2]); err == nil {
		t.Error("dangling cable: want an error")
	}
	tx.Callback().Query().Before("gorm:query").Register("fail", func(db *gorm.DB) { db.AddError(errors.New("boom")) })
	if err := Annotate(tx, &psus[0]); err == nil {
		t.Error("failing database: want an error")
	}
}

func TestDeleteDropsCables(t *testing.T) {
	tx := powerDB(t)
	for _, c := range []*PowerCable{cable(KindServer, 1, KindPowerSupply, 1), cable(KindServer, 2, KindPowerSupply, 2), cable(KindPowerSupply, 1, KindPowerSocket, 1), cable(KindPowerSupply, 2, KindPowerSocket, 1)} {
		if err := plug(tx, c); err != nil {
			t.Fatal(err)
		}
	}
	left := func() (ids []uint) {
		tx.Model(&PowerCable{}).Order("id").Pluck("id", &ids)
		return ids
	}
	var p PowerSupply
	tx.First(&p, 1)
	if err := Delete(tx, &p); err != nil {
		t.Fatal(err)
	}
	if got := left(); !reflect.DeepEqual(got, []uint{2, 4}) {
		t.Errorf("after deleting pdu1 (consumer and provider): cables %v, want [2 4]", got)
	}
	var s PowerSocket
	tx.First(&s, 1)
	if err := Delete(tx, &s); err != nil {
		t.Fatal(err)
	}
	if got := left(); !reflect.DeepEqual(got, []uint{2}) {
		t.Errorf("after deleting ws1: cables %v, want [2]", got)
	}
}

func TestEmptyRackDropsCables(t *testing.T) {
	tx := powerDB(t)
	rs := &RackSpace{Base: named("rs"), InRoom: InRoom{1}}
	rack := &Rack{Base: named("r"), Parent: Parent{KindRackSpace, 1}, Height: 42, Shape: "4-posts"}
	tx.Create(rs)
	tx.Create(rack)
	tx.Model(&Server{}).Where("id = 1").Updates(map[string]any{"parent_type": KindRack, "parent_id": rack.ID, "u_position": 1, "rail": "front"})
	tx.Model(&PowerSupply{}).Where("id = 2").Updates(map[string]any{"parent_type": KindRack, "parent_id": rack.ID, "mount_mode": Mount0U})
	for _, c := range []*PowerCable{cable(KindServer, 1, KindPowerSupply, 1), cable(KindServer, 2, KindPowerSupply, 1), cable(KindPowerSupply, 2, KindPowerSocket, 1), cable(KindPowerSupply, 1, KindPowerSocket, 2)} {
		if err := plug(tx, c); err != nil {
			t.Fatal(err)
		}
	}
	if err := EmptyRack(tx, rack.ID, nil); err != nil {
		t.Fatal(err)
	}
	var ids []uint
	tx.Model(&PowerCable{}).Order("id").Pluck("id", &ids)
	if !reflect.DeepEqual(ids, []uint{2, 4}) {
		t.Errorf("cables left %v, want [2 4]: those of server 1 and pdu2 dropped", ids)
	}
}

func TestAnnotateBeyondSQLiteParameterLimit(t *testing.T) {
	tx := testDB(t)
	const total = 33001
	for _, stmt := range []string{
		`INSERT INTO servers (id, name, parent_type, parent_id, size, depth, power_usage)
			SELECT i, 'server', 'rack', 1, 1, 'full', '{"value":1,"unit":"W"}' FROM ids`,
		`INSERT INTO power_cables (consumer_kind, consumer_id, provider_kind, provider_id)
			SELECT 'server', i, 'power-supply', 1 FROM ids`,
		`INSERT INTO tags (kind, item_id, tag)
			SELECT 'server', i, 'scale' FROM ids`,
	} {
		if err := tx.Exec(`WITH RECURSIVE ids (i) AS (SELECT 1 UNION ALL SELECT i+1 FROM ids WHERE i < ?) `+stmt, total).Error; err != nil {
			t.Fatal(err)
		}
	}
	var servers []Server
	if err := tx.Order("id").Find(&servers).Error; err != nil {
		t.Fatal(err)
	}
	if len(servers) != total {
		t.Fatalf("seeded %d servers, want %d", len(servers), total)
	}
	ms := make([]Model, total)
	for i := range servers {
		ms[i] = &servers[i]
	}
	if err := Annotate(tx, ms...); err != nil {
		t.Fatal(err)
	}
	for _, s := range servers {
		if len(s.Tags) != 1 || s.Tags[0] != "scale" {
			t.Fatalf("server %d tags = %v", s.ID, s.Tags)
		}
	}
	supplies := make([]PowerSupply, total)
	for i := range supplies {
		supplies[i].ID = uint(i + 1)
		ms[i] = &supplies[i]
	}
	queries := 0
	if err := tx.Callback().Query().Before("gorm:query").Register("count-load-queries", func(*gorm.DB) { queries++ }); err != nil {
		t.Fatal(err)
	}
	if err := Annotate(tx, ms...); err != nil {
		t.Fatal(err)
	}
	if supplies[0].LoadWatts != total || supplies[total-1].LoadWatts != 0 {
		t.Fatalf("loads = %g W and %g W, want %d W and 0 W", supplies[0].LoadWatts, supplies[total-1].LoadWatts, total)
	}
	if queries > 15 {
		t.Errorf("used %d queries for batched tags, cables and consumers", queries)
	}
}
