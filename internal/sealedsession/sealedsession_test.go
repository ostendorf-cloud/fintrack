// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

package sealedsession_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/ostendorf-cloud/fintrack/internal/sealedsession"
)

// Fixtures, not secrets.
var (
	keyA = bytes.Repeat([]byte{1}, sealedsession.KeyBytes)
	keyB = bytes.Repeat([]byte{2}, sealedsession.KeyBytes)
)

func TestSealOpen(t *testing.T) {
	t.Parallel()

	sealed, err := sealedsession.Seal(keyA, []byte("row-1"), []byte("session-id"))
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}

	if bytes.Contains(sealed, []byte("session-id")) {
		t.Error("sealed value holds the plaintext")
	}

	other, err := sealedsession.Seal(keyA, []byte("row-1"), []byte("session-id"))
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}

	if bytes.Equal(sealed, other) {
		t.Error("two seals of one value are equal, the nonce is not random")
	}

	tests := []struct {
		name    string
		key     []byte
		aad     []byte
		sealed  []byte
		want    string
		wantErr error
	}{
		{name: "same key and aad", key: keyA, aad: []byte("row-1"), sealed: sealed, want: "session-id"},
		{name: "other key", key: keyB, aad: []byte("row-1"), sealed: sealed, wantErr: sealedsession.ErrOpen},
		{name: "other aad", key: keyA, aad: []byte("row-2"), sealed: sealed, wantErr: sealedsession.ErrOpen},
		{name: "too short", key: keyA, aad: []byte("row-1"), sealed: []byte{1, 2, 3}, wantErr: sealedsession.ErrOpen},
		{name: "empty", key: keyA, aad: []byte("row-1"), sealed: nil, wantErr: sealedsession.ErrOpen},
		{name: "damaged", key: keyA, aad: []byte("row-1"), sealed: append(bytes.Clone(sealed[:len(sealed)-1]), sealed[len(sealed)-1]^1), wantErr: sealedsession.ErrOpen},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := sealedsession.Open(tt.key, tt.aad, tt.sealed)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}

			if string(got) != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSeal_rejectsShortKey(t *testing.T) {
	t.Parallel()

	if _, err := sealedsession.Seal([]byte("short"), nil, []byte("x")); err == nil {
		t.Error("Seal accepted a short key")
	}

	if _, err := sealedsession.Open([]byte("short"), nil, []byte("x")); err == nil {
		t.Error("Open accepted a short key")
	}
}
