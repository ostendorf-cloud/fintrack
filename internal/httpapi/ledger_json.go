// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/ostendorf-cloud/govue/api"

	"github.com/ostendorf-cloud/fintrack/internal/money"
	"github.com/ostendorf-cloud/fintrack/internal/storage"
)

const (
	dateLayout = "2006-01-02"

	// defaultLimit and maxLimit bound a page of a list, see docs/api.md.
	defaultLimit = 100
	maxLimit     = 500

	// maxName bounds the free text names of connections and accounts.
	maxName = 200

	// maxText bounds the free text fields of a transaction.
	maxText = 1000
)

var currencyPattern = regexp.MustCompile(`^[A-Z]{3}$`)

// list is the answer of every list route.
type list[T any] struct {
	Items      []T    `json:"items"`
	NextCursor string `json:"next_cursor,omitempty"`
}

// requireSession answers 401 before the handler reads a path, a query or a
// body, so an unauthenticated call never sees a validation error.
func (a *app) requireSession(h api.HandlerFunc) api.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		if _, err := a.requireCaller(r); err != nil {
			return err
		}

		return h(w, r)
	}
}

// scoped runs fn in the tenant scope of the caller. A storage sentinel leaves
// as the matching API error.
func (a *app) scoped(r *http.Request, fn func(ctx context.Context) error) error {
	c, err := a.requireCaller(r)
	if err != nil {
		return err
	}

	return storageError(a.store.WithTenant(r.Context(), c.TenantID, fn))
}

// optionalDate is a date or null.
func optionalDate(t time.Time) *string {
	if t.IsZero() {
		return nil
	}

	s := t.UTC().Format(dateLayout)

	return &s
}

// optionalTimestamp is an RFC 3339 timestamp in UTC or null.
func optionalTimestamp(t time.Time) *string {
	if t.IsZero() {
		return nil
	}

	s := t.UTC().Format(time.RFC3339)

	return &s
}

// parseDate reads a YYYY-MM-DD date.
func parseDate(field, s string) (time.Time, error) {
	t, err := time.Parse(dateLayout, s)
	if err != nil {
		return time.Time{}, api.Invalid(field + " must be a date as YYYY-MM-DD")
	}

	return t, nil
}

// parseAmount reads a decimal string. The API never takes a float.
func parseAmount(field, s string) (money.Decimal, error) {
	d, err := money.Parse(s)
	if err != nil {
		return money.Zero, api.Invalid(field + " must be a decimal string such as \"-12.50\"")
	}

	return d, nil
}

// parseCurrency checks an ISO 4217 shaped code.
func parseCurrency(s string) (string, error) {
	if !currencyPattern.MatchString(s) {
		return "", api.Invalid("currency must be an ISO 4217 code such as EUR")
	}

	return s, nil
}

// checkText refuses an over long or invalid UTF-8 text.
func checkText(field, s string, limit int) error {
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > limit {
		return api.Invalid(field + " is too long or not valid text")
	}

	return nil
}

// checkName requires a non empty name.
func checkName(field, s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", api.Invalid(field + " is required")
	}

	if err := checkText(field, s, maxName); err != nil {
		return "", err
	}

	return s, nil
}

// parseLimit reads the limit query parameter.
func parseLimit(r *http.Request) (int, error) {
	raw := r.URL.Query().Get("limit")
	if raw == "" {
		return defaultLimit, nil
	}

	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > maxLimit {
		return 0, api.Invalid("limit must be a number from 1 to " + strconv.Itoa(maxLimit))
	}

	return n, nil
}

// encodeCursor makes the opaque cursor of a transaction page.
func encodeCursor(c storage.TransactionCursor) string {
	date := ""
	if !c.Date.IsZero() {
		date = c.Date.UTC().Format(dateLayout)
	}

	return base64.RawURLEncoding.EncodeToString([]byte(date + "|" + c.ID.String()))
}

// decodeCursor reads a cursor made by encodeCursor.
func decodeCursor(s string) (storage.TransactionCursor, error) {
	bad := api.Invalid("cursor is not valid")

	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return storage.TransactionCursor{}, bad
	}

	date, id, ok := strings.Cut(string(raw), "|")
	if !ok {
		return storage.TransactionCursor{}, bad
	}

	var c storage.TransactionCursor

	if date != "" {
		if c.Date, err = time.Parse(dateLayout, date); err != nil {
			return storage.TransactionCursor{}, bad
		}
	}

	if c.ID, err = uuid.Parse(id); err != nil {
		return storage.TransactionCursor{}, bad
	}

	return c, nil
}

// deferred holds the fields of docs/api.md that issue #5 builds. They are
// read as raw JSON so that this issue refuses them with 501 and never
// silently drops them.
type deferred struct {
	CategoryID json.RawMessage `json:"category_id"`
	ProjectID  json.RawMessage `json:"project_id"`
	TaxFlag    json.RawMessage `json:"tax_flag"`
	TagIDs     json.RawMessage `json:"tag_ids"`
}

// present reports whether the body names any of the fields. With strict
// false a null or an empty tag list counts as absent.
func (d deferred) present(strict bool) bool {
	for _, raw := range []json.RawMessage{d.CategoryID, d.ProjectID, d.TaxFlag, d.TagIDs} {
		if raw == nil {
			continue
		}

		text := strings.TrimSpace(string(raw))
		if !strict && (text == "null" || text == "[]") {
			continue
		}

		return true
	}

	return false
}

// errDeferred is the answer for a field that issue #5 builds.
func errDeferred() error {
	return api.New(http.StatusNotImplemented, "not_implemented", "this field is built by issue #5").Exposed()
}
