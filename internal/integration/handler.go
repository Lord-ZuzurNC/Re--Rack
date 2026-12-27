package integration

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/Lord-ZuzurNC/Re--Rack/internal/authz"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/logging"
	"github.com/Lord-ZuzurNC/Re--Rack/internal/models"
)

type ctxKey struct{}

// Handler serves /integrations/v1/. Every request authenticates first, so an
// unknown path or method tells an anonymous caller nothing but 401.
func (s *Services) Handler(db *gorm.DB) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /integrations/v1/requests", s.route(ScopeRequestsRead, func(w http.ResponseWriter, r *http.Request, a *account) {
		listRequests(db.WithContext(r.Context()), w, r, a)
	}))
	mux.Handle("GET /integrations/v1/alerts", s.route(ScopeAlertsRead, func(w http.ResponseWriter, r *http.Request, a *account) {
		listAlerts(db.WithContext(r.Context()), w, r, a)
	}))
	mux.Handle("PUT /integrations/v1/requests/{id}/ticket", s.route(ScopeTicketsWrite, func(w http.ResponseWriter, r *http.Request, a *account) {
		putTicket(db.WithContext(r.Context()), w, r, a)
	}))
	mux.Handle("PUT /integrations/v1/racks/{id}/power", s.route(ScopePowerWrite, func(w http.ResponseWriter, r *http.Request, a *account) {
		putPower(db.WithContext(r.Context()), w, r, a)
	}))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		a := s.lookup(token)
		if !ok || a == nil {
			w.Header().Set("WWW-Authenticate", `Bearer realm="integrations"`)
			fail(w, http.StatusUnauthorized, "a valid service account bearer token is required")
			return
		}
		mux.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, a)))
	})
}

func (s *Services) route(scope string, fn func(http.ResponseWriter, *http.Request, *account)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a := r.Context().Value(ctxKey{}).(*account)
		if slices.Contains(a.scopes, scope) {
			fn(w, r, a)
			return
		}
		fail(w, http.StatusForbidden, "this service account lacks the "+scope+" scope")
	})
}

// page reads limit (1..200, default 50) and after (an id, default 0).
func page(r *http.Request) (limit int, after uint64, ok bool) {
	q := r.URL.Query()
	limit = 50
	if v, set := q["limit"]; set {
		n, err := strconv.Atoi(strings.Join(v, ","))
		if err != nil || n < 1 || n > 200 {
			return 0, 0, false
		}
		limit = n
	}
	if v, set := q["after"]; set {
		n, err := strconv.ParseUint(strings.Join(v, ","), 10, 63)
		if err != nil {
			return 0, 0, false
		}
		after = n
	}
	return limit, after, true
}

// pathID reads a positive id that fits both uint (32 bits on 386) and a
// PostgreSQL bigint, so a wider value can never wrap onto another row.
func pathID(s string) (uint, bool) {
	// Bit size 0 parses at uint width so 32-bit builds cannot wrap; the cap keeps ids within signed 64 bits.
	n, err := strconv.ParseUint(s, 10, 0)
	if err != nil || n == 0 || n > math.MaxInt64 {
		return 0, false
	}
	return uint(n), true
}

type ticketOut struct {
	Reference string    `json:"reference"`
	URL       string    `json:"url"`
	Service   string    `json:"service"`
	LinkedAt  time.Time `json:"linked_at"`
}

func ticketOf(t models.RequestTicket) *ticketOut {
	return &ticketOut{t.Reference, t.URL, t.Service, t.LinkedAt.UTC()}
}

// requestOut is a request without people, free text nor item contents.
type requestOut struct {
	ID              uint       `json:"id"`
	Type            string     `json:"type"`
	Status          string     `json:"status"`
	ItemKind        string     `json:"item_kind"`
	ReservationFrom *time.Time `json:"reservation_from"`
	ReservationTo   *time.Time `json:"reservation_to"`
	CreatedAt       time.Time  `json:"created_at"`
	DecidedAt       *time.Time `json:"decided_at"`
	Ticket          *ticketOut `json:"ticket"`
}

func listRequests(db *gorm.DB, w http.ResponseWriter, r *http.Request, a *account) {
	limit, after, ok := page(r)
	if !ok {
		fail(w, http.StatusBadRequest, "limit must be 1 to 200 and after a non-negative id")
		return
	}
	var reqs []models.Request
	if err := db.Where("project_id = ? AND id > ?", a.projectID, after).Order("id").Limit(limit).Find(&reqs).Error; err != nil {
		internal(w, r, err)
		return
	}
	ids := make([]uint, len(reqs))
	for i, q := range reqs {
		ids[i] = q.ID
	}
	var tickets []models.RequestTicket
	if len(ids) > 0 {
		if err := db.Where("request_id IN ?", ids).Find(&tickets).Error; err != nil {
			internal(w, r, err)
			return
		}
	}
	byRequest := make(map[uint]*ticketOut, len(tickets))
	for _, t := range tickets {
		byRequest[t.RequestID] = ticketOf(t)
	}
	out := make([]requestOut, len(reqs))
	for i, q := range reqs {
		out[i] = requestOut{q.ID, q.Type, q.Status, string(q.ItemKind), q.ReservationFrom, q.ReservationTo,
			q.CreatedAt.UTC(), q.DecidedAt, byRequest[q.ID]}
	}
	send(w, http.StatusOK, map[string]any{"items": out})
}

