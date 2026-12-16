package handlers

import (
	"fmt"
	"strings"
	"testing"
)

// TestPowerCables is the M7 flow over HTTP (SPEC §8): cables refused by
// kind or by power_mode, the two warnings computed on read, never blocking.
func TestPowerCables(t *testing.T) {
	a := newAPI(t)
	b := a.create("buildings", `{"name":"HQ"}`)
	f := a.create("floors", fmt.Sprintf(`{"name":"F1","building_id":%d}`, b))
	room := a.create("rooms", fmt.Sprintf(`{"name":"Lab","floor_id":%d}`, f))
	stock := a.create("stock-areas", fmt.Sprintf(`{"name":"dock","parent_type":"room","parent_id":%d}`, room))
	ws := a.create("power-sockets", fmt.Sprintf(`{"name":"W1","room_id":%d,"type":"IEC 60320 C13"}`, room))
	p := a.create("projects", `{"project_code":"P","project_name":"P","color":"red"}`)
	psu := func(name, extra string) int {
		return a.create("power-supplies", fmt.Sprintf(`{"name":%q,"parent_type":"stock-area","parent_id":%d,"project_id":%d,"size_u":1,"outlet_count":8,"socket_type":"IEC 60320 C13"%s}`, name, stock, p, extra))
	}
	srv := func(name, extra string) int {
		return a.create("servers", fmt.Sprintf(`{"name":%q,"parent_type":"stock-area","parent_id":%d,"project_id":%d,"size":1,"depth":"half"%s}`, name, stock, p, extra))
	}
	pdu1 := psu("pdu1", `,"maximum_draw":{"value":1000,"unit":"W"}`)
	pdu2 := psu("pdu2", "")
	single := srv("single", `,"power_usage":{"value":400,"unit":"W"}`)
	redundant := srv("redundant", `,"power_mode":"redundant","power_usage":{"value":700,"unit":"W"}`)
	volts := srv("volts", `,"power_usage":{"value":48,"unit":"V"}`)
	eq := a.create("equipment", fmt.Sprintf(`{"name":"eq","parent_type":"stock-area","parent_id":%d,"project_id":%d,"size_u":1,"depth":"half"}`, stock, p))

	if got := a.must(200, "GET", fmt.Sprint("/api/v1/servers/", single), "").json["power_mode"]; got != "single" {
		t.Errorf("omitted power_mode reads %v, want single", got)
	}
	cable := func(ck string, cid int, pk string, pid int) string {
		return fmt.Sprintf(`{"consumer_kind":%q,"consumer_id":%d,"provider_kind":%q,"provider_id":%d}`, ck, cid, pk, pid)
	}
	for _, tt := range []struct {
		name, body string
		code       int
		msg        string
	}{
		{"server into a stock-area", cable("server", single, "stock-area", stock), 422, `a server draws from ["power-supply" "power-socket"], not "stock-area"`},
		{"power-supply into a power-supply", cable("power-supply", pdu1, "power-supply", pdu2), 422, `a power-supply draws from ["power-socket"], not "power-supply"`},
		{"socket as consumer", cable("power-socket", ws, "power-supply", pdu1), 422, "consumer_kind must be one of"},
		{"single server", cable("server", single, "power-supply", pdu1), 201, ""},
		{"single server, 2nd cable", cable("server", single, "power-supply", pdu2), 409, "server 1 is single: it takes at most 1 power cable and already has 1"},
		{"redundant server", cable("server", redundant, "power-supply", pdu1), 201, ""},
		{"redundant server, 2nd", cable("server", redundant, "power-supply", pdu2), 201, ""},
		{"redundant server, 3rd", cable("server", redundant, "power-supply", pdu1), 409, "already cabled"},
		{"V server", cable("server", volts, "power-supply", pdu1), 201, ""},
		{"equipment without usage", cable("equipment", eq, "power-supply", pdu1), 201, ""},
		{"no such power-supply", cable("server", volts, "power-supply", 99), 422, "power-supply 99 does not exist"},
		{"pdu1 into W1", cable("power-supply", pdu1, "power-socket", ws), 201, ""},
		{"pdu2 into W1 too: Y cable, allowed", cable("power-supply", pdu2, "power-socket", ws), 201, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := a.do("POST", "/api/v1/power-cables", tt.body)
			if msg, _ := r.json["error"].(string); r.code != tt.code || !strings.Contains(msg, tt.msg) {
				t.Errorf("code = %d %s, want %d %q", r.code, r.body, tt.code, tt.msg)
			}
		})
	}
	third := a.do("POST", "/api/v1/power-cables", cable("server", redundant, "power-supply", psu("pdu3", "")))
	if third.code != 409 || !strings.Contains(third.body, "server 2 is redundant: it takes at most 2 power cables and already has 2") {
		t.Errorf("3rd cable of a redundant server = %d %s, want 409", third.code, third.body)
	}

	get := func(path string) string { return a.must(200, "GET", "/api/v1/"+path, "").body }
	if got := get(fmt.Sprint("power-sockets/", ws)); !strings.Contains(got, `"shared_socket":true`) {
		t.Errorf("W1 with 2 power-supplies = %s, want shared_socket", got)
	}
	want := `"power_alert":true,"load_watts":1100,"maximum_watts":1000,"load_uncomputed":"","incomparable_loads":[{"kind":"server","id":3,"name":"volts"}]`
	if got := get(fmt.Sprint("power-supplies/", pdu1)); !strings.Contains(got, want) {
		t.Errorf("pdu1 = %s, want %s", got, want)
	}
	if got := get("power-supplies"); !strings.Contains(got, want) || !strings.Contains(got, `"load_watts":700,"maximum_watts":null,"load_uncomputed":"no maximum_draw declared"`) {
		t.Errorf("list = %s, want both loads", got)
	}

	// The read-only fields sent back in a PUT are ignored, recomputed.
	body := strings.Replace(get(fmt.Sprint("power-supplies/", pdu1)), `"power_alert":true`, `"power_alert":false`, 1)
	if r := a.must(200, "PUT", fmt.Sprint("/api/v1/power-supplies/", pdu1), body); r.json["power_alert"] != true {
		t.Errorf("PUT echo = %s, want power_alert recomputed true", r.body)
	}
	body = strings.Replace(body, `"maximum_draw":{"value":1000,"unit":"W"}`, `"maximum_draw":{"value":230,"unit":"V"}`, 1)
	if r := a.must(200, "PUT", fmt.Sprint("/api/v1/power-supplies/", pdu1), body); r.json["power_alert"] != false ||
		!strings.Contains(r.body, `"maximum_watts":null,"load_uncomputed":"maximum_draw is in V, which does not convert to watts without a current: no alert computed"`) {
		t.Errorf("maximum_draw in V = %s, want no alert, said so", r.body)
	}

	// Turning the redundant server single with 2 cables is refused; unplugging one first lets it.
	srvBody := get(fmt.Sprint("servers/", redundant))
	r := a.do("PUT", fmt.Sprint("/api/v1/servers/", redundant), strings.Replace(srvBody, `"power_mode":"redundant"`, `"power_mode":"single"`, 1))
	if r.code != 409 || !strings.Contains(r.body, `server 2 has 2 power cables, more than power_mode \"single\" allows`) {
		t.Errorf("downgrade = %d %s, want 409", r.code, r.body)
	}
	a.must(204, "DELETE", "/api/v1/power-cables/3", "")
	a.must(200, "PUT", fmt.Sprint("/api/v1/servers/", redundant), strings.Replace(srvBody, `"power_mode":"redundant"`, `"power_mode":"single"`, 1))
	a.must(422, "PUT", fmt.Sprint("/api/v1/servers/", redundant), strings.Replace(srvBody, `"power_mode":"redundant"`, `"power_mode":"triple"`, 1))

	// Deleting an end drops its cables: pdu2 had the Y cable on W1.
	a.must(204, "DELETE", fmt.Sprint("/api/v1/power-supplies/", pdu2), "")
	if got := get(fmt.Sprint("power-sockets/", ws)); !strings.Contains(got, `"shared_socket":false`) {
		t.Errorf("W1 after deleting pdu2 = %s, want no longer shared", got)
	}
	if got := get("power-cables"); strings.Contains(got, fmt.Sprintf(`"provider_kind":"power-supply","provider_id":%d`, pdu2)) {
		t.Errorf("cables = %s, want none left on pdu2", got)
	}
}

