package handlers

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/db"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// A fresh schema per test keeps concurrency tests isolated on the PostgreSQL
// instance named by RERACK_TEST_POSTGRES (a PostgreSQL URL).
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
	if err := db.MigrateBuildingNames(gdb); err != nil {
		t.Fatal(err)
	}
	return gdb
}

func TestPostgresConcurrentLastAdmin(t *testing.T) {
	gdb := postgresTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	gdb = gdb.WithContext(ctx)
	first := models.Account{Email: "first@example.com", GlobalRole: models.RoleAdmin}
	last := models.Account{Email: "last@example.com", GlobalRole: models.RoleAdmin}
	if err := gdb.Create(&[]*models.Account{&first, &last}).Error; err != nil {
		t.Fatal(err)
	}

	// Demote one admin but keep the write uncommitted. Deleting the other has
	// to wait for this transaction before it can count.
	tx := gdb.Begin()
	defer tx.Rollback()
	first.GlobalRole = models.RoleTech
	if err := first.Check(tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Save(&first).Error; err != nil {
		t.Fatal(err)
	}
	result := make(chan error, 1)
	started := make(chan int, 1)
	go func() {
		result <- gdb.Transaction(func(other *gorm.DB) error {
			var pid int
			if err := other.Raw("SELECT pg_backend_pid()").Scan(&pid).Error; err != nil {
				return err
			}
			started <- pid
			return other.Delete(&last).Error
		})
	}()
	var pid int
	select {
	case pid = <-started:
	case err := <-result:
		t.Fatalf("delete could not start: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	for {
		select {
		case err := <-result:
			t.Fatalf("delete finished before the demotion committed: %v", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		default:
		}
		var waiting bool
		if err := gdb.Raw("SELECT EXISTS (SELECT 1 FROM pg_locks WHERE pid = ? AND NOT granted)", pid).Scan(&waiting).Error; err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := tx.Commit().Error; err != nil {
		t.Fatal(err)
	}
	if err := <-result; !errors.Is(err, models.ErrConflict) || !strings.Contains(err.Error(), "last active admin") {
		t.Fatalf("delete returned %v, want the last-admin conflict", err)
	}
}

func TestPostgresConcurrentTemplateApply(t *testing.T) {
	gdb := postgresTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	gdb = gdb.WithContext(ctx)

	// Let both applies pass the name check before either inserts its building.
	arrived, proceed := make(chan struct{}, 2), make(chan struct{})
	if err := gdb.Callback().Create().Before("gorm:create").Register("test:concurrent_building", func(tx *gorm.DB) {
		if _, ok := tx.Statement.Dest.(*models.Building); ok {
			arrived <- struct{}{}
			select {
			case <-proceed:
			case <-ctx.Done():
				tx.AddError(ctx.Err())
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	for _, name := range []string{"Annex", " annex "} {
		go func() {
			results <- gdb.Transaction(func(tx *gorm.DB) error {
				return apply(tx, models.Account{GlobalRole: models.RoleAdmin}, models.TemplateLayout{}, name, "", &models.Building{})
			})
		}()
	}
	for range 2 {
		select {
		case <-arrived:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	close(proceed)
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	// The conflicting spelling is the incoming name, which varies with the winner.
	if first != nil || !errors.Is(second, models.ErrConflict) || !strings.Contains(strings.ToLower(second.Error()), `a building named "annex" already exists`) {
		t.Fatalf("concurrent applies returned %v and %v, want success and a named conflict", first, second)
	}
	var count int64
	if err := gdb.Model(&models.Building{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("buildings: count=%d, error=%v", count, err)
	}
}

// placementWrites returns two writes that compete for a rack-space or rack U.
func placementWrites(t *testing.T, gdb *gorm.DB, parent models.Kind) (first, second models.Model, conflict string) {
	t.Helper()
	building := models.Building{Base: models.Base{Name: "HQ"}}
	create := func(row any) {
		t.Helper()
		if err := gdb.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	create(&building)
	floor := models.Floor{Base: models.Base{Name: "F1"}, BuildingID: building.ID}
	create(&floor)
	room := models.Room{Base: models.Base{Name: "Lab"}, FloorID: floor.ID}
	create(&room)
	space := models.RackSpace{Base: models.Base{Name: "A1"}, InRoom: models.InRoom{RoomID: room.ID}}
	create(&space)
	rack := func(name string) *models.Rack {
		return &models.Rack{Base: models.Base{Name: name, Tagged: models.Tagged{Tags: []string{models.TagInternal}}},
			Parent: models.Parent{ParentType: models.KindRackSpace, ParentID: space.ID}, Height: 12, Shape: "4-posts"}
	}
	r := rack("R")
	if parent == models.KindRackSpace {
		return r, rack("other"), `conflict: rack-space "A1" already holds rack "R". Choose an empty rack-space`
	}
	create(r)
	server := func(name string) *models.Server {
		u := 1.0
		return &models.Server{Base: models.Base{Name: name, Tagged: models.Tagged{Tags: []string{models.TagInternal}}},
			Parent: models.Parent{ParentType: models.KindRack, ParentID: r.ID}, Size: 1, Depth: "full", UPosition: &u}
	}
	return server("first"), server("second"), `conflict: U1 overlaps server "first" in rack "R". Try U2 on both rails`
}

func TestPlacementValidationPropagatesParentLockError(t *testing.T) {
	for _, parent := range []models.Kind{models.KindRackSpace, models.KindRack} {
		t.Run(string(parent), func(t *testing.T) {
			a := newAPI(t)
			first, second, conflict := placementWrites(t, a.gdb, parent)
			blocked := errors.New("parent lock query failed")
			if err := a.gdb.Callback().Query().Before("gorm:query").Register("test:parent_lock", func(tx *gorm.DB) {
				if m, ok := tx.Statement.Model.(models.Model); ok && m.Kind() == parent {
					if _, ok := tx.Statement.Clauses["FOR"]; ok {
						tx.AddError(blocked)
					}
				}
			}); err != nil {
				t.Fatal(err)
			}
			if err := a.gdb.Transaction(func(tx *gorm.DB) error {
				return insert(tx, models.Account{GlobalRole: models.RoleAdmin}, first)
			}); err != blocked {
				t.Fatalf("insert = %v, want %v", err, blocked)
			}
			if err := a.gdb.Callback().Query().Remove("test:parent_lock"); err != nil {
				t.Fatal(err)
			}
			admin := models.Account{GlobalRole: models.RoleAdmin}
			if err := a.gdb.Transaction(func(tx *gorm.DB) error { return insert(tx, admin, first) }); err != nil {
				t.Fatal(err)
			}
			err := a.gdb.Transaction(func(tx *gorm.DB) error { return insert(tx, admin, second) })
			if errorStatus(err) != 409 || err.Error() != conflict {
				t.Fatalf("second insert = %v, want 409 %s", err, conflict)
			}
		})
	}
}

func TestPostgresConcurrentPlainPlacement(t *testing.T) {
	for _, parent := range []models.Kind{models.KindRackSpace, models.KindRack} {
		t.Run(string(parent), func(t *testing.T) {
			gdb := postgresTestDB(t)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			gdb = gdb.WithContext(ctx)
			first, second, conflict := placementWrites(t, gdb, parent)
			admin := models.Account{GlobalRole: models.RoleAdmin}
			tx := gdb.Begin()
			defer tx.Rollback()
			if err := insert(tx, admin, first); err != nil {
				t.Fatal(err)
			}
			results, started := make(chan error, 1), make(chan int, 1)
			go func() {
				results <- gdb.Transaction(func(other *gorm.DB) error {
					var pid int
					if err := other.Raw("SELECT pg_backend_pid()").Scan(&pid).Error; err != nil {
						return err
					}
					started <- pid
					return insert(other, admin, second)
				})
			}()
			var pid int
			select {
			case pid = <-started:
			case err := <-results:
				t.Fatalf("second transaction could not start: %v", err)
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			for {
				select {
				case err := <-results:
					t.Fatalf("second insert finished before the first committed: %v", err)
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				default:
				}
				var waiting bool
				if err := gdb.Raw("SELECT EXISTS (SELECT 1 FROM pg_locks WHERE pid = ? AND NOT granted)", pid).Scan(&waiting).Error; err != nil {
					t.Fatal(err)
				}
				if waiting {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if err := tx.Commit().Error; err != nil {
				t.Fatal(err)
			}
			if err := <-results; errorStatus(err) != 409 || err.Error() != conflict {
				t.Fatalf("second insert = %v, want 409 %s", err, conflict)
			}
			var n int64
			if err := gdb.Model(first).Count(&n).Error; err != nil || n != 1 {
				t.Fatalf("occupants = %d, error = %v", n, err)
			}
		})
	}
}

func TestPostgresConcurrentContainerDeleteAndPlacement(t *testing.T) {
	for _, parent := range []models.Kind{models.KindRackSpace, models.KindRack} {
		t.Run(string(parent), func(t *testing.T) {
			gdb := postgresTestDB(t)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			gdb = gdb.WithContext(ctx)
			item, _, _ := placementWrites(t, gdb, parent)
			_, parentID := item.(models.Child).ParentRef()
			container := models.New(parent)
			admin := models.Account{GlobalRole: models.RoleAdmin}
			request := httptest.NewRequest(http.MethodDelete, "/", nil).
				WithContext(context.WithValue(ctx, accountKey{}, admin))

			// Placement has locked the container, but its new occupant is
			// invisible to the delete transaction until placement commits.
			tx := gdb.Begin()
			defer tx.Rollback()
			if err := insert(tx, admin, item); err != nil {
				t.Fatal(err)
			}
			results, started := make(chan error, 1), make(chan int, 1)
			go func() {
				results <- gdb.Transaction(func(other *gorm.DB) error {
					if err := find(other, container, parentID); err != nil {
						return err
					}
					var pid int
					if err := other.Raw("SELECT pg_backend_pid()").Scan(&pid).Error; err != nil {
						return err
					}
					started <- pid
					_, err := deleteEntity(other, request, container, false)
					return err
				})
			}()
			var pid int
			select {
			case pid = <-started:
			case err := <-results:
				t.Fatalf("delete could not start: %v", err)
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			for {
				select {
				case err := <-results:
					t.Fatalf("delete finished before placement committed: %v", err)
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				default:
				}
				var waiting bool
				if err := gdb.Raw("SELECT EXISTS (SELECT 1 FROM pg_locks WHERE pid = ? AND NOT granted)", pid).Scan(&waiting).Error; err != nil {
					t.Fatal(err)
				}
				if waiting {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if err := tx.Commit().Error; err != nil {
				t.Fatal(err)
			}
			err := <-results
			stored := models.New(item.Kind())
			if err := find(gdb, stored, item.GetID()); err != nil {
				t.Fatalf("placed item did not persist: %v", err)
			}
			kind, id := stored.(models.Child).ParentRef()
			if kind != parent || id != parentID {
				t.Fatalf("placed item's parent = %s/%d, want %s/%d", kind, id, parent, parentID)
			}
			if lookup := find(gdb, models.New(kind), id); lookup != nil {
				t.Fatalf("placed item's parent %s/%d did not survive delete (delete returned %v): %v", kind, id, err, lookup)
			}
			var conflict *models.ContainerDeleteConflict
			if !errors.As(err, &conflict) {
				t.Fatalf("delete returned %v, want a container contents conflict", err)
			}
		})
	}
}
