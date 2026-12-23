// Package scheduler runs the periodic alert check of SPEC §11: on each tick it
// evaluates the reservation, power and milestone triggers and delivers each
// newly true one to its recipients by in-app notification and mail.
package scheduler

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"time"

	"gorm.io/gorm"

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
			log.Printf("scheduler: %v", err)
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
}

// Tick runs one check: every alert true now that has just become true goes to
// the history (models.FiredAlert), and reaches each recipient that was not
// already alerted on it, then the log forgets the alerts no longer true,
// so they alert again if they come back. A failed mail is
// reported in the error, not retried: the alert counts as sent.
func (al Alerter) Tick(ctx context.Context) error {
	now := al.Now()
	return errors.Join(al.alert(ctx, now), PurgeExpiredAuth(al.DB.WithContext(ctx), now))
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
	type outgoing struct {
		to, subject, body string
	}
	var mails []outgoing
	err := al.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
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
					mails = append(mails, outgoing{acc.Email, "Re::Rack alert: " + a.Trigger, a.Message})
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

		var expired [][]any
		for l := range previous {
			if !active[l] {
				expired = append(expired, []any{l.Trigger, l.ObjectKind, l.ObjectID})
			}
		}
		for batch := range slices.Chunk(expired, batchSize) {
			if err := tx.Where("(trigger, object_kind, object_id) IN ?", batch).Delete(&models.AlertLog{}).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	var errs []error
	for _, m := range mails {
		if err := al.Mailer.Send(ctx, m.to, m.subject, m.body); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// recipients are every admin plus every holder of a project role on project
// (SPEC §11); only the admins when project is 0.
func recipients(tx *gorm.DB, project uint) ([]models.Account, error) {
	var to []models.Account
	err := tx.Where("NOT deactivated").Where("global_role = ? OR (global_role <> ? AND id IN (?))", models.RoleAdmin, models.RoleViewer,
		tx.Model(&models.ProjectMembership{}).Select("account_id").Where("project_id = ?", project)).
		Order("id").Find(&to).Error
	return to, err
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
