package handlers

import (
	"fmt"
	"net/http"
	"os"
	"time"

	"gorm.io/gorm"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/authz"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/mail"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/report"
)

// reportEntry adds the computed PDF size without reading the PDF into report history.
type reportEntry struct {
	models.Report
	PDFBytes int `json:"pdf_bytes"`
}

// Reports registers SPEC §12 under /api/v1:
//
//   - POST reports {"type": "global-report"} or {"type": "project-report",
//     "project_id": n} generates one now (authz.CanReport); GET reports lists
//     the ones the account may view, scheduled ones included, newest first;
//     GET reports/{id}/pdf downloads one.
//   - DELETE reports/{id} removes one (authz.CanDeleteReport, narrower than
//     viewing it); each listed report says whether the reader may.
//   - GET reports/allowed: the project ids (0: global) the account may report
//     on and schedule, so the UI only offers those, and whether mail is on.
//   - GET, POST scheduled-reports, PUT and DELETE scheduled-reports/{id}
//     (authz.CanSchedule to write, CanReport to see). PUT edits the cadence,
//     the alert window and paused, never the scope. Recipients and the next
//     run are computed, never given (report.Recipients, Runner.Next).
//   - POST scheduled-reports/{id}/run runs one now (authz.CanSchedule) and
//     answers the schedule with how it went.
func Reports(mux *http.ServeMux, db *gorm.DB, m mail.Mailer, now func() time.Time) {
	// Built per call: PublicURL is set after the routes are.
	runner := func() report.Runner {
		return report.Runner{DB: db, Mailer: m, Now: now, Specs: report.Specs(os.Getenv), PublicURL: PublicURL}
	}
	mux.Handle("POST /api/v1/reports", serve(func(r *http.Request) (int, any, error) {
		var in struct {
			Type      string `json:"type"`
			ProjectID *uint  `json:"project_id"`
		}
		if err := decode(r, &in); err != nil {
			return 0, nil, err
		}
		switch {
		case in.Type == models.ReportGlobal && in.ProjectID != nil:
			return 0, nil, fmt.Errorf("%w: a global report covers every project", models.ErrInvalid)
		case in.Type == models.ReportProject && deref(in.ProjectID) == 0:
			return 0, nil, fmt.Errorf("%w: choose a project for this report", models.ErrInvalid)
		case in.Type != models.ReportGlobal && in.Type != models.ReportProject:
			return 0, nil, fmt.Errorf("%w: choose a global or project report", models.ErrInvalid)
		}
		a, project := account(r), deref(in.ProjectID)
		if err := mayReport(db, a, project); err != nil {
			return 0, nil, err
		}
		at := now()
		b, err := report.Generate(db, at, project, nil, a.Email)
		if err != nil {
			return 0, nil, err
		}
		rep := models.Report{Type: in.Type, ProjectID: in.ProjectID, CreatedBy: a.Email, CreatedAt: at, PDF: b, CanDelete: true}
		err = db.Create(&rep).Error
		return http.StatusCreated, reportEntry{Report: rep, PDFBytes: len(b)}, err
	}))

	mux.Handle("GET /api/v1/reports", serve(func(r *http.Request) (int, any, error) {
		var all []reportEntry
		if err := db.Model(&models.Report{}).Select("id, type, project_id, schedule_id, created_by, created_at, last_alerts, alerts_from, alerts_to, since_previous, length(pdf) AS pdf_bytes").Order("id DESC").Find(&all).Error; err != nil {
			return 0, nil, err
		}
		a := account(r)
		ms, err := memberships(db, a)
		if err != nil {
			return 0, nil, err
		}
		for i := range all {
			all[i].CanDelete = authz.CanDeleteReport(a, ms, all[i].CreatedBy, deref(all[i].ProjectID))
		}
		return visible(db, a, all, func(x reportEntry) *uint { return x.ProjectID })
	}))

	mux.Handle("GET /api/v1/reports/{id}/pdf", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var rep models.Report
		id, err := pathID(r)
		if err == nil {
			err = find(db, &rep, id)
		}
		if err == nil {
			err = mayReport(db, account(r), deref(rep.ProjectID))
		}
		if err != nil {
			serve(func(*http.Request) (int, any, error) { return 0, nil, err })(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		scope := "global"
		if rep.ProjectID != nil {
			scope = fmt.Sprintf("project-%d", *rep.ProjectID)
		}
		disposition := "inline"
		if r.URL.Query().Get("download") == "1" {
			disposition = "attachment"
		}
		w.Header().Set("Content-Disposition", fmt.Sprintf(`%s; filename="rerack-%s-report-%s-%d.pdf"`,
			disposition, scope, rep.CreatedAt.UTC().Format(time.DateOnly), rep.ID))
		w.Header().Set("Cache-Control", "private, no-store")
		_, _ = w.Write(rep.PDF)
	}))

	mux.Handle("DELETE /api/v1/reports/{id}", serve(func(r *http.Request) (int, any, error) {
		id, err := pathID(r)
		if err != nil {
			return 0, nil, err
		}
		var rep models.Report
		if err := find(db.Omit("pdf"), &rep, id); err != nil {
			return 0, nil, err
		}
		a := account(r)
		ms, err := memberships(db, a)
		if err != nil {
			return 0, nil, err
		}
		if !authz.CanDeleteReport(a, ms, rep.CreatedBy, deref(rep.ProjectID)) {
			return 0, nil, fmt.Errorf("%w: only its creator, an admin, or a system-engineer or project-manager of its project may delete report %d", errForbidden, id)
		}
		return http.StatusNoContent, nil, db.Delete(&rep).Error
	}))

	mux.Handle("GET /api/v1/reports/allowed", serve(func(r *http.Request) (int, any, error) {
		a := account(r)
		ms, err := memberships(db, a)
		if err != nil {
			return 0, nil, err
		}
		var ids []uint
		if err := db.Model(&models.Project{}).Order("id").Pluck("id", &ids).Error; err != nil {
			return 0, nil, err
		}
		rep, sched := []uint{}, []uint{}
		for _, id := range append([]uint{0}, ids...) {
			if authz.CanReport(a, ms, id) {
				rep = append(rep, id)
			}
			if authz.CanSchedule(a, ms, id) {
				sched = append(sched, id)
			}
		}
		return http.StatusOK, map[string]any{"report": rep, "schedule": sched, "mail": mail.On(m)}, nil
	}))

	mux.Handle("GET /api/v1/scheduled-reports", serve(func(r *http.Request) (int, any, error) {
		var all []models.ScheduledReport
		if err := db.Order("id").Find(&all).Error; err != nil {
			return 0, nil, err
		}
		for i := range all {
			if err := computed(runner(), &all[i]); err != nil {
				return 0, nil, err
			}
		}
		return visible(db, account(r), all, func(x models.ScheduledReport) *uint { return x.ProjectID })
	}))

	mux.Handle("POST /api/v1/scheduled-reports", serve(func(r *http.Request) (int, any, error) {
		var s models.ScheduledReport
		if err := decode(r, &s); err != nil {
			return 0, nil, err
		}
		a := account(r)
		s = models.ScheduledReport{ProjectID: s.ProjectID, Cadence: s.Cadence, Paused: s.Paused, SincePrevious: s.SincePrevious,
			LastAlerts: s.LastAlerts, AlertsFrom: s.AlertsFrom, AlertsTo: s.AlertsTo, CreatedBy: a.Email}
		if err := validate(db, &s); err != nil {
			return 0, nil, err
		}
		if err := maySchedule(db, a, deref(s.ProjectID)); err != nil {
			return 0, nil, err
		}
		if err := db.Create(&s).Error; err != nil {
			return 0, nil, err
		}
		return http.StatusCreated, &s, computed(runner(), &s)
	}))

	// schedule is the schedule of the path, for an account that may write it.
	schedule := func(r *http.Request) (models.ScheduledReport, error) {
		var s models.ScheduledReport
		id, err := pathID(r)
		if err == nil {
			err = find(db, &s, id)
		}
		if err == nil {
			err = maySchedule(db, account(r), deref(s.ProjectID))
		}
		return s, err
	}

	mux.Handle("PUT /api/v1/scheduled-reports/{id}", serve(func(r *http.Request) (int, any, error) {
		var in models.ScheduledReport
		if err := decode(r, &in); err != nil {
			return 0, nil, err
		}
		s, err := schedule(r)
		if err != nil {
			return 0, nil, err
		}
		s.Cadence, s.Paused, s.SincePrevious, s.LastAlerts, s.AlertsFrom, s.AlertsTo = in.Cadence, in.Paused, in.SincePrevious, in.LastAlerts, in.AlertsFrom, in.AlertsTo
		if err := validate(db, &s); err != nil {
			return 0, nil, err
		}
		// These columns alone: the scope, who made it and its run state stay.
		if err := db.Model(&s).Select("cadence", "paused", "since_previous", "last_alerts", "alerts_from", "alerts_to").Updates(&s).Error; err != nil {
			return 0, nil, err
		}
		return http.StatusOK, &s, computed(runner(), &s)
	}))

	mux.Handle("POST /api/v1/scheduled-reports/{id}/run", serve(func(r *http.Request) (int, any, error) {
		s, err := schedule(r)
		if err != nil {
			return 0, nil, err
		}
		rn := runner()
		// A run that failed is the answer (last_run_status), not an error of this call.
		if err := rn.RunOne(r.Context(), &s); err != nil && s.LastRunStatus != models.RunFailed {
			return 0, nil, err
		}
		return http.StatusOK, &s, computed(rn, &s)
	}))

	mux.Handle("DELETE /api/v1/scheduled-reports/{id}", serve(func(r *http.Request) (int, any, error) {
		s, err := schedule(r)
		if err != nil {
			return 0, nil, err
		}
		return http.StatusNoContent, nil, db.Delete(&s).Error
	}))
}

