package integration

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/db"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// postgresTestDB migrates a throwaway schema on RERACK_TEST_POSTGRES (a
// PostgreSQL URL), dropped after the test; see internal/handlers/postgres_test.go.
func postgresTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("RERACK_TEST_POSTGRES")
	if dsn == "" {
		t.Skip("RERACK_TEST_POSTGRES is unset")
	}
	open := func(dsn string) *gorm.DB {
		gdb, err := gorm.Open(postgres.Open(dsn), &gorm.Config{TranslateError: true, Logger: logger.Discard})
		if err != nil {
			t.Fatal(err)
		}
		sqlDB, err := gdb.DB()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = sqlDB.Close() })
		return gdb
	}
	u, err := url.Parse(dsn)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		t.Fatal("RERACK_TEST_POSTGRES must be a PostgreSQL URL")
	}
	base := open(dsn)
	schema := "rerack_test_" + strings.ToLower(rand.Text())
	if err := base.Exec("CREATE SCHEMA " + schema).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := base.Exec("DROP SCHEMA " + schema + " CASCADE").Error; err != nil {
			t.Error(err)
		}
	})
	params := u.Query()
	params.Set("search_path", schema)
	u.RawQuery = params.Encode()
	gdb := open(u.String())
	if err := db.Migrate(gdb, models.Tables()...); err != nil {
		t.Fatal(err)
	}
	return gdb
}

func TestPostgresConcurrentPutTicket(t *testing.T) {
	gdb := postgresTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	gdb = gdb.WithContext(ctx)
	raw := gdb.Session(&gorm.Session{SkipHooks: true})
	p := models.Project{ProjectName: "one", Tag: "one"}
	if err := raw.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	req := models.Request{AccountID: 1, ProjectID: p.ID, Type: models.RequestVM, Status: models.StatusPending}
	if err := raw.Create(&req).Error; err != nil {
		t.Fatal(err)
	}
	s, err := FromEnv(env(`[{"name":"itsm","token":"` + tokA + `","project_id":` + strconv.FormatUint(uint64(p.ID), 10) + `,"scopes":["tickets:write","requests:read"]}]`))
	if err != nil {
		t.Fatal(err)
	}
	h := s.Handler(gdb)
	path := "/integrations/v1/requests/" + strconv.FormatUint(uint64(req.ID), 10) + "/ticket"

	// Hold the request row so both PUTs queue on its lock before either reads.
	hold := gdb.Begin()
	defer hold.Rollback()
	if err := hold.Clauses(clause.Locking{Strength: "UPDATE"}).Take(&models.Request{}, req.ID).Error; err != nil {
		t.Fatal(err)
	}
	codes := make([]int, 2)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Go(func() {
			ref := "INC-" + strconv.Itoa(i)
			r := httptest.NewRequest("PUT", path, strings.NewReader(`{"reference":"`+ref+`","url":"https://itsm.example/`+ref+`"}`)).WithContext(ctx)
			r.Header.Set("Authorization", "Bearer "+tokA)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, r)
			codes[i] = rec.Code
		})
	}
	for {
		var waiting int64
		// The first waiter holds the row's tuple lock and waits on our
		// transaction; the second waits on that tuple lock. Seeing it means both queued.
		if err := hold.Raw(`SELECT count(*) FROM pg_locks l JOIN pg_class c ON c.oid = l.relation
			WHERE NOT l.granted AND l.locktype = 'tuple' AND c.relname = 'requests'
			AND c.relnamespace = current_schema()::regnamespace`).Scan(&waiting).Error; err != nil {
			t.Fatal(err)
		}
		if waiting >= 1 {
			break
		}
		if ctx.Err() != nil {
			t.Fatal("PUTs never queued on the request lock")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := hold.Commit().Error; err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	slices.Sort(codes)
	if !slices.Equal(codes, []int{http.StatusCreated, http.StatusConflict}) {
		t.Fatalf("codes = %v, want one 201 and one 409", codes)
	}
	var n int64
	if err := gdb.Model(&models.RequestTicket{}).Where("request_id = ?", req.ID).Count(&n).Error; err != nil || n != 1 {
		t.Fatalf("%d tickets (%v), want 1", n, err)
	}

	// The listing shows the one link, then the ticket goes with its request.
	rec := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/integrations/v1/requests", nil)
	r.Header.Set("Authorization", "Bearer "+tokA)
	h.ServeHTTP(rec, r)
	var out struct {
		Items []struct {
			Ticket *struct{ Reference string } `json:"ticket"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || len(out.Items) != 1 || out.Items[0].Ticket == nil {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	if err := gdb.Exec("DELETE FROM requests WHERE id = ?", req.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Model(&models.RequestTicket{}).Count(&n).Error; err != nil || n != 0 {
		t.Fatalf("%d tickets after deleting the request (%v), want 0", n, err)
	}
	// The foreign key refuses a ticket for a missing request.
	orphan := models.RequestTicket{RequestID: req.ID, Reference: "INC-9", URL: "https://itsm.example/INC-9", Service: "itsm", LinkedAt: time.Now()}
	if err := gdb.Omit(clause.Associations).Create(&orphan).Error; err == nil {
		t.Fatal("ticket stored for a missing request")
	}
}
