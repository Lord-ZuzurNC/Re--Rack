package models

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	gdb, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := gdb.DB()
	sqlDB.SetMaxOpenConns(1) // every connection to :memory: is a separate database
	if err := gdb.AutoMigrate(Tables()...); err != nil {
		t.Fatal(err)
	}
	return gdb
}

func named(name string) Base { return Base{Name: name} }

func pt(x, y float64) Point    { return Point{x, y} }
func f(v float64) *float64     { return &v }
func at(x, y float64) Position { return Position{f(x), f(y)} }
func building(walls ...Point) *Building {
	return &Building{Base: named("b"), Walls: append([]Point{}, walls...)}
}
func quad(n int) Shape { return Shape{Corners: make([]Point, n)} }

func TestValidate(t *testing.T) {
	sock := func(typ string) *PowerSocket { return &PowerSocket{Base: named("s"), Type: typ} }
	rack := func(h int, shape string) *Rack { return &Rack{Base: named("r"), Height: h, Shape: shape} }
	server := func(size int, depth string) *Server { return &Server{Base: named("s"), Size: size, Depth: depth} }
	psu := func(n int, typ string) *PowerSupply {
		return &PowerSupply{Base: named("p"), OutletCount: n, SocketType: typ, SizeU: 1}
	}
	tests := []struct {
		name  string
		m     Model
		valid bool
	}{
		{"building", &Building{Base: named("HQ")}, true},
		{"building blank name", &Building{Base: named(" \t")}, false},
		{"building empty name", &Building{}, false},
		{"building walls", building(pt(0, 0), pt(100, 0), pt(-300, 700), pt(0, 0)), true},
		{"building walls blank name", &Building{Walls: []Point{pt(0, 0), pt(100, 0)}}, false},
		{"building walls empty", building(), false},
		{"building walls 1 point", building(pt(0, 0)), false},
		{"building walls typed x", building(pt(0, 0), pt(150, 0)), true},
		{"building walls typed y", building(pt(0, 0), pt(100, 0.5)), true},
		{"building walls repeated point", building(pt(0, 0), pt(100, 0), pt(100, 0)), false},
		{"building walls same x only", building(pt(0, 0), pt(0, 100)), true},
		{"building walls same y only", building(pt(0, 100), pt(100, 100)), true},
		{"room no corners", &Room{Base: named("r")}, true},
		{"room 4 corners", &Room{Base: named("r"), Shape: quad(4)}, true},
		{"room 3 corners", &Room{Base: named("r"), Shape: quad(3)}, false},
		{"room 5 corners", &Room{Base: named("r"), Shape: quad(5)}, true},
		{"room 7 corners", &Room{Base: named("r"), Shape: quad(7)}, true},
		{"room empty corners", &Room{Base: named("r"), Shape: quad(0)}, false},
		{"room blank name", &Room{Shape: quad(4)}, false},
		{"table 4 corners", &Table{Base: named("t"), Shape: quad(4)}, true},
		{"table 3 corners", &Table{Base: named("t"), Shape: quad(3)}, false},
		{"table 6 corners", &Table{Base: named("t"), Shape: quad(6)}, true},
		{"table blank name", &Table{Shape: quad(4)}, false},
		{"stock-area 4 corners", &StockArea{Base: named("s"), Shape: quad(4)}, true},
		{"stock-area 3 corners", &StockArea{Base: named("s"), Shape: quad(3)}, false},
		{"stock-area 5 corners", &StockArea{Base: named("s"), Shape: quad(5)}, true},
		{"stock-area blank name", &StockArea{Shape: quad(4)}, false},
		{"rack-space unplaced", &RackSpace{Base: named("rs")}, true},
		{"rack-space placed", &RackSpace{Base: named("rs"), Position: at(1, 2), Orientation: 359.9}, true},
		{"rack-space x only", &RackSpace{Base: named("rs"), Position: Position{X: f(1)}}, false},
		{"rack-space y only", &RackSpace{Base: named("rs"), Position: Position{Y: f(1)}}, false},
		{"rack-space orientation 360", &RackSpace{Base: named("rs"), Orientation: 360}, false},
		{"rack-space orientation negative", &RackSpace{Base: named("rs"), Orientation: -0.1}, false},
		{"rack-space blank name", &RackSpace{}, false},
		{"socket placed", &PowerSocket{Base: named("s"), Type: "IEC 60320 C13", Position: at(0, 0)}, true},
		{"socket x only", &PowerSocket{Base: named("s"), Type: "IEC 60320 C13", Position: Position{X: f(0)}}, false},
		{"floor blank name", &Floor{Base: named("")}, false},
		{"socket C13", sock("IEC 60320 C13"), true},
		{"socket C19", sock("IEC 60320 C19"), true},
		{"socket E+F", sock("CEE 7/5 Type E+F"), true},
		{"socket 3+E", sock("IEC 60309 32/30 3+E"), true},
		{"socket 4+E", sock("IEC 60309 32/30 4+E"), true},
		{"socket unknown type", sock("NEMA 5-15"), false},
		{"socket empty type", sock(""), false},
		{"socket blank name", &PowerSocket{Type: "IEC 60320 C13"}, false},

		{"rack 6U 2-posts", rack(6, "2-posts"), true},
		{"rack 48U 4-posts", rack(48, "4-posts"), true},
		{"rack 5U", rack(5, "2-posts"), false},
		{"rack 49U", rack(49, "2-posts"), false},
		{"rack 0U", rack(0, "2-posts"), false},
		{"rack bad shape", rack(42, "3-posts"), false},
		{"rack blank name", &Rack{Height: 42, Shape: "2-posts"}, false},

		{"server 1U half", server(1, "half"), true},
		{"server 5U full", server(5, "full"), true},
		{"server 0U", server(0, "half"), false},
		{"server 6U", server(6, "half"), false},
		{"server bad depth", server(2, "rear"), false},
		{"server blank name", &Server{Size: 1, Depth: "half"}, false},

		{"equipment front", &Equipment{Base: named("sw"), SizeU: 1, Depth: "half"}, true},
		{"equipment full", &Equipment{Base: named("sw"), SizeU: 1, Depth: "full"}, true},
		{"equipment 60U", &Equipment{Base: named("sw"), SizeU: 60, Depth: "half"}, true},
		{"equipment 0U", &Equipment{Base: named("sw"), Depth: "half"}, false},
		{"equipment no depth", &Equipment{Base: named("sw"), SizeU: 1}, false},
		{"equipment blank name", &Equipment{SizeU: 1, Depth: "half"}, false},

		{"non-rack-equipment", &NonRackEquipment{Base: named("monitor")}, true},
		{"non-rack-equipment blank name", &NonRackEquipment{}, false},

		{"power-supply 1 outlet", psu(1, "IEC 60320 C13"), true},
		{"power-supply 24 outlets", psu(24, "IEC 60309 32/30 4+E"), true},
		{"power-supply 0 outlets", psu(0, "IEC 60320 C13"), false},
		{"power-supply negative outlets", psu(-1, "IEC 60320 C13"), false},
		{"power-supply bad socket", psu(8, "C13"), false},
		{"power-supply blank name", &PowerSupply{OutletCount: 1, SocketType: "IEC 60320 C13", SizeU: 1}, false},
		{"power-supply 0U size", &PowerSupply{Base: named("p"), OutletCount: 1, SocketType: "IEC 60320 C13"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.m.Validate()
			if tt.valid && err != nil {
				t.Errorf("Validate() = %v, want nil", err)
			}
			if !tt.valid && !errors.Is(err, ErrInvalid) {
				t.Errorf("Validate() = %v, want ErrInvalid", err)
			}
		})
	}
}