func deref(p *uint) uint {
	if p == nil {
		return 0
	}
	return *p
}

// mayReport refuses a report of project (0: global) a may not generate or view.
func mayReport(db *gorm.DB, a models.Account, project uint) error {
	ms, err := memberships(db, a)
	if err != nil || authz.CanReport(a, ms, project) {
		return err
	}
	if project == 0 {
		return fmt.Errorf("%w: only an admin may generate or view a global report", errForbidden)
	}
	return fmt.Errorf("%w: only an admin or a holder of a role on project %d may generate or view its reports", errForbidden, project)
}

// maySchedule refuses a schedule of project (0: global) a may not write.
func maySchedule(db *gorm.DB, a models.Account, project uint) error {
	ms, err := memberships(db, a)
	if err != nil || authz.CanSchedule(a, ms, project) {
		return err
	}
	return fmt.Errorf("%w: only an admin, or a system-engineer or project-manager of the project for its own, may schedule reports", errForbidden)
}

// visible keeps the rows of all whose scope (project of: nil global) a may view.
func visible[T any](db *gorm.DB, a models.Account, all []T, project func(T) *uint) (int, any, error) {
	ms, err := memberships(db, a)
	out := []T{}
	for _, x := range all {
		if authz.CanReport(a, ms, deref(project(x))) {
			out = append(out, x)
		}
	}
	return http.StatusOK, out, err
}

// computed fills the read-only fields of s: its recipients and its next run.
func computed(rn report.Runner, s *models.ScheduledReport) error {
	to, err := report.Recipients(rn.DB, deref(s.ProjectID))
	s.Recipients = []string{}
	for _, a := range to {
		s.Recipients = append(s.Recipients, a.Email)
	}
	s.NextRun = rn.Next(*s)
	return err
}
