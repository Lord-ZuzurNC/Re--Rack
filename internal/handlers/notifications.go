package handlers

import (
	"fmt"
	"net/http"

	"gorm.io/gorm"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// Notifications registers the in-app alert list (SPEC §11 "push") of the
// logged-in account: GET /api/v1/notifications, latest 200, newest first, and
// POST /api/v1/notifications/{id}/read, POST /api/v1/notifications/read (all),
// DELETE /api/v1/notifications/{id} and DELETE /api/v1/notifications/read (all read).
// An account only ever sees, marks or deletes its own: each row has one recipient,
// so a delete never reaches anyone else's, and the alert log (not the row) stops a re-send.
func Notifications(mux *http.ServeMux, db *gorm.DB) {
	mux.Handle("GET /api/v1/notifications", serve(func(r *http.Request) (int, any, error) {
		list := []models.Notification{}
		if err := db.Where("account_id = ?", account(r).ID).Order("id DESC").Limit(200).Find(&list).Error; err != nil {
			return 0, nil, err
		}
		type entry struct {
			models.Notification
			MilestoneURL string `json:"milestone_url,omitempty"`
		}
		out := make([]entry, len(list))
		var ids []uint
		for i, n := range list {
			out[i].Notification = n
			if n.ObjectKind == models.KindMilestoneEvent {
				ids = append(ids, n.ObjectID)
			}
		}
		if len(ids) == 0 {
			return http.StatusOK, out, nil
		}
		var events []models.MilestoneEvent
		if err := db.Select("id", "project_id", "starts_at").Find(&events, ids).Error; err != nil {
			return 0, nil, err
		}
		links := make(map[uint]string, len(events))
		for _, ev := range events {
			links[ev.ID] = fmt.Sprintf("/calendar/?month=%s&project=%d", ev.From.UTC().Format("2006-01"), ev.ProjectID)
		}
		for i := range out {
			if out[i].ObjectKind == models.KindMilestoneEvent {
				out[i].MilestoneURL = links[out[i].ObjectID]
			}
		}
		return http.StatusOK, out, nil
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
