package models

import (
	"errors"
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
	if err := gdb.AutoMigrate(All...); err != nil {
		t.Fatal(err)
	}
	return gdb
}

func named(name string) Base { return Base{Name: name} }

func TestValidate(t *testing.T) {
	sock := func(typ string) *PowerSocket { return &PowerSocket{Base: named("s"), Type: typ} }
	tests := []struct {
		name  string
		m     Model
		valid bool
	}{
		{"building", &Building{named("HQ")}, true},
		{"building blank name", &Building{named(" \t")}, false},
		{"building empty name", &Building{}, false},
		{"floor blank name", &Floor{Base: named("")}, false},
		{"socket C13", sock("IEC 60320 C13"), true},
		{"socket C19", sock("IEC 60320 C19"), true},
		{"socket E+F", sock("CEE 7/5 Type E+F"), true},
		{"socket 3+E", sock("IEC 60309 32/30 3+E"), true},
		{"socket 4+E", sock("IEC 60309 32/30 4+E"), true},
		{"socket unknown type", sock("NEMA 5-15"), false},
		{"socket empty type", sock(""), false},
		{"socket blank name", &PowerSocket{Type: "IEC 60320 C13"}, false},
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
	b := &Building{named("HQ")}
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

func TestProtoPanicsOnUnknownKind(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("want panic")
		}
	}()
	proto("garage")
}
