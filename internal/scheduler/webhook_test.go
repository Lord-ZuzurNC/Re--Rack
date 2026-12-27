package scheduler

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

func (w *world) webhook() *snmpRecorder {
	rec := &snmpRecorder{}
	w.al.Webhook = rec.send
	return rec
}

func (w *world) mustSendWebhook() {
	w.t.Helper()
	if err := w.al.sendWebhook(context.Background()); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) webhookPending() int64 {
	w.t.Helper()
	n, err := WebhookPending(context.Background(), w.db)
	if err != nil {
		w.t.Fatal(err)
	}
	return n
}

func (w *world) webhookEpisodes() []models.WebhookEpisode {
	var eps []models.WebhookEpisode
	w.db.Order("id").Find(&eps)
	return eps
}

// TestWebhookOnly: webhooks alone open and close their episode, in order,
// and leave the SNMP tables untouched.
func TestWebhookOnly(t *testing.T) {
	w := newWorld(t)
	rec := w.webhook()
	s := w.server("gone", pid(w.pa), ptime(days(-1)), nil)
	w.mustTick()
	w.mustTick()
	eps := w.webhookEpisodes()
	if n := w.webhookPending(); n != 1 || len(eps) != 1 {
		t.Fatalf("%d webhooks, episodes %v, want 1 and 1", n, eps)
	}
	if err := w.db.Delete(s).Error; err != nil {
		t.Fatal(err)
	}
	w.mustTick()
	w.mustSendWebhook()
	open := snmpCall{eps[0].ID, Expired, "server", s.ID, true}
	closed := open
	closed.active = false
	if n := w.webhookPending(); n != 0 || len(w.webhookEpisodes()) != 0 || !slices.Equal(rec.calls, []snmpCall{open, closed}) {
		t.Fatalf("%d webhooks, episodes %v, calls %v", n, w.webhookEpisodes(), rec.calls)
	}
	if _, traps := w.pending(); traps != 0 || len(w.episodes()) != 0 {
		t.Errorf("snmp: %d traps, episodes %v, want none", traps, w.episodes())
	}
}

// TestChannelsIndependent: with both channels on, each keeps its own queue;
// SNMP down neither blocks nor duplicates webhooks, and recovers on its own
// with its open before its close.
func TestChannelsIndependent(t *testing.T) {
	logs := captureSlog(t)
	w := newWorld(t)
	snmp, hook := w.snmp(), w.webhook()
	clock := now
	w.al.Now = func() time.Time { return clock }
	s := w.server("near", pid(w.pa), ptime(days(3)), nil)
	w.mustTick()
	snmp.err = errors.New("down")
	w.mustSendSNMP()
	w.mustSendWebhook()
	if err := w.db.Model(s).Update("reservation_to", nil).Error; err != nil {
		t.Fatal(err)
	}
	w.mustTick()
	w.mustSendSNMP() // open not due yet, close held back
	w.mustSendWebhook()
	hep, sep := w.webhookEpisodes(), w.episodes()
	if _, traps := w.pending(); traps != 2 || w.webhookPending() != 0 || len(hep) != 0 || len(sep) != 0 {
		t.Fatalf("%d traps, %d webhooks, episodes %v %v", traps, w.webhookPending(), sep, hep)
	}
	if len(hook.calls) != 2 || !hook.calls[0].active || hook.calls[1].active || len(snmp.calls) != 1 {
		t.Fatalf("webhook calls %v, snmp calls %v", hook.calls, snmp.calls)
	}
	if !strings.Contains(logs.String(), "snmp trap failed, will retry") || strings.Contains(logs.String(), "webhook trap failed") {
		t.Errorf("log = %q", logs.String())
	}

	clock = clock.Add(retryDelay(1))
	snmp.err = nil
	w.mustSendSNMP()
	w.mustSendWebhook()
	if _, traps := w.pending(); traps != 0 || len(snmp.calls) != 3 || !snmp.calls[1].active || snmp.calls[2].active || len(hook.calls) != 2 {
		t.Errorf("%d traps, snmp calls %v, webhook calls %v", traps, snmp.calls, hook.calls)
	}
}

// TestWebhookEnabledMidAlert: a webhook switched on while an alert is
// already true opens its episode on the next tick, without a second SNMP
// open, and closes with SNMP.
func TestWebhookEnabledMidAlert(t *testing.T) {
	w := newWorld(t)
	snmp := w.snmp()
	s := w.server("gone", pid(w.pa), ptime(days(-1)), nil)
	w.mustTick()
	w.mustSendSNMP()
	hook := w.webhook()
	w.mustTick()
	w.mustSendSNMP()
	w.mustSendWebhook()
	if len(snmp.calls) != 1 || len(hook.calls) != 1 || !hook.calls[0].active || hook.calls[0].object != s.ID {
		t.Fatalf("snmp calls %v, webhook calls %v", snmp.calls, hook.calls)
	}
	if err := w.db.Delete(s).Error; err != nil {
		t.Fatal(err)
	}
	w.mustTick()
	w.mustSendSNMP()
	w.mustSendWebhook()
	if len(snmp.calls) != 2 || snmp.calls[1].active || len(hook.calls) != 2 || hook.calls[1].active {
		t.Errorf("snmp calls %v, webhook calls %v", snmp.calls, hook.calls)
	}
}

