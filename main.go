// Command Re--Rack serves the Re::Rack API and the static frontend on :$PORT
// (2463 by default).
package main

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/db"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/handlers"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/logging"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/mail"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/report"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/scheduler"
)

// fatal logs a failed startup step by error kind only: a database error may
// carry SQL, a DSN or values.
func fatal(step string, err error) {
	slog.Error("startup failed", "step", step, "error", logging.ErrorKind(err))
	os.Exit(1)
}

// fatalConfig logs a configuration error in full: those messages are ours and
// never echo secrets.
func fatalConfig(step string, err error) {
	slog.Error("startup failed", "step", step, "error", err.Error())
	os.Exit(1)
}

func main() {
	logging.Setup(os.Stdout)
	ctx := context.Background()

	// Before the database: a stack that cannot deliver login links never migrates.
	mailer, err := mail.FromEnv(os.Getenv)
	if err != nil {
		fatalConfig("mail settings", err)
	}
	if mail.DevLog(mailer) {
		slog.Warn("MAIL_DEV_LOG=true: mail, login tokens included, goes to stderr in plain text; development only")
	}

	gdb, err := db.Connect(ctx, db.DSN(os.Getenv))
	if err != nil {
		fatal("db connect", err)
	}
	for _, m := range []struct {
		step string
		run  func() error
	}{
		{"migrate stock-areas", func() error { return models.MigrateStockAreas(gdb) }},
		{"migrate", func() error { return db.Migrate(gdb, models.Tables()...) }},
		{"migrate building names", func() error { return db.MigrateBuildingNames(gdb) }},
		{"migrate building origins", func() error { return db.MigrateBuildingOrigins(gdb) }},
		{"migrate depths", func() error { return models.MigrateDepths(gdb) }},
		{"migrate accounts", func() error { return models.MigrateAccounts(gdb) }},
	} {
		if err := m.run(); err != nil {
			fatal(m.step, err)
		}
	}
	if seeded, err := models.SeedTemplates(gdb); err != nil {
		fatal("seed templates", err)
	} else if seeded {
		slog.Info("seeded building template", "template", models.DefaultTemplateName)
	}
	if err := db.RepairTemplateWalls(gdb); err != nil {
		fatal("repair template walls", err)
	}
	if email := os.Getenv("ADMIN_BOOTSTRAP_EMAIL"); email != "" {
		created, err := models.BootstrapAdmin(gdb, email)
		if err != nil {
			fatal("bootstrap admin", err)
		}
		if created {
			slog.Info("created the ADMIN_BOOTSTRAP_EMAIL admin account; log in via POST /api/v1/auth/request-link")
		}
	}
	sqlDB, err := gdb.DB()
	if err != nil {
		fatal("db pool", err)
	}
	slog.Info("migrations done")

	staticDir := os.Getenv("STATIC_DIR")
	if staticDir == "" {
		staticDir = "frontend/build"
	}

	interval, err := scheduler.Interval(os.Getenv)
	if err != nil {
		// The value is not echoed: it is arbitrary environment input.
		slog.Error("startup failed", "step", "ALERT_INTERVAL", "error", "must be a positive Go duration such as 15m")
		os.Exit(1)
	}
	alerter := scheduler.Alerter{DB: gdb, Mailer: mailer, Now: time.Now}
	go scheduler.Run(ctx, interval, alerter.Tick)
	if u := strings.TrimRight(os.Getenv("PUBLIC_URL"), "/"); u != "" {
		// The value is not echoed: it could carry user:password@.
		if p, err := url.Parse(u); err != nil || (p.Scheme != "http" && p.Scheme != "https") || p.Host == "" {
			slog.Error("startup failed", "step", "PUBLIC_URL", "error", "must be an http(s) address such as https://rerack.example.com")
			os.Exit(1)
		}
		handlers.PublicURL = u
	}

	if _, err := report.Start(ctx, report.Runner{DB: gdb, Mailer: mailer, Now: time.Now, PublicURL: handlers.PublicURL}, report.Specs(os.Getenv)); err != nil {
		slog.Error("startup failed", "step", "report schedules", "error", "REPORT_*_SPEC must be a valid cron spec")
		os.Exit(1)
	}

	mux := http.NewServeMux()
	mux.Handle("GET /healthz", handlers.Healthz(sqlDB.PingContext))
	handlers.API(mux, gdb, mailer)
	mux.Handle("GET /", http.FileServer(http.Dir(staticDir)))

	port := os.Getenv("PORT")
	if port == "" {
		port = "2463"
	}
	// No WriteTimeout: it would cut long PDF/CSV exports. Bodies are capped at 1 MiB, so 30s read is ample.
	srv := &http.Server{Addr: ":" + port, Handler: logging.HTTP(mux, handlers.SecurityHeaders(handlers.RequireSession(gdb, mux))),
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 120 * time.Second,
		ErrorLog: logging.ServerErrorLog()}
	slog.Info("listening", "addr", srv.Addr, "static_dir", staticDir)
	fatal("listen", srv.ListenAndServe())
}
