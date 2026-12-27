package scheduler

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/logging"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// SNMP worker settings, shared by the webhook worker. SNMPTimeout stays far
// below retryDelay(1), so a claimed trap is never claimed again while its
// send is still running.
const (
	SNMPPoll        = 30 * time.Second
	SNMPTimeout     = 30 * time.Second
	MaxSNMPAttempts = 6
)

// channel is one durable episode notifier: SNMP, or the webhook, which keeps
// the same rows (models.SNMPEpisode, models.SNMPTrap) in its own tables.
type channel struct {
	name, episodeTable, trapTable string
	send                          func(ctx context.Context, episodeID uint, trigger, kind string, objectID uint, active bool) error
}

func (al Alerter) snmp() channel {
	return channel{"snmp", "snmp_episodes", "snmp_traps", al.SNMP}
}

func (al Alerter) webhook() channel {
	return channel{"webhook", "webhook_episodes", "webhook_traps", al.Webhook}
}

// episodes opens an episode, and queues its open trap, for each active alert
// without one, and closes (deletes, queues the close trap) each episode whose
// alert ended, its object deleted included. Recipients play no part. It runs
// inside alert's serialized transaction; a channel enabled mid-alert opens
// its episodes on its first tick.
func (ch channel) episodes(tx *gorm.DB, active map[models.AlertLog]bool, now time.Time) error {
	var eps []models.SNMPEpisode
	if err := tx.Table(ch.episodeTable).Find(&eps).Error; err != nil {
		return err
	}
	open := make(map[models.AlertLog]bool, len(eps))
	var traps []models.SNMPTrap
	var closed []uint
	for _, e := range eps {
		key := models.AlertLog{Trigger: e.Trigger, ObjectKind: e.ObjectKind, ObjectID: e.ObjectID}
		open[key] = true
		if !active[key] {
			closed = append(closed, e.ID)
			traps = append(traps, models.SNMPTrap{EpisodeID: e.ID, Trigger: e.Trigger, ObjectKind: e.ObjectKind, ObjectID: e.ObjectID, NextAttemptAt: now})
		}
	}
	var fresh []models.SNMPEpisode
	for key := range active {
		if !open[key] {
			fresh = append(fresh, models.SNMPEpisode{Trigger: key.Trigger, ObjectKind: key.ObjectKind, ObjectID: key.ObjectID})
		}
	}
	slices.SortFunc(fresh, func(a, b models.SNMPEpisode) int {
		return cmp.Or(cmp.Compare(a.Trigger, b.Trigger), cmp.Compare(a.ObjectKind, b.ObjectKind), cmp.Compare(a.ObjectID, b.ObjectID))
	})
	const batchSize = 500
	if err := tx.Table(ch.episodeTable).CreateInBatches(&fresh, batchSize).Error; err != nil {
		return err
	}
	for _, e := range fresh {
		traps = append(traps, models.SNMPTrap{EpisodeID: e.ID, Active: true, Trigger: e.Trigger, ObjectKind: e.ObjectKind, ObjectID: e.ObjectID, NextAttemptAt: now})
	}
	for batch := range slices.Chunk(closed, batchSize) {
		if err := tx.Table(ch.episodeTable).Delete(&models.SNMPEpisode{}, batch).Error; err != nil {
			return err
		}
	}
	return tx.Table(ch.trapTable).Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(&traps, batchSize).Error
}

// RunSNMP delivers the queued SNMP traps every SNMPPoll until ctx ends, apart
// from Tick so a slow receiver never delays alerting. It returns at once when
// SNMP is nil (disabled).
func (al *Alerter) RunSNMP(ctx context.Context) {
	if al.SNMP == nil {
		return
	}
	Run(ctx, SNMPPoll, al.sendSNMP)
}

