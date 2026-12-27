package handlers

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/authz"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

type selfAccount struct {
	models.Account
	LastSeenVersion string `json:"last_seen_version"`
}

func self(a models.Account) selfAccount {
	return selfAccount{Account: a, LastSeenVersion: a.LastSeenVersion}
}

// Requests registers the reservation request workflow (SPEC §5) under
// /api/v1/requests, plus GET /api/v1/me and GET /api/v1/me/projects. API registers it; it must sit
// behind RequireSession.
//
// A pending request occupies nothing: filing checks the placeholder against
// the rack's (or rack-space's) real current contents only, so two pending
// requests may ask for the same slot. The first approved wins; approving the
// other then fails with a 409 naming the approval now in the way. Only peers
// named in reject_ids are rejected atomically with the approval. Approval locks
// the request and its target rack or rack-space row to serialize approvals.
func Requests(mux *http.ServeMux, db *gorm.DB) {
	rq := requests{db, time.Now}
	mux.Handle("GET /api/v1/me", serve(func(r *http.Request) (int, any, error) {
		return http.StatusOK, self(account(r)), nil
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
		return http.StatusOK, slices.DeleteFunc(all, func(p models.Project) bool { return !authz.CanWriteProject(p) || !authz.CanFile(a, ms, p.ID) }), nil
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
			MuteMail    *bool  `json:"mute_mail"`
			MuteInApp   *bool  `json:"mute_in_app"`
		}
		if err := decode(r, &in); err != nil {
			return 0, nil, err
		}
		a := account(r)
		a.DisplayName = strings.TrimSpace(in.DisplayName)
		fields := []string{"display_name"}
		if a.GlobalRole == models.RoleViewer {
			if in.MuteMail != nil || in.MuteInApp != nil {
				return 0, nil, fmt.Errorf("%w: viewers can change their display name only", errForbidden)
			}
		} else {
			if in.MuteMail != nil {
				a.MuteMail = *in.MuteMail
				fields = append(fields, "mute_mail")
			}
			if in.MuteInApp != nil {
				a.MuteInApp = *in.MuteInApp
				fields = append(fields, "mute_in_app")
			}
		}
		if err := a.Validate(); err != nil {
			return 0, nil, err
		}
		err := db.Model(&a).Select(fields).Updates(&a).Error
		return http.StatusOK, self(a), err
	}))
}

