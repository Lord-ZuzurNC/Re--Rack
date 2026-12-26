package scheduler

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/gorm"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

type snmpCall struct {
	episode       uint
	trigger, kind string
	object        uint
	active        bool
}

type snmpRecorder struct {
	mu    sync.Mutex
	calls []snmpCall
	err   error
}

func (r *snmpRecorder) send(_ context.Context, episode uint, trigger, kind string, object uint, active bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, snmpCall{episode, trigger, kind, object, active})
	return r.err
}

func (w *world) snmp() *snmpRecorder {
	rec := &snmpRecorder{}
	w.al.SNMP = rec.send
	return rec
}

func (w *world) mustSendSNMP() {
	w.t.Helper()
	if err := w.al.sendSNMP(context.Background()); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) pending() (int64, int64) {
	w.t.Helper()
	mails, traps, err := Pending(context.Background(), w.db)
	if err != nil {
		w.t.Fatal(err)
	}
	return mails, traps
}

func (w *world) episodes() []models.SNMPEpisode {
	var eps []models.SNMPEpisode
	w.db.Order("id").Find(&eps)
	return eps
}

// TestSNMPEpisodes: one open per episode however many ticks, no recipient
// needed, a close when the object is deleted, and a fresh episode when the
// alert comes back.
func TestSNMPEpisodes(t *testing.T) {
	w := newWorld(t)
	rec := w.snmp()
	w.db.Model(&models.Account{}).Where("1 = 1").Update("deactivated", true) // nobody to alert
	s := w.server("gone", pid(w.pa), ptime(days(-1)), nil)
	w.mustTick()
	w.mustTick()
	eps := w.episodes()
	if _, traps := w.pending(); traps != 1 || len(eps) != 1 {
		t.Fatalf("%d traps, episodes %v, want 1 and 1", traps, eps)
	}
	ep := eps[0].ID
	w.mustSendSNMP()
	w.mustTick()
	open := snmpCall{ep, Expired, "server", s.ID, true}
	if _, traps := w.pending(); traps != 0 || !slices.Equal(rec.calls, []snmpCall{open}) {
		t.Fatalf("%d traps, calls %v", traps, rec.calls)
	}

	if err := w.db.Delete(s).Error; err != nil {
		t.Fatal(err)
	}
	w.mustTick()
	w.mustTick()
	w.mustSendSNMP()
	closed := open
	closed.active = false
	if _, traps := w.pending(); traps != 0 || len(w.episodes()) != 0 || !slices.Equal(rec.calls, []snmpCall{open, closed}) {
		t.Fatalf("%d traps, episodes %v, calls %v", traps, w.episodes(), rec.calls)
	}

	w.server("again", nil, ptime(days(-1)), nil)
	w.mustTick()
	if eps := w.episodes(); len(eps) != 1 || eps[0].ID == ep {
		t.Errorf("episodes %v, want one new", eps)
	}
}

