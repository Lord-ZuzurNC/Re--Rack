package handlers

import (
	"net/http"

	"gorm.io/gorm"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// Notifications registers the in-app alert list (DESIGN §11 "push") of the
// logged-in account: GET /api/v1/notifications, newest first, and
// POST /api/v1/notifications/{id}/read, POST /api/v1/notifications/read (all),
// DELETE /api/v1/notifications/{id} and DELETE /api/v1/notifications/read (all read).
// An account only ever sees, marks or deletes its own: each row has one recipient,
// so a delete never reaches anyone else's, and the alert log (not the row) stops a re-send.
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
	mux.Handle("POST /api/v1/notifications/read", serve(func(r *http.Request) (int, any, error) {
		err := db.Model(&models.Notification{}).Where("account_id = ? AND NOT read", account(r).ID).Update("read", true).Error
		return http.StatusNoContent, nil, err
	}))
	mux.Handle("DELETE /api/v1/notifications/read", serve(func(r *http.Request) (int, any, error) {
		return http.StatusNoContent, nil, db.Where("account_id = ? AND read", account(r).ID).Delete(&models.Notification{}).Error
	}))
	mux.Handle("DELETE /api/v1/notifications/{id}", serve(func(r *http.Request) (int, any, error) {
		id, err := pathID(r)
		if err != nil {
			return 0, nil, err
		}
		var n models.Notification
		if err := find(db.Where("account_id = ?", account(r).ID), &n, id); err != nil {
			return 0, nil, err
		}
		return http.StatusNoContent, nil, db.Delete(&n).Error
	}))
}
