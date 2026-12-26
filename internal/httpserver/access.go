// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"context"
	"errors"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ostendorf-cloud/cashflut/internal/api/gen"
	"github.com/ostendorf-cloud/cashflut/internal/auth"
	"github.com/ostendorf-cloud/cashflut/internal/connection"
)

// publicRoutes need no session before they run. Every route that is not listed here needs one.
var publicRoutes = []string{
	"GET /healthz",
	"GET /readyz",
	"GET /v1/auth/login",
	"GET /v1/auth/callback",
	// The browser comes from the bank. The handler checks the session and redirects without one.
	"GET " + connection.CallbackPath,
}

// guardedMux registers every route behind the check of who calls.
type guardedMux struct {
	mux    *http.ServeMux
	server *server
}

func (g *guardedMux) HandleFunc(pattern string, h func(http.ResponseWriter, *http.Request)) {
	g.mux.HandleFunc(pattern, g.server.guard(pattern, h))
}

func (g *guardedMux) ServeHTTP(w http.ResponseWriter, r *http.Request) { g.mux.ServeHTTP(w, r) }

type userKey struct{}

func userFrom(ctx context.Context) auth.User {
	u, _ := ctx.Value(userKey{}).(auth.User)
	return u
}

func writing(method string) bool {
	return method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions
}

func (s *server) clientKey(r *http.Request) string { return auth.ClientKey(r, s.TrustedProxyHeader) }

// guard lets a request reach its route when the caller may call it. Whether a person may see an
// object is decided by the queries and by row-level security, which answer 404.
func (s *server) guard(pattern string, next http.HandlerFunc) http.HandlerFunc {
	if slices.Contains(publicRoutes, pattern) {
		return next
	}
	return func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && origin != s.AppURL {
			writeForbidden(w, "This origin is not allowed.")
			return
		}
		cookie, err := r.Cookie(s.Auth.SessionCookieName())
		if err != nil {
			writeUnauthenticated(w)
			return
		}
		user, err := s.Auth.Authenticate(r.Context(), cookie.Value)
		if errors.Is(err, auth.ErrUnauthenticated) {
			writeUnauthenticated(w)
			return
		}
		if err != nil {
			writeInternal(w, r, "checking the session failed", err)
			return
		}
		// A browser names the origin of every writing request, so one without it is not the app.
		if writing(r.Method) && origin == "" {
			writeForbidden(w, "The Origin header is missing.")
			return
		}
		if slices.Contains(uploadRoutes, pattern) {
			// A file takes longer than the timeouts of the server allow. Only a signed-in person
			// gets the longer ones.
			rc := http.NewResponseController(w)
			_ = rc.SetReadDeadline(time.Now().Add(uploadReadTimeout))
			_ = rc.SetWriteDeadline(time.Now().Add(uploadWriteTimeout))
		}
		next(w, r.WithContext(context.WithValue(r.Context(), userKey{}, user)))
	}
}

func writeRateLimited(w http.ResponseWriter, retry time.Duration) {
	w.Header().Set("Retry-After", strconv.Itoa(int(retry/time.Second)+1))
	WriteProblem(w, http.StatusTooManyRequests, gen.RateLimited, "Too many requests", "")
}

// A person has few requests that compute at once, so that the database connections and the memory
// stay free for the others. The page of the contracts sends three, so some wait.
// The forecast takes the same turns.
const (
	computingAtOnce  = 2
	computingWaiting = 10
)

// One statistics, net worth, budget or project request of a person runs at once, and ten wait:
// statistics, budgets and projects compute from the counted transactions, net worth from the balances. Each holds a database
// connection: with the two contract or forecast requests a person holds at most three. The queries of a running
// question take no turn here, so they can hold a fourth for a moment, and the smallest default pool
// has four.
const (
	statisticsAtOnce  = 1
	statisticsWaiting = 10
)

// limits are the rate limits of the process.
type limits struct {
	signIn, consent, application, upload, export *auth.Limiter
	// question holds the questions to the own data: each asks the model several times.
	question *auth.Limiter
	// contract holds the requests that compute from all transactions of a person, the forecast too. The page of the
	// contracts sends three, and sends them again after a change.
	contract *auth.Limiter
	// computing bounds how many of these requests of a person run at once: each holds a database
	// connection while it loads the transactions, and the memory for them until it is done.
	computing *auth.Gate
	// statistics bounds the statistics, net worth, budget and project requests of a person that run at
	// once.
	statistics *auth.Gate
}

func newLimits(now func() time.Time) limits {
	return limits{
		signIn:      auth.NewLimiter(20, time.Minute, now),
		consent:     auth.NewLimiter(20, time.Minute, now),
		application: auth.NewLimiter(10, time.Minute, now),
		upload:      auth.NewLimiter(30, time.Minute, now),
		export:      auth.NewLimiter(10, time.Minute, now),
		question:    auth.NewLimiter(10, time.Minute, now),
		contract:    auth.NewLimiter(120, time.Minute, now),
		computing:   auth.NewGate(computingAtOnce, computingWaiting),
		statistics:  auth.NewGate(statisticsAtOnce, statisticsWaiting),
	}
}

func securityHeadersMiddleware() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
			h.Set("Strict-Transport-Security", "max-age=31536000")
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("Referrer-Policy", "same-origin")
			h.Set("Cache-Control", "no-store")
			next.ServeHTTP(w, r)
		})
	}
}

// hostMiddleware answers only the configured hosts, which stops DNS rebinding. The probes are
// called by address. No list means no check.
func hostMiddleware(allowed []string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			probe := r.URL.Path == "/healthz" || r.URL.Path == "/readyz"
			if len(allowed) > 0 && !probe && !hostAllowed(allowed, r.Host) {
				WriteProblem(w, http.StatusMisdirectedRequest, gen.InvalidRequest, "This host is not served", "")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// hostAllowed compares a Host header with the list. An entry without a port allows every port.
func hostAllowed(allowed []string, host string) bool {
	name, _, err := net.SplitHostPort(host)
	if err != nil {
		name = strings.Trim(host, "[]")
	}
	return slices.ContainsFunc(allowed, func(a string) bool {
		return strings.EqualFold(a, host) || strings.EqualFold(a, name)
	})
}

// corsMiddleware lets the web app, which has an origin of its own, call the API with the session.
func corsMiddleware(origin string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if origin == "" || r.Header.Get("Origin") != origin {
				next.ServeHTTP(w, r)
				return
			}
			h := w.Header()
			h.Add("Vary", "Origin")
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Access-Control-Allow-Credentials", "true")
			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE")
				h.Set("Access-Control-Allow-Headers", "Content-Type")
				h.Set("Access-Control-Max-Age", "600")
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
