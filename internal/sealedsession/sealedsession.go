// Copyright 2026 Simon Ostendorf
// SPDX-License-Identifier: Elastic-2.0

// Package sealedsession encrypts the session id of a bank consent for storage.
//
// The id is sealed with AES-256-GCM under the application session key. The
// stored form is the random nonce followed by the ciphertext. The caller binds
// the value to its row through the additional data, so a value copied to
// another row does not open.
package sealedsession

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"

	"github.com/google/uuid"
)

// KeyBytes is the length of the key, an AES-256 key.
const KeyBytes = 32

// ErrOpen means a stored value did not open: a wrong key, other additional
// data, or a damaged value.
var ErrOpen = errors.New("sealedsession: cannot open the value")

func newGCM(key []byte) (cipher.AEAD, error) {
	if len(key) != KeyBytes {
		return nil, fmt.Errorf("sealedsession: key must be %d bytes", KeyBytes)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("sealedsession: build cipher: %w", err)
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("sealedsession: build gcm: %w", err)
	}

	return gcm, nil
}

// ConnectionAAD is the additional data that binds a sealed session id to the
// connection row that stores it.
func ConnectionAAD(id uuid.UUID) []byte { return []byte(id.String()) }

// Seal encrypts plaintext under key with a fresh random nonce. aad is
// authenticated but not stored.
func Seal(key, aad, plaintext []byte) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}

	nonce := make([]byte, gcm.NonceSize(), gcm.NonceSize()+len(plaintext)+gcm.Overhead())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("sealedsession: read nonce: %w", err)
	}

	return gcm.Seal(nonce, nonce, plaintext, aad), nil
}

// Open decrypts a value Seal made. A failure answers ErrOpen.
func Open(key, aad, sealed []byte) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}

	if len(sealed) < gcm.NonceSize()+gcm.Overhead() {
		return nil, ErrOpen
	}

	nonce, ciphertext := sealed[:gcm.NonceSize()], sealed[gcm.NonceSize():]

	plaintext, err := gcm.Open(nil, nonce, ciphertext, aad)
	if err != nil {
		return nil, ErrOpen
	}

	return plaintext, nil
}
