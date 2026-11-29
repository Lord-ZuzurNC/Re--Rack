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
		{KindPowerSupply, KindPowerSocket, ""},
		{KindServer, KindPowerSocket, `a server draws from a power-supply, not a "power-socket"`},
		{KindEquipment, KindPowerSocket, `a equipment draws from a power-supply, not a "power-socket"`},
		{KindPowerSupply, KindPowerSupply, `a power-supply draws from a power-socket, not a "power-supply"`},
		{KindServer, KindServer, "draws from a power-supply"},
		{KindPowerSocket, KindPowerSupply, `consumer_kind must be one of ["server" "equipment" "power-supply"], got "power-socket"`},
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
		return &Server{Base: named("s"), Parent: Parent{KindStockArea, 1}, Size: 1, Depth: "front", Powered: Powered{mode}, PowerUsage: u}
	}
	eq := func(mode string, u *Power) *Equipment {
		return &Equipment{Base: named("e"), Parent: Parent{KindStockArea, 1}, SizeU: 1, Depth: "front", Powered: Powered{mode}, PowerUsage: u}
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

// powerDB holds a stock-area, two power-sockets, two power-supplies and a
// server, an equipment and a power-supply in each power_mode, ids in that
// order per kind.
func powerDB(t *testing.T) *gorm.DB {
	t.Helper()
	tx := testDB(t)
	stock := Parent{KindStockArea, 1}
	for _, m := range []any{
		&Building{Base: named("b")}, &Floor{Base: named("f"), BuildingID: 1}, &Room{Base: named("r"), FloorID: 1},
		&StockArea{Base: named("sa"), InRoom: InRoom{1}},
		&PowerSocket{Base: named("ws1"), InRoom: InRoom{1}, Type: SocketTypes[0]},
		&PowerSocket{Base: named("ws2"), InRoom: InRoom{1}, Type: SocketTypes[0]},
		&PowerSupply{Base: named("pdu1"), Parent: stock, OutletCount: 8, SocketType: SocketTypes[0], SizeU: 1, Powered: Powered{PowerSingle}, MaximumDraw: pw(1000, "W")},
		&PowerSupply{Base: named("pdu2"), Parent: stock, OutletCount: 8, SocketType: SocketTypes[0], SizeU: 1, Powered: Powered{PowerRedundant}},
		&PowerSupply{Base: named("pdu3"), Parent: stock, OutletCount: 8, SocketType: SocketTypes[0], SizeU: 1, Powered: Powered{PowerSingle}},
		&Server{Base: named("single"), Parent: stock, Size: 1, Depth: "front", Powered: Powered{PowerSingle}, PowerUsage: pw(400, "W")},
		&Server{Base: named("redundant"), Parent: stock, Size: 1, Depth: "front", Powered: Powered{PowerRedundant}, PowerUsage: pw(3, "A")},
		&Equipment{Base: named("eq"), Parent: stock, SizeU: 1, Depth: "front", Powered: Powered{PowerSingle}, PowerUsage: pw(12, "V")},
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
		{"single server, 2nd cable", cable(KindServer, 1, KindPowerSupply, 2), ErrConflict, "server 1 is single: it takes at most 1 power cable(s) and already has 1"},
		{"redundant server, 1st cable", cable(KindServer, 2, KindPowerSupply, 1), nil, ""},
		{"redundant server, same power-supply again", cable(KindServer, 2, KindPowerSupply, 1), ErrConflict, "server 2 is already cabled to power-supply 1 (cable 2)"},
		{"redundant server, 2nd cable", cable(KindServer, 2, KindPowerSupply, 2), nil, ""},
		{"redundant server, 3rd cable", cable(KindServer, 2, KindPowerSupply, 3), ErrConflict, "server 2 is redundant: it takes at most 2 power cable(s) and already has 2"},
		{"equipment", cable(KindEquipment, 1, KindPowerSupply, 3), nil, ""},
		{"power-supply to a socket", cable(KindPowerSupply, 1, KindPowerSocket, 1), nil, ""},
		{"second power-supply on that socket", cable(KindPowerSupply, 3, KindPowerSocket, 1), nil, ""},
		{"redundant power-supply on 2 sockets", cable(KindPowerSupply, 2, KindPowerSocket, 1), nil, ""},
		{"... and its second", cable(KindPowerSupply, 2, KindPowerSocket, 2), nil, ""},
		{"no such consumer", cable(KindServer, 99, KindPowerSupply, 1), ErrInvalid, "server 99 does not exist"},
		{"no such provider", cable(KindServer, 1, KindPowerSupply, 99), ErrInvalid, "power-supply 99 does not exist"},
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

	for _, c := range []*PowerCable{cable(KindServer, 1, KindPowerSupply, 1), cable(KindServer, 2, KindPowerSupply, 1), cable(KindEquipment, 1, KindPowerSupply, 1), cable(KindServer, 2, KindPowerSupply, 2)} {
		if err := plug(tx, c); err != nil {
			t.Fatal(err)
		}
	}
	var psus []PowerSupply
	tx.Order("id").Find(&psus)
	ms := []Model{&psus[0], &psus[1], &psus[2]}
	if err := Annotate(tx, ms...); err != nil {
		t.Fatal(err)
	}
	want := []PowerLoad{
		// 400 W + 3 A x 230 V = 1090 W > 1000 W; the 12 V equipment is left out.
		{PowerAlert: true, LoadWatts: 1090, MaximumWatts: f(1000), IncomparableLoads: []Ref{{KindEquipment, 1, "eq"}}},
		// The redundant server counts in full here too.
		{LoadWatts: 690, LoadUncomputed: NoMaximumDraw, IncomparableLoads: []Ref{}},
		{LoadUncomputed: NoMaximumDraw, IncomparableLoads: []Ref{}},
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