func TestCheckParent(t *testing.T) {
	errDB := errors.New("db down")
	tests := []struct {
		name   string
		child  Kind
		parent Kind
		exists bool
		dbErr  error
		want   error // nil, ErrInvalid or errDB
		asked  bool  // whether exists must be consulted
	}{
		{"floor in building", KindFloor, KindBuilding, true, nil, nil, true},
		{"floor in missing building", KindFloor, KindBuilding, false, nil, ErrInvalid, true},
		{"floor in room", KindFloor, KindRoom, true, nil, ErrInvalid, false},
		{"room in floor", KindRoom, KindFloor, true, nil, nil, true},
		{"room in building", KindRoom, KindBuilding, true, nil, ErrInvalid, false},
		{"rack-space in room", KindRackSpace, KindRoom, true, nil, nil, true},
		{"table in floor", KindTable, KindFloor, true, nil, ErrInvalid, false},
		{"unknown parent kind", KindStockArea, "garage", true, nil, ErrInvalid, false},
		{"top-level kind has no parent", KindBuilding, KindBuilding, true, nil, ErrInvalid, false},
		{"lookup error propagates", KindFloor, KindBuilding, false, errDB, errDB, true},

		{"rack in rack-space", KindRack, KindRackSpace, true, nil, nil, true},
		{"rack in stock-area", KindRack, KindStockArea, true, nil, nil, true},
		{"rack in room", KindRack, KindRoom, true, nil, ErrInvalid, false},
		{"rack in missing rack-space", KindRack, KindRackSpace, false, nil, ErrInvalid, true},
		{"server in rack", KindServer, KindRack, true, nil, nil, true},
		{"server in stock-area", KindServer, KindStockArea, true, nil, nil, true},
		{"server in building", KindServer, KindBuilding, true, nil, ErrInvalid, false},
		{"server in room", KindServer, KindRoom, true, nil, ErrInvalid, false},
		{"server in rack-space", KindServer, KindRackSpace, true, nil, ErrInvalid, false},
		{"server in table", KindServer, KindTable, true, nil, ErrInvalid, false},
		{"server in missing rack", KindServer, KindRack, false, nil, ErrInvalid, true},
		{"equipment in rack", KindEquipment, KindRack, true, nil, nil, true},
		{"equipment in stock-area", KindEquipment, KindStockArea, true, nil, nil, true},
		{"equipment in power-socket", KindEquipment, KindPowerSocket, true, nil, ErrInvalid, false},
		{"non-rack-equipment on table", KindNonRackEquipment, KindTable, true, nil, nil, true},
		{"non-rack-equipment in stock-area", KindNonRackEquipment, KindStockArea, true, nil, nil, true},
		{"non-rack-equipment in rack", KindNonRackEquipment, KindRack, true, nil, ErrInvalid, false},
		{"power-supply in rack", KindPowerSupply, KindRack, true, nil, nil, true},
		{"power-supply on power-socket", KindPowerSupply, KindPowerSocket, true, nil, nil, true},
		{"power-supply in stock-area", KindPowerSupply, KindStockArea, true, nil, nil, true},
		{"power-supply on table", KindPowerSupply, KindTable, true, nil, ErrInvalid, false},
		{"empty parent type", KindServer, "", true, nil, ErrInvalid, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			asked := false
			err := CheckParent(tt.child, tt.parent, 7, func(k Kind, id uint) (bool, error) {
				asked = true
				if k != tt.parent || id != 7 {
					t.Errorf("exists(%q, %d), want (%q, 7)", k, id, tt.parent)
				}
				return tt.exists, tt.dbErr
			})
			if !errors.Is(err, tt.want) || (tt.want == nil && err != nil) {
				t.Errorf("CheckParent() = %v, want %v", err, tt.want)
			}
			if asked != tt.asked {
				t.Errorf("exists consulted = %v, want %v", asked, tt.asked)
			}
		})
	}
}

