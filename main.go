// Command Re--Rack serves the Re::Rack API and the static frontend on :$PORT
// (2463 by default).
package main

import (
	"context"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/db"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/handlers"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/mail"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/report"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/scheduler"
)

func main() {
	ctx := context.Background()

	gdb, err := db.Connect(ctx, db.DSN(os.Getenv))
	if err != nil {
		log.Fatal(err)
	}
	if err := models.MigrateStockAreas(gdb); err != nil {
		log.Fatalf("db: migrate stock-areas: %v", err)
	}
	if err := db.Migrate(gdb, models.Tables()...); err != nil {
		log.Fatalf("db: migrate: %v", err)
	}
	if err := db.MigrateBuildingNames(gdb); err != nil {
		log.Fatalf("db: migrate building names: %v", err)
	}
	if err := db.MigrateBuildingOrigins(gdb); err != nil {
		log.Fatalf("db: migrate building origins: %v", err)
	}
	if err := models.MigrateDepths(gdb); err != nil {
		log.Fatalf("db: migrate depths: %v", err)
	}
	if err := models.MigrateAccounts(gdb); err != nil {
		log.Fatalf("db: migrate accounts: %v", err)
	}
	if seeded, err := models.SeedTemplates(gdb); err != nil {
		log.Fatalf("seed templates: %v", err)
	} else if seeded {
		log.Printf("seeded building template %q", models.DefaultTemplateName)
	}
	if err := db.RepairTemplateWalls(gdb); err != nil {
		log.Fatalf("repair template walls: %v", err)
	}
	if email := os.Getenv("ADMIN_BOOTSTRAP_EMAIL"); email != "" {
		created, err := models.BootstrapAdmin(gdb, email)
		if err != nil {
			log.Fatalf("bootstrap admin: %v", err)
		}
		if created {
			log.Printf("created admin account %s; log in via POST /api/v1/auth/request-link", email)
		}
	}
	sqlDB, err := gdb.DB()
	if err != nil {
		log.Fatal(err)
	}

	staticDir := os.Getenv("STATIC_DIR")
	if staticDir == "" {
		staticDir = "frontend/build"
	}

	interval, err := scheduler.Interval(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	mailer, err := mail.FromEnv(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	alerter := scheduler.Alerter{DB: gdb, Mailer: mailer, Now: time.Now}
	go scheduler.Run(ctx, interval, alerter.Tick)
	if u := strings.TrimRight(os.Getenv("PUBLIC_URL"), "/"); u != "" {
		if p, err := url.Parse(u); err != nil || (p.Scheme != "http" && p.Scheme != "https") || p.Host == "" {
			log.Fatalf("PUBLIC_URL must be an http(s) address such as https://rerack.example.com, got %q", u)
		}
		handlers.PublicURL = u
	}

	if _, err := report.Start(ctx, report.Runner{DB: gdb, Mailer: mailer, Now: time.Now, PublicURL: handlers.PublicURL}, report.Specs(os.Getenv)); err != nil {
		log.Fatal(err)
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
	srv := &http.Server{Addr: ":" + port, Handler: handlers.SecurityHeaders(handlers.RequireSession(gdb, mux)),
		ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 120 * time.Second}
	log.Printf("listening on %s, serving %s", srv.Addr, staticDir)
	log.Fatal(srv.ListenAndServe())
}
