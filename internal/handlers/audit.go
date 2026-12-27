package handlers

import (
	"fmt"
	"net/http"
	"strconv"

	"gorm.io/gorm"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// audit records, in tx, action by actor on an entity as it was (before, nil
// on a creation) and as it is (after, nil on a deletion).
func audit(tx *gorm.DB, actor uint, action string, before, after models.Model) error {
	m := after
	if m == nil {
		m = before
	}
	return models.Audit(tx, actor, action, m.Kind(), m.GetID(), auditProject(m), models.AuditChanges(before, after))
}

// auditRequest records action by actor on a request, as audit does for an entity.
func auditRequest(tx *gorm.DB, actor uint, action string, before, after *models.Request) error {
	m := after
	if m == nil {
		m = before
	}
	return models.Audit(tx, actor, action, models.KindRequest, m.ID, m.ProjectID, models.AuditChanges(before, after))
}

// auditProject is the project an entity belongs to or is about, 0 for none.
func auditProject(m models.Model) uint {
	switch v := m.(type) {
	case *models.Project:
		return v.ID
	case *models.MilestoneEvent:
		return v.ProjectID
	case *models.ProjectMembership:
		return v.ProjectID
	}
	return models.ProjectOf(m)
}

// auditLog (GET /api/v1/audit, admin only by authz.RouteAllowed) lists events
// newest first, at most limit (default 50, max 200), before the id before.
func auditLog(db *gorm.DB) http.Handler {
	return serve(func(r *http.Request) (int, any, error) {
		q := r.URL.Query()
		limit := 50
		if q.Has("limit") {
			n, err := strconv.Atoi(q.Get("limit"))
			if err != nil || n < 1 || n > 200 {
				return 0, nil, fmt.Errorf("%w: limit must be between 1 and 200", errBadRequest)
			}
			limit = n
		}
		list := db.Order("id DESC").Limit(limit)
		if q.Has("before") {
			before, err := listID(q, "before")
			if err != nil {
				return 0, nil, err
			}
			list = list.Where("id < ?", before)
		}
		events := []models.AuditEvent{}
		err := list.Find(&events).Error
		return http.StatusOK, events, err
	})
}
