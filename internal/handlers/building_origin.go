package handlers

import (
	"fmt"
	"net/http"
	"slices"

	data "github.com/Lord-ZuzurNC/Re--Rack/internal/db"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func buildingOrigin(gdb *gorm.DB) http.Handler {
	return serve(func(r *http.Request) (int, any, error) {
		id, err := pathID(r)
		if err != nil {
			return 0, nil, err
		}
		var input struct {
			Walls []models.Point `json:"walls"`
			Draft []models.Point `json:"draft"`
			From  models.Point   `json:"from"`
			To    models.Point   `json:"to"`
		}
		if err := decode(r, &input); err != nil {
			return 0, nil, err
		}
		var out data.OriginGeometry
		err = gdb.Transaction(func(tx *gorm.DB) error {
			var b models.Building
			if err := find(tx.Clauses(clause.Locking{Strength: "UPDATE"}), &b, id); err != nil {
				return err
			}
			if !slices.Equal(b.Walls, input.Walls) {
				return fmt.Errorf("%w: walls changed since the plan was loaded", models.ErrConflict)
			}
			if !slices.Contains(b.Walls, input.From) && !slices.Contains(input.Draft, input.From) {
				return fmt.Errorf("%w: select a wall corner", models.ErrInvalid)
			}
			out, err = data.TranslateOrigin(tx, b, models.Point{X: input.From.X - input.To.X, Y: input.From.Y - input.To.Y})
			return err
		})
		return http.StatusOK, out, err
	})
}
