package models

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func id(v uint) *uint { return &v }

// TestOnlyObjectsHaveAProject (DESIGN §3): the five object kinds embed Owned,
// every other entity has no ProjectID field at all.
func TestOnlyObjectsHaveAProject(t *testing.T) {
	objects := []Kind{KindRack, KindServer, KindEquipment, KindNonRackEquipment, KindPowerSupply}
	for _, m := range All {
		k := m.(Model).Kind()
		_, field := reflect.TypeOf(m).Elem().FieldByName("ProjectID")
		_, isOwned := m.(owned)
		want := slices.Contains(objects, k)
		if k == KindProjectMembership { // a role on a project, not an entity a project owns
			field = false
		}
		if field != want || isOwned != want {
			t.Errorf("%s: ProjectID field %v, owned %v, want %v", k, field, isOwned, want)
		}
	}
}

func TestProjectOf(t *testing.T) {
	for _, tt := range []struct {
		m    Model
		want uint
	}{
		{&Server{Owned: Owned{ProjectID: id(4)}}, 4},
		{&PowerSupply{Owned: Owned{ProjectID: id(2)}}, 2},
		{&Rack{}, 0}, // internal
		{&Building{}, 0},
		{&Account{}, 0},
	} {
		if got := ProjectOf(tt.m); got != tt.want {
			t.Errorf("ProjectOf(%s) = %d, want %d", tt.m.Kind(), got, tt.want)
		}
	}
}

// TestCheckTags (DESIGN §3-4): an object needs a project, but for a rack or
// server tagged internal, which may then have none; internal only on a rack or
// server; a relation tag needs, in order, a known suffix, an existing project,
// internal on the same item, then its kind.
func TestCheckTags(t *testing.T) {
	projects := map[string]bool{"acme": true, "internal_it": true}
	in := TagInternal
	tests := []struct {
		kind    Kind
		project *uint
		tags    []string
		msg     string // "" when valid
	}{
		{KindPowerSocket, nil, []string{"anything-goes-42"}, ""},
		// a space separates tags (DESIGN §4): never inside one, whatever the kind.
		{KindPowerSocket, nil, []string{"noc team"}, `tag "noc team": a space separates tags`},
		{KindServer, id(3), []string{"noc\tteam"}, "a space separates tags"},
		{KindServer, id(3), []string{" noc"}, "a space separates tags"},
		{KindServer, id(3), []string{"noc", "Internal"}, ""},
		{KindServer, id(3), nil, ""},
		{KindServer, id(3), []string{""}, "blank"},
		{KindServer, id(3), []string{" \t"}, "blank"},
		// a project is mandatory on every object, never on a container.
		{KindRack, nil, nil, `a rack needs a project_id, or the tag "internal"`},
		{KindServer, nil, []string{"noc", "Internal"}, `a server needs a project_id, or the tag "internal"`},
		{KindEquipment, nil, nil, "a equipment needs a project_id"},
		{KindNonRackEquipment, nil, []string{"noc"}, "a non-rack-equipment needs a project_id"},
		{KindPowerSupply, nil, nil, "a power-supply needs a project_id"},
		{KindEquipment, id(3), nil, ""},
		{KindNonRackEquipment, id(3), nil, ""},
		{KindPowerSupply, id(3), nil, ""},
		{KindBuilding, nil, nil, ""},
		{KindRackSpace, nil, []string{"noc"}, ""},
		{KindProject, nil, nil, ""},
		// internal: on any object, never with a project; on no container.
		{KindRack, nil, []string{in}, ""},
		{KindServer, nil, []string{in, "noc"}, ""},
		{KindEquipment, nil, []string{in}, ""},
		{KindPowerSupply, nil, []string{in}, ""},
		{KindNonRackEquipment, nil, []string{in}, ""},
		{KindEquipment, id(3), []string{in}, `an item tagged "internal" belongs to no project: clear project 3 or the tag first`},
		{KindPowerSupply, nil, nil, `a power-supply needs a project_id, or the tag "internal"`},
		{KindRackSpace, nil, []string{in}, "not a rack-space"},
		{KindRoom, nil, []string{in}, "not a room"},
		{KindProject, nil, []string{in}, "not a project"},
		{KindRack, id(3), []string{in}, `an item tagged "internal" belongs to no project: clear project 3 or the tag first`},
		{KindServer, id(3), []string{"noc", in}, "clear project 3"},
		// relations.
		{KindRack, nil, []string{in, "acme::srv"}, ""},
		{KindRack, nil, []string{in, "acme::srv", "internal_it::srv"}, ""},
		{KindServer, nil, []string{in, "acme::vm", "internal_it::vm"}, ""},
		{KindRack, id(3), []string{"acme::srv"}, `tag "acme::srv": a relation goes only on an item tagged "internal"`},
		{KindServer, id(3), []string{"acme::vm"}, `a relation goes only on an item tagged "internal"`},
		{KindRack, nil, []string{in, "acme::vm"}, "goes on a server, not a rack"},
		{KindServer, nil, []string{in, "acme::srv"}, "goes on a rack, not a server"},
		{KindEquipment, id(3), []string{in, "acme::vm"}, "goes on a server, not a equipment"},
		{KindRack, nil, []string{in, "doesnotexist::srv"}, `no project has the tag "doesnotexist"`},
		{KindRack, id(3), []string{"doesnotexist::srv"}, `no project has the tag "doesnotexist"`}, // existence comes first
		{KindServer, id(3), []string{"doesnotexist::srv"}, `no project has the tag`},              // ... before kind too
		{KindServer, nil, []string{in, "::vm"}, `no project has the tag ""`},
		{KindServer, nil, []string{in, "acme::lan"}, `unknown relation "lan"`},
		{KindServer, nil, []string{in, "acme::"}, `unknown relation ""`},
		{KindServer, nil, []string{in, "acme::vm::vm"}, `unknown relation "vm::vm"`},
		// every error is reported.
		{KindEquipment, id(3), []string{in, "", "acme::srv"}, "invalid: an item tagged \"internal\" belongs to no project: clear project 3 or the tag first\ninvalid: a tag cannot be blank\ninvalid: tag \"acme::srv\": a ::srv relation goes on a rack"},
	}
	for _, tt := range tests {
		err := CheckTags(tt.kind, tt.project, tt.tags, func(p string) (bool, error) { return projects[p], nil })
		if (tt.msg == "") != (err == nil) || (err != nil && (!errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), tt.msg))) {
			t.Errorf("CheckTags(%s, %v, %q) = %v, want %q", tt.kind, tt.project, tt.tags, err, tt.msg)
		}
	}

	calls := 0
	CheckTags(KindServer, nil, []string{"plain", in, "acme::lan"}, func(string) (bool, error) { calls++; return true, nil })
	if calls != 0 {
		t.Errorf("isProject called %d times for plain tags and an unknown relation, want 0", calls)
	}
	boom := errors.New("boom")
	if err := CheckTags(KindServer, nil, []string{"acme::vm"}, func(string) (bool, error) { return true, boom }); !errors.Is(err, boom) {
		t.Errorf("lookup error = %v, want boom", err)
	}
}

