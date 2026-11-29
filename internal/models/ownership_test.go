package models

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func id(v uint) *uint { return &v }

func TestResolveOwner(t *testing.T) {
	// server 1 -> rack 2 -> rack-space 3 -> room 4 -> floor 5 -> building 6
	chain := func(projects map[Kind]uint) map[Kind]link {
		ls := map[Kind]link{
			KindServer:    {parent: KindRack, parentID: 2},
			KindRack:      {parent: KindRackSpace, parentID: 3},
			KindRackSpace: {parent: KindRoom, parentID: 4},
			KindRoom:      {parent: KindFloor, parentID: 5},
			KindFloor:     {parent: KindBuilding, parentID: 6},
			KindBuilding:  {},
		}
		for k, p := range projects {
			l := ls[k]
			l.project = id(p)
			ls[k] = l
		}
		return ls
	}
	ids := map[Kind]uint{KindServer: 1, KindRack: 2, KindRackSpace: 3, KindRoom: 4, KindFloor: 5, KindBuilding: 6}
	tests := []struct {
		name     string
		start    Kind
		projects map[Kind]uint
		want     *Owner
	}{
		{"set on the item", KindServer, map[Kind]uint{KindServer: 7, KindRack: 8}, &Owner{7, false, KindServer, 1}},
		{"inherited 1 level", KindServer, map[Kind]uint{KindRack: 8, KindBuilding: 9}, &Owner{8, true, KindRack, 2}},
		{"inherited many levels", KindServer, map[Kind]uint{KindBuilding: 9}, &Owner{9, true, KindBuilding, 6}},
		{"nearest wins", KindServer, map[Kind]uint{KindRoom: 4, KindBuilding: 9}, &Owner{4, true, KindRoom, 4}},
		{"top set on itself", KindBuilding, map[Kind]uint{KindBuilding: 9}, &Owner{9, false, KindBuilding, 6}},
		{"from the middle", KindRoom, map[Kind]uint{KindRack: 8, KindFloor: 5}, &Owner{5, true, KindFloor, 5}},
		{"unowned chain", KindServer, nil, nil},
		{"unowned top", KindBuilding, nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ls := chain(tt.projects)
			load := func(k Kind, got uint) (link, error) {
				if got != ids[k] {
					t.Fatalf("loaded %s %d, want %s %d", k, got, k, ids[k])
				}
				return ls[k], nil
			}
			got, err := resolveOwner(tt.start, ids[tt.start], load)
			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("resolveOwner = %+v, %v, want %+v", got, err, tt.want)
			}
		})
	}

	boom := errors.New("boom")
	n := 0
	_, err := resolveOwner(KindServer, 1, func(k Kind, _ uint) (link, error) {
		if n++; n == 2 {
			return link{}, boom
		}
		return chain(nil)[k], nil
	})
	if !errors.Is(err, boom) {
		t.Errorf("load error = %v, want boom", err)
	}
}

