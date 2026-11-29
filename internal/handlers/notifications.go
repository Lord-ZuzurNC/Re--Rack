package handlers

import (
	"net/http"

	"gorm.io/gorm"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// Notifications registers the in-app alert list (DESIGN §11 "push") of the
// logged-in account: GET /api/v1/notifications, newest first, and
// POST /api/v1/notifications/{id}/read. An account only ever sees or marks its own.
func Notifications(mux *http.ServeMux, db *gorm.DB) {
	mux.Handle("GET /api/v1/notifications", serve(func(r *http.Request) (int, any, error) {
		list := []models.Notification{}
		err := db.Where("account_id = ?", account(r).ID).Order("id DESC").Find(&list).Error
		return http.StatusOK, list, err
	}))
	mux.Handle("POST /api/v1/notifications/{id}/read", serve(func(r *http.Request) (int, any, error) {
		id, err := pathID(r)
		if err != nil {
			return 0, nil, err
		}
		var n models.Notification
		if err := find(db.Where("account_id = ?", account(r).ID), &n, id); err != nil {
			return 0, nil, err
		}
		n.Read = true
		return http.StatusOK, &n, db.Save(&n).Error
	}))
}