// TestPowerCablesObjects is the widened §8 flow over HTTP: a non-rack-equipment
// with its own power fields, an object straight into a power-socket, and
// outlet_count capping a power-supply's object cables but not its own.
func TestPowerCablesObjects(t *testing.T) {
	a := newAPI(t)
	b := a.create("buildings", `{"name":"HQ"}`)
	f := a.create("floors", fmt.Sprintf(`{"name":"F1","building_id":%d}`, b))
	room := a.create("rooms", fmt.Sprintf(`{"name":"Lab","floor_id":%d}`, f))
	stock := a.create("stock-areas", fmt.Sprintf(`{"name":"dock","parent_type":"room","parent_id":%d}`, room))
	desk := a.create("tables", fmt.Sprintf(`{"name":"desk","room_id":%d}`, room))
	ws := a.create("power-sockets", fmt.Sprintf(`{"name":"W1","room_id":%d,"type":"IEC 60320 C13"}`, room))
	p := a.create("projects", `{"project_code":"P","project_name":"P","color":"red"}`)
	nre := func(name, extra string) int {
		return a.create("non-rack-equipment", fmt.Sprintf(`{"name":%q,"parent_type":"table","parent_id":%d,"project_id":%d%s}`, name, desk, p, extra))
	}
	strip := a.create("power-supplies", fmt.Sprintf(`{"name":"strip","parent_type":"stock-area","parent_id":%d,"project_id":%d,"size_u":1,"outlet_count":1,"socket_type":"IEC 60320 C13","maximum_draw":{"value":100,"unit":"W"}}`, stock, p))
	pc := nre("pc", `,"power_usage":{"value":120,"unit":"W"}`)
	screen := nre("screen", `,"power_mode":"redundant","power_usage":{"value":30,"unit":"W"}`)

	if got := a.must(200, "GET", fmt.Sprint("/api/v1/non-rack-equipment/", pc), "").body; !strings.Contains(got, `"power_mode":"single","power_usage":{"value":120,"unit":"W"}`) {
		t.Errorf("pc = %s, want its power fields, single by default", got)
	}
	a.must(422, "POST", "/api/v1/non-rack-equipment", fmt.Sprintf(`{"name":"x","parent_type":"table","parent_id":%d,"project_id":%d,"power_mode":"dual"}`, desk, p))
	a.must(422, "POST", "/api/v1/non-rack-equipment", fmt.Sprintf(`{"name":"x","parent_type":"table","parent_id":%d,"project_id":%d,"power_usage":{"value":0,"unit":"W"}}`, desk, p))

	cable := func(ck string, cid int, pk string, pid int) string {
		return fmt.Sprintf(`{"consumer_kind":%q,"consumer_id":%d,"provider_kind":%q,"provider_id":%d}`, ck, cid, pk, pid)
	}
	for _, tt := range []struct {
		name, body string
		code       int
		msg        string
	}{
		{"pc into the strip", cable("non-rack-equipment", pc, "power-supply", strip), 201, ""},
		{"screen into the full strip", cable("non-rack-equipment", screen, "power-supply", strip), 409, fmt.Sprintf("power-supply %d has 1 outlet, all taken", strip)},
		{"pc into W1 too: single", cable("non-rack-equipment", pc, "power-socket", ws), 409, "non-rack-equipment 1 is single"},
		{"screen straight into W1", cable("non-rack-equipment", screen, "power-socket", ws), 201, ""},
		{"the full strip into W1: its own cap", cable("power-supply", strip, "power-socket", ws), 201, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := a.do("POST", "/api/v1/power-cables", tt.body)
			if msg, _ := r.json["error"].(string); r.code != tt.code || !strings.Contains(msg, tt.msg) {
				t.Errorf("code = %d %s, want %d %q", r.code, r.body, tt.code, tt.msg)
			}
		})
	}
	get := func(path string) string { return a.must(200, "GET", "/api/v1/"+path, "").body }
	if got, want := get(fmt.Sprint("power-supplies/", strip)), `"power_alert":true,"load_watts":120,"maximum_watts":100`; !strings.Contains(got, want) {
		t.Errorf("strip = %s, want %s: the non-rack-equipment counts", got, want)
	}
	if got := get(fmt.Sprint("power-sockets/", ws)); !strings.Contains(got, `"shared_socket":true`) {
		t.Errorf("W1 with an object and a power-supply = %s, want shared_socket", got)
	}

	// Deleting the pc frees its outlet.
	a.must(204, "DELETE", fmt.Sprint("/api/v1/non-rack-equipment/", pc), "")
	if got := get(fmt.Sprint("power-supplies/", strip)); !strings.Contains(got, `"power_alert":false,"load_watts":0`) {
		t.Errorf("strip after deleting pc = %s, want its cable gone", got)
	}
	a.must(201, "POST", "/api/v1/power-cables", cable("non-rack-equipment", screen, "power-supply", strip))
}

func TestPowerCableCannotBeUpdated(t *testing.T) {
	a := newAPI(t)
	const path = "/api/v1/power-cables/1"
	r := a.must(405, "PUT", path, `{"consumer_kind":"server","consumer_id":1,"provider_kind":"power-supply","provider_id":1}`)
	if r.body != "Method Not Allowed\n" || r.header.Get("Allow") != "DELETE, GET, HEAD" {
		t.Fatalf("PUT response = %q, Allow = %q", r.body, r.header.Get("Allow"))
	}
}
