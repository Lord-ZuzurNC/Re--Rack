package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/authz"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// Requests registers the reservation request workflow (DESIGN §5) under
// /api/v1/requests, plus GET /api/v1/me. API registers it; it must sit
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
	mux.Handle("POST /api/v1/requests", serve(rq.file))
	mux.Handle("GET /api/v1/requests", serve(rq.list))
	mux.Handle("GET /api/v1/requests/{id}", serve(rq.get))
	mux.Handle("POST /api/v1/requests/{id}/approve", serve(rq.decide(models.StatusApproved)))
	mux.Handle("POST /api/v1/requests/{id}/reject", serve(rq.decide(models.StatusRejected)))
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
	var req models.Request
	if err := decode(r, &req); err != nil {
		return 0, nil, err
	}
	req = models.Request{
		AccountID: a.ID, ProjectID: req.ProjectID, Type: req.Type, Status: models.StatusPending,
		Reservation: req.Reservation, RackSpaceID: req.RackSpaceID, RackID: req.RackID,
		ItemKind: req.ItemKind, Item: req.Item,
	}
	return http.StatusCreated, &req, rq.db.Transaction(func(tx *gorm.DB) error {
		ms, err := memberships(tx, a)
		if err != nil {
			return err
		}
		var tags []string
		if err := tx.Model(&models.Tag{}).Where("kind = ? AND item_id = ?", models.KindProject, req.ProjectID).Pluck("tag", &tags).Error; err != nil {
			return err
		}
		if !authz.CanFile(a, ms, req.ProjectID, tags) {
			return fmt.Errorf("%w: a request may only be filed against a project you hold a role on, or one tagged %q", errForbidden, authz.TagInternal)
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
// generic POST would: fields, container, project, rack placement.
func placeholder(tx *gorm.DB, req *models.Request) (models.Model, error) {
	item, err := req.Placeholder()
	if err != nil {
		return nil, err
	}
	return item, validate(tx, item)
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

// annotate sets CanApprove on each request for account a.
func (rq requests) annotate(tx *gorm.DB, a models.Account, reqs ...*models.Request) error {
	ms, err := memberships(tx, a)
	for _, req := range reqs {
		req.CanApprove = authz.CanDecide(a, ms, req)
	}
	return err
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
// a concurrent approval into the same rack or rack-space waits for this one.
func approve(tx *gorm.DB, req *models.Request) error {
	kind, id := req.Target()
	if err := models.Lock(tx, kind, id); err != nil {
		return err
	}
	item, err := placeholder(tx, req)
	if err != nil {
		return err
	}
	if err := tx.Create(item).Error; err != nil {
		return err
	}
	itemID := item.GetID()
	req.ItemID = &itemID
	return nil
}

// unapprove deletes the placeholder an approval of req created, if any and
// still there, as a plain DELETE would: refused while it contains anything.
func unapprove(tx *gorm.DB, req *models.Request) error {
	if req.ItemID == nil {
		return nil
	}
	item := models.New(req.ItemKind)
	if err := models.Lock(tx, req.ItemKind, *req.ItemID); err != nil {
		return err
	}
	switch err := find(tx, item, *req.ItemID); {
	case errors.Is(err, errNotFound): // deleted since: nothing left to undo
	case err != nil:
		return err
	default:
		if err := models.Delete(tx, item); err != nil {
			return err
		}
	}
	req.ItemID = nil
	return nil
}
