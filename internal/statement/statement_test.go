// SPDX-License-Identifier: Elastic-2.0

package statement

import (
	"context"
	"errors"
	"testing"
)

// Only a few files are read at once, and a request that ends stops waiting.
func TestFilesAreReadAFewAtATime(t *testing.T) {
	t.Parallel()
	s := New(nil, nil)
	var release func()
	for range parallelFiles {
		var err error
		if release, err = s.slot(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.slot(ended); !errors.Is(err, context.Canceled) {
		t.Fatalf("one more than the limit: %v", err)
	}
	release()
	if _, err := s.slot(t.Context()); err != nil {
		t.Fatal(err)
	}
}
