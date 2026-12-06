// Package scheduler runs the periodic alert check of DESIGN §11: on each tick it
// evaluates the reservation, power and milestone triggers and delivers each
// newly true one to its recipients by in-app notification, mail and webhook.
package scheduler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/mail"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// NearExpirationDays is the fixed lead time of a reservation's near-expiration
// alert: from this many days before reservation_to's day up to that day itself.
const NearExpirationDays = 7

// DefaultInterval is the tick period when ALERT_INTERVAL is unset.
const DefaultInterval = 5 * time.Minute

// Triggers (DESIGN §11).
const (
	NearExpiration = "reservation-near-expiration"
	Expired        = "reservation-expired"
	PowerAlert     = "power-alert"
	MilestoneDue   = "milestone-advance"
)

// Alert is one true trigger on one object, as the webhook receives it.
type Alert struct {
	Trigger    string      `json:"trigger"`
	ObjectKind models.Kind `json:"object_kind"`
	ObjectID   uint        `json:"object_id"`
	ProjectID  uint        `json:"project_id"` // 0: none (internal), admins only
	Message    string      `json:"message"`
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
	Client *http.Client
	Now    func() time.Time
}

// Tick runs one check: every alert true now that has just become true goes to
// the history (models.FiredAlert), and reaches each recipient that was not
// already alerted on it, then the log forgets the alerts no longer true,
// so they alert again if they come back. A failed mail or webhook is
// reported in the error, not retried: the alert counts as sent.
func (al Alerter) Tick(ctx context.Context) error {
	now := al.Now()
	alerts, err := Current(al.DB, now)
	if err != nil {
		return err
	}
	var errs []error
	on := map[models.AlertLog]bool{}
	for _, a := range alerts {
		key := models.AlertLog{Trigger: a.Trigger, ObjectKind: a.ObjectKind, ObjectID: a.ObjectID}
		on[key] = true
		if err := al.record(key, a, now); err != nil {
			return err
		}
		to, err := recipients(al.DB, a.ProjectID)
		if err != nil {
			return err
		}
		for _, acc := range to {
			errs = append(errs, al.deliver(ctx, a, acc))
		}
	}
	var logs []models.AlertLog
	if err := al.DB.Find(&logs).Error; err != nil {
		return err
	}
	for _, l := range logs {
		if !on[models.AlertLog{Trigger: l.Trigger, ObjectKind: l.ObjectKind, ObjectID: l.ObjectID}] {
			errs = append(errs, al.DB.Delete(&l).Error)
		}
	}
	return errors.Join(errs...)
}

// record adds a to the alert history when it has just become true: no
// account has been alerted on it yet (no log row for its key).
func (al Alerter) record(key models.AlertLog, a Alert, now time.Time) error {
	var n int64
	if err := al.DB.Model(&models.AlertLog{}).Where(&key).Count(&n).Error; err != nil || n > 0 {
		return err
	}
	return al.DB.Create(&models.FiredAlert{Trigger: a.Trigger, ObjectKind: a.ObjectKind, ObjectID: a.ObjectID, ProjectID: a.ProjectID, Message: a.Message, FiredAt: now}).Error
}

// recipients are every admin plus every holder of a project role on project
// (DESIGN §11); only the admins when project is 0.
func recipients(tx *gorm.DB, project uint) ([]models.Account, error) {
	var to []models.Account
	err := tx.Where("global_role = ? OR (global_role <> ? AND id IN (?))", models.RoleAdmin, models.RoleViewer,
		tx.Model(&models.ProjectMembership{}).Select("account_id").Where("project_id = ?", project)).
		Order("id").Find(&to).Error
	return to, err
}

// deliver sends a to acc once: the log row and the in-app notification are
// written together, then the mail and the webhook (when acc has one) go out,
// each channel skipped when acc muted it. The log row is written either way.
func (al Alerter) deliver(ctx context.Context, a Alert, acc models.Account) error {
	sent := false
	err := al.DB.Transaction(func(tx *gorm.DB) error {
		l := models.AlertLog{Trigger: a.Trigger, ObjectKind: a.ObjectKind, ObjectID: a.ObjectID, AccountID: acc.ID}
		res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&l)
		if res.Error != nil || res.RowsAffected == 0 {
			return res.Error
		}
		sent = true
		if acc.MuteInApp {
			return nil
		}
		return tx.Create(&models.Notification{AccountID: acc.ID, Trigger: a.Trigger, ObjectKind: a.ObjectKind, ObjectID: a.ObjectID, Message: a.Message}).Error
	})
	if err != nil || !sent {
		return err
	}
	var errs []error
	if !acc.MuteMail {
		errs = append(errs, al.Mailer.Send(ctx, acc.Email, "Re::Rack alert: "+a.Trigger, a.Message))
	}
	if acc.WebhookURL != "" && !acc.MuteWebhook {
		errs = append(errs, al.webhook(ctx, acc.WebhookURL, a))
	}
	return errors.Join(errs...)
}

// ponytail: one POST, no retry or backoff; queue failed deliveries if a
// receiver turns out to be flaky.
func (al Alerter) webhook(ctx context.Context, url string, a Alert) error {
	body, _ := json.Marshal(a) // plain strings and numbers: never fails
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("webhook %s: %w", url, err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := al.Client.Do(req)
	if err != nil {
		return fmt.Errorf("webhook %s: %w", url, err)
	}
	resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("webhook %s: %s", url, resp.Status)
	}
	return nil
}

// reserved are the kinds with a reservation window (DESIGN §9).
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
			msg := fmt.Sprintf("%s %q: reservation ends %s, in %d day(s)", m.Kind(), r.Name, day(r.ReservationTo).Format(models.DateLayout), daysUntil(now, r.ReservationTo))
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
		Order("id").Find(&vms).Error; err != nil {
		return nil, err
	}
	for _, r := range vms {
		trigger := ReservationTrigger(now, r.ReservationTo)
		if trigger == "" {
			continue
		}
		what := fmt.Sprintf("request %d (vm hosting on server %d)", r.ID, r.ServerID)
		msg := fmt.Sprintf("%s: reservation ends %s, in %d day(s)", what, day(r.ReservationTo).Format(models.DateLayout), daysUntil(now, r.ReservationTo))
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
			msg := fmt.Sprintf("milestone %q: %s to %s, starts in %d day(s)", ev.Name, day(ev.From).Format(models.DateLayout), day(ev.To).Format(models.DateLayout), max(daysUntil(now, ev.From), 0))
			out = append(out, Alert{MilestoneDue, models.KindMilestoneEvent, ev.ID, ev.ProjectID, msg})
		}
	}
	return out, nil
}

func deref(p *uint) uint {
	if p == nil {
		return 0
	}
	return *p
}
