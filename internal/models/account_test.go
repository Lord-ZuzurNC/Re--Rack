package models

import (
	"bytes"
	"errors"
	"log"
	"strings"
	"testing"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestLastAdminCheckLocksActiveRows(t *testing.T) {
	var queries bytes.Buffer
	gdb, err := gorm.Open(postgres.Open("postgres://unused@localhost/unused"), &gorm.Config{
		DryRun: true, DisableAutomaticPing: true,
		Logger: logger.New(log.New(&queries, "", 0), logger.Config{LogLevel: logger.Info}),
	})
	if err != nil {
		t.Fatal(err)
	}
	demoted := Account{ID: 1, GlobalRole: RoleTech}
	if err := demoted.Check(gdb); err != nil {
		t.Fatal(err)
	}
	if sql := queries.String(); !strings.Contains(sql, `WHERE global_role = 'admin' AND deactivated = false ORDER BY id FOR UPDATE`) {
		t.Errorf("last-admin guard must lock the active rows in order, got %s", sql)
	}
}

func TestEmailChangeRefusedWithHistory(t *testing.T) {
	gdb := testDB(t)
	admin := Account{Email: "boss@x.io", GlobalRole: RoleAdmin}
	busy := Account{Email: "busy@x.io", GlobalRole: RoleTech}
	idle := Account{Email: "idle@x.io", GlobalRole: RoleTech}
	for _, a := range []*Account{&admin, &busy, &idle} {
		if err := gdb.Create(a).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := gdb.Create(&Report{Type: ReportGlobal, CreatedBy: busy.Email, PDF: []byte("x")}).Error; err != nil {
		t.Fatal(err)
	}
	// Same email (any case) with history: other edits still pass.
	same := Account{ID: busy.ID, Email: " BUSY@x.io", GlobalRole: RoleTech}
	if err := same.Check(gdb); err != nil {
		t.Errorf("unchanged email with history = %v, want nil", err)
	}
	moved := Account{ID: busy.ID, Email: "new@x.io", GlobalRole: RoleTech}
	if err := moved.Check(gdb); !errors.Is(err, ErrConflict) || !strings.Contains(err.Error(), "has history (1 report): its email cannot be changed") {
		t.Errorf("email change with history = %v, want conflict", err)
	}
	free := Account{ID: idle.ID, Email: "other@x.io", GlobalRole: RoleTech}
	if err := free.Check(gdb); err != nil {
		t.Errorf("email change without history = %v, want nil", err)
	}
}
