package models

import (
	"errors"
	"testing"
)

func TestTagOf(t *testing.T) {
	for name, want := range map[string]string{
		"Alpha":            "alpha",
		"Network Ops":      "network_ops",
		"NOC":              "noc",
		"Big  Client Rack": "big__client_rack",
		"already_tagged":   "already_tagged",
		" Padded ":         "padded",
		"Tab\tSeparated":   "tab_separated",
		"No\u00a0Break":    "no_break",
		"Line\nBreak":      "line_break",
	} {
		if got := TagOf(name); got != want {
			t.Errorf("TagOf(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestProjectValidate(t *testing.T) {
	tests := []struct {
		code, name, color string
		valid             bool
	}{
		{"P-001", "Alpha", "red", true},
		{"", "Alpha", "red", false},
		{"P-001", " ", "red", false},
		{"", "", "red", false},
	}
	// Exact names only: no black/white/grey, no other spelling or case.
	for _, c := range []string{"", "black", "white", "grey", "gray", "blue", "green", "Red", "RED", " red", "light_blue", "lightblue", "#ff0000"} {
		tests = append(tests, struct {
			code, name, color string
			valid             bool
		}{"P-001", "Alpha", c, false})
	}
	for _, c := range Colors {
		tests = append(tests, struct {
			code, name, color string
			valid             bool
		}{"P-001", "Alpha", c, true})
	}
	for _, tt := range tests {
		err := (&Project{ProjectCode: tt.code, ProjectName: tt.name, Color: tt.color}).Validate()
		if tt.valid != (err == nil) || (err != nil && !errors.Is(err, ErrInvalid)) {
			t.Errorf("Validate(%q, %q, %q) = %v, want valid=%v", tt.code, tt.name, tt.color, err, tt.valid)
		}
	}
	if len(Colors) != 10 {
		t.Errorf("Colors = %q, want the 10 names", Colors)
	}
}

func TestProjectTagSavedAndRecomputed(t *testing.T) {
	gdb := testDB(t)
	p := &Project{ProjectCode: "P-001", ProjectName: "Network Ops"}
	gdb.Create(p)
	var got Project
	gdb.First(&got, p.ID)
	if got.Tag != "network_ops" {
		t.Errorf("tag after create = %q", got.Tag)
	}
	// A tag the client sets is kept, normalized like a derived one.
	got.Tag = " My Ops "
	gdb.Save(&got)
	gdb.First(&got, p.ID)
	if got.Tag != "my_ops" {
		t.Errorf("tag after override = %q", got.Tag)
	}
	got.ProjectName, got.Tag = "Client Rack", ""
	gdb.Save(&got)
	gdb.First(&got, p.ID)
	if got.Tag != "client_rack" {
		t.Errorf("tag after rename = %q", got.Tag)
	}
}
