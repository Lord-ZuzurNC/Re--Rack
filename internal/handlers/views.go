package handlers

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/pdf"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/render"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/report"
)

// Views registers GET /api/v1/views/{view}/export?format=pdf|svg (SPEC
// §14): global-visual and rack-view as a standalone SVG or a PDF through the
// SVG+text pipeline, device-list as a PDF table only. The query carries the
// view's state as the UI's URL does: the shared filter (render.ReadFilter),
// building and floor (global-visual), sort, desc=1 and kind (device-list: a
// comma-separated list of object kinds, empty for all), and repeated selected
// row keys (device-list), exporting all visible rows when no selected key is visible.
//
// It is a GET, so every role may call it: an export shows what the account
// already sees on the view, everything being readable by every role.
func Views(mux *http.ServeMux, db *gorm.DB, now func() time.Time) {
	mux.Handle("GET /api/v1/views/{view}/export", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		view, q := r.PathValue("view"), r.URL.Query()
		format := q.Get("format")
		f, err := render.ReadFilter(q)
		if err != nil {
			err = fmt.Errorf("%w: %v", errBadRequest, err)
		}
		vq := report.ViewQuery{Filter: f, Sort: q.Get("sort"), Desc: q.Get("desc") == "1", Selected: q["selected"]}
		for k := range strings.SplitSeq(q.Get("kind"), ",") {
			if k != "" {
				vq.Kinds = append(vq.Kinds, models.Kind(k))
			}
		}
		for k, dst := range map[string]*uint{"building": &vq.Building, "floor": &vq.Floor} {
			if v := q.Get(k); v != "" && err == nil {
				id, perr := strconv.ParseUint(v, 10, 0)
				if perr != nil {
					err = fmt.Errorf("%w: %s %q is not an id", errBadRequest, k, v)
				}
				*dst = uint(id)
			}
		}
		if err == nil && format != "pdf" && (format != "svg" || view == report.DeviceList) {
			err = fmt.Errorf("%w: format must be pdf, or svg for global-visual and rack-view, got %q", models.ErrInvalid, format)
		}
		var body []byte
		at := now()
		if err == nil {
			var doc pdf.Doc
			var d render.Drawing
			doc, d, err = report.ExportView(db, at, view, vq)
			switch {
			case err != nil:
			case format == "svg":
				body = render.Standalone(d)
			default:
				body, err = pdf.Build(doc)
			}
		}
		if err != nil {
			serve(func(*http.Request) (int, any, error) { return 0, nil, err })(w, r)
			return
		}
		w.Header().Set("Content-Type", map[string]string{"pdf": "application/pdf", "svg": "image/svg+xml"}[format])
		name := view
		if view == report.DeviceList {
			switch q.Get("kind") {
			case "rack":
				name = "racks"
			case "server,equipment,power-supply":
				name = "rackable"
			case "non-rack-equipment":
				name = "not-rackable"
			}
			name += "-" + at.UTC().Format(time.DateOnly)
		}
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="rerack-%s.%s"`, name, format))
		_, _ = w.Write(body)
	}))
}
