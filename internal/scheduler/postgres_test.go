package scheduler

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// slowMailer records sends and takes a moment, so concurrent deliveries overlap.
type slowMailer struct{ fakeMailer }

func (s *slowMailer) Send(ctx context.Context, to, subject, body string) error {
	time.Sleep(5 * time.Millisecond)
	return s.fakeMailer.Send(ctx, to, subject, body)
}

// TestPostgresConcurrentDelivery: two instances draining the same outbox send
// each mail exactly once (SKIP LOCKED claim), on the PostgreSQL named by
// RERACK_TEST_POSTGRES, in a fresh schema.
func TestPostgresConcurrentDelivery(t *testing.T) {
	dsn := os.Getenv("RERACK_TEST_POSTGRES")
	if dsn == "" {
		t.Skip("RERACK_TEST_POSTGRES is unset")
	}
	u, err := url.Parse(dsn)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		t.Fatal("RERACK_TEST_POSTGRES must be a PostgreSQL URL")
	}
	open := func(dsn string) *gorm.DB {
		gdb, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Discard})
		if err != nil {
			t.Fatal(err)
		}
		sqlDB, _ := gdb.DB()
		t.Cleanup(func() { _ = sqlDB.Close() })
		return gdb
	}
	base := open(dsn)
	schema := "rerack_test_" + strings.ToLower(rand.Text())
	if err := base.Exec("CREATE SCHEMA " + schema).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { base.Exec("DROP SCHEMA " + schema + " CASCADE") })
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	gdb := open(u.String())
	if err := gdb.AutoMigrate(models.Tables()...); err != nil {
		t.Fatal(err)
	}

	const n = 40
	for i := range n {
		acc := models.Account{Email: fmt.Sprintf("admin%d@example.com", i), GlobalRole: models.RoleAdmin}
		if err := gdb.Create(&acc).Error; err != nil {
			t.Fatal(err)
		}
		key := models.AlertLog{Trigger: Expired, ObjectKind: models.KindServer, ObjectID: 1, AccountID: acc.ID}
		mail := models.AlertMail{Trigger: Expired, ObjectKind: models.KindServer, ObjectID: 1, AccountID: acc.ID, Subject: "s", Body: "b", NextAttemptAt: now}
		if err := gdb.Create(&key).Error; err != nil {
			t.Fatal(err)
		}
		if err := gdb.Create(&mail).Error; err != nil {
			t.Fatal(err)
		}
	}
	mailers := []*slowMailer{{}, {}}
	var wg sync.WaitGroup
	errs := make([]error, len(mailers))
	for i, m := range mailers {
		wg.Go(func() {
			errs[i] = Alerter{DB: gdb, Mailer: m, Now: func() time.Time { return now }}.deliver(context.Background(), now)
		})
	}
	wg.Wait()
	seen := map[string]int{}
	for i, m := range mailers {
		if errs[i] != nil {
			t.Fatal(errs[i])
		}
		for _, s := range m.sent {
			seen[s.to]++
		}
	}
	var left int64
	gdb.Model(&models.AlertMail{}).Count(&left)
	if len(seen) != n || left != 0 {
		t.Fatalf("%d distinct recipients, %d left, want %d and 0", len(seen), left, n)
	}
	for to, c := range seen {
		if c != 1 {
			t.Errorf("%s mailed %d times", to, c)
		}
	}
}
