package handlers

import (
	"fmt"
	"net/http"
	"slices"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/authz"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

func setProjectClosed(db *gorm.DB) func(*http.Request) (int, any, error) {
	return func(r *http.Request) (int, any, error) {
		id, err := pathID(r)
		if err != nil {
			return 0, nil, err
		}
		var in struct {
			Closed *bool `json:"closed"`
		}
		if err := decode(r, &in); err != nil {
			return 0, nil, err
		}
		if in.Closed == nil {
			return 0, nil, fmt.Errorf("%w: supply closed as true or false", errBadRequest)
		}
		var p models.Project
		return http.StatusOK, &p, db.Transaction(func(tx *gorm.DB) error {
			if err := find(tx.Clauses(clause.Locking{Strength: "UPDATE"}), &p, id); err != nil {
				return err
			}
			a := account(r)
			if err := manage(tx, a, id, "close or reopen it"); err != nil {
				return err
			}
			was := p
			if err := tx.Model(&p).UpdateColumn("closed", *in.Closed).Error; err != nil {
				return err
			}
			if was.Closed != p.Closed {
				if err := audit(tx, a.ID, "update", &was, &p); err != nil {
					return err
				}
			}
			return annotate(tx, a, &p)
		})
	}
}

// checkOpenProjects holds shared row locks until the write commits, so a close
// cannot finish while an accepted write to the project is in flight.
func checkOpenProjects(tx *gorm.DB, ids ...uint) error {
	ids = slices.DeleteFunc(ids, func(id uint) bool { return id == 0 })
	if len(ids) == 0 {
		return nil
	}
	var projects []models.Project
	if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Order("id").Find(&projects, ids).Error; err != nil {
		return err
	}
	for _, p := range projects {
		if !authz.CanWriteProject(p) {
			return fmt.Errorf("%w: project %q is closed. Reopen it before making changes", models.ErrConflict, p.ProjectName)
		}
	}
	return nil
}

// checkOpenEntities checks both sides of changes in ownership or membership.
func checkOpenEntities(tx *gorm.DB, entities ...models.Model) error {
	var ids []uint
	for _, m := range entities {
		switch v := m.(type) {
		case *models.Project:
			ids = append(ids, v.ID)
		case *models.MilestoneEvent:
			ids = append(ids, v.ProjectID)
		case *models.ProjectMembership:
			ids = append(ids, v.ProjectID)
		case *models.PowerCable:
			for _, end := range []struct {
				kind models.Kind
				id   uint
			}{{v.ConsumerKind, v.ConsumerID}, {v.ProviderKind, v.ProviderID}} {
				item := models.New(end.kind)
				if err := find(tx, item, end.id); err != nil {
					return err
				}
				ids = append(ids, models.ProjectOf(item))
			}
		default:
			ids = append(ids, models.ProjectOf(m))
		}
	}
	return checkOpenProjects(tx, ids...)
}