func TestValidateParentAndFirstChild(t *testing.T) {
	gdb := testDB(t)
	b := &Building{Base: named("HQ")}
	gdb.Create(b)
	f := &Floor{Base: named("F1"), BuildingID: b.ID}

	if err := ValidateParent(gdb, b); err != nil {
		t.Errorf("building (no parent): %v", err)
	}
	if err := ValidateParent(gdb, f); err != nil {
		t.Errorf("floor in existing building: %v", err)
	}
	if err := ValidateParent(gdb, &Floor{Base: named("F"), BuildingID: b.ID + 1}); !errors.Is(err, ErrInvalid) {
		t.Errorf("floor in missing building: %v, want ErrInvalid", err)
	}

	if k, err := FirstChild(gdb, KindBuilding, b.ID); k != "" || err != nil {
		t.Errorf("empty building: FirstChild = %q, %v", k, err)
	}
	gdb.Create(f)
	if k, err := FirstChild(gdb, KindBuilding, b.ID); k != KindFloor || err != nil {
		t.Errorf("building with floor: FirstChild = %q, %v", k, err)
	}
	if k, _ := FirstChild(gdb, KindBuilding, b.ID+1); k != "" {
		t.Errorf("other building: FirstChild = %q, want empty", k)
	}

	r := &Room{Base: named("R"), FloorID: f.ID}
	gdb.Create(r)
	gdb.Create(&PowerSocket{Base: named("S"), InRoom: InRoom{r.ID}, Type: SocketTypes[0]})
	if k, _ := FirstChild(gdb, KindRoom, r.ID); k != KindPowerSocket {
		t.Errorf("room with socket: FirstChild = %q, want power-socket", k)
	}
	if k, _ := FirstChild(gdb, KindPowerSocket, 1); k != "" {
		t.Errorf("leaf kind: FirstChild = %q, want empty", k)
	}

	sqlDB, _ := gdb.DB()
	sqlDB.Close()
	if _, err := FirstChild(gdb, KindBuilding, b.ID); err == nil {
		t.Error("FirstChild on closed db: want error")
	}
	if err := ValidateParent(gdb, f); err == nil || errors.Is(err, ErrInvalid) {
		t.Errorf("ValidateParent on closed db = %v, want a db error", err)
	}
}