// TestCheckTags (DESIGN §4): internal only on a rack or server with no
// project of its own; a relation tag needs, in order, a known suffix, an
// existing project, internal on the same item, then its kind.
func TestCheckTags(t *testing.T) {
	projects := map[string]bool{"acme": true, "internal_it": true}
	in := TagInternal
	tests := []struct {
		kind    Kind
		project *uint
		tags    []string
		msg     string // "" when valid
	}{
		{KindPowerSocket, nil, []string{"anything-goes 42"}, ""},
		{KindServer, id(3), []string{"noc", "Internal"}, ""},
		{KindServer, nil, nil, ""},
		{KindServer, id(3), nil, ""},
		{KindServer, nil, []string{""}, "blank"},
		{KindServer, nil, []string{" \t"}, "blank"},
		// internal: kind and the project invariant.
		{KindRack, nil, []string{in}, ""},
		{KindServer, nil, []string{in, "noc"}, ""},
		{KindEquipment, nil, []string{in}, `tag "internal" goes on a rack or a server, not a equipment`},
		{KindPowerSupply, nil, []string{in}, "not a power-supply"},
		{KindRackSpace, nil, []string{in}, "not a rack-space"},
		{KindRoom, nil, []string{in}, "not a room"},
		{KindProject, nil, []string{in}, "not a project"},
		{KindRack, id(3), []string{in}, `an item tagged "internal" belongs to no project: clear project 3 or the tag first`},
		{KindServer, id(3), []string{"noc", in}, "clear project 3"},
		// relations.
		{KindRack, nil, []string{in, "acme::srv"}, ""},
		{KindRack, nil, []string{in, "acme::srv", "internal_it::srv"}, ""},
		{KindServer, nil, []string{in, "acme::vm", "internal_it::vm"}, ""},
		{KindRack, nil, []string{"acme::srv"}, `tag "acme::srv": a relation goes only on an item tagged "internal"`},
		{KindServer, id(3), []string{"acme::vm"}, `a relation goes only on an item tagged "internal"`},
		{KindRack, nil, []string{in, "acme::vm"}, "goes on a server, not a rack"},
		{KindServer, nil, []string{in, "acme::srv"}, "goes on a rack, not a server"},
		{KindEquipment, nil, []string{in, "acme::vm"}, "goes on a server, not a equipment"},
		{KindRack, nil, []string{in, "doesnotexist::srv"}, `no project has the tag "doesnotexist"`},
		{KindRack, nil, []string{"doesnotexist::srv"}, `no project has the tag "doesnotexist"`}, // existence comes first
		{KindServer, nil, []string{"doesnotexist::srv"}, `no project has the tag`},              // ... before kind too
		{KindServer, nil, []string{in, "::vm"}, `no project has the tag ""`},
		{KindServer, nil, []string{in, "acme::lan"}, `unknown relation "lan"`},
		{KindServer, nil, []string{in, "acme::"}, `unknown relation ""`},
		{KindServer, nil, []string{in, "acme::vm::vm"}, `unknown relation "vm::vm"`},
		// every error is reported.
		{KindEquipment, id(3), []string{in, "", "acme::srv"}, "not a equipment\ninvalid: an item tagged \"internal\" belongs to no project: clear project 3 or the tag first\ninvalid: a tag cannot be blank\ninvalid: tag \"acme::srv\": a ::srv relation goes on a rack"},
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
	internal, plain := &Server{Base: named("i")}, &Server{Base: named("p")}
	gdb.Create(internal)
	gdb.Create(plain)
	gdb.Create(&Tag{KindServer, internal.ID, TagInternal})
	gdb.Create(&Tag{KindServer, plain.ID, "noc"})
	gdb.Create(&Tag{KindRack, plain.ID, TagInternal}) // same id, other kind
	tests := []struct {
		name string
		m    Model
		msg  string
	}{
		{"nothing set", &Server{}, ""},
		{"existing project", &Rack{Base: Base{ProjectID: id(p.ID)}}, ""},
		{"missing project", &Rack{Base: Base{ProjectID: id(9)}}, "project 9 does not exist"},
		{"relation tag", &Server{Base: Base{Tagged: Tagged{[]string{"acme::vm", "internal"}}}}, ""},
		{"relation tag, not internal", &Server{Base: Base{Tagged: Tagged{[]string{"acme::vm"}}}}, `a relation goes only on an item tagged "internal"`},
		{"bad relation tag", &Server{Base: Base{Tagged: Tagged{[]string{"ok", "internal", "acme::srv"}}}}, "goes on a rack"},
		{"missing relation project", &Rack{Base: Base{Tagged: Tagged{[]string{"nope::srv"}}}}, `no project has the tag "nope"`},
		{"both wrong", &Rack{Base: Base{ProjectID: id(9), Tagged: Tagged{[]string{""}}}}, "project 9 does not exist\ninvalid: a tag cannot be blank"},
		{"internal with a project", &Rack{Base: Base{ProjectID: id(p.ID), Tagged: Tagged{[]string{"internal"}}}}, "belongs to no project"},
		{"project set, stored internal", &Server{Base: Base{ID: internal.ID, ProjectID: id(p.ID)}}, "clear project 1 or the tag first"},
		{"project set, stored plain", &Server{Base: Base{ID: plain.ID, ProjectID: id(p.ID)}}, ""},
		{"no project, stored internal", &Server{Base: Base{ID: internal.ID}}, ""},
		{"project set, stored internal, cleared", &Server{Base: Base{ID: internal.ID, ProjectID: id(p.ID), Tagged: Tagged{[]string{}}}}, ""},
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
	if err := ValidateRefs(gdb, &Server{Base: Base{ID: internal.ID, ProjectID: id(p.ID)}}); err == nil || errors.Is(err, ErrInvalid) {
		t.Errorf("no tags table: ValidateRefs = %v, want a db error", err)
	}
	sqlDB, _ := gdb.DB()
	sqlDB.Close()
	for _, m := range []Model{&Rack{Base: Base{ProjectID: id(p.ID)}}, &Server{Base: Base{Tagged: Tagged{[]string{"acme::vm"}}}}} {
		if err := ValidateRefs(gdb, m); err == nil || errors.Is(err, ErrInvalid) {
			t.Errorf("closed db: ValidateRefs(%T) = %v, want a db error", m, err)
		}
	}
}

func TestAnnotate(t *testing.T) {
	gdb := testDB(t)
	p1 := &Project{ProjectCode: "A", ProjectName: "Acme"}
	p2 := &Project{ProjectCode: "B", ProjectName: "Beta"}
	gdb.Create(p1)
	gdb.Create(p2)
	b := &Building{Base: named("b")}
	gdb.Create(b)
	f := &Floor{Base: named("f"), BuildingID: b.ID}
	gdb.Create(f)
	room := &Room{Base: Base{Name: "r", ProjectID: id(p1.ID)}, FloorID: f.ID}
	gdb.Create(room)
	rs := &RackSpace{Base: named("rs"), InRoom: InRoom{room.ID}}
	gdb.Create(rs)
	rack := &Rack{Base: named("rack"), Parent: Parent{KindRackSpace, rs.ID}}
	gdb.Create(rack)
	s1 := &Server{Base: named("s1"), Parent: inRack(rack.ID)}
	s2 := &Server{Base: Base{Name: "s2", ProjectID: id(p2.ID)}, Parent: inRack(rack.ID)}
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
	if want := (&Owner{p1.ID, true, KindRoom, room.ID}); !reflect.DeepEqual(list[0].EffectiveProject, want) {
		t.Errorf("s1 owner = %+v, want %+v", list[0].EffectiveProject, want)
	}
	if want := (&Owner{p2.ID, false, KindServer, s2.ID}); !reflect.DeepEqual(list[1].EffectiveProject, want) {
		t.Errorf("s2 owner = %+v, want %+v", list[1].EffectiveProject, want)
	}
	if !reflect.DeepEqual(list[0].Tags, []string{"acme::vm", "z"}) || list[1].Tags == nil || len(list[1].Tags) != 0 {
		t.Errorf("tags = %q, %q, want [acme::vm z], []", list[0].Tags, list[1].Tags)
	}

	bb := &Building{Base: named("b")}
	gdb.First(bb, b.ID)
	if err := Annotate(gdb, bb); err != nil || bb.EffectiveProject != nil {
		t.Errorf("unowned building = %+v, %v", bb.EffectiveProject, err)
	}
	pr := &Project{ID: p1.ID}
	gdb.Create(&Tag{KindProject, p1.ID, "internal"})
	if err := Annotate(gdb, pr); err != nil || !reflect.DeepEqual(pr.Tags, []string{"internal"}) {
		t.Errorf("project tags = %q, %v", pr.Tags, err)
	}
	acc := &Account{}
	if err := Annotate(gdb, acc); err != nil {
		t.Errorf("account: %v", err)
	}
	if err := Annotate(gdb); err != nil {
		t.Errorf("empty: %v", err)
	}

	// A dangling container is a db error, not an unowned item.
	if err := Annotate(gdb, &Server{Base: named("x"), Parent: inRack(99)}); err == nil {
		t.Error("missing rack: want an error")
	}

	// ProjectOf: the effective project's id, 0 for none or a kind no project owns.
	for _, tt := range []struct {
		m    Model
		want uint
	}{{&Server{Base: Base{ID: s1.ID}, Parent: inRack(rack.ID)}, p1.ID}, {&list[1], p2.ID}, {bb, 0}, {acc, 0}} {
		if got, err := ProjectOf(gdb, tt.m); got != tt.want || err != nil {
			t.Errorf("ProjectOf %s = %d, %v, want %d", tt.m.Kind(), got, err, tt.want)
		}
	}
	if _, err := ProjectOf(gdb, &Server{Base: named("x"), Parent: inRack(99)}); err == nil {
		t.Error("ProjectOf, missing rack: want an error")
	}
	gdb.Migrator().DropTable(&Tag{})
	if err := Annotate(gdb, &Server{Base: named("x"), Parent: inRack(rack.ID)}); err == nil {
		t.Error("missing tags table: want an error")
	}
}

func TestProjectReferences(t *testing.T) {
	t.Run("unreferenced or only inherited", func(t *testing.T) {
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
		{"explicit on a building", func(t *testing.T, p *Project) any { return &Building{Base: Base{Name: "b", ProjectID: &p.ID}} }, "still set on 1 building(s)"},
		{"explicit on a power-supply", func(t *testing.T, p *Project) any {
			return &PowerSupply{Base: Base{Name: "p", ProjectID: &p.ID}}
		}, "still set on 1 power-supply(s)"},
		{"::vm relation", func(t *testing.T, p *Project) any { return &Tag{KindServer, 1, "acme::vm"} }, "relation tag(s) acme::vm/::srv"},
		{"::srv relation", func(t *testing.T, p *Project) any { return &Tag{KindRack, 1, "acme::srv"} }, "still named by 1 relation tag(s)"},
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

	t.Run("rename", func(t *testing.T) {
		gdb := testDB(t)
		p := &Project{ProjectCode: "A", ProjectName: "Acme"}
		gdb.Create(p)
		if err := (&Project{ProjectCode: "A2", ProjectName: "Acme"}).Check(gdb); err != nil {
			t.Errorf("new project: %v", err)
		}
		if err := (&Project{ID: p.ID, ProjectCode: "A", ProjectName: "Acme Corp"}).Check(gdb); err != nil {
			t.Errorf("unreferenced rename: %v", err)
		}
		gdb.Create(&Tag{KindServer, 1, "acme::vm"})
		if err := (&Project{ID: p.ID, ProjectCode: "A2", ProjectName: "Acme"}).Check(gdb); err != nil {
			t.Errorf("same tag, new code: %v", err)
		}
		if err := (&Project{ID: p.ID, ProjectCode: "A", ProjectName: "Acme Corp"}).Check(gdb); !errors.Is(err, ErrConflict) {
			t.Errorf("referenced rename = %v, want conflict", err)
		}
		if err := (&Project{ID: 99, ProjectName: "x"}).Check(gdb); err == nil {
			t.Error("missing project: want an error")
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
		gdb.Migrator().DropTable(&Building{})
		if err := gdb.Delete(p).Error; err == nil || errors.Is(err, ErrConflict) {
			t.Errorf("missing buildings table = %v, want a db error", err)
		}
	})
}

func TestEmptyRackDropsTags(t *testing.T) {
	gdb := testDB(t)
	gdb.Create(&Rack{Base: named("r1"), Height: 10, Shape: "4-posts"})
	gdb.Create(&Rack{Base: named("r2"), Height: 10, Shape: "4-posts"})
	gdb.Create(&Server{Base: named("a"), Parent: inRack(1), Size: 1, Depth: "front", Mount: Mount{f(1), s("front")}})
	gdb.Create(&Server{Base: named("b"), Parent: inRack(2), Size: 1, Depth: "front", Mount: Mount{f(1), s("front")}})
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
