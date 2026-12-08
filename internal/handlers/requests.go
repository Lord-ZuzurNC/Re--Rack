package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/authz"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// Requests registers the reservation request workflow (SPEC §5) under
// /api/v1/requests, plus GET /api/v1/me and GET /api/v1/me/projects. API registers it; it must sit
// behind RequireSession.
//
// A pending request occupies nothing: filing checks the placeholder against
// the rack's (or rack-space's) real current contents only, so two pending
// requests may ask for the same slot. The first approved wins; approving the
// other then fails with a 409 naming the item now in the way, and the request
// stays pending for its approver to reject. Approval locks the request and its
// target rack or rack-space row, so concurrent approvals are serialized.
func Requests(mux *http.ServeMux, db *gorm.DB) {
	rq := requests{db, time.Now}
	mux.Handle("GET /api/v1/me", serve(func(r *http.Request) (int, any, error) {
		return http.StatusOK, account(r), nil
	}))
	// Every account, as colleagues see one: who is on a team and who can be
	// added to it, for any logged-in role. Settings, mute flags and login
	// times stay on the admin-only /accounts.
	mux.Handle("GET /api/v1/people", serve(func(r *http.Request) (int, any, error) {
		type person struct {
			ID          uint   `json:"id"`
			Email       string `json:"email"`
			DisplayName string `json:"display_name"`
			GlobalRole  string `json:"global_role"`
			Deactivated bool   `json:"deactivated"`
		}
		list := []person{}
		return http.StatusOK, list, db.Model(&models.Account{}).Order("id").Find(&list).Error
	}))
	// The projects the logged-in account may file a request against
	// (authz.CanFile): the request form's project list, nothing to refuse.
	mux.Handle("GET /api/v1/me/projects", serve(func(r *http.Request) (int, any, error) {
		a := account(r)
		ms, err := memberships(db, a)
		if err != nil {
			return 0, nil, err
		}
		all := []models.Project{} // [] not null when none
		if err := db.Order("id").Find(&all).Error; err != nil {
			return 0, nil, err
		}
		return http.StatusOK, slices.DeleteFunc(all, func(p models.Project) bool { return !authz.CanFile(a, ms, p.ID) }), nil
	}))
	mux.Handle("POST /api/v1/requests", serve(rq.file))
	mux.Handle("GET /api/v1/requests", serve(rq.list))
	mux.Handle("GET /api/v1/requests/{id}", serve(rq.get))
	mux.Handle("POST /api/v1/requests/{id}/approve", serve(rq.decide(models.StatusApproved)))
	mux.Handle("POST /api/v1/requests/{id}/reject", serve(rq.decide(models.StatusRejected)))
	mux.Handle("DELETE /api/v1/requests/{id}", serve(rq.withdraw))
	// PUT /me sets the display name and the channel opt-outs only.
	mux.Handle("PUT /api/v1/me", serve(func(r *http.Request) (int, any, error) {
		var in struct {
			DisplayName string `json:"display_name"`
			MuteMail    bool   `json:"mute_mail"`
			MuteInApp   bool   `json:"mute_in_app"`
		}
		if err := decode(r, &in); err != nil {
			return 0, nil, err
		}
		a := account(r)
		a.DisplayName, a.MuteMail, a.MuteInApp = strings.TrimSpace(in.DisplayName), in.MuteMail, in.MuteInApp
		if err := a.Validate(); err != nil {
			return 0, nil, err
		}
		return http.StatusOK, &a, db.Model(&a).Select("display_name", "mute_mail", "mute_in_app").Updates(&a).Error
	}))
}

// withdraw deletes a request (authz.CanWithdraw). Its item, once approved, stays.
func (rq requests) withdraw(r *http.Request) (int, any, error) {
	id, err := pathID(r)
	if err != nil {
		return 0, nil, err
	}
	var req models.Request
	if err := find(rq.db, &req, id); err != nil {
		return 0, nil, err
	}
	a := account(r)
	ms, err := memberships(rq.db, a)
	if err != nil {
		return 0, nil, err
	}
	if !authz.CanWithdraw(a, ms, &req) {
		return 0, nil, fmt.Errorf("%w: only its filer, an admin, or a system-engineer or project-manager of project %d may delete request %d", errForbidden, req.ProjectID, id)
	}
	return http.StatusNoContent, nil, rq.db.Delete(&req).Error
}

type requests struct {
	db  *gorm.DB
	now func() time.Time
}