func TestWithParent(t *testing.T) {
	gdb := testDB(t)
	room := &Room{Base: named("R")}
	other := &Room{Base: named("O")}
	gdb.Create(room)
	gdb.Create(other)
	gdb.Create(&Table{Base: named("T"), InRoom: InRoom{room.ID}})
	gdb.Create(&StockArea{Base: named("in-room"), Parent: Parent{KindRoom, room.ID}})
	// Same id under another parent kind must not match.
	gdb.Create(&StockArea{Base: named("on-floor"), Parent: Parent{KindFloor, room.ID}})

	names := func(child Model, k Kind, id uint) ([]string, bool) {
		q, ok := WithParent(gdb, child, k, id)
		var got []string
		if err := q.Order("id").Pluck("name", &got).Error; err != nil {
			t.Fatalf("WithParent(%s, %s, %d): %v", child.Kind(), k, id, err)
		}
		return got, ok
	}
	if got, ok := names(&Table{}, KindRoom, room.ID); !ok || !slices.Equal(got, []string{"T"}) {
		t.Errorf("tables in room = %v, %v", got, ok)
	}
	if got, _ := names(&Table{}, KindRoom, other.ID); len(got) != 0 {
		t.Errorf("tables in other room = %v, want none", got)
	}
	if got, ok := names(&StockArea{}, KindRoom, room.ID); !ok || !slices.Equal(got, []string{"in-room"}) {
		t.Errorf("stock-areas in room = %v, %v", got, ok)
	}
	if got, ok := names(&StockArea{}, KindFloor, room.ID); !ok || !slices.Equal(got, []string{"on-floor"}) {
		t.Errorf("stock-areas on floor = %v, %v", got, ok)
	}
	for _, k := range []Kind{KindFloor, Kind("room_id = 0 OR 1=1 --"), ""} {
		if q, ok := WithParent(gdb, &Table{}, k, room.ID); ok || q != gdb {
			t.Errorf("table in %q: ok = %v, want refused and query untouched", k, ok)
		}
	}
}

func TestParentColumn(t *testing.T) {
	for child, allowed := range parents {
		if len(allowed) == 1 && parentColumn(allowed[0]) != strings.ReplaceAll(string(allowed[0]), "-", "_")+"_id" {
			t.Errorf("%s: parentColumn(%s) = %q", child, allowed[0], parentColumn(allowed[0]))
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("parentColumn(rack): want panic")
		}
	}()
	parentColumn(KindRack)
}