func TestRelation(t *testing.T) {
	for tag, want := range map[string]string{"acme::srv": "acme", "::vm": "", "a::b::c": "a"} {
		if got, ok := Relation(tag); !ok || got != want {
			t.Errorf("Relation(%q) = %q, %v, want %q", tag, got, ok, want)
		}
	}
	if _, ok := Relation("internal"); ok {
		t.Error(`Relation("internal") is a relation`)
	}
}

func TestTagsRoundTrip(t *testing.T) {
	gdb := testDB(t)
	gdb.Create(&Project{ProjectCode: "A", ProjectName: "Acme"})
	stored := func(k Kind, id uint) []string {
		var rows []Tag
		gdb.Where("kind = ? AND item_id = ?", k, id).Order("tag").Find(&rows)
		out := []string{}
		for _, r := range rows {
			out = append(out, r.Tag)
		}
		return out
	}
	s := &Server{Base: named("s")}
	gdb.Create(s)
	other := &Rack{Base: named("r")}
	gdb.Create(other)
	gdb.Create(&Tag{KindRack, other.ID, "keep"})
	gdb.Create(&Tag{KindEquipment, s.ID, "keep"}) // same id, other kind

	s.Tags = []string{"internal", "acme::vm", "internal", "b", "acme::vm"}
	if err := ValidateRefs(gdb, s); err != nil {
		t.Fatal(err)
	}
	if want := []string{"acme::vm", "b", "internal"}; !reflect.DeepEqual(s.Tags, want) {
		t.Errorf("normalized tags = %q, want %q", s.Tags, want)
	}
	if err := WriteTags(gdb, s); err != nil {
		t.Fatal(err)
	}
	if got := stored(KindServer, s.ID); !reflect.DeepEqual(got, s.Tags) {
		t.Errorf("stored = %q, want %q", got, s.Tags)
	}

	s.Tags = nil // left out: kept
	if err := WriteTags(gdb, s); err != nil || len(stored(KindServer, s.ID)) != 3 {
		t.Errorf("nil tags: %v, stored %q, want kept", err, stored(KindServer, s.ID))
	}
	s.Tags = []string{"b"}
	WriteTags(gdb, s)
	if got := stored(KindServer, s.ID); !reflect.DeepEqual(got, []string{"b"}) {
		t.Errorf("replaced = %q, want [b]", got)
	}
	s.Tags = []string{}
	ValidateRefs(gdb, s)
	WriteTags(gdb, s)
	if got := stored(KindServer, s.ID); len(got) != 0 {
		t.Errorf("cleared = %q, want none", got)
	}
	if got := stored(KindRack, other.ID); !reflect.DeepEqual(got, []string{"keep"}) {
		t.Errorf("other item's tags = %q, want untouched", got)
	}
	if err := DeleteTags(gdb, KindRack, other.ID); err != nil || len(stored(KindRack, other.ID)) != 0 {
		t.Errorf("DeleteTags: %v, left %q", err, stored(KindRack, other.ID))
	}
	if got := stored(KindEquipment, s.ID); len(got) != 1 {
		t.Errorf("equipment %d tags = %q, want untouched", s.ID, got)
	}
	if err := WriteTags(gdb, &Account{}); err != nil {
		t.Errorf("untagged kind: %v", err)
	}
	gdb.Migrator().DropTable(&Tag{})
	s.Tags = []string{"b"}
	if err := WriteTags(gdb, s); err == nil {
		t.Error("missing tags table: want an error")
	}
}

