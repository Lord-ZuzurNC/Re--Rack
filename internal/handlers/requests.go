package handlers

import (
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

// file stores a new pending request from the logged-in account, once its
// placeholder passes every rule it will be held to on approval.
func (rq requests) file(r *http.Request) (int, any, error) {
	a := account(r)
	if !authz.CanFile(a) {
		return 0, nil, fmt.Errorf("%w: a %s account cannot file a request", errForbidden, a.GlobalRole)
	}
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
		req.CanApprove = req.Status == models.StatusPending && authz.CanApprove(a, ms, req.ProjectID)
	}
	return err
}

func memberships(tx *gorm.DB, a models.Account) ([]models.ProjectMembership, error) {
	var ms []models.ProjectMembership
	return ms, tx.Where("account_id = ?", a.ID).Find(&ms).Error
}

// decide approves or rejects a pending request. Only a system-engineer or
// project-manager of the request's project may (authz.CanApprove), either
// one alone: DESIGN §5's "project manager bypasses system engineer" means no
// sign-off chain, not a second step. Approving first re-checks the
// placeholder against the target's current contents, then creates it.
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
			if !authz.CanApprove(a, ms, req.ProjectID) {
				return fmt.Errorf("%w: only a system-engineer or project-manager of project %d may decide request %d", errForbidden, req.ProjectID, id)
			}
			if req.Status != models.StatusPending {
				return fmt.Errorf("%w: request %d is %s, not pending", models.ErrConflict, id, req.Status)
			}
			if status == models.StatusApproved {
				if err := approve(tx, &req); err != nil {
					return fmt.Errorf("request %d cannot be approved: %w", id, err)
				}
			}
			// Decided, it is no longer pending: CanApprove stays false.
			now := rq.now()
			req.Status, req.DecidedBy, req.DecidedAt = status, &a.ID, &now
			return tx.Save(&req).Error
		})
	}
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
