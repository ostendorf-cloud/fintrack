// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/govue/api"

	"github.com/ostendorf-cloud/fintrack/internal/importer"
	"github.com/ostendorf-cloud/fintrack/internal/provider"
	"github.com/ostendorf-cloud/fintrack/internal/storage"
	ledgersync "github.com/ostendorf-cloud/fintrack/internal/sync"
)

// maxImportBytes is the import file limit of docs/api.md.
const maxImportBytes = importer.MaxSize

// multipartOverhead is what a request may carry beyond the file: the part
// headers, the boundaries and the small form fields.
const multipartOverhead = 64 << 10

// maxFormField bounds a text part of the import form.
const maxFormField = 1 << 10

type connectionView struct {
	ID               uuid.UUID `json:"id"`
	Kind             string    `json:"kind"`
	Name             string    `json:"name"`
	Status           string    `json:"status"`
	ConsentExpiresAt *string   `json:"consent_expires_at"`
	LastSyncedAt     *string   `json:"last_synced_at"`
}

// readStatus is the status the API reports. A stored active status turns into
// expired once the consent end is not after now, and into expiring once it is
// at most ledgersync.ExpiringWithin away. A stored expiring status turns into
// expired once the consent end has passed, because the last sync wrote it
// while the consent still ran. This matches the sync rule. The stored row
// keeps what the last sync wrote.
func readStatus(c storage.Connection, now time.Time) string {
	if (c.Status != storage.StatusActive && c.Status != storage.StatusExpiring) || c.ConsentExpiresAt.IsZero() {
		return c.Status
	}

	left := c.ConsentExpiresAt.Sub(now)

	switch {
	case left <= 0:
		return storage.StatusExpired
	case left <= ledgersync.ExpiringWithin:
		return storage.StatusExpiring
	default:
		return c.Status
	}
}

func newConnectionView(c storage.Connection, now time.Time) connectionView {
	return connectionView{
		ID:               c.ID,
		Kind:             string(c.Kind),
		Name:             c.Name,
		Status:           readStatus(c, now),
		ConsentExpiresAt: optionalTimestamp(c.ConsentExpiresAt),
		LastSyncedAt:     optionalTimestamp(c.LastSyncedAt),
	}
}

type createConnectionRequest struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

type importResponse struct {
	Imported int `json:"imported"`
	Skipped  int `json:"skipped"`
}

func registerProviderConnections(mux *http.ServeMux, route func(http.Handler) http.Handler, a *app) {
	mux.Handle("GET /api/v1/provider-connections", route(a.authed(a.listConnections)))
	mux.Handle("POST /api/v1/provider-connections", route(a.authed(a.createConnection)))
	mux.Handle("GET /api/v1/provider-connections/{id}", route(a.authed(a.getConnection)))
	mux.Handle("DELETE /api/v1/provider-connections/{id}", route(a.authed(a.deleteConnection)))
	mux.Handle("POST /api/v1/provider-connections/{id}/sync", route(a.authed(a.syncConnection)))
	mux.Handle("POST /api/v1/provider-connections/{id}/import", route(a.authed(a.importConnection)))
}

func (a *app) listConnections(w http.ResponseWriter, r *http.Request) error {
	out := list[connectionView]{Items: []connectionView{}}
	now := a.now()

	err := a.tenantRun(r, func(ctx context.Context) error {
		rows, err := a.store.Connections().List(ctx)
		if err != nil {
			return err
		}

		for _, c := range rows {
			out.Items = append(out.Items, newConnectionView(c, now))
		}

		return nil
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusOK, out)
}

func (a *app) createConnection(w http.ResponseWriter, r *http.Request) error {
	var req createConnectionRequest
	if err := api.Decode(r, &req); err != nil {
		return err
	}

	kind := storage.ConnectionKind(req.Kind)
	if !kind.Valid() {
		return api.Invalid("kind must be one of mock, manual, balance_only, file_import, enablebanking, paypal")
	}

	name, err := checkName("name", req.Name)
	if err != nil {
		return err
	}

	var created storage.Connection

	err = a.tenantRun(r, func(ctx context.Context) error {
		var err error

		created, err = a.store.Connections().Create(ctx, storage.Connection{Kind: kind, Name: name})

		return err
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusCreated, newConnectionView(created, a.now()))
}

func (a *app) getConnection(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}

	var c storage.Connection

	err = a.tenantRun(r, func(ctx context.Context) error {
		var err error

		c, err = a.store.Connections().Get(ctx, id)

		return err
	})
	if err != nil {
		return err
	}

	return api.Write(w, http.StatusOK, newConnectionView(c, a.now()))
}

func (a *app) deleteConnection(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}

	err = a.tenantRun(r, func(ctx context.Context) error {
		return a.store.Connections().Delete(ctx, id)
	})
	if err != nil {
		return err
	}

	api.NoContent(w)

	return nil
}