func TestValidateRefs(t *testing.T) {
	gdb := testDB(t)
	p := &Project{ProjectCode: "A", ProjectName: "Acme"}
	gdb.Create(p)
	internal, plain := &Server{Base: named("i")}, &Server{Base: named("p"), Owned: Owned{ProjectID: id(p.ID)}}
	gdb.Create(internal)
	gdb.Create(plain)
	gdb.Create(&Tag{KindServer, internal.ID, TagInternal})
	gdb.Create(&Tag{KindServer, plain.ID, "noc"})
	gdb.Create(&Tag{KindRack, plain.ID, TagInternal}) // same id, other kind
	own := Owned{ProjectID: id(p.ID)}
	tests := []struct {
		name string
		m    Model
		msg  string
	}{
		{"object, nothing set", &Server{}, "a server needs a project_id"},
		{"container, nothing set", &Room{}, ""},
		{"existing project", &Rack{Owned: own}, ""},
		{"missing project", &Rack{Owned: Owned{ProjectID: id(9)}}, "project 9 does not exist"},
		{"relation tag", &Server{Base: Base{Tagged: Tagged{[]string{"acme::vm", "internal"}}}}, ""},
		{"relation tag, not internal", &Server{Owned: own, Base: Base{Tagged: Tagged{[]string{"acme::vm"}}}}, `a relation goes only on an item tagged "internal"`},
		{"bad relation tag", &Server{Base: Base{Tagged: Tagged{[]string{"ok", "internal", "acme::srv"}}}}, "goes on a rack"},
		{"missing relation project", &Rack{Owned: own, Base: Base{Tagged: Tagged{[]string{"nope::srv"}}}}, `no project has the tag "nope"`},
		{"both wrong", &Rack{Owned: Owned{ProjectID: id(9)}, Base: Base{Tagged: Tagged{[]string{""}}}}, "project 9 does not exist\ninvalid: a tag cannot be blank"},
		{"internal with a project", &Rack{Owned: own, Base: Base{Tagged: Tagged{[]string{"internal"}}}}, "belongs to no project"},
		{"project set, stored internal", &Server{Owned: own, Base: Base{ID: internal.ID}}, "clear project 1 or the tag first"},
		{"project set, stored plain", &Server{Owned: own, Base: Base{ID: plain.ID}}, ""},
		{"no project, stored internal", &Server{Base: Base{ID: internal.ID}}, ""},
		{"no project, stored plain", &Server{Base: Base{ID: plain.ID}}, "a server needs a project_id"},
		{"project set, stored internal, cleared", &Server{Owned: own, Base: Base{ID: internal.ID, Tagged: Tagged{[]string{}}}}, ""},
		{"internal cleared, no project", &Server{Base: Base{ID: internal.ID, Tagged: Tagged{[]string{}}}}, "a server needs a project_id, or the tag"},
		{"project shared tag", &Project{Tagged: Tagged{[]string{"noc"}}}, ""},
		{"project tagged internal", &Project{Tagged: Tagged{[]string{"internal"}}}, "not a project"},
		{"account", &Account{}, ""},
	}
	for _, tt := range tests {
		err := ValidateRefs(gdb, tt.m)
		if (tt.msg == "") != (err == nil) || (err != nil && (!errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), tt.msg))) {
			t.Errorf("%s: ValidateRefs = %v, want %q", tt.name, err, tt.msg)
		}
	}

	gdb.Migrator().DropTable(&Tag{})
	if err := ValidateRefs(gdb, &Server{Owned: own, Base: Base{ID: internal.ID}}); err == nil || errors.Is(err, ErrInvalid) {
		t.Errorf("no tags table: ValidateRefs = %v, want a db error", err)
	}
	sqlDB, _ := gdb.DB()
	sqlDB.Close()
	for _, m := range []Model{&Rack{Owned: own, Base: Base{Tagged: Tagged{[]string{}}}}, &Server{Base: Base{Tagged: Tagged{[]string{"internal", "acme::vm"}}}}} {
		if err := ValidateRefs(gdb, m); err == nil || errors.Is(err, ErrInvalid) {
			t.Errorf("closed db: ValidateRefs(%T) = %v, want a db error", m, err)
		}
	}
}

