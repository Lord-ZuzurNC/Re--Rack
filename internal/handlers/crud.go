package handlers

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/authz"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/mail"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

var (
	errBadRequest = errors.New("bad request")
	errNotFound   = errors.New("not found")
)

// API registers the auth routes and the CRUD routes of every entity under
// /api/v1. Wrap the mux in RequireSession to enforce login and roles.
func API(mux *http.ServeMux, db *gorm.DB, m mail.Mailer) {
	Resource[models.Building](mux, db, "buildings")
	mux.Handle("POST /api/v1/buildings/{id}/origin", buildingOrigin(db))
	Resource[models.Floor](mux, db, "floors")
	Resource[models.Room](mux, db, "rooms")
	Resource[models.RackSpace](mux, db, "rack-spaces")
	Resource[models.Table](mux, db, "tables")
	Resource[models.StockArea](mux, db, "stock-areas")
	Resource[models.PowerSocket](mux, db, "power-sockets")
	mux.Handle("POST /api/v1/power-sockets/batch", socketBatch(db))
	Resource[models.Rack](mux, db, "racks")
	mux.Handle("GET /api/v1/racks/{id}/power", rackPower(db))
	Resource[models.Server](mux, db, "servers")
	Resource[models.Equipment](mux, db, "equipment")
	Resource[models.NonRackEquipment](mux, db, "non-rack-equipment")
	Resource[models.PowerSupply](mux, db, "power-supplies")
	Resource[models.Project](mux, db, "projects")
	mux.Handle("PATCH /api/v1/projects/{id}/closed", serve(setProjectClosed(db)))
	Resource[models.PowerCable](mux, db, "power-cables")
	Resource[models.MilestoneEvent](mux, db, "milestone-events")
	Templates(mux, db)
	// No plain POST: an account is created by confirming a mailed code (SPEC §5).
	resource[models.Account](mux, db, "accounts", false)
	Resource[models.ProjectMembership](mux, db, "project-memberships")
	Requests(mux, db)
	Notifications(mux, db)
	Reports(mux, db, m, time.Now)
	Views(mux, db, time.Now)
	Tags(mux, db)
	mux.Handle("GET /api/v1/audit", auditLog(db))

	au := auth{db, m}
	mux.Handle("GET /api/v1/auth/mail-mode", serve(func(*http.Request) (int, any, error) {
		return http.StatusOK, map[string]bool{"mail": mail.On(m)}, nil
	}))
	aboutRoutes(mux, db)
	mux.Handle("POST /api/v1/accounts", serve(au.requestAccount))
	mux.Handle("POST /api/v1/accounts/confirm", serve(au.confirmAccount))
	mux.Handle("GET /api/v1/accounts/pending", serve(au.listPendingAccounts))
	mux.Handle("DELETE /api/v1/accounts/pending/{id}", serve(au.cancelPendingAccount))
	mux.Handle("POST /api/v1/auth/request-link", http.HandlerFunc(au.requestLink))
	mux.Handle("POST /api/v1/auth/verify", http.HandlerFunc(au.verify))
	mux.Handle("POST /api/v1/auth/logout", http.HandlerFunc(au.logout))
}

type entity[T any] interface {
	*T
	models.Model
}

// Resource registers POST/GET list, GET/PUT/DELETE by id for T under
// /api/v1/<path>. PUT replaces the whole entity, except tags when the body
// leaves them out (see models.Tagged) and project_id when it does without a
// move (see models.KeepProject). Creating, moving and deleting an item are
// gated alike (checkCreate, checkMove, checkDelete). DELETE refuses a container
// that still holds anything, except a rack told what to do with its contents
// (see emptyRack). Each created hook runs in the create transaction
// after the insert; an error rolls the creation back.
func Resource[T any, P entity[T]](mux *http.ServeMux, db *gorm.DB, path string, created ...func(context.Context, *gorm.DB, P) error) {
	resource(mux, db, path, true, created...)
}

