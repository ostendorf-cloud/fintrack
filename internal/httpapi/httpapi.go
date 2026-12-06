// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

// Package httpapi builds the two HTTP handlers of the service.
//
// Public serves /api/v1 and answers every other path with a JSON 404. Admin
// serves /healthz, /readyz and /metrics on the admin listener and nowhere
// else, so whatever routes to the public listener never reaches a probe or a
// scrape.
//
// Public gets an outer chain around the mux (Recover, RequestID, security
// headers, HTTP metrics, access log) and a per route chain (CORS when
// configured, rate limit, CSRF). The route chain wraps each handler so a
// refusal is counted against its route and not against the catch all.
//
// A route group that no issue has built yet answers 501 not_implemented to a
// logged in caller.
package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"time"

	"github.com/ostendorf-cloud/govue/account"
	"github.com/ostendorf-cloud/govue/api"
	"github.com/ostendorf-cloud/govue/clientip"
	"github.com/ostendorf-cloud/govue/csrf"
	"github.com/ostendorf-cloud/govue/health"
	"github.com/ostendorf-cloud/govue/metrics"
	"github.com/ostendorf-cloud/govue/middleware"
	"github.com/ostendorf-cloud/govue/ratelimit"
	"github.com/ostendorf-cloud/govue/session"

	"github.com/ostendorf-cloud/fintrack/internal/sealedsession"
	"github.com/ostendorf-cloud/fintrack/internal/storage"
	ledgersync "github.com/ostendorf-cloud/fintrack/internal/sync"
)

// maxRateLimitKeys bounds the number of client addresses the limiters track,
// so a flood of one shot addresses cannot grow them without bound.
const maxRateLimitKeys = 100_000

// PasswordVerifier checks a password against a stored hash. The empty hash
// stands for an unknown user and still costs one derivation.
type PasswordVerifier interface {
	VerifyPassword(ctx context.Context, encoded, password string) (account.PasswordCheck, error)
}

// Deps is everything NewHandler needs. Nothing here is built by this package.
type Deps struct {
	Logger   *slog.Logger
	Store    storage.Store
	Sessions *session.Manager
	Hasher   PasswordVerifier
	Health   *health.Registry
	Sync     *ledgersync.Service
	CSRFKey  []byte

	// EnableBanking serves the Enable Banking routes. Nil switches them off:
	// they answer 503 unavailable. Pass an untyped nil, not a nil pointer.
	EnableBanking EnableBankingClient
	// SessionKey encrypts the stored bank session id. It is required, and
	// exactly sealedsession.KeyBytes long, when EnableBanking is set.
	SessionKey []byte
	// CallbackURL is where the bank redirects the operator after the consent,
	// with the query parameters state and code. It is the SPA root, see "Enable
	// Banking" in docs/api.md. It is required when EnableBanking is set.
	CallbackURL string

	AllowedOrigins []string
	TrustedProxies []netip.Prefix
	AllowPlainHTTP bool

	RateLimitBurst int
	RateLimitPer   time.Duration
	LoginBurst     int
	LoginPer       time.Duration

	// Now is the clock of the access log. Nil is time.Now.
	Now func() time.Time
}

// Handlers is what NewHandler builds.
type Handlers struct {
	Public http.Handler
	Admin  http.Handler

	// reserved maps each pattern still answered by a 501 to the file that
	// registered it. The tests read it.
	reserved map[string]string
}