// TestRackInheritance (DESIGN §3): an object mounted in a rack, with no
// project of its own and not tagged internal, gets the rack's on write;
// nothing else inherits anything.
func TestRackInheritance(t *testing.T) {
	gdb := testDB(t)
	p, q := &Project{ProjectCode: "A", ProjectName: "Acme"}, &Project{ProjectCode: "B", ProjectName: "Beta"}
	gdb.Create(p)
	gdb.Create(q)
	rs := &RackSpace{Base: named("rs")}
	gdb.Create(rs)
	owned := &Rack{Base: named("o"), Owned: Owned{ProjectID: id(p.ID)}, Parent: Parent{KindRackSpace, rs.ID}}
	internal := &Rack{Base: named("i"), Parent: Parent{KindRackSpace, rs.ID}}
	gdb.Create(owned)
	gdb.Create(internal)
	gdb.Create(&Tag{KindRack, internal.ID, TagInternal})
	tagged := func(tags ...string) Base { return Base{Tagged: Tagged{tags}} }
	for _, tt := range []struct {
		name string
		m    Model
		want uint // the project after ValidateRefs, 0 for none
		msg  string
	}{
		{"server in an owned rack", &Server{Parent: inRack(owned.ID)}, p.ID, ""},
		{"equipment in an owned rack", &Equipment{Parent: inRack(owned.ID)}, p.ID, ""},
		{"power-supply in an owned rack", &PowerSupply{Parent: inRack(owned.ID)}, p.ID, ""},
		{"an update inherits nothing", &Server{Base: Base{ID: 99}, Parent: inRack(owned.ID)}, 0, "a server needs a project_id, or the tag"},
		{"own project wins", &Server{Owned: Owned{ProjectID: id(q.ID)}, Parent: inRack(owned.ID)}, q.ID, ""},
		{"internal server in an owned rack keeps none", &Server{Base: tagged(TagInternal), Parent: inRack(owned.ID)}, 0, ""},
		{"server in an internal rack", &Server{Parent: inRack(internal.ID)}, 0, "a server needs a project_id, or the tag"},
		{"equipment in an internal rack", &Equipment{Parent: inRack(internal.ID)}, 0, "a equipment needs a project_id"},
		{"power-supply in an internal rack", &PowerSupply{Parent: inRack(internal.ID)}, 0, "a power-supply needs a project_id"},
		{"internal server in an internal rack", &Server{Base: tagged(TagInternal), Parent: inRack(internal.ID)}, 0, ""},
		{"own project in an internal rack", &Server{Owned: Owned{ProjectID: id(q.ID)}, Parent: inRack(internal.ID)}, q.ID, ""},
		{"power-supply on a power-socket", &PowerSupply{Parent: Parent{KindPowerSocket, 1}}, 0, "a power-supply needs a project_id"},
		{"server in stock", &Server{Parent: Parent{KindStockArea, 1}}, 0, "a server needs a project_id"},
		{"non-rack-equipment on a table", &NonRackEquipment{Parent: Parent{KindTable, 1}}, 0, "a non-rack-equipment needs a project_id"},
		{"rack in a rack-space", &Rack{Parent: Parent{KindRackSpace, rs.ID}}, 0, "a rack needs a project_id"},
	} {
		err := ValidateRefs(gdb, tt.m)
		if (tt.msg == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), tt.msg)) || ProjectOf(tt.m) != tt.want {
			t.Errorf("%s: ValidateRefs = %v, project %d, want %q, %d", tt.name, err, ProjectOf(tt.m), tt.msg, tt.want)
		}
	}
	// A stored internal tag counts too when the list is left out.
	srv := &Server{Base: named("s"), Parent: inRack(owned.ID)}
	gdb.Create(srv)
	gdb.Create(&Tag{KindServer, srv.ID, TagInternal})
	if err := ValidateRefs(gdb, &Server{Base: Base{ID: srv.ID}, Parent: inRack(owned.ID)}); err != nil {
		t.Errorf("stored internal server in an owned rack: %v", err)
	}
	gdb.Migrator().DropTable(&Rack{})
	if err := ValidateRefs(gdb, &Server{Base: tagged(), Parent: inRack(owned.ID)}); err == nil || errors.Is(err, ErrInvalid) {
		t.Errorf("no racks table: ValidateRefs = %v, want a db error", err)
	}
}

