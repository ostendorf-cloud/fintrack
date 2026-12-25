// SPDX-License-Identifier: Elastic-2.0

// Package page cuts a bounded list into pages. The cursor is the ID of the last item of a page.
package page

import (
	"errors"
	"slices"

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