func TestPolymorphicParents(t *testing.T) {
	gdb := testDB(t)
	room := &Room{Base: named("R")}
	gdb.Create(room)
	rs1, rs2 := &RackSpace{Base: named("A1"), InRoom: InRoom{room.ID}}, &RackSpace{Base: named("A2"), InRoom: InRoom{room.ID}}
	stock := &StockArea{Base: named("dock"), Parent: Parent{KindRoom, room.ID}}
	gdb.Create(rs1)
	gdb.Create(rs2)
	gdb.Create(stock)

	r1 := &Rack{Base: named("R1"), Parent: Parent{KindRackSpace, rs1.ID}, Height: 42, Shape: "4-posts"}
	if err := ValidateParent(gdb, r1); err != nil {
		t.Fatalf("rack into empty rack-space: %v", err)
	}
	gdb.Create(r1)
	if err := ValidateParent(gdb, r1); err != nil {
		t.Errorf("re-validating the rack already in the rack-space: %v", err)
	}
	r2 := &Rack{Base: named("R2"), Parent: Parent{KindRackSpace, rs1.ID}, Height: 42, Shape: "4-posts"}
	if err := ValidateParent(gdb, r2); !errors.Is(err, ErrConflict) {
		t.Errorf("second rack into occupied rack-space = %v, want ErrConflict", err)
	}
	r2.ParentID = rs2.ID
	if err := ValidateParent(gdb, r2); err != nil {
		t.Errorf("rack into the other rack-space: %v", err)
	}
	r2.Parent = Parent{KindStockArea, stock.ID}
	if err := ValidateParent(gdb, r2); err != nil {
		t.Errorf("rack into stock-area: %v", err)
	}
	gdb.Create(r2)
	if err := ValidateParent(gdb, &Rack{Base: named("R3"), Parent: Parent{KindStockArea, stock.ID}}); err != nil {
		t.Errorf("stock-area holds several racks: %v", err)
	}
	if k, _ := FirstChild(gdb, KindRackSpace, rs1.ID); k != KindRack {
		t.Errorf("occupied rack-space: FirstChild = %q, want rack", k)
	}
	if k, _ := FirstChild(gdb, KindRackSpace, rs2.ID); k != "" {
		t.Errorf("empty rack-space: FirstChild = %q", k)
	}
	if k, _ := FirstChild(gdb, KindStockArea, stock.ID); k != KindRack {
		t.Errorf("stock-area: FirstChild = %q, want rack", k)
	}
	// A rack's id must not be confused with a stock-area of the same id.
	gdb.Create(&Server{Base: named("S"), Parent: Parent{KindRack, r1.ID}, Size: 1, Depth: "half"})
	if k, _ := FirstChild(gdb, KindRack, r1.ID); k != KindServer {
		t.Errorf("rack with server: FirstChild = %q", k)
	}
	if k, _ := FirstChild(gdb, KindRack, r2.ID); k != "" {
		t.Errorf("empty rack: FirstChild = %q", k)
	}

	sqlDB, _ := gdb.DB()
	sqlDB.Close()
	r1.Parent = Parent{KindStockArea, stock.ID}
	if err := ValidateParent(gdb, r1); err == nil || errors.Is(err, ErrInvalid) {
		t.Errorf("closed db = %v, want a db error", err)
	}
}

func TestOccupancyQueryError(t *testing.T) {
	gdb := testDB(t)
	rs := &RackSpace{Base: named("A1")}
	gdb.Create(rs)
	gdb.Migrator().DropTable(&Rack{})
	err := ValidateParent(gdb, &Rack{Parent: Parent{KindRackSpace, rs.ID}})
	if err == nil || errors.Is(err, ErrInvalid) || errors.Is(err, ErrConflict) {
		t.Errorf("occupancy query on missing table = %v, want a db error", err)
	}
}

func TestProtoPanicsOnUnknownKind(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("want panic")
		}
	}()
	proto("garage")
}

func TestBootstrapAdmin(t *testing.T) {
	gdb := testDB(t)
	if created, err := BootstrapAdmin(gdb, ""); created || err != nil {
		t.Errorf("empty email = %v, %v", created, err)
	}
	if created, err := BootstrapAdmin(gdb, "not an email"); created || !errors.Is(err, ErrInvalid) {
		t.Errorf("bad email = %v, %v", created, err)
	}
	if created, err := BootstrapAdmin(gdb, " Root@Example.com "); !created || err != nil {
		t.Fatalf("first boot = %v, %v", created, err)
	}
	if created, err := BootstrapAdmin(gdb, "other@example.com"); created || err != nil {
		t.Errorf("second boot = %v, %v", created, err)
	}
	var all []Account
	gdb.Find(&all)
	if len(all) != 1 || all[0].Email != "root@example.com" || all[0].GlobalRole != RoleAdmin {
		t.Errorf("accounts = %+v", all)
	}
	sqlDB, _ := gdb.DB()
	sqlDB.Close()
	if created, err := BootstrapAdmin(gdb, "root@example.com"); created || err == nil {
		t.Errorf("closed db = %v, %v", created, err)
	}
}

func TestAccountValidate(t *testing.T) {
	for _, tt := range []struct {
		a     Account
		valid bool
	}{
		{Account{Email: "a@b.c", GlobalRole: RoleViewer}, true},
		{Account{Email: "a@b.c", GlobalRole: RoleTech}, true},
		{Account{Email: "a@b.c", GlobalRole: RoleAdmin}, true},
		{Account{Email: "a@b.c", GlobalRole: "Admin"}, false},
		{Account{Email: "a@b.c"}, false},
		{Account{Email: "ab.c", GlobalRole: RoleTech}, false},
		{Account{Email: " a@b.c", GlobalRole: RoleTech}, false},
		{Account{GlobalRole: RoleTech}, false},
		{Account{Email: "a@b.c", GlobalRole: RoleTech, DisplayName: strings.Repeat("x", 100)}, true},
		{Account{Email: "a@b.c", GlobalRole: RoleTech, DisplayName: strings.Repeat("x", 101)}, false},
	} {
		if err := tt.a.Validate(); (err == nil) != tt.valid || (err != nil && !errors.Is(err, ErrInvalid)) {
			t.Errorf("Validate(%+v) = %v, want valid %v", tt.a, err, tt.valid)
		}
	}
	for _, role := range ProjectRoles {
		if err := (&ProjectMembership{Role: role}).Validate(); err != nil {
			t.Errorf("role %s: %v", role, err)
		}
	}
	if err := (&ProjectMembership{Role: RoleAdmin}).Validate(); err == nil {
		t.Error("a global role was accepted as a project role")
	}
}

func TestMembershipChecks(t *testing.T) {
	gdb := testDB(t)
	tech := &Account{Email: "t@example.com", GlobalRole: RoleTech}
	viewer := &Account{Email: "v@example.com", GlobalRole: RoleViewer}
	p := &Project{ProjectCode: "P", ProjectName: "Net"}
	for _, v := range []any{tech, viewer, p} {
		if err := gdb.Create(v).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, tt := range []struct {
		name string
		m    ProjectMembership
		want error
	}{
		{"tech", ProjectMembership{AccountID: tech.ID, ProjectID: p.ID}, nil},
		{"viewer", ProjectMembership{AccountID: viewer.ID, ProjectID: p.ID}, ErrInvalid},
		{"missing account", ProjectMembership{AccountID: 99, ProjectID: p.ID}, ErrInvalid},
		{"missing project", ProjectMembership{AccountID: tech.ID, ProjectID: 99}, ErrInvalid},
	} {
		if err := tt.m.Check(gdb); !errors.Is(err, tt.want) || (tt.want == nil) != (err == nil) {
			t.Errorf("%s: Check = %v, want %v", tt.name, err, tt.want)
		}
	}

	m := &ProjectMembership{AccountID: tech.ID, ProjectID: p.ID, Role: RoleEngineer}
	if err := gdb.Create(m).Error; err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name string
		a    Account
		want error
	}{
		{"member made viewer", Account{ID: tech.ID, GlobalRole: RoleViewer}, ErrConflict},
		{"member stays tech", Account{ID: tech.ID, GlobalRole: RoleTech}, nil},
		{"non-member made viewer", Account{ID: viewer.ID, GlobalRole: RoleViewer}, nil},
		{"new viewer", Account{GlobalRole: RoleViewer}, nil},
	} {
		if err := tt.a.Check(gdb); !errors.Is(err, tt.want) || (tt.want == nil) != (err == nil) {
			t.Errorf("%s: Check = %v, want %v", tt.name, err, tt.want)
		}
	}

	sqlDB, _ := gdb.DB()
	sqlDB.Close()
	if err := m.Check(gdb); err == nil || errors.Is(err, ErrInvalid) {
		t.Errorf("closed db: membership Check = %v", err)
	}
	if err := (&Account{ID: tech.ID, GlobalRole: RoleViewer}).Check(gdb); err == nil || errors.Is(err, ErrConflict) {
		t.Errorf("closed db: account Check = %v", err)
	}
}

