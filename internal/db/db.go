// Package db owns the PostgreSQL connection and schema migration.
package db

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// DSN returns DATABASE_URL when set, otherwise builds a URL from the
// discrete libpq-style variables, with defaults for anything missing.
func DSN(getenv func(string) string) string {
	if dsn := getenv("DATABASE_URL"); dsn != "" {
		return dsn
	}
	or := func(key, def string) string {
		if v := getenv(key); v != "" {
			return v
		}
		return def
	}
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(or("PGUSER", "postgres"), getenv("PGPASSWORD")),
		Host:     or("PGHOST", "localhost") + ":" + or("PGPORT", "5432"),
		Path:     "/" + or("PGDATABASE", "postgres"),
		RawQuery: "sslmode=" + url.QueryEscape(or("PGSSLMODE", "disable")),
	}
	return u.String()
}

// Connect opens the database (gorm.Open pings it), retrying with exponential
// backoff (~1 min total) so the app survives starting before PostgreSQL is ready.
func Connect(ctx context.Context, dsn string) (*gorm.DB, error) {
	var gdb *gorm.DB
	err := retry(ctx, 8, 500*time.Millisecond, func() (err error) {
		gdb, err = gorm.Open(postgres.Open(dsn), &gorm.Config{TranslateError: true})
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("db: connect: %w", err)
	}
	pool, err := gdb.DB()
	if err != nil {
		return nil, err
	}
	configurePool(pool)
	return gdb, nil
}

func configurePool(pool *sql.DB) {
	pool.SetMaxOpenConns(25)
	pool.SetMaxIdleConns(10)
	pool.SetConnMaxLifetime(30 * time.Minute)
}

// Migrate creates or updates the tables for the given models.
func Migrate(gdb *gorm.DB, models ...any) error {
	return gdb.AutoMigrate(models...)
}

// retry calls fn up to attempts times, doubling the wait after each failure.
func retry(ctx context.Context, attempts int, delay time.Duration, fn func() error) error {
	var err error
	for i := range attempts {
		if err = fn(); err == nil {
			return nil
		}
		if i == attempts-1 {
			break
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
		delay *= 2
	}
	return err
}