// resource is Resource, without the POST unless post.
func resource[T any, P entity[T]](mux *http.ServeMux, db *gorm.DB, path string, post bool, created ...func(context.Context, *gorm.DB, P) error) {
	base := "/api/v1/" + path

	if post {
		mux.Handle("POST "+base, serve(func(r *http.Request) (int, any, error) {
			v := P(new(T))
			if err := decode(r, v); err != nil {
				return 0, nil, err
			}
			v.SetID(0)
			err := db.Transaction(func(tx *gorm.DB) error {
				if err := insert(tx, account(r), v); err != nil {
					return err
				}
				for _, hook := range created {
					if err := hook(r.Context(), tx, v); err != nil {
						return err
					}
				}
				return annotate(tx, account(r), v)
			})
			if err == nil && r.URL.Query().Get("editor_history") == "create" && editorHistoryKind(v.Kind()) {
				return http.StatusCreated, editorCreation{Item: v, UndoToken: editorUndoToken(r, v)}, nil
			}
			return http.StatusCreated, v, err
		}))
	}

	// List filters are combined with AND.
	mux.Handle("GET "+base, serve(func(r *http.Request) (int, any, error) {
		list := []T{}
		query, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil {
			return 0, nil, fmt.Errorf("%w: invalid list query", errBadRequest)
		}
		model := P(new(T))
		q, err := filterList(db.Order("id"), model, query)
		if err != nil {
			return 0, nil, err
		}
		if model.Kind() == models.KindProject && query.Get("include_closed") != "true" {
			q = q.Where("closed = ?", false)
		}
		if tag := query.Get("tag"); tag != "" {
			q = q.Where("id IN (?)", db.Model(&models.Tag{}).Select("item_id").Where("kind = ? AND tag = ?", model.Kind(), tag))
		}
		if err := q.Find(&list).Error; err != nil {
			return 0, nil, err
		}
		ms := make([]models.Model, len(list))
		for i := range list {
			ms[i] = P(&list[i])
		}
		return http.StatusOK, list, annotate(db, account(r), ms...)
	}))

	mux.Handle("GET "+base+"/{id}", serve(func(r *http.Request) (int, any, error) {
		id, err := pathID(r)
		if err != nil {
			return 0, nil, err
		}
		v := P(new(T))
		if err := find(db, v, id); err != nil {
			return 0, nil, err
		}
		return http.StatusOK, v, annotate(db, account(r), v)
	}))

	update := serve(func(r *http.Request) (int, any, error) {
		id, err := pathID(r)
		if err != nil {
			return 0, nil, err
		}
		raw, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, 1<<20))
		if err != nil {
			return 0, nil, fmt.Errorf("%w: %v", errBadRequest, err)
		}
		r.Body = io.NopCloser(bytes.NewReader(raw))
		v := P(new(T))
		if err := decode(r, v); err != nil {
			return 0, nil, err
		}
		var sent map[string]json.RawMessage
		json.Unmarshal(raw, &sent) // decode accepted it: an object, or null (nothing sent)
		v.SetID(id)
		return http.StatusOK, v, db.Transaction(func(tx *gorm.DB) error {
			old := P(new(T))
			if old.Kind() == models.KindProject {
				if err := models.Lock(tx, models.KindProject, id); err != nil {
					return err
				}
				any(v).(*models.Project).Closed = false // only the state endpoint can change it
			}
			if err := find(tx, old, id); err != nil {
				return err
			}
			if _, ok := sent["project_id"]; !ok {
				models.KeepProject(old, v)
			}
			source, destination := models.RackOf(old), models.RackOf(v)
			if source != 0 && source != destination {
				// Lock both racks in ID order when moving between them.
				for _, rackID := range []uint{min(source, destination), max(source, destination)} {
					if rackID != 0 {
						if err := models.Lock(tx, models.KindRack, rackID); err != nil {
							return err
						}
					}
				}
			}
			if err := validate(tx, v); err != nil {
				return err
			}
			if err := checkTags(tx, account(r), v); err != nil {
				return err
			}
			if err := checkMove(tx, account(r), old, v); err != nil {
				return err
			}
			if err := checkPlan(tx, account(r), old, v); err != nil {
				return err
			}
			if err := checkProject(tx, account(r), old, v); err != nil {
				return err
			}
			if err := checkOpenEntities(tx, old, v); err != nil {
				return err
			}
			if err := tx.Save(v).Error; err != nil {
				return buildingWriteError(v, err)
			}
			if err := models.WriteTags(tx, v); err != nil {
				return err
			}
			if source != destination || models.ProjectOf(old) != models.ProjectOf(v) {
				if err := models.PruneRackRelation(tx, source, models.ProjectOf(old)); err != nil {
					return err
				}
			}
			action := "update"
			if models.Moved(old, v) {
				action = "move"
			}
			if action == "move" || len(models.AuditChanges(old, v)) > 0 {
				if err := audit(tx, account(r).ID, action, old, v); err != nil {
					return err
				}
			}
			return annotate(tx, account(r), v)
		})
	})
	if P(new(T)).Kind() != models.KindPowerCable {
		mux.Handle("PUT "+base+"/{id}", update)
	}

	mux.Handle("DELETE "+base+"/{id}", serve(func(r *http.Request) (int, any, error) {
		id, err := pathID(r)
		if err != nil {
			return 0, nil, err
		}
		mode := r.URL.Query().Get("editor_history")
		status := http.StatusNoContent
		var result *editorDeletion
		err = db.Transaction(func(tx *gorm.DB) error {
			v := P(new(T))
			if err := find(tx, v, id); err != nil {
				return err
			}
			if !editorHistoryKind(v.Kind()) {
				mode = ""
			}
			if mode == "report" {
				status = http.StatusOK
				if err := annotate(tx, account(r), v); err != nil {
					return err
				}
				result = &editorDeletion{Item: v}
			}
			effects, err := deleteEntity(tx, r, v, mode == "protect")
			if result != nil {
				result.Effects = effects
			}
			return err
		})
		if result != nil {
			return status, result, err
		}
		return status, nil, err
	}))
}

