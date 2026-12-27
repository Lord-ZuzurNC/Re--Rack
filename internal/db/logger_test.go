package db

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/logging"
)

func TestLoggerKeepsSQLOut(t *testing.T) {
	prev := slog.Default()
	defer slog.SetDefault(prev)
	var buf bytes.Buffer
	logging.Setup(&buf)

	gdb, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{TranslateError: true, Logger: Logger{}})
	if err != nil {
		t.Fatal(err)
	}
	type secretRow struct {
		ID    uint
		Email string `gorm:"uniqueIndex"`
	}
	if err := gdb.AutoMigrate(&secretRow{}); err != nil {
		t.Fatal(err)
	}
	buf.Reset()
	if err := gdb.Create(&secretRow{Email: "a@example.com"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Create(&secretRow{Email: "a@example.com"}).Error; err == nil {
		t.Fatal("duplicate accepted")
	}
	_ = gdb.Exec("SELECT * FROM no_such_table WHERE token = 'tok3n'").Error
	var row secretRow
	_ = gdb.Where("email = ?", "missing@example.com").First(&row).Error // not found: no line
	l := Logger{}
	l.Error(context.Background(), "failed to initialize database, got error %v", "dial postgres://u:pw@db")
	l.Warn(context.Background(), "warn %v", "pw")
	l.Info(context.Background(), "info %v", "pw")
	if l.LogMode(4) != l {
		t.Error("LogMode changes the logger")
	}
	l.Trace(context.Background(), time.Now().Add(-time.Second), func() (string, int64) { return "SELECT slow", 1 }, nil)
	l.Trace(context.Background(), time.Now(), func() (string, int64) { return "SELECT fast", 1 }, nil)

	out := buf.String()
	for _, leak := range []string{"a@example.com", "missing@", "SELECT", "INSERT", "tok3n", "pw", "postgres://", "no_such_table"} {
		if strings.Contains(out, leak) {
			t.Errorf("GORM log leaks %q: %s", leak, out)
		}
	}
	for _, want := range []string{`"error":"duplicate_key"`, `"error":"internal"`, `"detail":"failed to initialize database, got error %v"`, `"msg":"db slow query"`} {
		if !strings.Contains(out, want) {
			t.Errorf("GORM log lacks %s: %s", want, out)
		}
	}
	if n := strings.Count(out, "\n"); n != 5 {
		t.Errorf("%d lines, want 5 (duplicate, bad table, error, warn, slow): %s", n, out)
	}
	for line := range strings.SplitSeq(strings.TrimSpace(out), "\n") {
		var rec map[string]any
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("not JSON: %s", line)
		}
		// The slow query began a second ago: its duration is in milliseconds.
		if d, _ := rec["duration_ms"].(float64); rec["msg"] == "db slow query" && (d < 1000 || d > 60000) {
			t.Errorf("slow query duration_ms = %v, want about 1000", rec["duration_ms"])
		}
	}
}
