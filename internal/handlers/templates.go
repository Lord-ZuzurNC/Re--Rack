package handlers

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/http"
	"slices"

	"gorm.io/gorm"

	data "github.com/Lord-ZuzurNC/Re--Rack/internal/db"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

// Templates registers the building-template routes (SPEC §15): the generic
// CRUD under /api/v1/building-templates, a new one stamped with the email of
// the account creating it, and POST .../{id}/apply, which creates a new
// building from the template and returns it.
func Templates(mux *http.ServeMux, db *gorm.DB) {
	Resource[models.BuildingTemplate](mux, db, "building-templates", func(ctx context.Context, tx *gorm.DB, t *models.BuildingTemplate) error {
		a, _ := ctx.Value(accountKey{}).(models.Account)
		t.CreatedBy = a.Email
		return tx.Model(t).Update("created_by", a.Email).Error
	})
	mux.Handle("POST /api/v1/building-templates/{id}/apply", serve(func(r *http.Request) (int, any, error) {
		id, err := pathID(r)
		if err != nil {
			return 0, nil, err
		}
		var body struct {
			Name       string `json:"name"`
			RackPrefix string `json:"rack_prefix"` // put before each rack's name, "PAR-" making "PAR-R01"
		}
		if err := decode(r, &body); err != nil {
			return 0, nil, err
		}
		b := &models.Building{}
		return http.StatusCreated, b, db.Transaction(func(tx *gorm.DB) error {
			var t models.BuildingTemplate
			if err := find(tx, &t, id); err != nil {
				return err
			}
			if err := apply(tx, account(r), t.Layout, body.Name, body.RackPrefix, b); err != nil {
				return err
			}
			return models.Annotate(tx, b)
		})
	}))
}

// validateTemplateLayout uses the same inserts as Apply, including checks
// between entities in the layout. Their rows are rolled back before saving
// the template. The admin role is used to validate the layout independently
// of who saves it, since only an admin can apply it.
func validateTemplateLayout(tx *gorm.DB, layout models.TemplateLayout) error {
	if err := tx.Exec("SAVEPOINT template_layout").Error; err != nil {
		return err
	}
	err := apply(tx, models.Account{GlobalRole: models.RoleAdmin}, layout, "Template validation "+rand.Text(), "", &models.Building{})
	if rollback := tx.Exec("ROLLBACK TO SAVEPOINT template_layout").Error; rollback != nil {
		return rollback
	}
	return err
}

// apply creates, for a, the building b named name and its whole subtree from
// l, each rack's name after prefix. Every entity goes through insert, so the rules of a plain POST hold: the
// racks and power-supplies are tagged internal (an admin's tag, SPEC §4).
func apply(tx *gorm.DB, a models.Account, l models.TemplateLayout, name, prefix string, b *models.Building) error {
	base := func(name string) models.Base { return models.Base{Name: name} }
	put := func(what string, m models.Model) error {
		if err := insert(tx, a, m); err != nil {
			return fmt.Errorf("%s: %w", what, err)
		}
		return nil
	}
	*b = models.Building{Base: base(name), Walls: slices.Clone(l.Walls)}
	if err := put("building", b); err != nil {
		return err
	}
	for _, f := range l.Floors {
		floor := &models.Floor{Base: base(f.Name), BuildingID: b.ID}
		if err := put("floor "+f.Name, floor); err != nil {
			return err
		}
		for _, s := range f.StockAreas {
			if err := put("stock-area "+s.Name, &models.StockArea{Base: base(s.Name), Parent: models.Parent{ParentType: models.KindFloor, ParentID: floor.ID}, Shape: models.Shape{Corners: s.Corners}}); err != nil {
				return err
			}
		}
		for _, rm := range f.Rooms {
			room := &models.Room{Base: base(rm.Name), Shape: models.Shape{Corners: rm.Corners}, FloorID: floor.ID}
			if err := put("room "+rm.Name, room); err != nil {
				return err
			}
			in := models.InRoom{RoomID: room.ID}
			for _, s := range rm.StockAreas {
				if err := put("stock-area "+s.Name, &models.StockArea{Base: base(s.Name), Parent: models.Parent{ParentType: models.KindRoom, ParentID: room.ID}, Shape: models.Shape{Corners: s.Corners}}); err != nil {
					return err
				}
			}
			for _, t := range rm.Tables {
				if err := put("table "+t.Name, &models.Table{Base: base(t.Name), InRoom: in, Shape: models.Shape{Corners: t.Corners}}); err != nil {
					return err
				}
			}
			for _, rs := range rm.RackSpaces {
				space := &models.RackSpace{Base: base(rs.Name), InRoom: in, Position: rs.Position, Orientation: rs.Orientation}
				if err := put("rack-space "+rs.Name, space); err != nil {
					return err
				}
				if rs.Rack == nil {
					continue
				}
				tr := rs.Rack
				rack := &models.Rack{Base: base(prefix + tr.Name), Parent: models.Parent{ParentType: models.KindRackSpace, ParentID: space.ID}, Height: tr.Height, Shape: tr.Shape}
				rack.Tags = []string{models.TagInternal}
				if err := put("rack "+rack.Name, rack); err != nil {
					return err
				}
				for _, ps := range tr.PowerSupplies {
					p := &models.PowerSupply{Base: base(ps.Name), Parent: models.Parent{ParentType: models.KindRack, ParentID: rack.ID},
						OutletCount: ps.OutletCount, SocketType: ps.SocketType, SizeU: ps.SizeU, MountMode: ps.MountMode, UPosition: ps.UPosition, Powered: models.Powered{PowerMode: ps.PowerMode}}
					p.Tags = []string{models.TagInternal}
					if err := put("power-supply "+ps.Name, p); err != nil {
						return err
					}
				}
			}
		}
	}
	if len(b.Walls) > 0 && b.Walls[0] != (models.Point{}) {
		geometry, err := data.TranslateOrigin(tx, *b, b.Walls[0])
		if err != nil {
			return err
		}
		b.Walls = geometry.Walls
	}
	return nil
}
