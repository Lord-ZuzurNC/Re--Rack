package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/integration"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/mail"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/metrics"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/scheduler"
	"gorm.io/gorm"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

// testToken is a throwaway value of the accepted length, not a real secret.
var testToken = strings.Repeat("t", metrics.MinTokenBytes)

func TestObservabilityOffByDefault(t *testing.T) {
	sys, snmp, met, err := observability(env(nil), mail.SMTP{})
	if sys != nil || snmp != nil || met != nil || err != nil {
		t.Fatalf("got %v %v %v %v", sys, snmp, met, err)
	}
}

func TestObservabilityOn(t *testing.T) {
	sys, _, met, err := observability(env(map[string]string{"SYSLOG_ADDR": "logs.invalid:6514", "METRICS_TOKEN": testToken}), mail.SMTP{})
	if sys == nil || met == nil || err != nil {
		t.Fatalf("got %v %v %v", sys, met, err)
	}
}

func TestObservabilityRefusesDevLogWithSyslog(t *testing.T) {
	_, _, _, err := observability(env(map[string]string{"SYSLOG_ADDR": "logs.invalid:6514"}), mail.LogMailer{Dev: io.Discard})
	if !errors.Is(err, errDevLogSyslog) || strings.Contains(err.Error(), "logs.invalid") {
		t.Fatalf("err = %v", err)
	}
	// Dev log alone stays allowed.
	if _, _, _, err := observability(env(nil), mail.LogMailer{Dev: io.Discard}); err != nil {
		t.Fatalf("dev log alone: %v", err)
	}
}

// Each package's error reaches startup without echoing the value.
func TestObservabilityErrorsWithoutValues(t *testing.T) {
	for name, e := range map[string]map[string]string{
		"syslog":  {"SYSLOG_ADDR": "s3cret-no-port"},
		"snmp":    {"SNMP_ADDR": "s3cret-no-port"},
		"metrics": {"METRICS_TOKEN": "s3cret"},
	} {
		sys, snmp, met, err := observability(env(e), mail.SMTP{})
		if err == nil || sys != nil || snmp != nil || met != nil || strings.Contains(err.Error(), "s3cret") {
			t.Errorf("%s: got %v %v %v %v", name, sys, snmp, met, err)
		}
	}
}

func TestServerSettingsDefaults(t *testing.T) {
	s, err := serverSettings(env(nil))
	if err != nil || s.interval != scheduler.DefaultInterval || s.port != "2463" || s.publicURL != "" || s.specs["daily"] != "@daily" {
		t.Fatalf("got %+v %v", s, err)
	}
	s, err = serverSettings(env(map[string]string{"ALERT_INTERVAL": "2m", "PORT": "1", "PUBLIC_URL": "https://rr.example/", "REPORT_DAILY_SPEC": "@every 5s"}))
	if err != nil || s.interval != 2*time.Minute || s.port != "1" || s.publicURL != "https://rr.example" || s.specs["daily"] != "@every 5s" {
		t.Fatalf("got %+v %v", s, err)
	}
	if s, err := serverSettings(env(map[string]string{"PORT": "65535", "PUBLIC_URL": "http://rr.example:8080"})); err != nil || s.port != "65535" {
		t.Fatalf("upper bounds: %+v %v", s, err)
	}
}

// Each bad value fails before the database, naming the variable, never the value.
func TestServerSettingsRefusesBeforeStart(t *testing.T) {
	for _, c := range []struct {
		env  map[string]string
		want error
	}{
		{map[string]string{"ALERT_INTERVAL": "s3cret"}, errInterval},
		{map[string]string{"ALERT_INTERVAL": "-1m"}, errInterval},
		{map[string]string{"PORT": "s3cret"}, errPort},
		{map[string]string{"PORT": "0"}, errPort},
		{map[string]string{"PORT": "65536"}, errPort},
		{map[string]string{"PORT": "+80"}, errPort},
		{map[string]string{"PUBLIC_URL": "https://admin:s3cret@rr.example"}, errPublicURL},
		{map[string]string{"PUBLIC_URL": "https://s3cret@rr.example"}, errPublicURL},
		{map[string]string{"PUBLIC_URL": "ftp://s3cret.example"}, errPublicURL},
		{map[string]string{"PUBLIC_URL": "https://"}, errPublicURL},
		{map[string]string{"PUBLIC_URL": "http://[::1"}, errPublicURL},
		{map[string]string{"REPORT_MONTHLY_SPEC": "s3cret"}, errBadSpec},
	} {
		s, err := serverSettings(env(c.env))
		if err != c.want || s.specs != nil || strings.Contains(err.Error(), "s3cret") {
			t.Errorf("%v: got %+v %v", c.env, s, err)
		}
	}
}

func TestObserveTick(t *testing.T) {
	boom := errors.New("boom")
	var gotErr error
	var at time.Time
	before := time.Now()
	err := observeTick(func(context.Context) error { return boom }, func(t time.Time, err error) { at, gotErr = t, err })(t.Context())
	if err != boom || gotErr != boom || at.Before(before) {
		t.Fatalf("err %v observed %v at %v", err, gotErr, at)
	}
}

func testServer(met *metrics.Metrics) http.Handler { return testServerWith(met, nil) }

func testServerWith(met *metrics.Metrics, integ http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "spa") })
	// A nil DB is never reached: these requests carry no session credential.
	return serverHandler((*gorm.DB)(nil), mux, met, integ)
}

func get(h http.Handler, path, auth string) *httptest.ResponseRecorder {
	return do(h, "GET", path, auth)
}