// syncConnection starts a sync in the background and answers 202 with the
// connection. A kind without a provider and a run in progress answer 409.
func (a *app) syncConnection(w http.ResponseWriter, r *http.Request) error {
	c, err := a.requireCaller(r)
	if err != nil {
		return err
	}

	id, err := pathID(r)
	if err != nil {
		return err
	}

	conn, err := a.sync.Start(r.Context(), c.TenantID, id)

	var limited *ledgersync.RateLimitError

	switch {
	case errors.As(err, &limited):
		return rateLimited(limited.RetryAfter)
	case errors.Is(err, ledgersync.ErrNotSyncable):
		return api.Conflict("this kind of connection has no provider to sync")
	case errors.Is(err, ledgersync.ErrBusy):
		return api.Conflict("a sync of this connection is already running")
	case err != nil:
		return storageError(err)
	}

	return api.Write(w, http.StatusAccepted, newConnectionView(conn, a.now()))
}

// importConnection reads one CSV or CAMT.053 file from a multipart form and
// writes it into the ledger. The optional part account_id names the account
// of a file that names none.
func (a *app) importConnection(w http.ResponseWriter, r *http.Request) error {
	c, err := a.requireCaller(r)
	if err != nil {
		return err
	}

	id, err := pathID(r)
	if err != nil {
		return err
	}

	// Refuse a connection of the wrong kind before the file is read.
	err = storageError(a.store.WithTenant(r.Context(), c.TenantID, func(ctx context.Context) error {
		conn, err := a.store.Connections().Get(ctx, id)
		if err != nil {
			return err
		}

		if conn.Kind != storage.KindFileImport {
			return api.Conflict("only a connection of kind file_import takes a file")
		}

		return nil
	}))
	if err != nil {
		return err
	}

	data, accountID, err := readImportForm(w, r)
	if err != nil {
		return err
	}

	statement, err := importer.Parse(bytes.NewReader(data), "")
	if errors.Is(err, provider.ErrInvalidFile) {
		return api.Invalid(err.Error())
	}

	if err != nil {
		return api.Internal(err)
	}

	res, err := a.sync.Import(r.Context(), c.TenantID, id, accountID, statement)

	switch {
	case errors.Is(err, ledgersync.ErrNotFileImport):
		return api.Conflict("only a connection of kind file_import takes a file")
	case errors.Is(err, ledgersync.ErrAccountRequired):
		return api.Invalid("the file names no account, send the part account_id")
	case err != nil:
		return storageError(err)
	}

	// The contract has no third counter, so a row the file changed counts as
	// imported. Skipped rows are the unchanged ones.
	return api.Write(w, http.StatusOK, importResponse{Imported: res.Imported + res.Updated, Skipped: res.Skipped})
}

// readImportForm streams the multipart body. It keeps the part file in memory
// up to the limit and reads the optional part account_id.
func readImportForm(w http.ResponseWriter, r *http.Request) ([]byte, *uuid.UUID, error) {
	mediaType, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/form-data" || params["boundary"] == "" {
		return nil, nil, api.Invalid("the body must be multipart/form-data")
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxImportBytes+multipartOverhead)
	reader := multipart.NewReader(r.Body, params["boundary"])

	var (
		data      []byte
		haveFile  bool
		accountID *uuid.UUID
	)

	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return nil, nil, importReadError(err)
		}

		switch part.FormName() {
		case "file":
			data, err = io.ReadAll(io.LimitReader(part, maxImportBytes+1))
			if err != nil {
				return nil, nil, importReadError(err)
			}

			if len(data) > maxImportBytes {
				return nil, nil, tooLarge()
			}

			haveFile = true
		case "account_id":
			raw, err := io.ReadAll(io.LimitReader(part, maxFormField))
			if err != nil {
				return nil, nil, importReadError(err)
			}

			parsed, err := uuid.Parse(string(bytes.TrimSpace(raw)))
			if err != nil {
				return nil, nil, api.Invalid("account_id must be a UUID")
			}

			accountID = &parsed
		default:
			return nil, nil, api.Invalid(fmt.Sprintf("unknown part %q", part.FormName()))
		}
	}

	if !haveFile {
		return nil, nil, api.Invalid("the part file is required")
	}

	return data, accountID, nil
}

func tooLarge() error {
	return api.New(http.StatusRequestEntityTooLarge, api.CodeRequestTooLarge,
		fmt.Sprintf("the file must be at most %d bytes", maxImportBytes))
}

// importReadError separates a body over the limit from a malformed one.
func importReadError(err error) error {
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		return tooLarge()
	}

	return api.Invalid("the multipart body is malformed")
}
