package models

import (
	"bytes"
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