// RunWebhook is RunSNMP for the webhook channel: same settings, its own
// queue, so neither channel's outage delays the other.
func (al *Alerter) RunWebhook(ctx context.Context) {
	if al.Webhook == nil {
		return
	}
	Run(ctx, SNMPPoll, al.sendWebhook)
}

func (al *Alerter) sendSNMP(ctx context.Context) error { return al.drain(ctx, al.snmp()) }

func (al *Alerter) sendWebhook(ctx context.Context) error { return al.drain(ctx, al.webhook()) }

// drain sends ch's due traps oldest first, each claimed like a mail (see
// deliver): attempt counted and lease taken in its own SKIP LOCKED
// transaction, so concurrent instances never send one twice. A trap waits
// while an older one of its episode is queued, so a close never overtakes its
// open. Failures are logged by ids and error kind only.
//
// shortcut: the first failure ends this round (receiver likely down); a
// failing open also holds back only its own close.
func (al *Alerter) drain(ctx context.Context, ch channel) error {
	db := al.DB.WithContext(ctx)
	t := ch.trapTable
	for ctx.Err() == nil {
		var tr models.SNMPTrap
		found, exhausted := false, false
		err := db.Transaction(func(tx *gorm.DB) error {
			res := tx.Table(t).Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
				Where("next_attempt_at <= ?", al.Now()).
				Where("NOT EXISTS (SELECT 1 FROM " + t + " o WHERE o.episode_id = " + t + ".episode_id AND o.id < " + t + ".id)").
				Order("id").Limit(1).Find(&tr)
			if res.Error != nil || res.RowsAffected == 0 {
				return res.Error
			}
			found = true
			if tr.Attempts >= MaxSNMPAttempts { // last attempt claimed but never settled
				exhausted = true
				return tx.Table(t).Delete(&tr).Error
			}
			tr.Attempts++
			tr.NextAttemptAt = al.Now().Add(retryDelay(tr.Attempts))
			return tx.Table(t).Model(&tr).Select("attempts", "next_attempt_at").Updates(&tr).Error
		})
		if err != nil || !found {
			return err
		}
		attrs := []any{"trap_id", tr.ID, "episode_id", tr.EpisodeID, "active", tr.Active, "trigger", tr.Trigger, "object_kind", tr.ObjectKind, "object_id", tr.ObjectID, "attempt", tr.Attempts}
		if exhausted {
			slog.Error("scheduler: "+ch.name+" trap abandoned", attrs...)
			continue
		}
		sctx, cancel := context.WithTimeout(ctx, SNMPTimeout)
		err = ch.send(sctx, tr.EpisodeID, tr.Trigger, string(tr.ObjectKind), tr.ObjectID, tr.Active)
		cancel()
		if err == nil {
			if err := db.Table(t).Delete(&tr).Error; err != nil {
				return err
			}
			continue
		}
		attrs = append(attrs, "error_kind", logging.ErrorKind(err))
		if tr.Attempts >= MaxSNMPAttempts {
			slog.Error("scheduler: "+ch.name+" trap abandoned", attrs...)
			return db.Table(t).Delete(&tr).Error
		}
		slog.Warn("scheduler: "+ch.name+" trap failed, will retry", append(attrs, "retry_at", tr.NextAttemptAt)...)
		return nil
	}
	return nil
}

// Pending counts the alert mails and SNMP traps waiting for delivery, due or
// waiting to retry.
func Pending(ctx context.Context, db *gorm.DB) (mails, traps int64, err error) {
	db = db.WithContext(ctx)
	err = errors.Join(
		db.Model(&models.AlertMail{}).Count(&mails).Error,
		db.Model(&models.SNMPTrap{}).Count(&traps).Error,
	)
	return mails, traps, err
}

// WebhookPending counts the webhook notifications waiting for delivery, due
// or waiting to retry.
func WebhookPending(ctx context.Context, db *gorm.DB) (int64, error) {
	var n int64
	err := db.WithContext(ctx).Model(&models.WebhookTrap{}).Count(&n).Error
	return n, err
}