// TestKeepProject: an update that leaves its project out keeps old's, unless
// it moves to another container; a non-object has nothing to keep.
func TestKeepProject(t *testing.T) {
	old := &Server{Owned: Owned{ProjectID: id(7)}, Parent: inRack(1)}
	for _, tt := range []struct {
		name string
		m    *Server
		want uint
	}{
		{"same rack", &Server{Parent: inRack(1)}, 7},
		{"another rack", &Server{Parent: inRack(2)}, 0},
		{"a stock-area of the same id", &Server{Parent: Parent{KindStockArea, 1}}, 0},
	} {
		KeepProject(old, tt.m)
		if got := ProjectOf(tt.m); got != tt.want {
			t.Errorf("%s: project %d, want %d", tt.name, got, tt.want)
		}
	}
	KeepProject(&Room{}, &Room{}) // a container: no project, no panic
}

func TestAnnotate(t *testing.T) {
	gdb := testDB(t)
	s1, s2 := &Server{Base: named("s1")}, &Server{Base: named("s2")}
	gdb.Create(s1)
	gdb.Create(s2)
	gdb.Create(&Tag{KindServer, s1.ID, "z"})
	gdb.Create(&Tag{KindServer, s1.ID, "acme::vm"})
	gdb.Create(&Tag{KindRack, s2.ID, "rack-tag"}) // same id, other kind

	var list []Server
	gdb.Order("id").Find(&list)
	if err := Annotate(gdb, &list[0], &list[1]); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(list[0].Tags, []string{"acme::vm", "z"}) || list[1].Tags == nil || len(list[1].Tags) != 0 {
		t.Errorf("tags = %q, %q, want [acme::vm z], []", list[0].Tags, list[1].Tags)
	}
	pr := &Project{ID: 1}
	gdb.Create(&Tag{KindProject, 1, "internal"})
	if err := Annotate(gdb, pr); err != nil || !reflect.DeepEqual(pr.Tags, []string{"internal"}) {
		t.Errorf("project tags = %q, %v", pr.Tags, err)
	}
	if err := Annotate(gdb, &Account{}); err != nil {
		t.Errorf("account: %v", err)
	}
	if err := Annotate(gdb); err != nil {
		t.Errorf("empty: %v", err)
	}
	gdb.Migrator().DropTable(&Tag{})
	if err := Annotate(gdb, &Server{}); err == nil {
		t.Error("missing tags table: want an error")
	}
}