// file stores a new pending request from the logged-in account against a
// project it may file against (authz.CanFile), once its placeholder passes
// every rule it will be held to on approval.
func (rq requests) file(r *http.Request) (int, any, error) {
	a := account(r)
	var in models.Request
	if err := decode(r, &in); err != nil {
		return 0, nil, err
	}
	req := models.Request{
		AccountID: a.ID, ProjectID: in.ProjectID, Type: in.Type, Status: models.StatusPending,
		Reservation: in.Reservation, RackSpaceID: in.RackSpaceID, RackID: in.RackID, ServerID: in.ServerID,
		ItemKind: in.ItemKind, Item: in.Item,
	}
	if req.Type == models.RequestItemReservation {
		req.ItemID = in.ItemID // the item it reserves; any other type's is set on approval
	}
	return http.StatusCreated, &req, rq.db.Transaction(func(tx *gorm.DB) error {
		ms, err := memberships(tx, a)
		if err != nil {
			return err
		}
		if !authz.CanFile(a, ms, req.ProjectID) {
			return fmt.Errorf("%w: a request may only be filed against a project you hold a role on", errForbidden)
		}
		if err := req.Validate(rq.now()); err != nil {
			return err
		}
		if _, err := placeholder(tx, &req); err != nil {
			return err
		}
		if err := tx.Create(&req).Error; err != nil {
			return err
		}
		return rq.annotate(tx, a, &req)
	})
}

// placeholder builds req's item and checks it against the database as the
// generic POST would: fields, container, project, rack placement; then, into
// a rack, the landing rule of a move (mayLand). A vm request has no item
// (nil): its server must be internal (vmHost). Nor has an item-reservation
// request: its item must be free to reserve (reservable).
func placeholder(tx *gorm.DB, req *models.Request) (models.Model, error) {
	switch req.Type {
	case models.RequestVM:
		return nil, vmHost(tx, req)
	case models.RequestItemReservation:
		return nil, reservable(tx, req)
	}
	item, err := req.Placeholder()
	if err != nil {
		return nil, err
	}
	if err := validate(tx, item); err != nil {
		return nil, err
	}
	return item, mayLand(tx, req)
}

// vmHost refuses a vm request whose server does not exist or is not
// internal: a project's VMs on its own server need no request.
func vmHost(tx *gorm.DB, req *models.Request) error {
	_, id := req.Target()
	var n int64
	if err := tx.Model(&models.Server{}).Where("id = ?", id).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("%w: server %d does not exist", models.ErrInvalid, id)
	}
	tags, err := tagsOf(tx, models.KindServer, id)
	if err != nil || slices.Contains(tags, models.TagInternal) {
		return err
	}
	return fmt.Errorf("%w: a vm request targets a server tagged %q; server %d is not", models.ErrInvalid, models.TagInternal, id)
}

// reservable refuses an item-reservation request whose item does not exist,
// is not of the request's project (an internal one has none), or already
// carries a window: checked at filing and again at approval, as a slot is.
func reservable(tx *gorm.DB, req *models.Request) error {
	k, id := req.Target()
	item := models.New(k)
	switch err := find(tx, item, id); {
	case errors.Is(err, errNotFound):
		return fmt.Errorf("%w: %s %d does not exist", models.ErrInvalid, k, id)
	case err != nil:
		return err
	}
	if p := models.ProjectOf(item); p != req.ProjectID {
		return fmt.Errorf("%w: a request of project %d may only reserve an item of that project; %s %d is of project %d", errForbidden, req.ProjectID, k, id, p)
	}
	if w := item.(interface{ Window() *models.Reservation }).Window(); w.ReservationFrom != nil || w.ReservationTo != nil {
		return fmt.Errorf("%w: %s %d already carries a reservation window", models.ErrConflict, k, id)
	}
	return nil
}

func tagsOf(tx *gorm.DB, k models.Kind, id uint) ([]string, error) {
	var tags []string
	return tags, tx.Model(&models.Tag{}).Where("kind = ? AND item_id = ?", k, id).Pluck("tag", &tags).Error
}

// mayLand refuses a rack-position request into a rack its project may not
// target (authz.CanTarget, SPEC §5-6): only the project's own rack, or an
// internal one, which approving marks "<its tag>::srv". Checked at filing and
// again at approval, the rack may have changed in between.
func mayLand(tx *gorm.DB, req *models.Request) error {
	if req.Type != models.RequestRackPosition {
		return nil
	}
	var rack models.Rack
	var p models.Project
	var tags []string
	if err := errors.Join(tx.First(&rack, *req.RackID).Error, tx.First(&p, req.ProjectID).Error,
		tx.Model(&models.Tag{}).Where("kind = ? AND item_id = ?", models.KindRack, rack.ID).Pluck("tag", &tags).Error); err != nil {
		return err
	}
	if authz.CanTarget(p, models.ProjectOf(&rack), tags) {
		return nil
	}
	return fmt.Errorf("%w: a request of project %d %q may only target a rack of that project, or one tagged %q; rack %d is not",
		errForbidden, p.ID, p.ProjectName, models.TagInternal, rack.ID)
}