// Project deletion preflight has report and schedule counts. Only expose it on
// projects the reader can manage.
func annotate(tx *gorm.DB, a models.Account, ms ...models.Model) error {
	err := models.Annotate(tx, ms...)
	if err != nil || len(ms) == 0 || ms[0].Kind() != models.KindProject {
		return err
	}
	roles, err := memberships(tx, a)
	if err != nil {
		return err
	}
	projects := make([]*models.Project, 0, len(ms))
	for _, m := range ms {
		p := m.(*models.Project)
		p.DeleteBlockers = nil
		if authz.CanManageProject(a, roles, p.ID) {
			projects = append(projects, p)
		}
	}
	return models.LoadProjectDeleteBlockers(tx, projects...)
}

// insert creates m for a, as any POST does: validated, then refused unless a
// may plan it, tag it and create it there (checkPlan, checkTags, checkCreate),
// then written with its tags.
func insert(tx *gorm.DB, a models.Account, m models.Model) error {
	if p, ok := m.(*models.Project); ok {
		p.Closed = false
	}
	for _, check := range []func() error{
		func() error { return validate(tx, m) },
		func() error { return checkPlan(tx, a, m) },
		func() error { return checkTeam(tx, a, m) },
		func() error { return checkTags(tx, a, m) },
		func() error { return checkCreate(tx, a, m) },
		func() error { return checkOpenEntities(tx, m) },
		func() error { return buildingWriteError(m, tx.Create(m).Error) },
	} {
		if err := check(); err != nil {
			return err
		}
	}
	if err := audit(tx, a.ID, "create", nil, m); err != nil {
		return err
	}
	if m.Kind() == models.KindProject {
		if role := authz.CreatorProjectRole(a); role != "" {
			member := models.ProjectMembership{AccountID: a.ID, ProjectID: m.GetID(), Role: role}
			if err := tx.Create(&member).Error; err != nil {
				return err
			}
			if err := audit(tx, a.ID, "create", nil, &member); err != nil {
				return err
			}
		}
	}
	return models.WriteTags(tx, m)
}

// buildingWriteError names the proposed building if a concurrent write claimed
// its name after the preflight check.
func buildingWriteError(m models.Model, err error) error {
	if b, ok := m.(*models.Building); ok && errors.Is(err, gorm.ErrDuplicatedKey) {
		return fmt.Errorf("%w: a building named %q already exists", models.ErrConflict, strings.TrimSpace(b.Name))
	}
	return err
}