func do(h http.Handler, method, path, auth string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	if auth != "" {
		r.Header.Set("Authorization", auth)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func checkWrapped(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	if w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("X-Request-ID") == "" {
		t.Errorf("headers = %v", w.Header())
	}
}

func TestMetricsOffIs404NotSPA(t *testing.T) {
	h := testServer(nil)
	w := get(h, "/metrics", "Bearer "+testToken)
	if w.Code != http.StatusNotFound || strings.Contains(w.Body.String(), "spa") {
		t.Fatalf("/metrics = %d %q", w.Code, w.Body)
	}
	checkWrapped(t, w)
	if w := get(h, "/", ""); w.Code != http.StatusOK || w.Body.String() != "spa" {
		t.Fatalf("/ = %d %q", w.Code, w.Body)
	}
}

func TestMetricsOnBearerBeforeSession(t *testing.T) {
	met, err := metrics.FromEnv(env(map[string]string{"METRICS_TOKEN": testToken}))
	if err != nil {
		t.Fatal(err)
	}
	h := testServer(met)
	w := get(h, "/metrics", "")
	if w.Code != http.StatusUnauthorized || !strings.Contains(w.Header().Get("WWW-Authenticate"), "metrics") {
		t.Fatalf("no token = %d %v", w.Code, w.Header())
	}
	checkWrapped(t, w)
	// The gate still guards the API.
	if w := get(h, "/api/v1/projects", ""); w.Code != http.StatusUnauthorized {
		t.Fatalf("api = %d", w.Code)
	}
	get(h, "/", "")
	w = get(h, "/metrics", "Bearer "+testToken)
	body := w.Body.String()
	if w.Code != http.StatusOK || strings.Contains(body, testToken) || strings.Contains(body, "spa") {
		t.Fatalf("token = %d %q", w.Code, body)
	}
	checkWrapped(t, w)
	// The middleware fed ObserveHTTP: two 4xx and one 2xx before this scrape.
	if !strings.Contains(body, `rerack_http_requests_total{code="2xx"} 1`) || !strings.Contains(body, `rerack_http_requests_total{code="4xx"} 2`) {
		t.Errorf("counters missing in %q", body)
	}
	// HEAD scrapes; other methods get 405 from the mux, token or not, never the SPA.
	r := httptest.NewRequest("HEAD", "/metrics", nil)
	r.Header.Set("Authorization", "Bearer "+testToken)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusOK || w.Body.Len() != 0 {
		t.Fatalf("HEAD = %d %q", w.Code, w.Body)
	}
	r = httptest.NewRequest("POST", "/metrics", nil)
	r.Header.Set("Authorization", "Bearer "+testToken)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusMethodNotAllowed || !strings.Contains(w.Header().Get("Allow"), "GET") || strings.Contains(w.Body.String(), "spa") {
		t.Fatalf("POST = %d %v %q", w.Code, w.Header(), w.Body)
	}
	checkWrapped(t, w)
}

func TestIntegrationsOffIs404NotSPA(t *testing.T) {
	h := testServer(nil)
	for _, m := range []string{"GET", "PUT", "POST"} {
		w := do(h, m, "/integrations/v1/requests", "Bearer x")
		if w.Code != http.StatusNotFound || strings.Contains(w.Body.String(), "spa") {
			t.Errorf("%s = %d %q", m, w.Code, w.Body)
		}
		checkWrapped(t, w)
	}
	// Only the exact prefix leaves the SPA.
	if w := get(h, "/integrations/v1x", ""); w.Body.String() != "spa" {
		t.Errorf("/integrations/v1x = %d %q", w.Code, w.Body)
	}
}

// svcToken is a throwaway value of the accepted shape, not a real secret.
var svcToken = strings.Repeat("s", 43)

func TestIntegrationsOnBearerBeforeSession(t *testing.T) {
	svc, err := integration.FromEnv(env(map[string]string{"SERVICE_ACCOUNTS": `[{"name":"itsm","token":"` + svcToken + `","project_id":1,"scopes":["alerts:read"]}]`}))
	if err != nil || svc == nil {
		t.Fatal(err)
	}
	met, err := metrics.FromEnv(env(map[string]string{"METRICS_TOKEN": testToken}))
	if err != nil {
		t.Fatal(err)
	}
	// A nil DB is never reached: no request below passes both token and scope.
	h := testServerWith(met, svc.Handler(nil))
	for _, m := range []string{"GET", "PUT", "DELETE"} {
		w := do(h, m, "/integrations/v1/requests", "")
		if w.Code != http.StatusUnauthorized || !strings.Contains(w.Header().Get("WWW-Authenticate"), "integrations") {
			t.Errorf("%s no token = %d %v", m, w.Code, w.Header())
		}
		checkWrapped(t, w)
	}
	// Neither a session-less API call nor the metrics token opens it.
	if w := get(h, "/integrations/v1/requests", "Bearer "+testToken); w.Code != http.StatusUnauthorized {
		t.Errorf("metrics token = %d", w.Code)
	}
	// The service token passed: the missing scope answers, not the session gate.
	w := get(h, "/integrations/v1/requests", "Bearer "+svcToken)
	if w.Code != http.StatusForbidden || strings.Contains(w.Body.String(), svcToken) || strings.Contains(w.Body.String(), "spa") {
		t.Fatalf("token = %d %q", w.Code, w.Body)
	}
	checkWrapped(t, w)
	// The request log fed the metrics: five 4xx above.
	body := get(h, "/metrics", "Bearer "+testToken).Body.String()
	if !strings.Contains(body, `rerack_http_requests_total{code="4xx"} 5`) {
		t.Errorf("counters in %q", body)
	}
}
