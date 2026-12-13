package handlers

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

func TestEditorCreateUndoGrant(t *testing.T) {
	a := newAPI(t)
	building := a.create("buildings", `{"name":"HQ"}`)
	tech := a.session("tech@example.com", models.RoleTech)
	create := a.as(tech, "POST", "/api/v1/floors?editor_history=create", fmt.Sprintf(`{"name":"New","building_id":%d}`, building))
	if create.code != http.StatusCreated {
		t.Fatalf("create: %d %s", create.code, create.body)
	}
	id := int(create.json["item"].(map[string]any)["id"].(float64))
	token := create.json["undo_token"].(string)
	other := a.create("floors", fmt.Sprintf(`{"name":"Existing","building_id":%d}`, building))
	del := func(session, mode string, id int, want int) {
		t.Helper()
		req := httptest.NewRequest("DELETE", fmt.Sprintf("/api/v1/floors/%d%s", id, mode), nil)
		req.Header.Set("Authorization", "Bearer "+session)
		req.Header.Set("X-Editor-Undo", token)
		rec := httptest.NewRecorder()
		a.h.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("delete: %d %s, want %d", rec.Code, rec.Body.String(), want)
		}
	}
	del(tech, "", id, http.StatusForbidden)
	del(a.session("other@example.com", models.RoleTech), "?editor_history=protect", id, http.StatusForbidden)
	del(tech, "?editor_history=protect", other, http.StatusForbidden)
	del(tech, "?editor_history=protect", id, http.StatusNoContent)
}

func TestEditorSocketBatchAndDeleteEffects(t *testing.T) {
	a := newAPI(t)
	b := a.create("buildings", `{"name":"HQ"}`)
	f := a.create("floors", fmt.Sprintf(`{"name":"Floor","building_id":%d}`, b))
	room := a.create("rooms", fmt.Sprintf(`{"name":"Room","floor_id":%d}`, f))
	batch := func(type2 string) string {
		return fmt.Sprintf(`{"sockets":[{"name":"PS 1","room_id":%d,"type":"IEC 60320 C13","x":0,"y":0},{"name":"PS 2","room_id":%d,"type":%q,"x":1800,"y":0}]}`, room, room, type2)
	}
	const batchPath = "/api/v1/power-sockets/batch"
	a.must(422, "POST", batchPath, batch("invalid"))
	if got := strings.TrimSpace(a.must(200, "GET", "/api/v1/power-sockets", "").body); got != "[]" {
		t.Fatalf("failed line creation left sockets: %s", got)
	}
	a.must(201, "POST", batchPath, batch("IEC 60320 C13"))
	var sockets []models.PowerSocket
	if err := a.gdb.Order("id").Find(&sockets).Error; err != nil || len(sockets) != 2 {
		t.Fatalf("saved sockets: %v, %v", sockets, err)
	}
	first, second := sockets[0].ID, sockets[1].ID
	if err := a.gdb.Create(&models.PowerCable{ConsumerKind: models.KindPowerSupply, ConsumerID: 1, ProviderKind: models.KindPowerSocket, ProviderID: second}).Error; err != nil {
		t.Fatal(err)
	}
	remove := fmt.Sprintf(`{"remove":[%d,%d]}`, first, second)
	a.must(409, "POST", batchPath, remove)
	a.must(200, "GET", fmt.Sprintf("/api/v1/power-sockets/%d", first), "")
	a.must(200, "GET", fmt.Sprintf("/api/v1/power-sockets/%d", second), "")
	reply := a.must(200, "DELETE", fmt.Sprintf("/api/v1/power-sockets/%d?editor_history=report", second), "")
	if effects := reply.json["effects"].(map[string]any); effects["cables"] != true {
		t.Fatalf("missing cable effect: %s", reply.body)
	}
	a.must(204, "POST", batchPath, fmt.Sprintf(`{"remove":[%d]}`, first))
}