// withdraw deletes a request (authz.CanWithdraw). Its item, once approved, stays.
func (rq requests) withdraw(r *http.Request) (int, any, error) {
	id, err := pathID(r)
	if err != nil {
		return 0, nil, err
	}
	return http.StatusNoContent, nil, rq.db.Transaction(func(tx *gorm.DB) error {
		var req models.Request
		if err := find(tx, &req, id); err != nil {
			return err
		}
		if req.Type == models.RequestRackPosition {
			kind, rackID := req.Target()
			if err := models.Lock(tx, kind, rackID); err != nil {
				return err
			}
		}
		req = models.Request{}
		if err := find(tx.Clauses(clause.Locking{Strength: "UPDATE"}), &req, id); err != nil {
			return err
		}
		a := account(r)
		ms, err := memberships(tx, a)
		if err != nil {
			return err
		}
		if !authz.CanWithdraw(a, ms, &req) {
			project, err := projectLabel(tx, req.ProjectID)
			if err != nil {
				return err
			}
			return fmt.Errorf("%w: ask the filer, an admin, or a system engineer or project manager of %s to delete request #%d", errForbidden, project, id)
		}
		if err := checkOpenProjects(tx, req.ProjectID); err != nil {
			return err
		}
		if err := tx.Delete(&req).Error; err != nil {
			return err
		}
		if err := auditRequest(tx, a.ID, "delete", &req, nil); err != nil {
			return err
		}
		if req.Status == models.StatusApproved {
			return models.PruneRequestRackRelation(tx, &req)
		}
		return nil
	})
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
		if req.ProjectID == 0 {
			return fmt.Errorf("%w: Choose a project for this reservation", models.ErrInvalid)
		}
		ms, err := memberships(tx, a)
		if err != nil {
			return err
		}
		if !authz.CanFile(a, ms, req.ProjectID) {
			project, err := projectLabel(tx, req.ProjectID)
			if err != nil {
				return err
			}
			return fmt.Errorf("%w: a request may only be filed against a project you hold a role on. Choose one of your projects or ask a project manager of %s for a role", errForbidden, project)
		}
		if err := checkOpenProjects(tx, req.ProjectID); err != nil {
			return err
		}
		now := rq.now()
		if err := req.Validate(now); err != nil {
			return err
		}
		if _, err := placeholder(tx, &req, now); err != nil {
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
func placeholder(tx *gorm.DB, req *models.Request, now time.Time) (models.Model, error) {
	switch req.Type {
	case models.RequestVM:
		return nil, vmHost(tx, req)
	case models.RequestItemReservation:
		return nil, reservable(tx, req, now)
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
	var server models.Server
	switch err := find(tx, &server, id); {
	case errors.Is(err, errNotFound):
		return fmt.Errorf("%w: the selected server no longer exists. Choose an internal server", models.ErrInvalid)
	case err != nil:
		return err
	}
	tags, err := tagsOf(tx, models.KindServer, id)
	if err != nil || slices.Contains(tags, models.TagInternal) {
		return err
	}
	return fmt.Errorf("%w: server %q is unavailable for VM hosting requests. Choose a server tagged %q", models.ErrInvalid, server.Name, models.TagInternal)
}

// reservable refuses an item-reservation request whose item does not exist,
// is not of the request's project (an internal one has none), or already
// carries a window: checked at filing and again at approval, as a slot is.
func reservable(tx *gorm.DB, req *models.Request, now time.Time) error {
	k, id := req.Target()
	item := models.New(k)
	switch err := find(tx, item, id); {
	case errors.Is(err, errNotFound):
		return fmt.Errorf("%w: the selected %s no longer exists. Open another object to reserve it", models.ErrInvalid, k)
	case err != nil:
		return err
	}
	itemLabel := models.Label(item)
	if models.ProjectOf(item) != req.ProjectID {
		project, err := projectLabel(tx, req.ProjectID)
		if err != nil {
			return err
		}
		return fmt.Errorf("%w: %s is unavailable to %s. Choose an object owned by that project", errForbidden, itemLabel, project)
	}
	if w := item.(interface{ Window() *models.Reservation }).Window(); w.BlocksRenewal(now) {
		return fmt.Errorf("%w: %s already has a reservation window. Choose another object or wait until its reservation ends", models.ErrConflict, itemLabel)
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
	if err := errors.Join(tx.First(&rack, *req.RackID).Error, tx.First(&p, req.ProjectID).Error); err != nil {
		return err
	}
	tags, err := tagsOf(tx, models.KindRack, rack.ID)
	if err != nil {
		return err
	}
	if authz.CanTarget(p, models.ProjectOf(&rack), tags) {
		return nil
	}
	return fmt.Errorf("%w: rack %q is unavailable to project %q. Pick one of that project's racks or an internal rack", errForbidden, rack.Name, p.ProjectName)
}

func (rq requests) list(r *http.Request) (int, any, error) {
	list := []models.Request{}
	query := rq.db.Model(&models.Request{})
	if r.URL.Query().Get("active_hosting") == "true" {
		query = query.Where("type <> ? OR status <> ? OR EXISTS (?)", models.RequestVM, models.StatusApproved, models.VMHostingTag(rq.db))
	}
	if err := query.Order("id").Find(&list).Error; err != nil {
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
	if err != nil {
		return err
	}
	ids := map[uint]struct{}{}
	for _, req := range reqs {
		ids[req.ProjectID] = struct{}{}
	}
	closedIDs := map[uint]bool{}
	for batch := range slices.Chunk(slices.Collect(maps.Keys(ids)), models.QueryBatchSize) {
		var found []uint
		if err := tx.Model(&models.Project{}).Where("id IN ? AND closed = ?", batch, true).Pluck("id", &found).Error; err != nil {
			return err
		}
		for _, id := range found {
			closedIDs[id] = true
		}
	}
	for _, req := range reqs {
		req.CanApprove = authz.CanDecide(a, ms, req)
		req.CanDelete = authz.CanWithdraw(a, ms, req)
		if req.Status == models.StatusPending {
			req.BlockedBy, err = blocker(tx, req, rq.now())
			if err != nil {
				return err
			}
		}
		if closedIDs[req.ProjectID] {
			req.CanApprove, req.CanDelete = false, false
			req.DecisionReason = "This project is closed. Reopen it before making changes."
		} else if !req.CanApprove {
			_, req.DecisionReason = decisionRefusal(a, ms, req, "this project")
		}
	}
	return name(tx, reqs)
}

// blocker returns the first approval whose live result occupies the target.
func blocker(tx *gorm.DB, req *models.Request, now time.Time) (*uint, error) {
	if req.Type == models.RequestVM {
		return nil, nil
	}
	var approved []models.Request
	query := tx.Where("status = ? AND type = ? AND id <> ?", models.StatusApproved, req.Type, req.ID)
	switch req.Type {
	case models.RequestRackPosition:
		query = query.Where("rack_id = ?", req.RackID)
	case models.RequestRackSpace:
		query = query.Where("rack_space_id = ?", req.RackSpaceID)
	case models.RequestItemReservation:
		query = query.Where("item_kind = ? AND item_id = ?", req.ItemKind, req.ItemID)
	}
	if err := query.Order("id").Find(&approved).Error; err != nil {
		return nil, err
	}
	for i := range approved {
		blocks, err := approved[i].Blocks(tx, req, now)
		if err != nil {
			return nil, err
		}
		if blocks {
			return &approved[i].ID, nil
		}
	}
	return nil, nil
}

// name sets each request's TargetName, and its Requester and Approver to the Label of the account
// that filed it and of the one that decided it. A decider deleted since
// (DecidedBy cleared) is models.DeletedAccount; a pending request has none.
func name(tx *gorm.DB, reqs []*models.Request) error {
	if len(reqs) == 0 {
		return nil
	}
	ids := map[uint]struct{}{}
	for _, req := range reqs {
		ids[req.AccountID] = struct{}{}
		if req.DecidedBy != nil {
			ids[*req.DecidedBy] = struct{}{}
		}
		if p := req.PreviousDecision; p != nil && p.DecidedBy != nil {
			ids[*p.DecidedBy] = struct{}{}
		}
	}
	labels := map[uint]string{}
	for batch := range slices.Chunk(slices.Collect(maps.Keys(ids)), models.QueryBatchSize) {
		var accs []models.Account
		if err := tx.Where("id IN ?", batch).Find(&accs).Error; err != nil {
			return err
		}
		for i := range accs {
			labels[accs[i].ID] = accs[i].Label()
		}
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
		if req.Status != models.StatusPending {
			req.Approver = deciderLabel(labels, req.DecidedBy)
		}
		if p := req.PreviousDecision; p != nil && p.Status != "" {
			p.Approver = deciderLabel(labels, p.DecidedBy)
		} else {
			req.PreviousDecision = nil
		}
	}
	return nil
}

func deciderLabel(labels map[uint]string, id *uint) string {
	if id != nil && labels[*id] != "" {
		return labels[*id]
	}
	return models.DeletedAccount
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
		var input struct {
			Reason    string `json:"reason"`
			RejectIDs []uint `json:"reject_ids"`
		}
		if r.Body != nil && r.Body != http.NoBody && r.ContentLength != 0 {
			if err := decode(r, &input); err != nil {
				return 0, nil, err
			}
		}
		if (status == models.StatusRejected && len(input.RejectIDs) > 0) || (status == models.StatusApproved && input.Reason != "") {
			return 0, nil, errBadRequest
		}
		a := account(r)
		var req models.Request
		return http.StatusOK, &req, rq.db.WithContext(r.Context()).Transaction(func(tx *gorm.DB) error {
			if err := find(tx, &req, id); err != nil {
				return err
			}
			if status == models.StatusApproved || req.Type == models.RequestRackPosition {
				// Lock the rack before its requests when approving or removing a relation.
				kind, targetID := req.Target()
				if err := models.Lock(tx, kind, targetID); err != nil {
					return err
				}
			}
			req = models.Request{}
			locked := tx.Clauses(clause.Locking{Strength: "UPDATE"})
			if err := find(locked, &req, id); err != nil {
				return err
			}
			ms, err := memberships(tx, a)
			if err != nil {
				return err
			}
			if !authz.CanDecide(a, ms, &req) {
				project, err := projectLabel(tx, req.ProjectID)
				if err != nil {
					return err
				}
				code, reason := decisionRefusal(a, ms, &req, project)
				return fmt.Errorf("%w: request #%d. %s", code, id, reason)
			}
			if err := checkOpenProjects(tx, req.ProjectID); err != nil {
				return err
			}
			if req.Status == status {
				return fmt.Errorf("%w: request #%d is already %s", models.ErrConflict, id, status)
			}
			now := rq.now().UTC()
			was := req
			if status == models.StatusApproved {
				blockedBy, err := blocker(tx, &req, now)
				if err != nil {
					return err
				}
				if blockedBy != nil {
					return approvalConflict{fmt.Sprintf("Blocked by approved #%d", *blockedBy)}
				}
				for _, otherID := range input.RejectIDs {
					var other models.Request
					if err := find(tx.Clauses(clause.Locking{Strength: "UPDATE"}), &other, otherID); err != nil {
						if errors.Is(err, errNotFound) {
							return fmt.Errorf("%w: #%d is no longer a pending request", models.ErrConflict, otherID)
						}
						return err
					}
					if otherID == id || other.Status != models.StatusPending || !req.ConflictsWith(&other) {
						return fmt.Errorf("%w: #%d is no longer a pending conflict for #%d", models.ErrConflict, otherID, id)
					}
					if !authz.CanDecide(a, ms, &other) {
						return fmt.Errorf("%w: you cannot reject #%d", errForbidden, otherID)
					}
					if err := checkOpenProjects(tx, other.ProjectID); err != nil {
						return err
					}
					was := other
					other.Status, other.DecidedBy, other.DecidedAt = models.StatusRejected, &a.ID, &now
					other.DecidedByRole = authz.ProjectRole(a, ms, other.ProjectID)
					other.RejectionReason = fmt.Sprintf("Conflicts with approved #%d", id)
					if err := tx.Save(&other).Error; err != nil {
						return err
					}
					if err := auditRequest(tx, a.ID, models.StatusRejected, &was, &other); err != nil {
						return err
					}
				}
				if err := approve(tx, &req, now); err != nil {
					message := strings.TrimPrefix(err.Error(), "conflict: ")
					if errors.Is(err, models.ErrConflict) {
						message, _, _ = strings.Cut(message, ". Try ")
						message, _, _ = strings.Cut(message, ". Choose ")
						return approvalConflict{message}
					}
					return fmt.Errorf("#%d cannot be approved: %w", id, err)
				}
			} else {
				err = unapprove(tx, &req)
			}
			if err != nil {
				return fmt.Errorf("request #%d cannot be %s: %w", id, status, err)
			}
			if req.Status != models.StatusPending {
				req.PreviousDecision = &models.PreviousDecision{
					Status: req.Status, DecidedBy: req.DecidedBy, DecidedAt: req.DecidedAt,
				}
			}
			req.Status, req.DecidedBy, req.DecidedAt = status, &a.ID, &now
			req.DecidedByRole = authz.ProjectRole(a, ms, req.ProjectID)
			req.RejectionReason = strings.TrimSpace(input.Reason)
			if err := tx.Save(&req).Error; err != nil {
				return err
			}
			if err := auditRequest(tx, a.ID, status, &was, &req); err != nil {
				return err
			}
			if status == models.StatusRejected && req.PreviousDecision != nil && req.PreviousDecision.Status == models.StatusApproved {
				if err := models.PruneRequestRackRelation(tx, &req); err != nil {
					return err
				}
			}
			return rq.annotate(tx, a, &req)
		})
	}
}

type approvalConflict struct{ message string }

func (e approvalConflict) Error() string { return e.message }
func (e approvalConflict) Unwrap() error { return models.ErrConflict }

// decisionRefusal explains an unavailable action and preserves its HTTP error class.
func decisionRefusal(a models.Account, ms []models.ProjectMembership, req *models.Request, project string) (error, string) {
	lead := authz.CanApprove(a, ms, req.ProjectID, 0) // requester 0 checks the role alone
	if req.Status == models.StatusPending {
		if lead {
			return errForbidden, fmt.Sprintf("You filed this request. Ask another system engineer or a project manager of %s to decide it.", project)
		}
		return errForbidden, fmt.Sprintf("Awaiting a system engineer or project manager of %s.", project)
	}
	code := errForbidden
	if lead {
		code = models.ErrConflict
	}
	if req.DecidedByRole == models.RoleSystemEngineer {
		return code, fmt.Sprintf("Only a project manager of %s can override this decision.", project)
	}
	return code, "This decision is final. File a new request if the reservation needs to change."
}

// approve creates the placeholder with its target already locked, then marks
// an internal target as used by the project (relate).
func approve(tx *gorm.DB, req *models.Request, now time.Time) error {
	kind, id := req.Target()
	item, err := placeholder(tx, req, now)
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
// Approving adds it if absent. Overriding a VM approval drops its relation
// unless another approval still targets the server. Rack relations are
// pruned after the request and its placed item have been updated.
func relate(tx *gorm.DB, req *models.Request, add bool) error {
	k, id := req.Target()
	if k == models.KindRackSpace || (k == models.KindRack && !add) {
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
// Overriding a VM approval also checks its relation and clears its alerts.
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
