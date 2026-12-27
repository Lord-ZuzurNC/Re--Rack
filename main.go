// Command Re--Rack serves the Re::Rack API and the static frontend on :$PORT
// (2463 by default).
package main

import (
	"cmp"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/db"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/handlers"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/integration"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/logging"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/mail"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/metrics"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/notify"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/report"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/scheduler"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/webhook"
	"gorm.io/gorm"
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
	cfg, err := serverSettings(os.Getenv)
	if err != nil {
		fatalConfig("server settings", err)
	}
	sys, snmp, met, err := observability(os.Getenv, mailer)
	if err != nil {
		fatalConfig("observability settings", err)
	}
	if sys != nil {
		go sys.Run(ctx)
		logging.Setup(io.MultiWriter(os.Stdout, sys))
	}
	services, err := integration.FromEnv(os.Getenv)
	if err != nil {
		fatalConfig("integration settings", err)
	}
	hook, err := webhook.FromEnv(os.Getenv)
	if err != nil {
		fatalConfig("webhook settings", err)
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
		{"redact report details", func() error { return db.RedactReportDetails(gdb) }},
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

	alerter := scheduler.Alerter{DB: gdb, Mailer: mailer, Now: time.Now}
	if snmp != nil {
		alerter.SNMP = snmp.Send // before alerter.Tick below copies alerter
		go alerter.RunSNMP(ctx)
	}
	if hook != nil {
		alerter.Webhook = hook.Send // same: before alerter.Tick
		go alerter.RunWebhook(ctx)
		met.SetWebhookPending(func(ctx context.Context) (int64, error) { return scheduler.WebhookPending(ctx, gdb) })
	}
	go scheduler.Run(ctx, cfg.interval, observeTick(alerter.Tick, met.ObserveTick))
	if met != nil {
		var dropped func() uint64
		if sys != nil {
			dropped = sys.Dropped
		}
		met.SetSources(sqlDB, dropped, func(ctx context.Context) (int64, int64, error) { return scheduler.Pending(ctx, gdb) })
	}
	handlers.PublicURL = cfg.publicURL

	if _, err := report.Start(ctx, report.Runner{DB: gdb, Mailer: mailer, Now: time.Now, PublicURL: handlers.PublicURL}, cfg.specs); err != nil {
		fatalConfig("report schedules", errBadSpec) // checked above: unreachable
	}

	mux := http.NewServeMux()
	mux.Handle("GET /healthz", handlers.Healthz(sqlDB.PingContext))
	handlers.API(mux, gdb, mailer)
	mux.Handle("GET /", http.FileServer(http.Dir(staticDir)))

	// No WriteTimeout: it would cut long PDF/CSV exports. Bodies are capped at 1 MiB, so 30s read is ample.
	var integ http.Handler // nil: integrations off
	if services != nil {
		integ = services.Handler(gdb)
	}
	srv := &http.Server{Addr: ":" + cfg.port, Handler: serverHandler(gdb, mux, met, integ),
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 120 * time.Second,
		ErrorLog: logging.ServerErrorLog()}
	slog.Info("listening", "addr", srv.Addr, "static_dir", staticDir)
	fatal("listen", srv.ListenAndServe())
}

// errDevLogSyslog: MAIL_DEV_LOG prints login tokens; forwarding logs off the
// host must not sit next to it.
var errDevLogSyslog = errors.New("MAIL_DEV_LOG=true cannot be combined with SYSLOG_ADDR")

// observability reads the optional syslog sink, SNMP sender and metrics, each
// nil when off. Their errors name variables, never values.
func observability(getenv func(string) string, mailer mail.Mailer) (*logging.Syslog, *notify.Sender, *metrics.Metrics, error) {
	if mail.DevLog(mailer) && getenv("SYSLOG_ADDR") != "" {
		return nil, nil, nil, errDevLogSyslog
	}
	sys, err := logging.SyslogFromEnv(getenv)
	if err != nil {
		return nil, nil, nil, err
	}
	snmp, err := notify.FromEnv(getenv)
	if err != nil {
		return nil, nil, nil, err
	}
	met, err := metrics.FromEnv(getenv)
	if err != nil {
		return nil, nil, nil, err
	}
	return sys, snmp, met, nil
}

// settings are the server's own variables.
type settings struct {
	interval  time.Duration
	publicURL string
	port      string
	specs     map[string]string
}

// Their errors name variables, never values: PUBLIC_URL could carry user:password@.
var (
	errInterval  = errors.New("ALERT_INTERVAL must be a positive Go duration such as 15m")
	errPort      = errors.New("PORT must be a TCP port from 1 to 65535")
	errPublicURL = errors.New("PUBLIC_URL must be an http(s) address without credentials, such as https://rerack.example.com")
	errBadSpec   = errors.New("REPORT_*_SPEC must be a valid cron spec")
)

// serverSettings checks the server's variables before the database and any
// worker, so a bad value never migrates or half-starts.
func serverSettings(getenv func(string) string) (settings, error) {
	interval, err := scheduler.Interval(getenv)
	if err != nil {
		return settings{}, errInterval
	}
	s := settings{interval: interval, port: cmp.Or(getenv("PORT"), "2463"), specs: report.Specs(getenv)}
	if n, err := strconv.ParseUint(s.port, 10, 16); err != nil || n == 0 {
		return settings{}, errPort
	}
	if u := strings.TrimRight(getenv("PUBLIC_URL"), "/"); u != "" {
		if p, err := url.Parse(u); err != nil || (p.Scheme != "http" && p.Scheme != "https") || p.Host == "" || p.User != nil {
			return settings{}, errPublicURL
		}
		s.publicURL = u
	}
	if _, err := report.Parse(s.specs); err != nil {
		return settings{}, errBadSpec
	}
	return s, nil
}

// observeTick reports each tick's end time and outcome to observe.
func observeTick(tick func(context.Context) error, observe func(time.Time, error)) func(context.Context) error {
	return func(ctx context.Context) error {
		err := tick(ctx)
		observe(time.Now(), err)
		return err
	}
}

// integrationsPrefix is served by the integration API's own Bearer service
// tokens, outside the session gate.
const integrationsPrefix = "/integrations/v1/"

// serverHandler serves /metrics and integrationsPrefix ahead of the session
// gate (each checks its own Bearer token; nil answers 404, never the SPA) and
// the rest through it, all behind the security headers and the request log.
func serverHandler(gdb *gorm.DB, mux *http.ServeMux, met *metrics.Metrics, integ http.Handler) http.Handler {
	// GET only: "/metrics" for all methods conflicts with "GET /"; the mux answers 405 to the rest.
	mux.Handle("GET /metrics", met)
	if integ == nil {
		integ = http.NotFoundHandler()
	}
	// Registered for the log's route label only (all methods would conflict
	// with "GET /"): the prefix check below serves every method, so an
	// unknown one meets the token check before any 405.
	mux.Handle("GET "+integrationsPrefix, integ)
	mux.Handle("PUT "+integrationsPrefix, integ)
	gated := handlers.RequireSession(gdb, mux)
	route := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, integrationsPrefix) {
			integ.ServeHTTP(w, r)
			return
		}
		gated.ServeHTTP(w, r)
	})
	return logging.HTTPObserved(mux, handlers.SecurityHeaders(route), met.ObserveHTTP)
}