// alertOut is a fired alert without its message, which may name people.
type alertOut struct {
	ID         uint      `json:"id"`
	Trigger    string    `json:"trigger"`
	ObjectKind string    `json:"object_kind"`
	ObjectID   uint      `json:"object_id"`
	FiredAt    time.Time `json:"fired_at"`
}

func listAlerts(db *gorm.DB, w http.ResponseWriter, r *http.Request, a *account) {
	limit, after, ok := page(r)
	if !ok {
		fail(w, http.StatusBadRequest, "limit must be 1 to 200 and after a non-negative id")
		return
	}
	var fired []models.FiredAlert
	if err := db.Where("project_id = ? AND id > ?", a.projectID, after).Order("id").Limit(limit).Find(&fired).Error; err != nil {
		internal(w, r, err)
		return
	}
	out := make([]alertOut, len(fired))
	for i, f := range fired {
		out[i] = alertOut{f.ID, f.Trigger, string(f.ObjectKind), f.ObjectID, f.FiredAt.UTC()}
	}
	send(w, http.StatusOK, map[string]any{"items": out})
}

var (
	errNotFound = errors.New("not found")
	errClosed   = errors.New("closed")
	errOther    = errors.New("other reference")
)

func putTicket(db *gorm.DB, w http.ResponseWriter, r *http.Request, a *account) {
	id, ok := pathID(r.PathValue("id"))
	if !ok {
		fail(w, http.StatusNotFound, "request not found")
		return
	}
	var in struct {
		Reference string `json:"reference"`
		URL       string `json:"url"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || dec.Decode(&struct{}{}) != io.EOF {
		fail(w, http.StatusBadRequest, "body must be one JSON object {reference, url} of at most 4096 bytes")
		return
	}
	t := models.RequestTicket{RequestID: id, Reference: in.Reference, URL: in.URL, Service: a.name}
	if err := t.Validate(); err != nil {
		fail(w, http.StatusBadRequest, strings.TrimPrefix(err.Error(), models.ErrInvalid.Error()+": "))
		return
	}
	status := http.StatusOK
	err := db.Transaction(func(tx *gorm.DB) error {
		var req models.Request
		// The request lock serializes writers on this request's ticket.
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "project_id").
			Where("id = ? AND project_id = ?", id, a.projectID).Take(&req).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errNotFound
		} else if err != nil {
			return err
		}
		var p models.Project
		err = tx.Clauses(clause.Locking{Strength: "SHARE"}).Take(&p, req.ProjectID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errNotFound
		} else if err != nil {
			return err
		}
		if !authz.CanWriteProject(p) {
			return errClosed
		}
		var have models.RequestTicket
		err = tx.Where("request_id = ?", id).Take(&have).Error
		switch {
		case err == nil && have.Reference == t.Reference && have.URL == t.URL:
			t = have
			return nil
		case err == nil:
			return errOther
		case !errors.Is(err, gorm.ErrRecordNotFound):
			return err
		}
		// At PostgreSQL's precision, so a replay answers the same linked_at.
		t.LinkedAt = time.Now().UTC().Truncate(time.Microsecond)
		status = http.StatusCreated
		return tx.Omit(clause.Associations).Create(&t).Error
	})
	switch {
	case errors.Is(err, errNotFound):
		fail(w, http.StatusNotFound, "request not found")
	case errors.Is(err, errClosed):
		fail(w, http.StatusConflict, "the request's project is closed")
	case errors.Is(err, errOther):
		fail(w, http.StatusConflict, "the request is already linked to another ticket")
	case err != nil:
		internal(w, r, err)
	default:
		send(w, status, map[string]any{"request_id": t.RequestID, "ticket": ticketOf(t)})
	}
}

func send(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, msg string) {
	send(w, status, map[string]string{"error": msg})
}

// internal logs only the error kind: raw driver errors can carry SQL, values or tokens.
func internal(w http.ResponseWriter, r *http.Request, err error) {
	slog.ErrorContext(r.Context(), "integration request failed", "error_kind", logging.ErrorKind(err))
	fail(w, http.StatusInternalServerError, "internal error")
}
