package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"gorm.io/gorm"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// rackPower serves GET /api/v1/racks/{id}/power: the rack's latest measured
// draw, or null when none was pushed by its current project. Readable by
// whoever may read the rack.
func rackPower(db *gorm.DB) http.HandlerFunc {
	return serve(func(r *http.Request) (int, any, error) {
		id, err := pathID(r)
		if err != nil {
			return 0, nil, err
		}
		var rack models.Rack
		if err := find(db, &rack, id); err != nil {
			return 0, nil, err
		}
		var p models.RackPower
		// A NULL project (an internal rack) matches no row.
		err = db.Where("rack_id = ? AND project_id = ?", id, rack.ProjectID).Take(&p).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return http.StatusOK, json.RawMessage("null"), nil
		}
		p.MeasuredAt = p.MeasuredAt.UTC()
		return http.StatusOK, &p, err
	})
}