// emptyRack applies a rack DELETE's choice for its contents (SPEC §7):
// ?to_stock_area=<id> moves them to that stock-area, unmounted; ?cascade=true
// deletes them. With neither, they stay and the delete is refused as for any
// non-empty container.
func emptyRack(tx *gorm.DB, r *http.Request, rack *models.Rack) error {
	q := r.URL.Query()
	to, cascade := q.Get("to_stock_area"), q.Get("cascade")
	if to != "" && cascade != "" {
		return fmt.Errorf("%w: pass to_stock_area or cascade, not both", errBadRequest)
	}
	if to != "" {
		sa, err := strconv.ParseUint(to, 10, 0)
		if err != nil || sa > math.MaxInt64 {
			return fmt.Errorf("%w: invalid to_stock_area %q", errBadRequest, to)
		}
		u := uint(sa)
		if err := mayEmpty(tx, account(r), rack); err != nil {
			return err
		}
		if err := models.Audit(tx, account(r).ID, "empty", rack.Kind(), rack.ID, models.ProjectOf(rack),
			map[string]models.Change{"to_stock_area": {After: u}}); err != nil {
			return err
		}
		return models.EmptyRack(tx, rack.ID, &u)
	}
	if cascade == "" {
		return nil
	}
	if cascade != "true" {
		return fmt.Errorf("%w: cascade must be true, got %q", errBadRequest, cascade)
	}
	if err := mayEmpty(tx, account(r), rack); err != nil {
		return err
	}
	if err := models.Audit(tx, account(r).ID, "empty", rack.Kind(), rack.ID, models.ProjectOf(rack),
		map[string]models.Change{"cascade": {After: true}}); err != nil {
		return err
	}
	return models.EmptyRack(tx, rack.ID, nil)
}