func TestDeleteAndNew(t *testing.T) {
	gdb := testDB(t)
	if a, b := New(KindRack), New(KindRack); a == b || a.Kind() != KindRack || a.GetID() != 0 {
		t.Errorf("New(rack) = %#v, %#v, want two distinct empty racks", a, b)
	}
	full, empty := &Rack{Base: named("full")}, &Rack{Base: named("empty")}
	gdb.Create(full)
	gdb.Create(empty)
	gdb.Create(&Server{Base: named("s"), Parent: inRack(full.ID)})
	gdb.Create(&Tag{KindRack, empty.ID, "x"})
	gdb.Create(&Tag{KindRack, full.ID, "x"})
	if err := Delete(gdb, full); !errors.Is(err, ErrConflict) || !strings.Contains(err.Error(), `rack "full" still contains server "s"`) {
		t.Errorf("deleting a non-empty rack = %v", err)
	}
	if err := Delete(gdb, empty); err != nil {
		t.Fatal(err)
	}
	var racks, tags int64
	gdb.Model(&Rack{}).Count(&racks)
	gdb.Model(&Tag{}).Count(&tags)
	if racks != 1 || tags != 1 {
		t.Errorf("%d rack(s), %d tag(s) left, want the full rack's", racks, tags)
	}
	// A delete hook's refusal is returned.
	p := &Project{ProjectCode: "A", ProjectName: "A"}
	gdb.Create(p)
	gdb.Model(full).Update("project_id", p.ID)
	if err := Delete(gdb, p); !errors.Is(err, ErrConflict) {
		t.Errorf("deleting a referenced project = %v", err)
	}
	sqlDB, _ := gdb.DB()
	sqlDB.Close()
	if err := Delete(gdb, empty); err == nil || errors.Is(err, ErrConflict) {
		t.Errorf("query error = %v", err)
	}
}

// TestMigrateStockAreas: a stock-area table from before SPEC §3 let one sit
// on a floor keeps its rows, now in their room by parent_type/parent_id; a
// second run, or a fresh database, changes nothing.
func TestMigrateStockAreas(t *testing.T) {
	gdb, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := gdb.DB()
	sqlDB.SetMaxOpenConns(1)
	if err := MigrateStockAreas(gdb); err != nil { // no table yet
		t.Fatal(err)
	}
	for _, q := range []string{
		"CREATE TABLE stock_areas (id integer PRIMARY KEY, name text NOT NULL, corners text, room_id integer NOT NULL)",
		"INSERT INTO stock_areas (id, name, room_id) VALUES (1, 'dock', 7)",
	} {
		if err := gdb.Exec(q).Error; err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := MigrateStockAreas(gdb); err != nil {
			t.Fatal(err)
		}
	}
	if err := gdb.AutoMigrate(Tables()...); err != nil {
		t.Fatal(err)
	}
	var s StockArea
	if err := gdb.First(&s, 1).Error; err != nil || s.Name != "dock" || s.ParentType != KindRoom || s.ParentID != 7 {
		t.Errorf("migrated = %+v, %v", s, err)
	}
	if gdb.Migrator().HasColumn("stock_areas", "room_id") {
		t.Error("room_id still there")
	}
	cols, _ := gdb.Migrator().ColumnTypes("stock_areas")
	for _, c := range cols {
		if n, ok := c.Nullable(); ok && n && (c.Name() == "parent_type" || c.Name() == "parent_id") {
			t.Errorf("%s is nullable", c.Name())
		}
	}
}

// TestMigrateAccounts: an accounts table from when alerts went by webhook
// loses its webhook columns and keeps its rows; a second run, or a fresh
// database, changes nothing.
func TestMigrateAccounts(t *testing.T) {
	gdb, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := gdb.DB()
	sqlDB.SetMaxOpenConns(1)
	if err := MigrateAccounts(gdb); err != nil { // no table yet
		t.Fatal(err)
	}
	if err := gdb.AutoMigrate(Tables()...); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		"ALTER TABLE accounts ADD COLUMN webhook_url text NOT NULL DEFAULT ''",
		"ALTER TABLE accounts ADD COLUMN mute_webhook numeric NOT NULL DEFAULT false",
		"INSERT INTO accounts (id, email, global_role, webhook_url, mute_mail) VALUES (1, 'a@b.c', 'tech', 'https://h/x', true)",
	} {
		if err := gdb.Exec(q).Error; err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := MigrateAccounts(gdb); err != nil {
			t.Fatal(err)
		}
	}
	for _, col := range []string{"webhook_url", "mute_webhook"} {
		if gdb.Migrator().HasColumn("accounts", col) {
			t.Errorf("%s still there", col)
		}
	}
	var a Account
	if err := gdb.First(&a, 1).Error; err != nil || a.Email != "a@b.c" || !a.MuteMail {
		t.Errorf("migrated = %+v, %v", a, err)
	}
}

