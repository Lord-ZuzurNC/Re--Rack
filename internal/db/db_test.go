package db

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

func TestDSN(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{
			name: "DATABASE_URL wins over discrete vars",
			env:  map[string]string{"DATABASE_URL": "postgres://a:b@c:1/d", "PGHOST": "ignored"},
			want: "postgres://a:b@c:1/d",
		},
		{
			name: "defaults when nothing set",
			env:  map[string]string{},
			want: "postgres://postgres:@localhost:5432/postgres?sslmode=disable",
		},
		{
			name: "all discrete vars",
			env: map[string]string{
				"PGHOST": "db", "PGPORT": "6543", "PGUSER": "rack",
				"PGPASSWORD": "secret", "PGDATABASE": "rerack", "PGSSLMODE": "require",
			},
			want: "postgres://rack:secret@db:6543/rerack?sslmode=require",
		},
		{
			name: "password with reserved characters is escaped",
			env:  map[string]string{"PGPASSWORD": "p@ss/w:rd?"},
			want: "postgres://postgres:p%40ss%2Fw%3Ard%3F@localhost:5432/postgres?sslmode=disable",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := DSN(func(k string) string { return tt.env[k] })
			if got != tt.want {
				t.Errorf("DSN() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRetry(t *testing.T) {
	errFail := errors.New("fail")
	tests := []struct {
		name      string
		attempts  int
		failFirst int // fn fails this many times, then succeeds
		wantCalls int
		wantErr   error
	}{
		{"succeeds first try", 3, 0, 1, nil},
		{"succeeds on last try", 3, 2, 3, nil},
		{"gives up after attempts", 3, 5, 3, errFail},
		{"single attempt no wait", 1, 5, 1, errFail},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			err := retry(context.Background(), tt.attempts, time.Millisecond, func() error {
				calls++
				if calls <= tt.failFirst {
					return errFail
				}
				return nil
			})
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("err = %v, want %v", err, tt.wantErr)
			}
			if calls != tt.wantCalls {
				t.Errorf("calls = %d, want %d", calls, tt.wantCalls)
			}
		})
	}
}

func TestRetryBackoffDoubles(t *testing.T) {
	var stamps []time.Time
	_ = retry(context.Background(), 3, 20*time.Millisecond, func() error {
		stamps = append(stamps, time.Now())
		return errors.New("fail")
	})
	first, second := stamps[1].Sub(stamps[0]), stamps[2].Sub(stamps[1])
	if first < 20*time.Millisecond || second < 40*time.Millisecond {
		t.Errorf("waits = %v, %v; want >= 20ms, >= 40ms", first, second)
	}
}

func TestRetryNoWaitAfterLastAttempt(t *testing.T) {
	done := make(chan error, 1)
	go func() {
		done <- retry(context.Background(), 1, time.Hour, func() error { return errors.New("fail") })
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Error("want error from failed attempt")
		}
	case <-time.After(100 * time.Millisecond):
		t.Fatal("retry slept after the final attempt")
	}
}

func TestRetryStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	err := retry(ctx, 5, time.Hour, func() error {
		calls++
		cancel()
		return errors.New("fail")
	})
	if !errors.Is(err, context.Canceled) || calls != 1 {
		t.Errorf("err = %v, calls = %d; want context.Canceled, 1", err, calls)
	}
}

func TestMigrateBuildingNames(t *testing.T) {
	gdb, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{TranslateError: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		"CREATE TABLE buildings (id integer primary key, name text NOT NULL)",
		"INSERT INTO buildings VALUES (1, 'Lab'), (2, ' lab '), (3, 'LAB (2)'), (4, 'lab')",
	} {
		if err := gdb.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := MigrateBuildingNames(gdb); err != nil {
			t.Fatal(err)
		}
	}
	var names []string
	if err := gdb.Table("buildings").Order("id").Pluck("name", &names).Error; err != nil {
		t.Fatal(err)
	}
	if want := []string{"Lab", "lab (3)", "LAB (2)", "lab (4)"}; !slices.Equal(names, want) {
		t.Fatalf("names = %v, want %v", names, want)
	}
	if err := gdb.Exec("INSERT INTO buildings (name) VALUES (' lAb ')").Error; !errors.Is(err, gorm.ErrDuplicatedKey) {
		t.Fatalf("duplicate insert = %v", err)
	}
}

func TestMigrateProjectClosed(t *testing.T) {
	gdb, err := gorm.Open(sqlite.Open(":memory:"))
	if err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		"CREATE TABLE projects (id integer primary key, project_code text NOT NULL, project_name text NOT NULL, tag text NOT NULL, color text NOT NULL DEFAULT 'red')",
		"INSERT INTO projects (id, project_code, project_name, tag) VALUES (1, 'A', 'Delivery', 'delivery')",
	} {
		if err := gdb.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := Migrate(gdb, &models.Project{}); err != nil {
		t.Fatal(err)
	}
	var legacy models.Project
	if err := gdb.First(&legacy, 1).Error; err != nil || legacy.Closed {
		t.Fatalf("legacy project is closed: %t, %v", legacy.Closed, err)
	}
	if err := gdb.Exec("UPDATE projects SET closed = TRUE WHERE id = 1").Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Exec("INSERT INTO projects (id, project_code, project_name, tag) VALUES (2, 'B', 'Install', 'install')").Error; err != nil {
		t.Fatal(err)
	}
	if err := Migrate(gdb, &models.Project{}); err != nil {
		t.Fatal(err)
	}
	var states []bool
	if err := gdb.Model(&models.Project{}).Order("id").Pluck("closed", &states).Error; err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(states, []bool{true, false}) {
		t.Fatalf("closed states = %v", states)
	}
}

func TestConfigurePoolLimits(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"))
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	configurePool(pool)
	var release []func() error
	for range 12 {
		conn, err := pool.Conn(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		release = append(release, conn.Close)
	}
	for _, close := range release {
		if err := close(); err != nil {
			t.Fatal(err)
		}
	}
	if st := pool.Stats(); st.MaxOpenConnections != 25 || st.Idle != 10 || st.MaxIdleClosed != 2 {
		t.Fatalf("unexpected pool stats: %+v", st)
	}
}
