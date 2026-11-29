package db

import (
	"context"
	"errors"
	"testing"
	"time"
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
