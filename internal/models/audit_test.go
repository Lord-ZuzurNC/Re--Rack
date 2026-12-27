package models

import (
	"reflect"
	"testing"
)

func TestAuditChanges(t *testing.T) {
	p1, p2 := uint(1), uint(2)
	before := &Rack{Base: Base{Name: "old"}, Parent: Parent{ParentType: KindRackSpace, ParentID: 3}, Owned: Owned{ProjectID: &p1}}
	after := &Rack{Base: Base{Name: "new"}, Parent: Parent{ParentType: KindRackSpace, ParentID: 4}, Owned: Owned{ProjectID: &p2}}
	want := map[string]Change{
		"parent_id":  {Before: float64(3), After: float64(4)},
		"project_id": {Before: float64(1), After: float64(2)},
	}
	if got := AuditChanges(before, after); !reflect.DeepEqual(got, want) {
		t.Errorf("update = %v, want %v (name is not whitelisted)", got, want)
	}
	var none *Rack
	if got := AuditChanges(none, after)["parent_type"]; got.Before != nil || got.After != string(KindRackSpace) {
		t.Errorf("creation parent_type = %+v", got)
	}
	if got := AuditChanges(before, nil)["project_id"]; got.Before != float64(1) || got.After != nil {
		t.Errorf("deletion project_id = %+v", got)
	}
	if got := AuditChanges(&Account{Email: "a@x", GlobalRole: RoleTech}, &Account{Email: "b@x", GlobalRole: RoleTech}); len(got) != 0 {
		t.Errorf("an email change is logged: %v", got)
	}
}
