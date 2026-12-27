// Package scheduler runs the periodic alert check of SPEC §11: on each tick it
// evaluates the reservation, power and milestone triggers and delivers each
// newly true one to its recipients by in-app notification and mail.
package scheduler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/logging"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/mail"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// NearExpirationDays is the fixed lead time of a reservation's near-expiration
// alert: from this many days before reservation_to's day up to that day itself.
const NearExpirationDays = 7

// DefaultInterval is the tick period when ALERT_INTERVAL is unset.
const DefaultInterval = 5 * time.Minute

// Triggers (SPEC §11).
const (
	NearExpiration = "reservation-near-expiration"
	Expired        = "reservation-expired"
	PowerAlert     = "power-alert"
	MilestoneDue   = "milestone-advance"
)

// Alert is one true trigger on one object.
type Alert struct {
	Trigger    string
	ObjectKind models.Kind
	ObjectID   uint
	ProjectID  uint // 0: none (internal), admins only
	Message    string
}

// Interval reads the tick period from ALERT_INTERVAL (a Go duration), or
// DefaultInterval when unset.
func Interval(getenv func(string) string) (time.Duration, error) {
	v := getenv("ALERT_INTERVAL")
	if v == "" {
		return DefaultInterval, nil
	}
	d, err := time.ParseDuration(v)
	if err == nil && d <= 0 {
		err = errors.New("must be positive")
	}
	if err != nil {
		return 0, fmt.Errorf("ALERT_INTERVAL %q: %w", v, err)
	}
	return d, nil
}