func TestProjectReferences(t *testing.T) {
	t.Run("unreferenced", func(t *testing.T) {
		gdb := testDB(t)
		p := &Project{ProjectCode: "A", ProjectName: "Acme"}
		gdb.Create(p)
		gdb.Create(&Server{Base: named("s")})
		gdb.Create(&Tag{KindServer, 1, "acme"})      // plain tag equal to the project tag
		gdb.Create(&Tag{KindServer, 1, "beta::vm"})  // another project's relation
		gdb.Create(&Tag{KindServer, 1, "acme::vmx"}) // not a relation suffix
		if err := gdb.Delete(p).Error; err != nil {
			t.Errorf("delete = %v, want ok", err)
		}
	})

	for _, tt := range []struct {
		name string
		ref  func(*testing.T, *Project) any
		msg  string
	}{
		{"set on a rack", func(t *testing.T, p *Project) any { return &Rack{Base: named("r"), Owned: Owned{ProjectID: &p.ID}} }, "still set on 1 rack(s)"},
		{"set on a power-supply", func(t *testing.T, p *Project) any {
			return &PowerSupply{Base: named("p"), Owned: Owned{ProjectID: &p.ID}}
		}, "still set on 1 power-supply(s)"},
		{"set on a non-rack-equipment", func(t *testing.T, p *Project) any {
			return &NonRackEquipment{Base: named("n"), Owned: Owned{ProjectID: &p.ID}}
		}, "still set on 1 non-rack-equipment(s)"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			gdb := testDB(t)
			p := &Project{ProjectCode: "A", ProjectName: "Acme"}
			gdb.Create(p)
			gdb.Create(tt.ref(t, p))
			err := gdb.Delete(p).Error
			if !errors.Is(err, ErrConflict) || !strings.Contains(err.Error(), tt.msg) {
				t.Errorf("delete = %v, want conflict %q", err, tt.msg)
			}
			var n int64
			gdb.Model(&Project{}).Count(&n)
			if n != 1 {
				t.Errorf("project deleted anyway")
			}
		})
	}

	// Relation tags are system-written (DESIGN §4): deleting the project drops
	// those naming it, renaming it renames them.
	t.Run("relations follow", func(t *testing.T) {
		gdb := testDB(t)
		p := &Project{ProjectCode: "A", ProjectName: "Acme", Color: "red"}
		gdb.Create(p)
		for _, tag := range []Tag{{KindServer, 1, "acme::vm"}, {KindRack, 1, "acme::srv"}, {KindRack, 1, "beta::srv"}, {KindRack, 2, "acme"}} {
			gdb.Create(&tag)
		}
		tags := func() []string {
			var out []string
			gdb.Model(&Tag{}).Order("kind, item_id, tag").Pluck("tag", &out)
			return out
		}
		p.ProjectCode = "A2"
		if err := gdb.Save(p).Error; err != nil || !slices.Equal(tags(), []string{"acme::srv", "beta::srv", "acme", "acme::vm"}) {
			t.Errorf("same name: %v, %q", err, tags())
		}
		p.ProjectName = "Acme Corp"
		if err := gdb.Save(p).Error; err != nil || !slices.Equal(tags(), []string{"acme_corp::srv", "beta::srv", "acme", "acme_corp::vm"}) {
			t.Errorf("renamed: %v, %q", err, tags())
		}
		if err := gdb.Delete(p).Error; err != nil || !slices.Equal(tags(), []string{"beta::srv", "acme"}) {
			t.Errorf("deleted: %v, %q", err, tags())
		}
	})

	// A project's code and tag must each be unique: either one would merge into another
	// project's relation tags (BeforeUpdate), or two projects would share the identifier
	// a report/UI treats as theirs.
	t.Run("code and tag are unique", func(t *testing.T) {
		gdb := testDB(t)
		a := &Project{ProjectCode: "A", ProjectName: "Acme", Color: "red"}
		if err := gdb.Create(a).Error; err != nil {
			t.Fatalf("create a: %v", err)
		}
		if err := gdb.Create(&Project{ProjectCode: "A", ProjectName: "Beta", Color: "yellow"}).Error; !errors.Is(err, ErrConflict) || !strings.Contains(err.Error(), `project code "A" is already used by project`) {
			t.Errorf("duplicate code on create = %v, want conflict", err)
		}
		if err := gdb.Create(&Project{ProjectCode: "B", ProjectName: "Beta", Tag: "acme", Color: "yellow"}).Error; !errors.Is(err, ErrConflict) || !strings.Contains(err.Error(), `tag "acme" is already used by project`) {
			t.Errorf("duplicate tag on create = %v, want conflict", err)
		}
		b := &Project{ProjectCode: "B", ProjectName: "Beta", Color: "yellow"}
		if err := gdb.Create(b).Error; err != nil {
			t.Fatalf("create b: %v", err)
		}
		b.ProjectCode = "A"
		if err := gdb.Save(b).Error; !errors.Is(err, ErrConflict) || !strings.Contains(err.Error(), `project code "A" is already used by project`) {
			t.Errorf("duplicate code on update = %v, want conflict", err)
		}
		b.ProjectCode = "B"
		b.Tag = "acme"
		if err := gdb.Save(b).Error; !errors.Is(err, ErrConflict) || !strings.Contains(err.Error(), `tag "acme" is already used by project`) {
			t.Errorf("duplicate tag on update = %v, want conflict", err)
		}
		// Saving a project with no actual change passes: it only ever collides with another.
		if err := gdb.Save(a).Error; err != nil {
			t.Errorf("re-saving a unchanged = %v, want ok", err)
		}
	})

	t.Run("db errors", func(t *testing.T) {
		gdb := testDB(t)
		p := &Project{ProjectCode: "A", ProjectName: "Acme"}
		gdb.Create(p)
		gdb.Migrator().DropTable(&Tag{})
		if err := gdb.Delete(p).Error; err == nil || errors.Is(err, ErrConflict) {
			t.Errorf("missing tags table = %v, want a db error", err)
		}
		gdb.Migrator().DropTable(&Rack{})
		if err := gdb.Delete(p).Error; err == nil || errors.Is(err, ErrConflict) {
			t.Errorf("missing racks table = %v, want a db error", err)
		}
	})
}

