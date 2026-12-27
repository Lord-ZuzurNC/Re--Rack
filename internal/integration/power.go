package integration

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/authz"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// now is the clock bounding measured_at; tests replace it.
var now = time.Now

var (
	errOlder     = errors.New("older measurement")
	errDifferent = errors.New("different measurement")
)

// putPower stores the latest measured draw of one of the account's project
// racks. Only a strictly newer measured_at replaces it; the same one again
// with the same watts and source is an idempotent replay.
func putPower(db *gorm.DB, w http.ResponseWriter, r *http.Request, a *account) {
	id, err := strconv.ParseUint(r.PathValue("id"), 10, 63)
	if err != nil || id == 0 {
		fail(w, http.StatusNotFound, "rack not found")
		return
	}
	var in struct {
		Watts      *float64 `json:"watts"`
		Source     *string  `json:"source"`
		MeasuredAt *string  `json:"measured_at"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || dec.Decode(&struct{}{}) != io.EOF || in.Watts == nil || in.Source == nil || in.MeasuredAt == nil {
		fail(w, http.StatusBadRequest, "body must be one JSON object {watts, source, measured_at} of at most 4096 bytes")
		return
	}
	at, err := time.Parse(time.RFC3339, *in.MeasuredAt)
	if err != nil {
		fail(w, http.StatusBadRequest, "measured_at must be an RFC 3339 time with Z or an offset")
		return
	}
	p := models.RackPower{RackID: uint(id), ProjectID: a.projectID, Watts: *in.Watts, Source: *in.Source, MeasuredAt: at}
	if err := p.Validate(now()); err != nil {
		fail(w, http.StatusBadRequest, strings.TrimPrefix(err.Error(), models.ErrInvalid.Error()+": "))
		return
	}
	err = db.Transaction(func(tx *gorm.DB) error {
		var rack models.Rack
		// The rack lock serializes writers on this rack's measurement.
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "project_id").
			Where("id = ? AND project_id = ?", id, a.projectID).Take(&rack).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errNotFound
		} else if err != nil {
			return err
		}
		var proj models.Project
		// The rack's foreign key and its lock keep this project in place.
		if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Take(&proj, a.projectID).Error; err != nil {
			return err
		}
		if !authz.CanWriteProject(proj) {
			return errClosed
		}
		var have models.RackPower
		// A row left by the rack's former project is ignored, then replaced.
		err = tx.Where("rack_id = ? AND project_id = ?", id, a.projectID).Take(&have).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
		case err != nil:
			return err
		case have.MeasuredAt.Equal(p.MeasuredAt) && have.Watts == p.Watts && have.Source == p.Source:
			return nil
		case have.MeasuredAt.Equal(p.MeasuredAt):
			return errDifferent
		case have.MeasuredAt.After(p.MeasuredAt):
			return errOlder
		}
		return tx.Omit(clause.Associations).Clauses(clause.OnConflict{UpdateAll: true}).Create(&p).Error
	})
	switch {
	case errors.Is(err, errNotFound):
		fail(w, http.StatusNotFound, "rack not found")
	case errors.Is(err, errClosed):
		fail(w, http.StatusConflict, "the rack's project is closed")
	case errors.Is(err, errDifferent):
		fail(w, http.StatusConflict, "a different measurement is already stored for this measured_at")
	case errors.Is(err, errOlder):
		fail(w, http.StatusConflict, "a newer measurement is already stored")
	case err != nil:
		internal(w, r, err)
	default:
		send(w, http.StatusOK, p)
	}
}
