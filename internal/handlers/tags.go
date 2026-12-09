package handlers

import (
	"net/http"

	"gorm.io/gorm"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// Tags registers GET /api/v1/tags, every stored tag with how many items of
// each kind carry it (with matches=1, also how many objects match each filter),
// and POST /api/v1/tags/rename (admin only, authz.RouteAllowed)
// {"from","to","apply"}: renames, or merges into an existing tag, a free tag on
// every item; without "apply":true it only previews the counts.
func Tags(mux *http.ServeMux, db *gorm.DB) {
	mux.Handle("GET /api/v1/tags", serve(func(r *http.Request) (int, any, error) {
		uses, err := models.TagUses(db)
		if err != nil || r.URL.Query().Get("matches") != "1" {
			return http.StatusOK, uses, err
		}
		matches, err := models.TagMatches(db)
		return http.StatusOK, struct {
			Uses    []models.TagUse `json:"uses"`
			Matches []models.TagUse `json:"matches"`
		}{uses, matches}, err
	}))
	mux.Handle("POST /api/v1/tags/rename", serve(func(r *http.Request) (int, any, error) {
		var in struct {
			From  string `json:"from"`
			To    string `json:"to"`
			Apply bool   `json:"apply"`
		}
		if err := decode(r, &in); err != nil {
			return 0, nil, err
		}
		var out models.TagRename
		return http.StatusOK, &out, db.Transaction(func(tx *gorm.DB) (err error) {
			out, err = models.RenameTag(tx, in.From, in.To, in.Apply)
			return err
		})
	}))
}
