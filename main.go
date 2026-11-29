// Command Re--Rack serves the Re::Rack API and the static frontend on :2463.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/db"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/handlers"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

func main() {
	ctx := context.Background()

	gdb, err := db.Connect(ctx, db.DSN(os.Getenv))
	if err != nil {
		log.Fatal(err)
	}
	if err := db.Migrate(gdb, models.All...); err != nil {
		log.Fatalf("db: migrate: %v", err)
	}
	sqlDB, err := gdb.DB()
	if err != nil {
		log.Fatal(err)
	}

	staticDir := os.Getenv("STATIC_DIR")
	if staticDir == "" {
		staticDir = "frontend/build"
	}

	mux := http.NewServeMux()
	mux.Handle("GET /healthz", handlers.Healthz(sqlDB.PingContext))
	handlers.API(mux, gdb)
	mux.Handle("GET /", http.FileServer(http.Dir(staticDir)))

	srv := &http.Server{Addr: ":2463", Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	log.Printf("listening on %s, serving %s", srv.Addr, staticDir)
	log.Fatal(srv.ListenAndServe())
}
