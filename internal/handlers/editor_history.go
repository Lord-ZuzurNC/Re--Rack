package handlers

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"slices"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/authz"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
	"gorm.io/gorm"
)

type editorCreation struct {
	Item      models.Model `json:"item"`
	UndoToken string       `json:"undo_token"`
}

// Grants only allow a session to undo creation of the specific record it made.
var editorSigningKey = func() [32]byte {
	var key [32]byte
	rand.Read(key[:])
	return key
}()

func editorUndoToken(r *http.Request, m models.Model) string {
	mac := hmac.New(sha256.New, editorSigningKey[:])
	raw, browser := sessionCredential(r)
	fmt.Fprintf(mac, "%s:%d:%s:%d", sessionHash(raw, browser), account(r).ID, m.Kind(), m.GetID())
	return hex.EncodeToString(mac.Sum(nil))
}

func canUndoCreation(r *http.Request, m models.Model) bool {
	proof := r.Header.Get("X-Editor-Undo")
	return editorHistoryKind(m.Kind()) && proof != "" && hmac.Equal([]byte(proof), []byte(editorUndoToken(r, m)))
}

type editorDeletion struct {
	Item    models.Model         `json:"item"`
	Effects models.DeleteEffects `json:"effects"`
}

func editorHistoryKind(kind models.Kind) bool {
	switch kind {
	case models.KindBuilding, models.KindFloor, models.KindRoom, models.KindStockArea,
		models.KindTable, models.KindRackSpace, models.KindPowerSocket, models.KindBuildingTemplate:
		return true
	}
	return false
}

func deleteEntity(tx *gorm.DB, r *http.Request, m models.Model, protect bool) (models.DeleteEffects, error) {
	var effects models.DeleteEffects
	a := account(r)
	if err := checkPlan(tx, a, m); err != nil {
		return effects, err
	}
	if err := checkProject(tx, a, m); err != nil {
		return effects, err
	}
	if !authz.CanDeleteContainer(a, m.Kind()) && !(protect && canUndoCreation(r, m)) {
		return effects, fmt.Errorf("%w: ask an admin to delete %s", errForbidden, models.Label(m))
	}
	if err := mayTouch(tx, a, models.ProjectOf(m), "delete "+models.Label(m)); err != nil {
		return effects, err
	}
	if rackID := models.RackOf(m); rackID != 0 {
		if err := models.Lock(tx, models.KindRack, rackID); err != nil {
			return effects, err
		}
	}
	// Lock an entity's row first (parent before child, like placement and approval)
	// so a concurrent write cannot land a child in a container being deleted.
	if m.Kind() == models.KindProject || slices.ContainsFunc(models.All, func(x any) bool { return x.(models.Model).Kind() == m.Kind() }) {
		if err := models.Lock(tx, m.Kind(), m.GetID()); err != nil {
			return effects, err
		}
	}
	if err := checkOpenEntities(tx, m); err != nil {
		return effects, err
	}
	if rack, ok := m.(*models.Rack); ok {
		if err := emptyRack(tx, r, rack); err != nil {
			return effects, err
		}
	}
	effects, err := models.DeleteWithEffects(tx, m)
	if err == nil && protect && (effects.Cables || effects.Related) {
		err = fmt.Errorf("%w: undo would remove connected cables, requests or alerts from %s", models.ErrConflict, models.Label(m))
	}
	if err == nil {
		err = audit(tx, a.ID, "delete", m, nil)
	}
	return effects, err
}

// socketBatch writes or removes one socket line as a single transaction.
func socketBatch(gdb *gorm.DB) http.Handler {
	return serve(func(r *http.Request) (int, any, error) {
		var batch struct {
			Sockets []models.PowerSocket `json:"sockets"`
			Remove  []uint               `json:"remove"`
		}
		if err := decode(r, &batch); err != nil {
			return 0, nil, err
		}
		if (len(batch.Sockets) == 0) == (len(batch.Remove) == 0) {
			return 0, nil, fmt.Errorf("%w: supply sockets to create or IDs to remove", errBadRequest)
		}
		err := gdb.Transaction(func(tx *gorm.DB) error {
			for i := range batch.Sockets {
				s := &batch.Sockets[i]
				s.ID = 0
				if err := insert(tx, account(r), s); err != nil {
					return err
				}
				if err := annotate(tx, account(r), s); err != nil {
					return err
				}
			}
			for _, id := range batch.Remove {
				var s models.PowerSocket
				if err := find(tx, &s, id); err != nil {
					return err
				}
				if _, err := deleteEntity(tx, r, &s, true); err != nil {
					return err
				}
			}
			return nil
		})
		if len(batch.Remove) > 0 {
			return http.StatusNoContent, nil, err
		}
		return http.StatusCreated, batch.Sockets, err
	})
}