// TestWebhookAbandoned: retries at growing intervals, then one abandon logged
// under the webhook's name; SNMP's queue stays empty.
func TestWebhookAbandoned(t *testing.T) {
	logs := captureSlog(t)
	w := newWorld(t)
	rec := w.webhook()
	rec.err = errors.New("down")
	clock := now
	w.al.Now = func() time.Time { return clock }
	w.server("gone", nil, ptime(days(-1)), nil)
	w.mustTick()
	for i := range MaxSNMPAttempts {
		w.mustSendWebhook()
		w.mustSendWebhook() // not due again yet
		if len(rec.calls) != i+1 {
			t.Fatalf("round %d: %d calls", i, len(rec.calls))
		}
		clock = clock.Add(retryDelay(i + 1))
	}
	got := logs.String()
	if w.webhookPending() != 0 || strings.Count(got, "webhook trap abandoned") != 1 || strings.Count(got, "webhook trap failed, will retry") != MaxSNMPAttempts-1 || strings.Contains(got, "snmp trap") {
		t.Fatalf("%d webhooks, log %q", w.webhookPending(), got)
	}

	w.mustCreate(&models.WebhookTrap{EpisodeID: 99, Trigger: Expired, ObjectKind: models.KindServer, ObjectID: 1, Attempts: MaxSNMPAttempts, NextAttemptAt: clock})
	w.mustSendWebhook()
	if w.webhookPending() != 0 || len(rec.calls) != MaxSNMPAttempts || strings.Count(logs.String(), "webhook trap abandoned") != 2 {
		t.Errorf("exhausted claim: %d webhooks, %d calls", w.webhookPending(), len(rec.calls))
	}
}

// TestRunWebhook: disabled returns at once without queueing; enabled sends at
// once and stops with its context, SNMP disabled staying idle.
func TestRunWebhook(t *testing.T) {
	w := newWorld(t)
	w.server("gone", pid(w.pa), ptime(days(-1)), nil)
	w.mustTick()
	if w.webhookPending() != 0 || len(w.webhookEpisodes()) != 0 {
		t.Fatalf("disabled: %d webhooks", w.webhookPending())
	}
	w.runWebhook(context.Background())

	rec := w.webhook()
	w.mustTick()
	ctx, cancel := context.WithCancel(context.Background())
	w.al.Webhook = func(ctx context.Context, ep uint, trigger, kind string, obj uint, active bool) error {
		cancel()
		return rec.send(ctx, ep, trigger, kind, obj, active)
	}
	w.runWebhook(ctx)
	if len(rec.calls) != 1 {
		t.Errorf("%d calls, want 1", len(rec.calls))
	}
	w.runSNMP(context.Background())
}

func (w *world) runWebhook(parent context.Context) {
	w.t.Helper()
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	done := make(chan struct{})
	go func() {
		w.al.RunWebhook(ctx)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		cancel()
		<-done
		w.t.Fatal("RunWebhook did not return")
	}
}

// TestWebhookPending counts only webhook rows and fails with the database.
func TestWebhookPending(t *testing.T) {
	w := newWorld(t)
	w.mustCreate(&models.SNMPTrap{EpisodeID: 1, Active: true, Trigger: Expired, ObjectKind: models.KindServer, ObjectID: 1, NextAttemptAt: now},
		&models.WebhookTrap{EpisodeID: 1, Active: true, Trigger: Expired, ObjectKind: models.KindServer, ObjectID: 1, NextAttemptAt: now},
		&models.WebhookTrap{EpisodeID: 1, Trigger: Expired, ObjectKind: models.KindServer, ObjectID: 1, NextAttemptAt: now})
	if n := w.webhookPending(); n != 2 {
		t.Errorf("webhook pending = %d, want 2", n)
	}
	if _, traps := w.pending(); traps != 1 {
		t.Errorf("snmp pending = %d, want 1", traps)
	}
	sqlDB, _ := w.db.DB()
	sqlDB.Close()
	if _, err := WebhookPending(context.Background(), w.db); err == nil {
		t.Error("closed db: no error")
	}
}

// TestWebhookMigrationKeepsSNMP: adding the webhook tables to a schema that
// already holds SNMP rows keeps them, and migrating again is a no-op.
func TestWebhookMigrationKeepsSNMP(t *testing.T) {
	w := newWorld(t)
	w.mustCreate(&models.SNMPEpisode{Trigger: Expired, ObjectKind: models.KindServer, ObjectID: 1},
		&models.SNMPTrap{EpisodeID: 1, Active: true, Trigger: Expired, ObjectKind: models.KindServer, ObjectID: 1, NextAttemptAt: now})
	if err := w.db.Migrator().DropTable(&models.WebhookEpisode{}, &models.WebhookTrap{}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := w.db.AutoMigrate(models.Tables()...); err != nil {
			t.Fatal(err)
		}
	}
	if _, traps := w.pending(); traps != 1 || len(w.episodes()) != 1 || w.webhookPending() != 0 {
		t.Errorf("after migration: %d traps, episodes %v, %d webhooks", traps, w.episodes(), w.webhookPending())
	}
}
