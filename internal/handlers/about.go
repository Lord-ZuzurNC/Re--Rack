package handlers

import (
	"fmt"
	"net/http"
	"regexp"

	"gorm.io/gorm"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

var releaseVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+[a-z]*$|^0\.0\.0-dev$`)

func aboutRoutes(mux *http.ServeMux, db *gorm.DB) {
	mux.Handle("PUT /api/v1/me/last-seen-version", serve(func(r *http.Request) (int, any, error) {
		var in struct {
			Version string `json:"version"`
		}
		if err := decode(r, &in); err != nil {
			return 0, nil, err
		}
		if len(in.Version) > 64 || !releaseVersion.MatchString(in.Version) {
			return 0, nil, fmt.Errorf("%w: invalid release version", errBadRequest)
		}
		return http.StatusNoContent, nil, db.WithContext(r.Context()).Exec(
			"UPDATE accounts SET last_seen_version = ? WHERE id = ?", in.Version, account(r).ID,
		).Error
	}))
	mux.Handle("GET /api/v1/support/admins", serve(func(r *http.Request) (int, any, error) {
		type contact struct {
			DisplayName string `json:"display_name"`
			Email       string `json:"email"`
		}
		admins := []contact{}
		err := db.WithContext(r.Context()).Model(&models.Account{}).
			Select("display_name", "email").Where("global_role = ? AND deactivated = ?", models.RoleAdmin, false).
			Order("id").Find(&admins).Error
		return http.StatusOK, admins, err
	}))
}
