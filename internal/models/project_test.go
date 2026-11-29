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
	} {
		if got := TagOf(name); got != want {
			t.Errorf("TagOf(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestProjectValidate(t *testing.T) {
	tests := []struct {
		code, name string
		valid      bool
	}{
		{"P-001", "Alpha", true},
		{"", "Alpha", false},
		{"P-001", " ", false},
		{"", "", false},
	}
	for _, tt := range tests {
		err := (&Project{ProjectCode: tt.code, ProjectName: tt.name}).Validate()
		if tt.valid != (err == nil) || (err != nil && !errors.Is(err, ErrInvalid)) {
			t.Errorf("Validate(%q, %q) = %v, want valid=%v", tt.code, tt.name, err, tt.valid)
		}
	}
}

func TestProjectTagSavedAndRecomputed(t *testing.T) {
	gdb := testDB(t)
	p := &Project{ProjectCode: "P-001", ProjectName: "Network Ops", Tag: "forged"}
	gdb.Create(p)
	var got Project
	gdb.First(&got, p.ID)
	if got.Tag != "network_ops" {
		t.Errorf("tag after create = %q", got.Tag)
	}
	got.ProjectName = "Client Rack"
	gdb.Save(&got)
	gdb.First(&got, p.ID)
	if got.Tag != "client_rack" {
		t.Errorf("tag after rename = %q", got.Tag)
	}
}