// mayEmpty refuses emptying rack id, moving its contents out or deleting them,
// unless a may move or delete each of them (mayTouch on their projects).
func mayEmpty(tx *gorm.DB, a models.Account, rack *models.Rack) error {
	for _, m := range []models.Model{&models.Server{}, &models.Equipment{}, &models.PowerSupply{}} {
		var projects []uint // 0: an internal one
		if err := tx.Model(m).Distinct("COALESCE(project_id, 0)").Where("parent_type = ? AND parent_id = ?", models.KindRack, rack.ID).Pluck("COALESCE(project_id, 0)", &projects).Error; err != nil {
			return err
		}
		for _, p := range projects {
			if err := checkOpenProjects(tx, p); err != nil {
				return err
			}
			if err := mayTouch(tx, a, p, fmt.Sprintf("empty %s of its %s", models.Label(rack), m.Kind())); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkTags refuses adding or removing a tag on m that a may not
// (authz.CanTag): internal unless an admin, and a relation tag ever, approving
// a request writes those (SPEC §6). Tags m keeps as they are pass, whoever
// saves it.
func checkTags(tx *gorm.DB, a models.Account, m models.Model) error {
	changed, err := models.ChangedTags(tx, m)
	if err != nil {
		return err
	}
	for _, tag := range changed {
		if authz.CanTag(a, tag) {
			continue
		}
		if _, relation := models.Relation(tag); relation {
			if ok, err := mayDropVM(tx, a, m, tag); err != nil || ok {
				if err != nil {
					return err
				}
				continue
			}
			return fmt.Errorf("%w: the relation tag %q is written by approving a request, never by hand: keep the item's relation tags as they are", errForbidden, tag)
		}
		return fmt.Errorf("%w: only an admin may add or remove the tag %q", errForbidden, tag)
	}
	return nil
}

// mayDropVM reports whether a may drop, by hand, the changed relation tag tag
// from m: the one exception to relation tags being written by approval alone,
// ending a server's hosting of one project's VMs (SPEC §4). Only dropping
// (m stores tag), only "<p>::vm" on a server, only by an admin or a
// system-engineer or project-manager of p, who could override the approval
// that wrote it anyway.
func mayDropVM(tx *gorm.DB, a models.Account, m models.Model, tag string) (bool, error) {
	project, _ := models.Relation(tag)
	if m.Kind() != models.KindServer || tag != models.RelationTag(models.KindServer, project) {
		return false, nil
	}
	var stored int64
	var p models.Project
	ms, err := memberships(tx, a)
	if err := errors.Join(err,
		tx.Model(&models.Tag{}).Where("kind = ? AND item_id = ? AND tag = ?", m.Kind(), m.GetID(), tag).Count(&stored).Error,
		tx.Where("tag = ?", project).Limit(1).Find(&p).Error); err != nil {
		return false, err
	}
	if stored == 0 || p.ID == 0 || !authz.CanMove(a, ms, p.ID) {
		return false, nil
	}
	return true, checkOpenProjects(tx, p.ID)
}

// checkPlan refuses writing a milestone-event, as it is (ms[0]) and as it
// becomes (ms[1], on an update), of a project a may not plan for
// (authz.CanPlan). Any other entity passes.
func checkPlan(tx *gorm.DB, a models.Account, ms ...models.Model) error {
	for _, m := range ms {
		ev, ok := m.(*models.MilestoneEvent)
		if !ok {
			return nil
		}
		roles, err := memberships(tx, a)
		if err != nil {
			return err
		}
		if !authz.CanPlan(a, roles, ev.ProjectID) {
			return fmt.Errorf("%w: only a system-engineer or project-manager of project %d, or an admin, may write its milestone-events", errForbidden, ev.ProjectID)
		}
	}
	return nil
}

// checkProject refuses changing or deleting a project, as it is (ms[0]) and,
// on an update, as it becomes, or one of the roles on it, unless a may manage
// that project (authz.CanManageProject). Any other entity passes.
func checkProject(tx *gorm.DB, a models.Account, ms ...models.Model) error {
	if _, ok := ms[0].(*models.Project); !ok {
		return checkTeam(tx, a, ms...)
	}
	return manage(tx, a, ms[0].GetID(), "rename, recolour or delete it")
}

// checkTeam refuses writing a role on a project, as it is and as it becomes,
// unless a may manage that project. Any other entity passes.
func checkTeam(tx *gorm.DB, a models.Account, ms ...models.Model) error {
	for _, m := range ms {
		if pm, ok := m.(*models.ProjectMembership); ok {
			if err := manage(tx, a, pm.ProjectID, "grant, change or remove its roles"); err != nil {
				return err
			}
		}
	}
	return nil
}

// manage refuses what on project unless a may manage it.
func manage(tx *gorm.DB, a models.Account, project uint, what string) error {
	ms, err := memberships(tx, a)
	if err != nil || authz.CanManageProject(a, ms, project) {
		return err
	}
	var p models.Project
	tx.First(&p, project) // only names it in the refusal
	return fmt.Errorf("%w: only an admin or the project-manager of %q may %s", errForbidden, p.ProjectName, what)
}

// checkMove refuses moving m, stored as old (models.Moved), unless mayTouch
// allows it on old's project, then, into a new container, unless checkLanding
// does. Any other edit passes; staying in its container (a new mount, a new
// project) lands nowhere.
func checkMove(tx *gorm.DB, a models.Account, old, m models.Model) error {
	if !models.Moved(old, m) {
		return nil
	}
	project := models.ProjectOf(old)
	if err := mayTouch(tx, a, project, "move "+models.Label(old)); err != nil {
		return err
	}
	k, id := m.(models.Child).ParentRef()
	if ok, oid := old.(models.Child).ParentRef(); ok == k && oid == id {
		return nil
	}
	return checkLanding(tx, a, project, m)
}

// checkCreate refuses creating m, validated (its project inherited if it
// would be), as a move into its container would be refused: mayTouch on its
// project, then checkLanding. A container, of no project, needs only the
// generic write; an internal item already needed an admin to be tagged so.
func checkCreate(tx *gorm.DB, a models.Account, m models.Model) error {
	if !authz.CanCreate(a, m.Kind()) {
		return fmt.Errorf("%w: only an admin may create a %s", errForbidden, m.Kind())
	}
	project := models.ProjectOf(m)
	if err := mayTouch(tx, a, project, "create a "+string(m.Kind())); err != nil {
		return err
	}
	return checkLanding(tx, a, project, m)
}

// mayTouch refuses what (to move, create or delete an item) on project unless
// authz.CanMove allows a to: an item of no project, whoever may write.
func mayTouch(tx *gorm.DB, a models.Account, project uint, what string) error {
	ms, err := memberships(tx, a)
	if err != nil || authz.CanMove(a, ms, project) {
		return err
	}
	name, err := projectLabel(tx, project)
	if err != nil {
		return err
	}
	return fmt.Errorf("%w: only a system-engineer or project-manager of %s may %s", errForbidden, name, what)
}

func projectLabel(tx *gorm.DB, id uint) (string, error) {
	var p models.Project
	err := tx.Select("id", "project_name").Where("id = ?", id).Limit(1).Find(&p).Error
	if err != nil {
		return "", err
	}
	if p.ID == 0 {
		return "the selected project", nil
	}
	return fmt.Sprintf("project %q", p.ProjectName), nil
}

// checkLanding refuses putting m, an item of project, into its container when
// authz.CanLand denies it: a rack of another project or of none. An admin, or
// an item of no project, lands anywhere.
func checkLanding(tx *gorm.DB, a models.Account, project uint, m models.Model) error {
	if a.GlobalRole == models.RoleAdmin || project == 0 {
		return nil
	}
	k, id := m.(models.Child).ParentRef()
	dest := models.New(k)
	if err := find(tx, dest, id); err != nil {
		return err
	}
	destProject := models.ProjectOf(dest)
	var item models.Project
	var tags []string
	for _, err := range []error{
		tx.First(&item, project).Error,
		tx.Model(&models.Tag{}).Where("kind = ? AND item_id = ?", k, id).Pluck("tag", &tags).Error,
	} {
		if err != nil {
			return err
		}
	}
	if authz.CanLand(item, k, destProject, tags) {
		return nil
	}
	where := "has no project"
	if destProject != 0 {
		owner, err := projectLabel(tx, destProject)
		if err != nil {
			return err
		}
		where = "belongs to " + owner
	}
	return fmt.Errorf("%w: %s %s and cannot hold %s from project %q. Choose a rack of project %q or a rack tagged %q and %q",
		errForbidden, models.Label(dest), where, models.Label(m), item.ProjectName, item.ProjectName, models.TagInternal, models.RelationTag(models.KindRack, item.Tag))
}

func validate(tx *gorm.DB, m models.Model) error {
	if err := m.Validate(); err != nil {
		return err
	}
	if err := models.ValidateParent(tx, m); err != nil {
		return err
	}
	if err := models.ValidateRefs(tx, m); err != nil {
		return err
	}
	if c, ok := m.(models.Checker); ok {
		if err := c.Check(tx); err != nil {
			return err
		}
	}
	if t, ok := m.(*models.BuildingTemplate); ok {
		return validateTemplateLayout(tx, t.Layout)
	}
	return nil
}

func find(tx *gorm.DB, v any, id uint) error {
	err := tx.First(v, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return errNotFound
	}
	return err
}

// decode reads exactly one JSON value into v, refusing unknown fields. A project_id
// sent to an entity without one is a container told to own something (SPEC
// §3): invalid, not just malformed.
func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	err := dec.Decode(v)
	if m, ok := v.(models.Model); ok && err != nil && err.Error() == `json: unknown field "project_id"` {
		return fmt.Errorf("%w: a %s never has a project_id: only a rack, server, equipment, non-rack-equipment or power-supply does", models.ErrInvalid, m.Kind())
	}
	if err != nil {
		return fmt.Errorf("%w: %v", errBadRequest, err)
	}
	if dec.Decode(new(json.RawMessage)) != io.EOF {
		return fmt.Errorf("%w: unexpected data after JSON value", errBadRequest)
	}
	return nil
}

func filterList(q *gorm.DB, model models.Model, query url.Values) (*gorm.DB, error) {
	if query.Has("parent_type") || query.Has("parent_id") {
		kind := models.Kind(query.Get("parent_type"))
		id, err := listID(query, "parent_id")
		if err != nil || len(query["parent_type"]) != 1 || kind == "" {
			return nil, fmt.Errorf("%w: supply parent_type and a positive parent_id together", errBadRequest)
		}
		var supported bool
		q, supported = models.WithParent(q, model, kind, id)
		if !supported {
			return nil, fmt.Errorf("%w: %q is not a supported parent_type for %s", errBadRequest, kind, model.Kind())
		}
	}
	if query.Has("project_id") {
		id, err := listID(query, "project_id")
		if err != nil {
			return nil, err
		}
		if !models.HasProjectColumn(model) {
			return nil, fmt.Errorf("%w: project_id is not supported for %s", errBadRequest, model.Kind())
		}
		q = q.Where("project_id = ?", id)
	}
	return q, nil
}

func listID(query url.Values, key string) (uint, error) {
	// Bit size 0 parses at uint width so 32-bit builds cannot wrap; the cap keeps IDs within signed 64 bits.
	id, err := strconv.ParseUint(query.Get(key), 10, 0)
	if err != nil || id == 0 || id > math.MaxInt64 || len(query[key]) != 1 {
		return 0, fmt.Errorf("%w: %s must be a positive integer", errBadRequest, key)
	}
	return uint(id), nil
}

func acceptsGzip(headers []string) bool {
	for _, header := range headers {
		for _, encoding := range strings.Split(header, ",") {
			name, params, _ := strings.Cut(encoding, ";")
			if !strings.EqualFold(strings.TrimSpace(name), "gzip") {
				continue
			}
			if strings.TrimSpace(params) == "" {
				return true
			}
			key, value, _ := strings.Cut(strings.TrimSpace(params), "=")
			q, err := strconv.ParseFloat(value, 64)
			if key == "q" && err == nil && q > 0 && q <= 1 {
				return true
			}
		}
	}
	return false
}

func pathID(r *http.Request) (uint, error) {
	// Bit size 0 rejects values beyond uint on 32-bit builds; PostgreSQL bigint caps IDs at MaxInt64.
	id, err := strconv.ParseUint(r.PathValue("id"), 10, 0)
	if err != nil || id > math.MaxInt64 {
		return 0, fmt.Errorf("%w: invalid id %q", errBadRequest, r.PathValue("id"))
	}
	return uint(id), nil
}

// serve turns h's result into a response: body as JSON on success, or an
// {"error": ...} body whose status follows the error's kind.
func serve(h func(*http.Request) (int, any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		code, body, err := h(r)
		if err != nil {
			code = errorStatus(err)
			body = map[string]string{"error": err.Error()}
			// A constraint the checks missed (a race, a rule kept only in the
			// schema): never show its SQLSTATE text.
			switch {
			case errors.Is(err, gorm.ErrDuplicatedKey):
				body = map[string]string{"error": "conflict: this already exists: reload the page to see it"}
			case errors.Is(err, gorm.ErrForeignKeyViolated):
				body = map[string]string{"error": "conflict: something else still refers to this, or what it refers to is gone: reload the page and try again"}
			}
			if conflict, ok := errors.AsType[*models.ContainerDeleteConflict](err); ok {
				body = map[string]any{"error": err.Error(), "blockers": conflict.Blockers}
			}
			if conflict, ok := errors.AsType[*models.ProjectDeleteConflict](err); ok {
				body = map[string]any{"error": err.Error(), "delete_blockers": conflict.Project.DeleteBlockers}
			}
			if code == http.StatusInternalServerError {
				body = map[string]string{"error": "internal error"}
			}
		}
		if body == nil {
			w.WriteHeader(code)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Add("Vary", "Accept-Encoding")
		if r.Method != http.MethodHead && acceptsGzip(r.Header.Values("Accept-Encoding")) {
			w.Header().Set("Content-Encoding", "gzip")
			w.WriteHeader(code)
			zip := gzip.NewWriter(w)
			defer zip.Close()
			_ = json.NewEncoder(zip).Encode(body)
			return
		}
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(body)
	}
}

func errorStatus(err error) int {
	switch {
	case errors.Is(err, errBadRequest):
		return http.StatusBadRequest
	case errors.Is(err, errNotFound):
		return http.StatusNotFound
	case errors.Is(err, models.ErrInvalid):
		return http.StatusUnprocessableEntity
	case errors.Is(err, errUnauthorized):
		return http.StatusUnauthorized
	case errors.Is(err, errForbidden):
		return http.StatusForbidden
	case errors.Is(err, errTooMany):
		return http.StatusTooManyRequests
	case errors.Is(err, models.ErrConflict),
		errors.Is(err, gorm.ErrDuplicatedKey),
		errors.Is(err, gorm.ErrForeignKeyViolated):
		return http.StatusConflict
	}
	return http.StatusInternalServerError
}