// NewHandler builds both handlers and returns every construction problem at
// once.
func NewHandler(d Deps) (Handlers, error) {
	var problems []error

	fail := func(err error) {
		if err != nil {
			problems = append(problems, err)
		}
	}

	if d.Logger == nil {
		fail(errors.New("httpapi: logger is required"))
	}

	if d.Store == nil {
		fail(errors.New("httpapi: store is required"))
	}

	if d.Sessions == nil {
		fail(errors.New("httpapi: sessions is required"))
	}

	if d.Hasher == nil {
		fail(errors.New("httpapi: hasher is required"))
	}

	if d.Health == nil {
		fail(errors.New("httpapi: health registry is required"))
	}

	if d.Sync == nil {
		fail(errors.New("httpapi: sync service is required"))
	}

	if len(d.CSRFKey) < session.MinKeyBytes {
		fail(fmt.Errorf("httpapi: csrf key needs at least %d bytes", session.MinKeyBytes))
	}

	if d.EnableBanking != nil && len(d.SessionKey) != sealedsession.KeyBytes {
		fail(fmt.Errorf("httpapi: session key needs exactly %d bytes", sealedsession.KeyBytes))
	}

	if d.EnableBanking != nil && d.CallbackURL == "" {
		fail(errors.New("httpapi: callback url is required"))
	}

	now := d.Now
	if now == nil {
		now = time.Now
	}

	clientIPs := clientip.NewResolver(d.TrustedProxies)

	// Without a session there is no token to check. The route then answers
	// 401 itself, so the protector has nothing to protect.
	protector, err := csrf.New(func(r *http.Request) (string, bool) {
		s, ok, err := d.Sessions.Read(r.Context(), r)
		if err != nil || !ok {
			return "", false
		}

		return csrf.Token(d.CSRFKey, s.ID), true
	})
	fail(err)

	if protector != nil {
		protector.OnRefusal(func(w http.ResponseWriter, r *http.Request, _ error) {
			api.WriteError(w, r, api.PermissionDenied("cross origin or stale request, please reload"))
		})

		for _, origin := range d.AllowedOrigins {
			fail(protector.TrustOrigin(origin))
		}
	}

	var cors *middleware.CORS

	if len(d.AllowedOrigins) > 0 {
		cors, err = middleware.NewCORS(middleware.CORSConfig{
			Origins:     d.AllowedOrigins,
			Headers:     []string{"Content-Type", csrf.HeaderName},
			Credentials: true,
		})
		fail(err)
	}

	rateLimit, err := middleware.NewRateLimit(middleware.RateLimitConfig{
		Limiter:  ratelimit.New(d.RateLimitBurst, d.RateLimitPer, maxRateLimitKeys),
		ClientIP: clientIPs,
		Respond:  rateLimitRespond,
	})
	fail(err)

	security := middleware.DefaultSecurity()
	if d.AllowPlainHTTP {
		// A browser on plain HTTP must never be told to upgrade every future
		// visit to HTTPS.
		security.HSTS = 0
	}

	metricsRegistry := metrics.NewRegistry()
	httpMetrics := metrics.NewHTTP(metricsRegistry)

	if err := errors.Join(problems...); err != nil {
		return Handlers{}, fmt.Errorf("httpapi: build handler: %w", err)
	}

	a := &app{
		logger:       d.Logger,
		store:        d.Store,
		sessions:     d.Sessions,
		hasher:       d.Hasher,
		sync:         d.Sync,
		csrfKey:      d.CSRFKey,
		bank:         d.EnableBanking,
		sessionKey:   d.SessionKey,
		callbackURL:  d.CallbackURL,
		now:          now,
		clientIPs:    clientIPs,
		loginByIP:    ratelimit.New(d.LoginBurst, d.LoginPer, maxRateLimitKeys),
		loginByEmail: ratelimit.New(d.LoginBurst, d.LoginPer, maxRateLimitKeys),
		reserved:     map[string]string{},
	}

	// route is the per handler chain, outermost first. It runs on the
	// handler the mux dispatches to and not in the outer chain, so a refusal
	// is counted against the real route.
	route := func(h http.Handler) http.Handler {
		var mws []middleware.Middleware
		if cors != nil {
			mws = append(mws, cors.Middleware)
		}

		mws = append(mws, rateLimit.Middleware, protector.Middleware)

		return middleware.Chain(h, mws...)
	}

	mux := http.NewServeMux()

	for _, register := range registrations {
		register(mux, route, a)
	}

	// The probes and the metrics live on Admin. Their patterns here answer
	// 404, so the metrics name the probed path and not the catch all.
	for _, path := range [...]string{"/metrics", "/healthz", "/readyz"} {
		mux.Handle(path, route(api.NotFoundHandler()))
		mux.Handle(path+"/", route(api.NotFoundHandler()))
	}

	// This server serves no page. A path no route matches answers the JSON
	// error shape, never HTML.
	mux.Handle("/", route(api.NotFoundHandler()))

	// RequestID and the security middleware replace the request, which the
	// metrics and the access log need not to have happened yet: they read
	// the pattern off the request value the mux matched.
	public := middleware.Chain(mux,
		middleware.Recover(d.Logger),
		middleware.RequestID(d.Logger),
		security.Middleware,
		httpMetrics.Middleware,
		middleware.AccessLog{ClientIP: clientIPs, Now: d.Now}.Middleware,
	)

	adminMux := http.NewServeMux()
	d.Health.Handle(adminMux)
	adminMux.Handle("GET /metrics", metrics.Handler(metricsRegistry))

	// Recover and RequestID only. A probe or a scrape is not browser
	// traffic, so headers, CSRF, the limiter and the access log add nothing.
	admin := middleware.Chain(adminMux,
		middleware.Recover(d.Logger),
		middleware.RequestID(d.Logger),
	)

	return Handlers{Public: public, Admin: admin, reserved: a.reserved}, nil
}
