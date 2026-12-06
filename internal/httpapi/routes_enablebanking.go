// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/enablebanking-go"
	"github.com/ostendorf-cloud/govue/api"

	"github.com/ostendorf-cloud/fintrack/internal/sealedsession"
	"github.com/ostendorf-cloud/fintrack/internal/storage"
)

const (
	// authStateTTL is how long a started authorisation accepts its state.
	authStateTTL = 15 * time.Minute

	// stateBytes is the size of the random state before encoding.
	stateBytes = 32

	// consentValidity is the consent a new authorisation asks for. A bank with
	// a shorter maximum wins.
	consentValidity = 90 * 24 * time.Hour

	// bankCallTimeout bounds one call to the Enable Banking API.
	bankCallTimeout = 20 * time.Second

	maxBankName = 200
	maxCode     = 4096
	maxState    = 256
)

var countryPattern = regexp.MustCompile(`^[A-Z]{2}$`)

// EnableBankingClient is the part of the Enable Banking client the routes use.
// *enablebanking.Client satisfies it.
type EnableBankingClient interface {
	ListASPSPs(ctx context.Context, opts enablebanking.ListASPSPsOptions) ([]enablebanking.ASPSP, error)
	StartAuth(ctx context.Context, req enablebanking.StartAuthRequest) (*enablebanking.StartAuthResponse, error)
	CreateSession(ctx context.Context, code string) (*enablebanking.Session, error)
}

type bankView struct {
	Name    string `json:"name"`
	Country string `json:"country"`
}

type startAuthorisationRequest struct {
	BankName string `json:"bank_name"`
	Country  string `json:"country"`
}

type startAuthorisationResponse struct {
	URL string `json:"url"`
}

type finishAuthorisationRequest struct {
	State string `json:"state"`
	Code  string `json:"code"`
}

// registerEnableBanking serves the Enable Banking routes of docs/api.md.
func registerEnableBanking(mux *http.ServeMux, route func(http.Handler) http.Handler, a *app) {
	mux.Handle("GET /api/v1/enablebanking/banks", route(a.authed(a.listBanks)))
	mux.Handle("POST /api/v1/provider-connections/{id}/authorisation", route(a.authed(a.startAuthorisation)))
	mux.Handle("POST /api/v1/provider-connections/{id}/authorisation/finish", route(a.authed(a.finishAuthorisation)))
}

// requireEnableBanking answers 503 when Enable Banking is not configured.
func (a *app) requireEnableBanking() error {
	if a.bank == nil {
		return api.Unavailable("Enable Banking is not configured").Exposed()
	}

	return nil
}

// bankError is the answer to a failed call to the Enable Banking API. The
// cause reaches the log only. The client keeps tokens, codes and session ids
// out of its errors.
func bankError(err error) error {
	return api.New(http.StatusBadGateway, "bad_gateway", "the bank service did not answer as expected").
		WithCause(err).Exposed()
}

func (a *app) listBanks(w http.ResponseWriter, r *http.Request) error {
	if err := a.requireEnableBanking(); err != nil {
		return err
	}

	country := r.URL.Query().Get("country")
	if !countryPattern.MatchString(country) {
		return api.Invalid("country is required and must be two upper case letters")
	}

	ctx, cancel := context.WithTimeout(r.Context(), bankCallTimeout)
	defer cancel()

	banks, err := a.bank.ListASPSPs(ctx, enablebanking.ListASPSPsOptions{Country: country})
	if err != nil {
		return bankError(err)
	}

	out := list[bankView]{Items: make([]bankView, 0, len(banks))}
	for _, b := range banks {
		out.Items = append(out.Items, bankView{Name: b.Name, Country: b.Country})
	}

	return api.Write(w, http.StatusOK, out)
}

