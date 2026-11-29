package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"

	"gorm.io/gorm"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

var (
	errBadRequest = errors.New("bad request")
	errNotFound   = errors.New("not found")
)

// API registers the CRUD routes of every entity under /api/v1.
func API(mux *http.ServeMux, db *gorm.DB) {
	Resource[models.Building](mux, db, "buildings")
	Resource[models.Floor](mux, db, "floors")
	Resource[models.Room](mux, db, "rooms")
	Resource[models.RackSpace](mux, db, "rack-spaces")
	Resource[models.Table](mux, db, "tables")
	Resource[models.StockArea](mux, db, "stock-areas")
	Resource[models.PowerSocket](mux, db, "power-sockets")
	Resource[models.Rack](mux, db, "racks")
	Resource[models.Server](mux, db, "servers")
	Resource[models.Equipment](mux, db, "equipment")
	Resource[models.NonRackEquipment](mux, db, "non-rack-equipment")
	Resource[models.PowerSupply](mux, db, "power-supplies")
	Resource[models.Project](mux, db, "projects")
}

type entity[T any] interface {
	*T
	models.Model
}

// Resource registers POST/GET list, GET/PUT/DELETE by id for T under
// /api/v1/<path>. PUT replaces the whole entity. DELETE refuses a container
// that still holds anything.
func Resource[T any, P entity[T]](mux *http.ServeMux, db *gorm.DB, path string) {
	base := "/api/v1/" + path

	mux.Handle("POST "+base, serve(func(r *http.Request) (int, any, error) {
		v := P(new(T))
		if err := decode(r, v); err != nil {
			return 0, nil, err
		}
		v.SetID(0)
		return http.StatusCreated, v, db.Transaction(func(tx *gorm.DB) error {
			if err := validate(tx, v); err != nil {
				return err
			}
			return tx.Create(v).Error
		})
	}))

	mux.Handle("GET "+base, serve(func(*http.Request) (int, any, error) {
		list := []T{}
		err := db.Order("id").Find(&list).Error
		return http.StatusOK, list, err
	}))

	mux.Handle("GET "+base+"/{id}", serve(func(r *http.Request) (int, any, error) {
		id, err := pathID(r)
		if err != nil {
			return 0, nil, err
		}
		v := P(new(T))
		return http.StatusOK, v, find(db, v, id)
	}))

	mux.Handle("PUT "+base+"/{id}", serve(func(r *http.Request) (int, any, error) {
		id, err := pathID(r)
		if err != nil {
			return 0, nil, err
		}
		v := P(new(T))
		if err := decode(r, v); err != nil {
			return 0, nil, err
		}
		v.SetID(id)
		return http.StatusOK, v, db.Transaction(func(tx *gorm.DB) error {
			if err := find(tx, P(new(T)), id); err != nil {
				return err
			}
			if err := validate(tx, v); err != nil {
				return err
			}
			return tx.Save(v).Error
		})
	}))

	mux.Handle("DELETE "+base+"/{id}", serve(func(r *http.Request) (int, any, error) {
		id, err := pathID(r)
		if err != nil {
			return 0, nil, err
		}
		return http.StatusNoContent, nil, db.Transaction(func(tx *gorm.DB) error {
			v := P(new(T))
			if err := find(tx, v, id); err != nil {
				return err
			}
			child, err := models.FirstChild(tx, v.Kind(), id)
			if err != nil {
				return err
			}
			if child != "" {
				return fmt.Errorf("%w: %s %d still contains a %s", models.ErrConflict, v.Kind(), id, child)
			}
			return tx.Delete(v).Error
		})
	}))
}

// ponytail: validation and write share a transaction but no row lock, so two
// concurrent requests can still race (e.g. two racks into one rack-space).
// Add SELECT ... FOR UPDATE on the parent row if that ever matters.
func validate(tx *gorm.DB, m models.Model) error {
	if err := m.Validate(); err != nil {
		return err
	}
	return models.ValidateParent(tx, m)
}

func find(tx *gorm.DB, v any, id uint) error {
	err := tx.First(v, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return errNotFound
	}
	return err
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("%w: %v", errBadRequest, err)
	}
	return nil
}

func pathID(r *http.Request) (uint, error) {
	id, err := strconv.ParseUint(r.PathValue("id"), 10, 0)
	if err != nil {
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
			code, body = errorStatus(err), map[string]string{"error": err.Error()}
			if code == http.StatusInternalServerError {
				log.Printf("%s %s: %v", r.Method, r.URL.Path, err)
				body = map[string]string{"error": "internal error"}
			}
		}
		if body == nil {
			w.WriteHeader(code)
			return
		}
		w.Header().Set("Content-Type", "application/json")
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
	case errors.Is(err, models.ErrConflict):
		return http.StatusConflict
	}
	return http.StatusInternalServerError
}
