package db

import (
	"testing"
	"time"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestRedactReportDetails(t *testing.T) {
	tx, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := Migrate(tx, models.Tables()...); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	rows := []struct{ status, before, after string }{
		{models.RunFailed, `report not generated: ERROR: relation "x" (SQLSTATE 42P01) SELECT * FROM accounts`, "report not generated (redacted)"},
		{models.RunFailed, "report 7 stored, but not mailed to everyone: 550 5.1.1 <ops@example.test> unknown", "report 7 stored, but not mailed to everyone (redacted)"},
		{models.RunFailed, "report 8 stored, but not mailed to everyone (550 <ops@example.test>)", "report 8 stored, but not mailed to everyone (redacted)"},
		{models.RunFailed, "report not generated (internal) SELECT 1", "report not generated (redacted)"},
		{models.RunFailed, "", "report not generated (redacted)"},
		{models.RunFailed, "report not generated (database_42P01)", "report not generated (database_42P01)"},
		{models.RunFailed, "report 9 stored, but not mailed to everyone (smtp_550)", "report 9 stored, but not mailed to everyone (smtp_550)"},
		{models.RunFailed, "report not generated (private_token)", "report not generated (redacted)"},
		{models.RunFailed, "report not generated (database_2350)", "report not generated (redacted)"},
		{models.RunFailed, "report not generated (database_235051)", "report not generated (redacted)"},
		{models.RunFailed, "report not generated (database_2350a)", "report not generated (redacted)"},
		{models.RunFailed, "report 12 stored, but not mailed to everyone (smtp_55)", "report 12 stored, but not mailed to everyone (redacted)"},
		{models.RunFailed, "report 13 stored, but not mailed to everyone (smtp_5500)", "report 13 stored, but not mailed to everyone (redacted)"},
		{models.RunFailed, "report 14 stored, but not mailed to everyone (smtp_55a)", "report 14 stored, but not mailed to everyone (redacted)"},
		{models.RunFailed, "report 15 stored, but not mailed to everyone (SMTP relay does not offer STARTTLS; cleartext is only allowed on loopback, or with SMTP_ALLOW_PLAINTEXT_LAN on a private relay at port 25 without auth)",
			"report 15 stored, but not mailed to everyone (SMTP relay does not offer STARTTLS; cleartext is only allowed on loopback, or with SMTP_ALLOW_PLAINTEXT_LAN on a private relay at port 25 without auth)"},
		{models.RunFailed, "report 16 stored, but not mailed to everyone (mail address is not a single bare address) x", "report 16 stored, but not mailed to everyone (redacted)"},
		{models.RunFailed, "report not generated (mail address is not a single bare address: ops)", "report not generated (redacted)"},
		{models.RunFailed, "report not generated (redacted)", "report not generated (redacted)"},
		{models.RunSent, "report 10 mailed to 2 recipients", "report 10 mailed to 2 recipients"},
		{models.RunNotMailed, "report 11 stored; mail is off (SMTP_HOST unset), nobody was mailed", "report 11 stored; mail is off (SMTP_HOST unset), nobody was mailed"},
		{"", "", ""},
	}
	for _, r := range rows {
		s := models.ScheduledReport{Cadence: "daily", LastAlerts: 5, CreatedBy: "a", CreatedAt: at,
			LastRunAt: &at, LastSuccessAt: &at, LastRunStatus: r.status, LastRunDetail: r.before}
		if err := tx.Create(&s).Error; err != nil {
			t.Fatal(err)
		}
	}
	for run := range 2 {
		if err := RedactReportDetails(tx); err != nil {
			t.Fatal(err)
		}
		var got []models.ScheduledReport
		if err := tx.Order("id").Find(&got).Error; err != nil {
			t.Fatal(err)
		}
		if len(got) != len(rows) {
			t.Fatalf("run %d: %d rows", run, len(got))
		}
		for i, s := range got {
			if s.LastRunDetail != rows[i].after || s.LastRunStatus != rows[i].status ||
				!s.LastRunAt.Equal(at) || !s.LastSuccessAt.Equal(at) || !s.CreatedAt.Equal(at) || s.Cadence != "daily" || s.LastAlerts != 5 {
				t.Errorf("run %d row %d: %q %q %v %v", run, i, s.LastRunStatus, s.LastRunDetail, s.LastRunAt, s.LastSuccessAt)
			}
		}
	}
}

func TestSafeFailedDetailKinds(t *testing.T) {
	for _, k := range []string{"internal", "timeout", "canceled", "not_found", "duplicate_key", "foreign_key",
		"tls_certificate", "network", "redacted", "database_23505", "database_42P01", "smtp_550", "SMTP server does not support AUTH"} {
		if !safeFailedDetail("report not generated ("+k+")") || !safeFailedDetail("report 3 stored, but not mailed to everyone ("+k+")") {
			t.Errorf("kind %q not kept", k)
		}
	}
	for _, d := range []string{"report not generated ()", "report not generated (Internal)", "report x stored, but not mailed to everyone (internal)",
		"prefix report not generated (internal)", "report not generated (internal) (internal)"} {
		if safeFailedDetail(d) {
			t.Errorf("%q kept", d)
		}
	}
}

func TestRedactReportDetailsError(t *testing.T) {
	tx, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: Logger{}})
	if err != nil {
		t.Fatal(err)
	}
	// No table: the error is returned, never swallowed.
	if RedactReportDetails(tx) == nil {
		t.Fatal("want an error without scheduled_reports")
	}
	if err := Migrate(tx, models.Tables()...); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := tx.Create(&models.ScheduledReport{Cadence: "daily", LastAlerts: 1, CreatedBy: "a",
			LastRunStatus: models.RunFailed, LastRunDetail: "legacy SELECT"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Exec(`CREATE TRIGGER block BEFORE UPDATE ON scheduled_reports WHEN NEW.id = 2
		BEGIN SELECT RAISE(ABORT, 'blocked'); END`).Error; err != nil {
		t.Fatal(err)
	}
	if RedactReportDetails(tx) == nil {
		t.Fatal("want the failed update's error")
	}
	var first models.ScheduledReport
	if err := tx.First(&first, 1).Error; err != nil || first.LastRunDetail != "legacy SELECT" {
		t.Fatalf("first row not rolled back: %q %v", first.LastRunDetail, err)
	}
}