// startAuthorisation starts the consent at the bank and stores the hash of
// its state. The row lock serialises it with finish.
func (a *app) startAuthorisation(w http.ResponseWriter, r *http.Request) error {
	if err := a.requireEnableBanking(); err != nil {
		return err
	}

	id, err := pathID(r)
	if err != nil {
		return err
	}

	var req startAuthorisationRequest
	if err := api.Decode(r, &req); err != nil {
		return err
	}

	if req.BankName == "" || len(req.BankName) > maxBankName {
		return api.Invalid("bank_name is required")
	}

	if !countryPattern.MatchString(req.Country) {
		return api.Invalid("country must be two upper case letters")
	}

	var url string

	err = a.tenantRun(r, func(ctx context.Context) error {
		conn, err := a.store.Connections().Lock(ctx, id)
		if err != nil {
			return err
		}

		if conn.Kind != storage.KindEnableBanking {
			return api.Conflict("only a connection of kind enablebanking has an authorisation")
		}

		// The read status counts a lapsed consent as expired, so the
		// operator can renew what the API reports as expired.
		if status := readStatus(conn, a.now()); status != storage.StatusPending && status != storage.StatusExpired {
			return api.Conflict("only a pending or expired connection can start an authorisation")
		}

		url, err = a.beginAuthorisation(ctx, id, req)

		return err
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusOK, startAuthorisationResponse{URL: url})
}

func (a *app) beginAuthorisation(ctx context.Context, id uuid.UUID, req startAuthorisationRequest) (string, error) {
	callCtx, cancel := context.WithTimeout(ctx, bankCallTimeout)
	defer cancel()

	banks, err := a.bank.ListASPSPs(callCtx, enablebanking.ListASPSPsOptions{Country: req.Country})
	if err != nil {
		return "", bankError(err)
	}

	validity := consentValidity
	known := false

	for _, b := range banks {
		if b.Name != req.BankName || b.Country != req.Country {
			continue
		}

		known = true

		if b.MaximumConsentValidity > 0 && b.MaximumConsentValidity < validity {
			validity = b.MaximumConsentValidity
		}

		break
	}

	if !known {
		return "", api.Invalid("the bank is unknown for this country")
	}

	state, err := newState()
	if err != nil {
		return "", api.Internal(err)
	}

	now := a.now()

	res, err := a.bank.StartAuth(callCtx, enablebanking.StartAuthRequest{
		ASPSP:       enablebanking.ASPSPRef{Name: req.BankName, Country: req.Country},
		State:       state,
		RedirectURL: a.callbackURL,
		ValidUntil:  now.Add(validity),
		PSUType:     "personal",
	})
	if err != nil {
		return "", bankError(err)
	}

	if res == nil || res.URL == "" {
		return "", bankError(errors.New("start authorisation: no url in the answer"))
	}

	hash := hashState(state)

	_, err = a.store.Connections().SetAuthorisation(ctx, id, storage.ConnectionAuth{
		StateHash:   hash[:],
		ExpiresAt:   now.Add(authStateTTL),
		BankName:    req.BankName,
		BankCountry: req.Country,
	})
	if err != nil {
		return "", err
	}

	return res.URL, nil
}

// finishAuthorisation checks the returned state, exchanges the code for a
// session and activates the connection.
func (a *app) finishAuthorisation(w http.ResponseWriter, r *http.Request) error {
	if err := a.requireEnableBanking(); err != nil {
		return err
	}

	id, err := pathID(r)
	if err != nil {
		return err
	}

	var req finishAuthorisationRequest
	if err := api.Decode(r, &req); err != nil {
		return err
	}

	if req.State == "" || len(req.State) > maxState {
		return api.Invalid("state is required")
	}

	if req.Code == "" || len(req.Code) > maxCode {
		return api.Invalid("code is required")
	}

	var done storage.Connection

	err = a.tenantRun(r, func(ctx context.Context) error {
		conn, err := a.store.Connections().Lock(ctx, id)
		if err != nil {
			return err
		}

		if conn.Kind != storage.KindEnableBanking || !conn.Auth.Started() {
			return api.Conflict("no authorisation is started for this connection")
		}

		got := hashState(req.State)
		if subtle.ConstantTimeCompare(got[:], conn.Auth.StateHash) != 1 {
			return api.Invalid("the state is unknown or does not match")
		}

		if !a.now().Before(conn.Auth.ExpiresAt) {
			return api.Invalid("the state has expired, start the authorisation again")
		}

		done, err = a.completeAuthorisation(ctx, conn, req.Code)

		return err
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusOK, newConnectionView(done, a.now()))
}

func (a *app) completeAuthorisation(ctx context.Context, conn storage.Connection, code string) (storage.Connection, error) {
	callCtx, cancel := context.WithTimeout(ctx, bankCallTimeout)
	defer cancel()

	session, err := a.bank.CreateSession(callCtx, code)
	if err != nil {
		return storage.Connection{}, bankError(err)
	}

	if session == nil || session.ID == "" {
		return storage.Connection{}, bankError(errors.New("create session: no session in the answer"))
	}

	// The answer of create session can carry no status. A session id without
	// a status means the consent was granted.
	if session.Status != "" && session.Status != enablebanking.SessionAuthorized {
		a.logger.WarnContext(ctx, "bank did not authorise the access", "session_status", string(session.Status))

		return storage.Connection{}, api.Invalid("the bank did not authorise the access")
	}

	sealed, err := sealedsession.Seal(a.sessionKey, sealedsession.ConnectionAAD(conn.ID), []byte(session.ID))
	if err != nil {
		return storage.Connection{}, api.Internal(fmt.Errorf("seal session: %w", err))
	}

	// A bank that names no end leaves the zero time. The consent then lasts
	// at most what the authorisation asked for.
	expires := session.ValidUntil
	if expires.IsZero() {
		expires = a.now().Add(consentValidity)
	}

	return a.store.Connections().CompleteAuthorisation(ctx, conn.ID, sealed, expires.UTC())
}

func newState() (string, error) {
	b := make([]byte, stateBytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("read random state: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(b), nil
}

func hashState(state string) [sha256.Size]byte { return sha256.Sum256([]byte(state)) }