// TestSNMPWriteFailure: a failed trap write fails the tick and rolls back the
// whole alert transaction, so the next tick fires the alert again.
func TestSNMPWriteFailure(t *testing.T) {
	w := newWorld(t)
	w.snmp()
	fail := true
	if err := w.db.Callback().Create().Before("gorm:create").Register("test:fail_snmp_traps", func(db *gorm.DB) {
		if fail && db.Statement.Table == "snmp_traps" {
			db.AddError(errors.New("trap write failed"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	w.server("gone", pid(w.pa), ptime(days(-1)), nil)
	if err := w.tick(); err == nil {
		t.Fatal("tick: no error")
	}
	var fired, logs int64
	w.db.Model(&models.FiredAlert{}).Count(&fired)
	w.db.Model(&models.AlertLog{}).Count(&logs)
	if _, traps := w.pending(); traps != 0 || fired != 0 || logs != 0 || len(w.episodes()) != 0 {
		t.Fatalf("committed: %d traps, %d fired, %d logs, episodes %v", traps, fired, logs, w.episodes())
	}
	fail = false
	w.mustTick()
	if _, traps := w.pending(); traps != 1 || len(w.episodes()) != 1 {
		t.Errorf("retry: %d traps, episodes %v", traps, w.episodes())
	}
}

// TestSNMPOrderAndRetries: a failed open is retried after its delay, holds
// back its close until then, and the log carries ids, never the error text.
func TestSNMPOrderAndRetries(t *testing.T) {
	logs := captureSlog(t)
	w := newWorld(t)
	rec := w.snmp()
	clock := now
	w.al.Now = func() time.Time { return clock }
	s := w.server("near", pid(w.pa), ptime(days(3)), nil)
	w.mustTick()
	rec.err = errors.New("timeout to 192.0.2.7 community s3cret")
	w.mustSendSNMP()
	var tr models.SNMPTrap
	w.db.First(&tr)
	if tr.Attempts != 1 || !tr.NextAttemptAt.Equal(now.Add(retryDelay(1))) {
		t.Errorf("trap = %d attempts, next %v", tr.Attempts, tr.NextAttemptAt)
	}
	if err := w.db.Model(s).Update("reservation_to", nil).Error; err != nil {
		t.Fatal(err)
	}
	w.mustTick()
	w.mustSendSNMP() // open not due, close held back
	if _, traps := w.pending(); traps != 2 || len(rec.calls) != 1 {
		t.Fatalf("%d traps, %d calls, want 2 and 1", traps, len(rec.calls))
	}
	got := logs.String()
	if !strings.Contains(got, "snmp trap failed, will retry") || !strings.Contains(got, "error_kind=") || strings.Contains(got, "192.0.2.7") || strings.Contains(got, "s3cret") {
		t.Errorf("log = %q", got)
	}

	clock = clock.Add(retryDelay(1))
	rec.err = nil
	w.mustSendSNMP()
	ep := tr.EpisodeID
	want := []snmpCall{{ep, NearExpiration, "server", s.ID, true}, {ep, NearExpiration, "server", s.ID, true}, {ep, NearExpiration, "server", s.ID, false}}
	if _, traps := w.pending(); traps != 0 || !slices.Equal(rec.calls, want) {
		t.Errorf("%d traps, calls %v", traps, rec.calls)
	}
}

// TestSNMPAbandoned: a trap failing MaxSNMPAttempts times, at growing
// intervals, is dropped and reported once; one whose last attempt was claimed
// but never settled is dropped unsent.
func TestSNMPAbandoned(t *testing.T) {
	logs := captureSlog(t)
	w := newWorld(t)
	rec := w.snmp()
	rec.err = errors.New("down")
	clock := now
	w.al.Now = func() time.Time { return clock }
	w.server("gone", nil, ptime(days(-1)), nil)
	w.mustTick()
	for i := range MaxSNMPAttempts {
		if len(rec.calls) != i {
			t.Fatalf("round %d: %d calls", i, len(rec.calls))
		}
		w.mustSendSNMP()
		clock = clock.Add(retryDelay(i + 1))
	}
	// Dropped by the 6th failure itself, not by a later claim.
	if _, traps := w.pending(); traps != 0 || len(rec.calls) != MaxSNMPAttempts || strings.Count(logs.String(), "snmp trap abandoned") != 1 {
		t.Fatalf("%d traps, %d calls, log %q", traps, len(rec.calls), logs.String())
	}

	w.mustCreate(&models.SNMPTrap{EpisodeID: 99, Trigger: Expired, ObjectKind: models.KindServer, ObjectID: 1, Attempts: MaxSNMPAttempts, NextAttemptAt: clock})
	w.mustSendSNMP()
	if _, traps := w.pending(); traps != 0 || len(rec.calls) != MaxSNMPAttempts || strings.Count(logs.String(), "snmp trap abandoned") != 2 {
		t.Errorf("exhausted claim: %d traps, %d calls", traps, len(rec.calls))
	}
}

// TestSNMPDisabled: with no SNMP func the tick keeps no episode, queues no
// trap, and RunSNMP returns at once.
func TestSNMPDisabled(t *testing.T) {
	w := newWorld(t)
	w.server("gone", pid(w.pa), ptime(days(-1)), nil)
	w.mustTick()
	if _, traps := w.pending(); traps != 0 || len(w.episodes()) != 0 {
		t.Errorf("disabled: %d traps, episodes %v", traps, w.episodes())
	}
	w.runSNMP(context.Background())
}

// runSNMP fails the test unless RunSNMP(ctx) returns within a second; on
// timeout it cancels the worker and waits for it before failing.
func (w *world) runSNMP(parent context.Context) {
	w.t.Helper()
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	done := make(chan struct{})
	go func() {
		w.al.RunSNMP(ctx)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		cancel()
		<-done
		w.t.Fatal("RunSNMP did not return")
	}
}

// TestRunSNMP: the worker sends at once and stops with its context.
func TestRunSNMP(t *testing.T) {
	w := newWorld(t)
	rec := w.snmp()
	w.server("gone", pid(w.pa), ptime(days(-1)), nil)
	w.mustTick()
	ctx, cancel := context.WithCancel(context.Background())
	w.al.SNMP = func(ctx context.Context, ep uint, trigger, kind string, obj uint, active bool) error {
		cancel()
		return rec.send(ctx, ep, trigger, kind, obj, active)
	}
	w.runSNMP(ctx)
	if len(rec.calls) != 1 {
		t.Errorf("%d calls, want 1", len(rec.calls))
	}
}

// TestPending counts both queues and fails with the database.
func TestPending(t *testing.T) {
	w := newWorld(t)
	w.queue(0)
	w.mustCreate(&models.SNMPTrap{EpisodeID: 1, Active: true, Trigger: Expired, ObjectKind: models.KindServer, ObjectID: 1, NextAttemptAt: now},
		&models.SNMPTrap{EpisodeID: 1, Trigger: Expired, ObjectKind: models.KindServer, ObjectID: 1, NextAttemptAt: now})
	if mails, traps := w.pending(); mails != 1 || traps != 2 {
		t.Errorf("pending = %d, %d; want 1, 2", mails, traps)
	}
	sqlDB, _ := w.db.DB()
	sqlDB.Close()
	if _, _, err := Pending(context.Background(), w.db); err == nil {
		t.Error("closed db: no error")
	}
}
