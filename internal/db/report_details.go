package db

import (
	"regexp"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/mail"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// failedDetail splits a failed-run detail report.RunOne writes into its fixed
// sentence and error kind.
var failedDetail = regexp.MustCompile(`^(report not generated|report [0-9]+ stored, but not mailed to everyone) \((.*)\)$`)

// codedKind is a logging.ErrorKind carrying a code: a 5-character SQLSTATE or
// a 3-digit SMTP reply code.
var codedKind = regexp.MustCompile(`^(database_[0-9A-Z]{5}|smtp_[0-9]{3})$`)

// fixedKinds are logging.ErrorKind's constant labels, plus our own redacted.
var fixedKinds = map[string]bool{"internal": true, "timeout": true, "canceled": true, "not_found": true,
	"duplicate_key": true, "foreign_key": true, "tls_certificate": true, "network": true, "redacted": true}

// safeFailedDetail reports whether detail is a fixed sentence with a known
// error kind, so it holds no SQL, SMTP reply text or token.
func safeFailedDetail(detail string) bool {
	m := failedDetail.FindStringSubmatch(detail)
	return m != nil && (fixedKinds[m[2]] || codedKind.MatchString(m[2]) || mail.IsStaticKind(m[2]))
}

var storedPrefix = regexp.MustCompile(`^report [0-9]+ stored, but not mailed to everyone`)

// redactedDetail keeps a stored report's id, the only part of an old detail
// known to be ours, and drops the rest. Its result matches safeFailedDetail.
func redactedDetail(detail string) string {
	if p := storedPrefix.FindString(detail); p != "" {
		return p + " (redacted)"
	}
	return "report not generated (redacted)"
}

// RedactReportDetails rewrites failed-run details written before RunOne kept
// error kinds only: they may quote SQL or SMTP replies. Status, dates and
// details in the current shape stay; a second run changes nothing.
func RedactReportDetails(gdb *gorm.DB) error {
	return gdb.Transaction(func(tx *gorm.DB) error {
		var rows []models.ScheduledReport
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "last_run_detail").
			Where("last_run_status = ?", models.RunFailed).Find(&rows).Error; err != nil {
			return err
		}
		for _, s := range rows {
			if safeFailedDetail(s.LastRunDetail) {
				continue
			}
			if err := tx.Model(&models.ScheduledReport{}).Where("id = ?", s.ID).
				Update("last_run_detail", redactedDetail(s.LastRunDetail)).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