func (rq requests) list(r *http.Request) (int, any, error) {
	list := []models.Request{}
	if err := rq.db.Order("id").Find(&list).Error; err != nil {
		return 0, nil, err
	}
	ptrs := make([]*models.Request, len(list))
	for i := range list {
		ptrs[i] = &list[i]
	}
	return http.StatusOK, list, rq.annotate(rq.db, account(r), ptrs...)
}

func (rq requests) get(r *http.Request) (int, any, error) {
	id, err := pathID(r)
	if err != nil {
		return 0, nil, err
	}
	var req models.Request
	if err := find(rq.db, &req, id); err != nil {
		return 0, nil, err
	}
	return http.StatusOK, &req, rq.annotate(rq.db, account(r), &req)
}

// annotate sets CanApprove and CanDelete on each request for account a, and
// names its requester and decider.
func (rq requests) annotate(tx *gorm.DB, a models.Account, reqs ...*models.Request) error {
	ms, err := memberships(tx, a)
	for _, req := range reqs {
		req.CanApprove = authz.CanDecide(a, ms, req)
		req.CanDelete = authz.CanWithdraw(a, ms, req)
	}
	return errors.Join(err, name(tx, reqs))
}

// name sets each request's TargetName, and its Requester and Approver to the Label of the account
// that filed it and of the one that decided it. A decider deleted since
// (DecidedBy cleared) is models.DeletedAccount; a pending request has none.
func name(tx *gorm.DB, reqs []*models.Request) error {
	if len(reqs) == 0 {
		return nil
	}
	var ids []uint
	for _, req := range reqs {
		ids = append(ids, req.AccountID)
		if req.DecidedBy != nil {
			ids = append(ids, *req.DecidedBy)
		}
	}
	var accs []models.Account
	if err := tx.Where("id IN ?", ids).Find(&accs).Error; err != nil {
		return err
	}
	labels := map[uint]string{}
	for i := range accs {
		labels[accs[i].ID] = accs[i].Label()
	}
	for _, req := range reqs {
		if k, id := req.Target(); id != 0 {
			var names []string
			if err := tx.Model(models.New(k)).Where("id = ?", id).Pluck("name", &names).Error; err != nil {
				return err
			}
			if len(names) > 0 {
				req.TargetName = names[0]
			}
		}
		req.Requester = labels[req.AccountID]
		switch {
		case req.DecidedBy != nil:
			req.Approver = labels[*req.DecidedBy]
		case req.Status != models.StatusPending:
			req.Approver = models.DeletedAccount
		}
	}
	return nil
}

func memberships(tx *gorm.DB, a models.Account) ([]models.ProjectMembership, error) {
	var ms []models.ProjectMembership
	return ms, tx.Where("account_id = ?", a.ID).Find(&ms).Error
}

// decide approves or rejects a request (authz.CanDecide): a pending one, or,
// as a project-manager of its project, one a system-engineer decided. Either
// decider alone suffices, there is no sign-off chain. Approving re-checks the
// placeholder against the target's current contents, then creates it;
// overriding an approval deletes it again, refused while it holds anything.
func (rq requests) decide(status string) func(*http.Request) (int, any, error) {
	return func(r *http.Request) (int, any, error) {
		id, err := pathID(r)
		if err != nil {
			return 0, nil, err
		}
		a := account(r)
		var req models.Request
		return http.StatusOK, &req, rq.db.Transaction(func(tx *gorm.DB) error {
			if err := find(tx.Clauses(clause.Locking{Strength: "UPDATE"}), &req, id); err != nil {
				return err
			}
			ms, err := memberships(tx, a)
			if err != nil {
				return err
			}
			if !authz.CanDecide(a, ms, &req) {
				return refusal(a, ms, &req)
			}
			if req.Status == status {
				return fmt.Errorf("%w: request %d is already %s", models.ErrConflict, id, status)
			}
			if status == models.StatusApproved {
				err = approve(tx, &req)
			} else {
				err = unapprove(tx, &req)
			}
			if err != nil {
				return fmt.Errorf("request %d cannot be %s: %w", id, status, err)
			}
			// CanApprove stays false: the decider cannot override their own decision.
			now := rq.now()
			req.Status, req.DecidedBy, req.DecidedAt = status, &a.ID, &now
			req.DecidedByRole = authz.ProjectRole(a, ms, req.ProjectID)
			return tx.Save(&req).Error
		})
	}
}

