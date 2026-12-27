package handlers

import (
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gorm.io/gorm"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

var releaseVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+[a-z]*$|^0\.0\.0-dev$`)

// newerVersion reports whether release a is after b by major, minor and patch, the stage
// suffix ignored (as the About page compares them); every release is after an empty b.
func newerVersion(a, b string) bool {
	if b == "" {
		return true
	}
	if strings.Count(b, ".") < 2 { // not a release: replace it
		return true
	}
	return slices.Compare(release(a), release(b)) > 0
}

// release is a version's major, minor and patch numbers.
func release(v string) []int {
	var n []int
	for _, part := range strings.SplitN(v, ".", 3) {
		i, _ := strconv.Atoi(strings.TrimRightFunc(part, notDigit))
		n = append(n, i)
	}
	return n
}

func notDigit(r rune) bool { return r < '0' || r > '9' }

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
		// Only ever forward: opening About on an older build keeps the newer version seen.
		var seen string
		tx := db.WithContext(r.Context())
		if err := tx.Raw("SELECT last_seen_version FROM accounts WHERE id = ?", account(r).ID).Scan(&seen).Error; err != nil {
			return 0, nil, err
		}
		if !newerVersion(in.Version, seen) {
			return http.StatusNoContent, nil, nil
		}
		return http.StatusNoContent, nil, tx.Exec(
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