func TestEmptyRackDropsTags(t *testing.T) {
	gdb := testDB(t)
	gdb.Create(&Rack{Base: named("r1"), Height: 10, Shape: "4-posts"})
	gdb.Create(&Rack{Base: named("r2"), Height: 10, Shape: "4-posts"})
	gdb.Create(&Server{Base: named("a"), Parent: inRack(1), Size: 1, Depth: "half", Mount: Mount{f(1), s("front")}})
	gdb.Create(&Server{Base: named("b"), Parent: inRack(2), Size: 1, Depth: "half", Mount: Mount{f(1), s("front")}})
	gdb.Create(&Tag{KindServer, 1, "gone"})
	gdb.Create(&Tag{KindServer, 2, "kept"})
	gdb.Create(&Tag{KindRack, 1, "rack-kept"})
	if err := EmptyRack(gdb, 1, nil); err != nil {
		t.Fatal(err)
	}
	var left []Tag
	gdb.Order("tag").Find(&left)
	if want := []Tag{{KindServer, 2, "kept"}, {KindRack, 1, "rack-kept"}}; !reflect.DeepEqual(left, want) {
		t.Errorf("tags left = %v, want %v", left, want)
	}
}

func TestChangedTags(t *testing.T) {
	gdb := testDB(t)
	s := &Server{Base: named("s")}
	gdb.Create(s)
	gdb.Create(&Tag{KindServer, s.ID, "a"})
	gdb.Create(&Tag{KindRack, s.ID, "c"}) // same id, other kind
	for _, tt := range []struct {
		name string
		m    Model
		want []string
	}{
		{"untagged kind", &Account{ID: s.ID}, nil},
		{"tags left out", &Server{Base: Base{ID: s.ID}}, nil},
		{"new item", &Server{Base: Base{Tagged: Tagged{[]string{"a", "b"}}}}, []string{"a", "b"}},
		{"stored item, one added", &Server{Base: Base{ID: s.ID, Tagged: Tagged{[]string{"a", "c"}}}}, []string{"c"}},
		{"stored item, kept", &Server{Base: Base{ID: s.ID, Tagged: Tagged{[]string{"a"}}}}, nil},
		{"stored item, swapped", &Server{Base: Base{ID: s.ID, Tagged: Tagged{[]string{"d"}}}}, []string{"d", "a"}},
		{"cleared", &Server{Base: Base{ID: s.ID, Tagged: Tagged{[]string{}}}}, []string{"a"}},
	} {
		if got, err := ChangedTags(gdb, tt.m); err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: %q, %v, want %q", tt.name, got, err, tt.want)
		}
	}
	sqlDB, _ := gdb.DB()
	sqlDB.Close()
	if _, err := ChangedTags(gdb, &Server{Base: Base{Tagged: Tagged{[]string{"a"}}}}); err == nil {
		t.Error("query error swallowed")
	}
}