func TestValidateParentLocksRackParents(t *testing.T) {
	gdb := testDB(t)
	var locked []Kind
	if err := gdb.Callback().Query().Before("gorm:query").Register("test:locks", func(tx *gorm.DB) {
		if _, ok := tx.Statement.Clauses["FOR"]; ok {
			locked = append(locked, tx.Statement.Model.(Model).Kind())
		}
	}); err != nil {
		t.Fatal(err)
	}
	room := &Room{Base: named("R")}
	gdb.Create(room)
	rs := &RackSpace{Base: named("A1"), InRoom: InRoom{room.ID}}
	gdb.Create(rs)
	rack := &Rack{Base: named("R1"), Parent: Parent{KindRackSpace, rs.ID}, Height: 42, Shape: "4-posts"}
	gdb.Create(rack)
	for _, c := range []struct {
		m    Model
		want []Kind
	}{
		{&RackSpace{Base: named("A2"), InRoom: InRoom{room.ID}}, nil},
		{&Rack{Base: named("R2"), Parent: Parent{KindRackSpace, rs.ID}, Height: 42, Shape: "4-posts"}, []Kind{KindRackSpace}},
		{&Server{Base: named("S"), Parent: Parent{KindRack, rack.ID}, Size: 1, Depth: "half"}, []Kind{KindRack}},
	} {
		locked = nil
		_ = ValidateParent(gdb, c.m)
		if !slices.Equal(locked, c.want) {
			t.Errorf("%s: locked %v, want %v", c.m.Kind(), locked, c.want)
		}
	}
}

func TestScaleIndexes(t *testing.T) {
	tx := testDB(t)
	for _, entry := range []struct {
		model any
		name  string
		cols  []string
	}{
		{&Rack{}, "idx_racks_parent", []string{"parent_type", "parent_id"}},
		{&Server{}, "idx_servers_parent", []string{"parent_type", "parent_id"}},
		{&Server{}, "idx_servers_reservation_to", []string{"reservation_to"}},
		{&Equipment{}, "idx_equipment_parent", []string{"parent_type", "parent_id"}},
		{&PowerSupply{}, "idx_power_supplies_parent", []string{"parent_type", "parent_id"}},
		{&NonRackEquipment{}, "idx_non_rack_equipments_parent", []string{"parent_type", "parent_id"}},
		{&StockArea{}, "idx_stock_areas_parent", []string{"parent_type", "parent_id"}},
		{&Floor{}, "idx_floors_building_id", []string{"building_id"}},
		{&Room{}, "idx_rooms_floor_id", []string{"floor_id"}},
		{&RackSpace{}, "idx_rack_spaces_room_id", []string{"room_id"}},
		{&Table{}, "idx_tables_room_id", []string{"room_id"}},
		{&PowerSocket{}, "idx_power_sockets_room_id", []string{"room_id"}},
		{&Request{}, "idx_requests_item", []string{"item_kind", "item_id"}},
		{&Request{}, "idx_requests_rack_id", []string{"rack_id"}},
		{&Request{}, "idx_requests_rack_space_id", []string{"rack_space_id"}},
		{&Request{}, "idx_requests_server_id", []string{"server_id"}},
		{&Notification{}, "idx_notifications_inbox", []string{"account_id", "id"}},
		{&Notification{}, "idx_notifications_object", []string{"object_kind", "object_id"}},
		{&AlertLog{}, "idx_alert_logs_object", []string{"object_kind", "object_id"}},
		{&FiredAlert{}, "idx_fired_alerts_object", []string{"object_kind", "object_id"}},
		{&Report{}, "idx_reports_schedule_id", []string{"schedule_id"}},
		{&ProjectMembership{}, "idx_project_memberships_project_id", []string{"project_id"}},
	} {
		if !tx.Migrator().HasIndex(entry.model, entry.name) {
			t.Errorf("%T is missing %s", entry.model, entry.name)
			continue
		}
		var columns []string
		if err := tx.Raw(`SELECT name FROM pragma_index_info(?) ORDER BY seqno`, entry.name).Scan(&columns).Error; err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(columns, entry.cols) {
			t.Errorf("%s = %v, want %v", entry.name, columns, entry.cols)
		}
	}
}