// refusal says why a may not decide req.
func refusal(a models.Account, ms []models.ProjectMembership, req *models.Request) error {
	switch {
	case !authz.CanApprove(a, ms, req.ProjectID, 0): // requester 0 is no account: the role alone decides
		return fmt.Errorf("%w: only a system-engineer or project-manager of project %d may decide request %d", errForbidden, req.ProjectID, req.ID)
	case req.Status == models.StatusPending:
		return fmt.Errorf("%w: a system-engineer may not decide request %d, which they filed", errForbidden, req.ID)
	case req.DecidedByRole == models.RoleProjectManager:
		return fmt.Errorf("%w: request %d is %s by a project-manager, final", models.ErrConflict, req.ID, req.Status)
	}
	return fmt.Errorf("%w: request %d is %s, not pending", models.ErrConflict, req.ID, req.Status)
}

// approve creates req's placeholder item, after locking its container row so
// a concurrent approval into the same rack or rack-space waits for this one,
// then marks an internal target as used by the project (relate).
func approve(tx *gorm.DB, req *models.Request) error {
	kind, id := req.Target()
	if err := models.Lock(tx, kind, id); err != nil {
		return err
	}
	item, err := placeholder(tx, req)
	if err != nil {
		return err
	}
	if req.Type == models.RequestItemReservation {
		return tx.Model(models.New(kind)).Where("id = ?", id).
			Updates(map[string]any{"reservation_from": req.ReservationFrom, "reservation_to": req.ReservationTo}).Error
	}
	if item != nil {
		if err := tx.Create(item).Error; err != nil {
			return err
		}
		itemID := item.GetID()
		req.ItemID = &itemID
	}
	return relate(tx, req, true)
}

// relate adds (add) or drops the relation tag of req's project on its target
// when that target is internal (SPEC §4, §6): "<tag>::srv" on a rack for a
// rack-position request, "<tag>::vm" on a server for a vm one; a rack-space
// request relates nothing, nor does a request into the project's own rack.
// Approving adds it, if not there yet; overriding an approval drops it unless
// another approved request of the project still targets the same item.
func relate(tx *gorm.DB, req *models.Request, add bool) error {
	k, id := req.Target()
	if k == models.KindRackSpace {
		return nil
	}
	var p models.Project
	tags, err := tagsOf(tx, k, id)
	if err := errors.Join(err, tx.First(&p, req.ProjectID).Error); err != nil || !slices.Contains(tags, models.TagInternal) {
		return err
	}
	tag := models.RelationTag(k, p.Tag)
	if add {
		return models.AddRelation(tx, k, id, tag)
	}
	var n int64
	err = tx.Model(&models.Request{}).Where("project_id = ? AND status = ? AND id <> ?", req.ProjectID, models.StatusApproved, req.ID).
		Where(strings.ReplaceAll(string(k), "-", "_")+"_id = ?", id).Count(&n).Error
	if err != nil || n > 0 {
		return err
	}
	return models.DropRelation(tx, k, id, tag)
}

// unreserve undoes an approved item-reservation request: its item's window
// is cleared, unless changed since (no longer ending on the request's
// reservation_to). The item itself always stays. Rejecting a pending one
// changes nothing.
func unreserve(tx *gorm.DB, req *models.Request) error {
	if req.Status != models.StatusApproved {
		return nil
	}
	k, id := req.Target()
	return tx.Model(models.New(k)).Where("id = ? AND reservation_to = ?", id, req.ReservationTo).
		Updates(map[string]any{"reservation_from": nil, "reservation_to": nil}).Error
}

// unapprove deletes the placeholder an approval of req created, if any and
// still there, as a plain DELETE would: refused while it contains anything.
// Overriding an approval also drops the relation it added (relate) and a vm
// request's reservation alerts.
func unapprove(tx *gorm.DB, req *models.Request) error {
	if req.Type == models.RequestItemReservation {
		return unreserve(tx, req)
	}
	if req.Status == models.StatusApproved {
		// A vm request's reservation alerts go, as an item's go with it.
		if err := errors.Join(relate(tx, req, false), models.ForgetAlerts(tx, models.KindRequest, req.ID)); err != nil {
			return err
		}
	}
	if req.ItemID == nil {
		return nil
	}
	item, itemID := models.New(req.ItemKind), *req.ItemID
	if err := models.Lock(tx, req.ItemKind, itemID); err != nil {
		return err
	}
	// Detached first: deleting the item deletes the requests still pointing at
	// it. This also sets req.ItemID to nil, as the rejection leaves it.
	if err := tx.Model(req).Update("item_id", nil).Error; err != nil {
		return err
	}
	switch err := find(tx, item, itemID); {
	case errors.Is(err, errNotFound): // deleted since: nothing left to undo
	case err != nil:
		return err
	default:
		if err := models.Delete(tx, item); err != nil {
			return err
		}
	}
	return nil
}
