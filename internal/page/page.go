// SPDX-License-Identifier: Elastic-2.0

// Package page cuts a list into pages. The cursor of a bounded list is the ID of the last item of a
// page, the one of a list read page by page its day and ID.
package page

import (
	"encoding/base64"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

// The limits of one page.
const (
	DefaultLimit = 50
	MaxLimit     = 200
)

// ErrInvalid says that the limit or the cursor of a request is not usable.
var ErrInvalid = errors.New("the limit or the cursor is not valid")

// Limit reads the parameter limit.
func Limit(limit *int) (int, error) {
	if limit == nil {
		return DefaultLimit, nil
	}
	if *limit < 1 || *limit > MaxLimit {
		return 0, ErrInvalid
	}
	return *limit, nil
}

// Cut returns the page of items that follows the cursor, and the cursor of the next page or nil.
func Cut[T any](limit *int, cursor *string, items []T, id func(T) uuid.UUID) ([]T, *string, error) {
	n, err := Limit(limit)
	if err != nil {
		return nil, nil, err
	}
	if cursor != nil && *cursor != "" {
		i := slices.IndexFunc(items, func(item T) bool { return id(item).String() == *cursor })
		if i < 0 {
			return nil, nil, ErrInvalid
		}
		items = items[i+1:]
	}
	if len(items) <= n {
		return items, nil, nil
	}
	next := id(items[n-1]).String()
	return items[:n], &next, nil
}

// Dated is the cursor of a list ordered by a day and an ID. The day is YYYY-MM-DD.
func Dated(date string, id uuid.UUID) string {
	return base64.RawURLEncoding.EncodeToString([]byte(date + " " + id.String()))
}

// ParseDated reads a cursor of Dated.
func ParseDated(cursor string) (date string, id uuid.UUID, err error) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return "", uuid.Nil, ErrInvalid
	}
	date, rest, _ := strings.Cut(string(raw), " ")
	if _, err := time.Parse(time.DateOnly, date); err != nil {
		return "", uuid.Nil, ErrInvalid
	}
	if id, err = uuid.Parse(rest); err != nil {
		return "", uuid.Nil, ErrInvalid
	}
	return date, id, nil
}
