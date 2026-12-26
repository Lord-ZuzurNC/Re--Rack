// Package logging emits JSON logs on a stream a collector can forward, and
// keeps request data (URLs, bodies, cookies, addresses, SQL, raw errors) out
// of them.
package logging

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"net/textproto"
	"reflect"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
)

// Setup makes w the JSON sink of slog and of the standard log package, with
// UTC timestamps.
func Setup(w io.Writer) {
	slog.SetDefault(slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) == 0 && a.Key == slog.TimeKey {
				a.Value = slog.TimeValue(a.Value.Time().UTC())
			}
			return a
		},
	})))
}

// Kinded is an error whose LogKind is a fixed, data-free label.
type Kinded interface{ LogKind() string }

// ErrorKind labels err for a log line without its message, which may carry
// addresses, SQL or relay replies.
func ErrorKind(err error) string {
	var kinded Kinded
	var state interface{ SQLState() string }
	var smtp *textproto.Error
	var netErr net.Error
	switch {
	case err == nil:
		return ""
	case errors.As(err, &kinded):
		return kinded.LogKind()
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.As(err, &state):
		return "database_" + state.SQLState()
	case errors.Is(err, gorm.ErrRecordNotFound):
		return "not_found"
	case errors.Is(err, gorm.ErrDuplicatedKey):
		return "duplicate_key"
	case errors.Is(err, gorm.ErrForeignKeyViolated):
		return "foreign_key"
	case errors.As(err, &smtp):
		return "smtp_" + strconv.Itoa(smtp.Code)
	case errors.As(err, new(*tls.CertificateVerificationError)), errors.As(err, new(x509.UnknownAuthorityError)),
		errors.As(err, new(x509.HostnameError)), errors.As(err, new(x509.CertificateInvalidError)):
		return "tls_certificate"
	case errors.As(err, &netErr):
		if netErr.Timeout() {
			return "timeout"
		}
		return "network"
	}
	return "internal"
}

type requestIDKey struct{}

// RequestID is the id HTTP gave the request of ctx, or "".
func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// HTTP logs one line per request: method, the route pattern mux matches
// (never the URL or its query), status, duration and a fresh request id, also
// sent back as X-Request-ID. A client-sent id is ignored: it is untrusted.
func HTTP(mux *http.ServeMux, next http.Handler) http.Handler { return HTTPObserved(mux, next, nil) }

// HTTPObserved is HTTP that also passes each status and duration to observe,
// when not nil.
func HTTPObserved(mux *http.ServeMux, next http.Handler, observe func(status int, elapsed time.Duration)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		b := make([]byte, 8)
		_, _ = rand.Read(b)
		id := hex.EncodeToString(b)
		w.Header().Set("X-Request-ID", id)
		h, route := mux.Handler(r)
		switch {
		case reflect.TypeOf(h) == redirectType:
			route = "redirect" // mux may return the raw request path here
		case route == "":
			route = "unmatched"
		}
		method := r.Method
		if !knownMethods[method] {
			method = "other"
		}
		rec := &recorder{ResponseWriter: w, status: http.StatusOK}
		ctx := context.WithValue(r.Context(), requestIDKey{}, id)
		next.ServeHTTP(rec, r.WithContext(ctx))
		elapsed := time.Since(start)
		if observe != nil {
			observe(rec.status, elapsed)
		}
		slog.LogAttrs(ctx, slog.LevelInfo, "http request",
			slog.String("request_id", id), slog.String("method", method), slog.String("route", route),
			slog.Int("status", rec.status), slog.Float64("duration_ms", float64(elapsed.Microseconds())/1000))
	})
}

var redirectType = reflect.TypeOf(http.RedirectHandler("", 0))

// knownMethods bounds the logged method: any token is a valid method.
var knownMethods = map[string]bool{
	http.MethodGet: true, http.MethodHead: true, http.MethodPost: true, http.MethodPut: true,
	http.MethodPatch: true, http.MethodDelete: true, http.MethodOptions: true,
	http.MethodConnect: true, http.MethodTrace: true,
}

// ServerErrorLog is an http.Server ErrorLog that logs only a fixed category:
// net/http messages carry client addresses and raw panic values.
func ServerErrorLog() *log.Logger { return log.New(serverErrors{}, "", 0) }

type serverErrors struct{}

func (serverErrors) Write(p []byte) (int, error) {
	kind := "other"
	switch s := string(p); {
	case strings.HasPrefix(s, "http: panic serving"):
		kind = "panic"
	case strings.HasPrefix(s, "http: TLS handshake error"):
		kind = "tls_handshake"
	case strings.HasPrefix(s, "http: Accept error"):
		kind = "accept"
	}
	slog.Error("http server error", "kind", kind)
	return len(p), nil
}

type recorder struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (r *recorder) WriteHeader(code int) {
	if !r.wrote {
		r.status, r.wrote = code, true
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *recorder) Write(b []byte) (int, error) {
	r.wrote = true
	return r.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach Flush and deadlines.
func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }
