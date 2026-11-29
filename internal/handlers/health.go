// Package handlers holds the HTTP handlers.
package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

// Healthz reports service health, including whether the database answers a ping.
func Healthz(ping func(context.Context) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()

		type health struct {
			Status string `json:"status"`
			DB     string `json:"db"`
		}
		code, body := http.StatusOK, health{"ok", "ok"}
		if err := ping(ctx); err != nil {
			code, body = http.StatusServiceUnavailable, health{"degraded", "error"}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(body)
	}
}