// Run calls tick at once, then every interval until ctx ends, logging its errors.
func Run(ctx context.Context, interval time.Duration, tick func(context.Context) error) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		if err := tick(ctx); err != nil {
			slog.Error("scheduler: tick failed", "error_kind", logging.ErrorKind(err))
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// day is t's calendar day, in UTC as every date of the app.
func day(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// daysUntil counts whole days from now's day to t's: 0 on the same day,
// negative once t's day is past.
func daysUntil(now, t time.Time) int {
	return int(day(t).Sub(day(now)).Hours() / 24)
}

// ReservationTrigger is the trigger a reservation ending at to is in at now:
// Expired after to's day, NearExpiration within NearExpirationDays of it,
// else "".
func ReservationTrigger(now, to time.Time) string {
	switch d := daysUntil(now, to); {
	case d < 0:
		return Expired
	case d <= NearExpirationDays:
		return NearExpiration
	}
	return ""
}

// Due reports whether ev's advance alert is on at now: from advance_days
// before its from day until its to day is over.
func Due(now time.Time, ev models.MilestoneEvent) bool {
	return daysUntil(now, ev.From) <= ev.AdvanceDays && daysUntil(now, ev.To) >= 0
}

// Alerter evaluates the triggers against DB and delivers what is new.
type Alerter struct {
	DB     *gorm.DB
	Mailer mail.Mailer
	Now    func() time.Time
	// SNMP sends one episode notification (see RunSNMP); nil disables SNMP.
	SNMP func(ctx context.Context, episodeID uint, trigger, kind string, objectID uint, active bool) error
	// Webhook is SNMP's twin with its own episodes and queue (see RunWebhook);
	// nil disables it.
	Webhook func(ctx context.Context, episodeID uint, trigger, kind string, objectID uint, active bool) error
}

// Tick runs one check: every alert true now that has just become true goes to
// the history (models.FiredAlert), and reaches each recipient that was not
// already alerted on it, then the log forgets the alerts no longer true,
// so they alert again if they come back. Mails go through the
// models.AlertMail outbox, then the due ones are delivered.
func (al Alerter) Tick(ctx context.Context) error {
	now := al.Now()
	return errors.Join(al.alert(ctx, now), al.deliver(ctx, now), PurgeExpiredAuth(al.DB.WithContext(ctx), now))
}

// MaxMailAttempts bounds the sends of one alert mail before it is abandoned.
const MaxMailAttempts = 6

// retryDelay is the wait after attempt n (1-based): 5 min doubling, at most
// 6 h. Its minimum outlasts a send's timeout, so a claimed row is never
// claimed again while its send is still running.
func retryDelay(n int) time.Duration {
	return min(5*time.Minute<<min(n-1, 7), 6*time.Hour) // inner min: no shift overflow
}

// deliver sends the due outbox mails one at a time. Each row is claimed in its
// own transaction (attempt counted, next attempt pushed back, SKIP LOCKED) so
// concurrent instances never send it twice, and a crash mid-send retries it
// later. A row whose alert ended, or whose account was deactivated, muted mail
// or lost its role, is dropped unsent. Failures are logged by ids only.
//
// shortcut: the first failed send ends this tick's delivery (relay likely down,
// each send can take 30 s); one bad address delays the queue by a tick. Split
// by error class if that ever matters.
// shortcut: a crash after the relay accepted but before the delete resends
// that mail once (at least once delivery).
func (al Alerter) deliver(ctx context.Context, now time.Time) error {
	db := al.DB.WithContext(ctx)
	for ctx.Err() == nil {
		var m models.AlertMail
		found, exhausted := false, false
		err := db.Transaction(func(tx *gorm.DB) error {
			res := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
				Where("next_attempt_at <= ?", now).Order("id").Limit(1).Find(&m)
			if res.Error != nil || res.RowsAffected == 0 {
				return res.Error
			}
			found = true
			// The last attempt was claimed but never settled (crash, DB error): no extra send.
			if m.Attempts >= MaxMailAttempts {
				exhausted = true
				return tx.Delete(&m).Error
			}
			m.Attempts++
			// A fresh clock: a long queue can outlast the tick's now, and the lease must cover the send.
			m.NextAttemptAt = al.Now().Add(retryDelay(m.Attempts))
			return tx.Model(&m).Select("attempts", "next_attempt_at").Updates(&m).Error
		})
		if err != nil || !found {
			return err
		}
		attrs := []any{"outbox_id", m.ID, "trigger", m.Trigger, "object_kind", m.ObjectKind, "object_id", m.ObjectID, "attempt", m.Attempts}
		if exhausted {
			slog.Error("scheduler: alert mail abandoned", attrs...)
			continue
		}
		var to []models.Account
		err = recipientsQuery(db, m.ProjectID).Where("id = ? AND NOT mute_mail", m.AccountID).
			Where("EXISTS (?)", db.Model(&models.AlertLog{}).Select("1").
				Where("trigger = ? AND object_kind = ? AND object_id = ? AND account_id = ?", m.Trigger, m.ObjectKind, m.ObjectID, m.AccountID)).
			Limit(1).Find(&to).Error
		if err != nil {
			return err
		}
		if len(to) == 0 {
			if err := db.Delete(&m).Error; err != nil {
				return err
			}
			continue
		}
		if al.Mailer.Send(ctx, to[0].Email, m.Subject, m.Body) == nil {
			if err := db.Delete(&m).Error; err != nil {
				return err
			}
			continue
		}
		if m.Attempts >= MaxMailAttempts {
			slog.Error("scheduler: alert mail abandoned", attrs...)
			return db.Delete(&m).Error
		}
		slog.Warn("scheduler: alert mail failed, will retry", append(attrs, "retry_at", m.NextAttemptAt)...)
		return nil
	}
	return nil
}

// PurgeExpiredAuth deletes the sessions and login tokens expired at now: every
// auth read already requires expires_at > now, so they are dead rows.
// Invitations (models.PendingAccount) are kept.
func PurgeExpiredAuth(tx *gorm.DB, now time.Time) error {
	return errors.Join(
		tx.Where("expires_at <= ?", now).Delete(&models.Session{}).Error,
		tx.Where("expires_at <= ?", now).Delete(&models.LoginToken{}).Error,
	)
}

func (al Alerter) alert(ctx context.Context, now time.Time) error {
	return al.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Serialize the read and write of the deduplication log across ticks.
		if tx.Dialector.Name() == "postgres" {
			if err := tx.Exec("SELECT pg_advisory_xact_lock(?)", int64(0x52655261636B01)).Error; err != nil {
				return err
			}
		}
		alerts, err := Current(tx, now)
		if err != nil {
			return err
		}
		var logs []models.AlertLog
		if err := tx.Find(&logs).Error; err != nil {
			return err
		}
		sent := make(map[models.AlertLog]bool, len(logs))
		previous := map[models.AlertLog]bool{}
		for _, l := range logs {
			sent[l] = true
			l.AccountID = 0
			previous[l] = true
		}

		const batchSize = 500
		byProject := map[uint][]models.Account{}
		active := map[models.AlertLog]bool{}
		var history []models.FiredAlert
		var pending []models.AlertLog
		var notifications []models.Notification
		var mails []models.AlertMail
		for _, a := range alerts {
			key := models.AlertLog{Trigger: a.Trigger, ObjectKind: a.ObjectKind, ObjectID: a.ObjectID}
			if !previous[key] && !active[key] {
				history = append(history, models.FiredAlert{Trigger: a.Trigger, ObjectKind: a.ObjectKind, ObjectID: a.ObjectID, ProjectID: a.ProjectID, Message: a.Message, FiredAt: now})
			}
			active[key] = true
			to, ok := byProject[a.ProjectID]
			if !ok {
				var err error
				to, err = recipients(tx, a.ProjectID)
				if err != nil {
					return err
				}
				byProject[a.ProjectID] = to
			}
			for _, acc := range to {
				l := key
				l.AccountID = acc.ID
				if sent[l] {
					continue
				}
				sent[l] = true
				pending = append(pending, l)
				if !acc.MuteInApp {
					notifications = append(notifications, models.Notification{AccountID: acc.ID, Trigger: a.Trigger, ObjectKind: a.ObjectKind, ObjectID: a.ObjectID, Message: a.Message})
				}
				if !acc.MuteMail {
					mails = append(mails, models.AlertMail{Trigger: a.Trigger, ObjectKind: a.ObjectKind, ObjectID: a.ObjectID, AccountID: acc.ID,
						ProjectID: a.ProjectID, Subject: "Re::Rack alert: " + a.Trigger, Body: a.Message, NextAttemptAt: now})
				}
			}
		}
		if err := tx.CreateInBatches(&history, batchSize).Error; err != nil {
			return err
		}
		if err := tx.CreateInBatches(&pending, batchSize).Error; err != nil {
			return err
		}
		if err := tx.CreateInBatches(&notifications, batchSize).Error; err != nil {
			return err
		}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(&mails, batchSize).Error; err != nil {
			return err
		}

		for _, ch := range []channel{al.snmp(), al.webhook()} {
			if ch.send != nil {
				if err := ch.episodes(tx, active, now); err != nil {
					return err
				}
			}
		}

		var expired [][]any
		for l := range previous {
			if !active[l] {
				expired = append(expired, []any{l.Trigger, l.ObjectKind, l.ObjectID})
			}
		}
		for batch := range slices.Chunk(expired, batchSize) {
			// An ended alert's unsent mails go with its log.
			for _, m := range []any{&models.AlertLog{}, &models.AlertMail{}} {
				if err := tx.Where("(trigger, object_kind, object_id) IN ?", batch).Delete(m).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// recipients are every admin plus every holder of a project role on project
// (SPEC §11); only the admins when project is 0.
func recipients(tx *gorm.DB, project uint) ([]models.Account, error) {
	var to []models.Account
	err := recipientsQuery(tx, project).Order("id").Find(&to).Error
	return to, err
}

func recipientsQuery(tx *gorm.DB, project uint) *gorm.DB {
	return tx.Model(&models.Account{}).Where("NOT deactivated").Where("global_role = ? OR (global_role <> ? AND id IN (?))", models.RoleAdmin, models.RoleViewer,
		tx.Model(&models.ProjectMembership{}).Select("account_id").Where("project_id = ?", project))
}

// reserved are the kinds with a reservation window (SPEC §9).
var reserved = []models.Model{&models.Rack{}, &models.Server{}, &models.Equipment{}, &models.NonRackEquipment{}, &models.PowerSupply{}}

// Current lists every trigger true at now: the ongoing alerts.
func Current(tx *gorm.DB, now time.Time) ([]Alert, error) {
	var out []Alert
	for _, m := range reserved {
		var rows []struct {
			ID            uint
			Name          string
			ProjectID     *uint
			ReservationTo time.Time
		}
		if err := tx.Model(m).Where("reservation_to IS NOT NULL").Order("id").Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			trigger := ReservationTrigger(now, r.ReservationTo)
			if trigger == "" {
				continue
			}
			msg := fmt.Sprintf("%s %q: reservation ends %s, %s", m.Kind(), r.Name, day(r.ReservationTo).Format(models.DateLayout), inDays(daysUntil(now, r.ReservationTo)))
			if trigger == Expired {
				msg = fmt.Sprintf("%s %q: reservation expired on %s", m.Kind(), r.Name, day(r.ReservationTo).Format(models.DateLayout))
			}
			out = append(out, Alert{trigger, m.Kind(), r.ID, deref(r.ProjectID), msg})
		}
	}

	// An approved vm request's window: the time its "<tag>::vm" hosting is meant
	// for, alerted on the request itself, which is all that carries it.
	var vms []struct {
		ID            uint
		ProjectID     uint
		ServerID      uint
		ReservationTo time.Time
	}
	if err := tx.Model(&models.Request{}).Where("type = ? AND status = ? AND reservation_to IS NOT NULL", models.RequestVM, models.StatusApproved).
		Where("EXISTS (?)", models.VMHostingTag(tx)).Order("id").Find(&vms).Error; err != nil {
		return nil, err
	}
	for _, r := range vms {
		trigger := ReservationTrigger(now, r.ReservationTo)
		if trigger == "" {
			continue
		}
		what := fmt.Sprintf("request %d (vm hosting on server %d)", r.ID, r.ServerID)
		msg := fmt.Sprintf("%s: reservation ends %s, %s", what, day(r.ReservationTo).Format(models.DateLayout), inDays(daysUntil(now, r.ReservationTo)))
		if trigger == Expired {
			msg = fmt.Sprintf("%s: reservation expired on %s", what, day(r.ReservationTo).Format(models.DateLayout))
		}
		out = append(out, Alert{trigger, models.KindRequest, r.ID, r.ProjectID, msg})
	}

	var psus []models.PowerSupply
	if err := tx.Order("id").Find(&psus).Error; err != nil {
		return nil, err
	}
	ms := make([]models.Model, len(psus))
	for i := range psus {
		ms[i] = &psus[i]
	}
	if err := models.Annotate(tx, ms...); err != nil {
		return nil, err
	}
	for _, p := range psus {
		if p.PowerAlert {
			msg := fmt.Sprintf("power-supply %q: load %g W over its maximum %g W", p.Name, p.LoadWatts, *p.MaximumWatts)
			out = append(out, Alert{PowerAlert, models.KindPowerSupply, p.ID, deref(p.ProjectID), msg})
		}
	}

	var events []models.MilestoneEvent
	if err := tx.Order("id").Find(&events).Error; err != nil {
		return nil, err
	}
	for _, ev := range events {
		if Due(now, ev) {
			when := "under way"
			if n := daysUntil(now, ev.From); n > 0 {
				when = "starts " + inDays(n)
			}
			msg := fmt.Sprintf("milestone %q: %s to %s, %s", ev.Name, day(ev.From).Format(models.DateLayout), day(ev.To).Format(models.DateLayout), when)
			out = append(out, Alert{MilestoneDue, models.KindMilestoneEvent, ev.ID, ev.ProjectID, msg})
		}
	}
	return out, nil
}

// inDays is "today", "in 1 day" or "in n days".
func inDays(n int) string {
	if n == 0 {
		return "today"
	}
	return "in " + models.Plural(int64(n), "day")
}

func deref(p *uint) uint {
	if p == nil {
		return 0
	}
	return *p
}
